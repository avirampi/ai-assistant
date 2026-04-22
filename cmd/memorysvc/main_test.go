package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AviramPiletzki/ai-assistant/internal/contracts"
	"github.com/AviramPiletzki/ai-assistant/internal/memory"

	_ "modernc.org/sqlite"
)

// failingPinger simulates a DB that fails health checks.
type failingPinger struct{}

func (f *failingPinger) PingContext(_ context.Context) error {
	return errors.New("connection refused")
}

// healthyPinger simulates a healthy DB ping.
type healthyPinger struct{}

func (h *healthyPinger) PingContext(_ context.Context) error { return nil }

// setupTestDB creates an in-memory SQLite DB with the memories schema.
func setupTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS memories (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL,
			key TEXT NOT NULL,
			value TEXT NOT NULL,
			category TEXT DEFAULT 'general',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`)
	if err != nil {
		t.Fatalf("create schema: %v", err)
	}
	return db
}

// post is a helper for sending a POST request with a JSON body.
func post(handler http.Handler, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func decodeResp(t *testing.T, rec *httptest.ResponseRecorder) contracts.ServiceResponse {
	t.Helper()
	var resp contracts.ServiceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return resp
}

// ── Healthz wrong method ──────────────────────────────────────────────────────

func TestHealthz_WrongMethod(t *testing.T) {
	handler := buildHandler(&healthyPinger{}, memory.NewService(setupTestDB(t)))

	req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}

// ── Health endpoint ───────────────────────────────────────────────────────────

func TestHealthz_Healthy(t *testing.T) {
	handler := buildHandler(&healthyPinger{}, memory.NewService(setupTestDB(t)))

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestHealthz_Unhealthy(t *testing.T) {
	handler := buildHandler(&failingPinger{}, memory.NewService(setupTestDB(t)))

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec.Code)
	}
	resp := decodeResp(t, rec)
	if resp.OK || resp.Error == nil || resp.Error.Code != "db_unhealthy" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

// ── Save → Recall → List → Delete flow ───────────────────────────────────────

func TestMemoryEndToEndFlow(t *testing.T) {
	db := setupTestDB(t)
	handler := buildHandler(&healthyPinger{}, memory.NewService(db))

	// Save
	rec := post(handler, "/v1/memory/save",
		`{"user_id":42,"key":"city","value":"Jerusalem","category":"personal"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("save: expected 200, got %d — %s", rec.Code, rec.Body)
	}
	resp := decodeResp(t, rec)
	if !resp.OK {
		t.Fatalf("save: expected ok=true, got %+v", resp)
	}

	// Recall
	rec = post(handler, "/v1/memory/recall", `{"user_id":42,"query":"city"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("recall: expected 200, got %d", rec.Code)
	}
	resp = decodeResp(t, rec)
	if !resp.OK || !strings.Contains(resp.Result, "Jerusalem") {
		t.Fatalf("recall: unexpected result: %+v", resp)
	}

	// List (no category filter)
	rec = post(handler, "/v1/memory/list", `{"user_id":42}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: expected 200, got %d", rec.Code)
	}
	resp = decodeResp(t, rec)
	if !resp.OK || !strings.Contains(resp.Result, "city") {
		t.Fatalf("list: unexpected result: %+v", resp)
	}

	// List with matching category filter
	rec = post(handler, "/v1/memory/list", `{"user_id":42,"category":"personal"}`)
	resp = decodeResp(t, rec)
	if !resp.OK || !strings.Contains(resp.Result, "Jerusalem") {
		t.Fatalf("list with category: expected Jerusalem, got %+v", resp)
	}

	// List with non-matching category — should return empty
	rec = post(handler, "/v1/memory/list", `{"user_id":42,"category":"work"}`)
	resp = decodeResp(t, rec)
	if !resp.OK || strings.Contains(resp.Result, "Jerusalem") {
		t.Fatalf("list with wrong category: expected no results, got %+v", resp)
	}

	// Delete
	rec = post(handler, "/v1/memory/delete", `{"user_id":42,"key":"city"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: expected 200, got %d", rec.Code)
	}
	resp = decodeResp(t, rec)
	if !resp.OK {
		t.Fatalf("delete: expected ok=true, got %+v", resp)
	}

	// Recall after delete — should return no matches
	rec = post(handler, "/v1/memory/recall", `{"user_id":42,"query":"city"}`)
	resp = decodeResp(t, rec)
	if !resp.OK || strings.Contains(resp.Result, "Jerusalem") {
		t.Fatalf("recall after delete: expected empty, got %+v", resp)
	}
}

// ── User isolation ────────────────────────────────────────────────────────────

func TestMemoryUserIsolation(t *testing.T) {
	db := setupTestDB(t)
	handler := buildHandler(&healthyPinger{}, memory.NewService(db))

	// Save under user 42
	rec := post(handler, "/v1/memory/save",
		`{"user_id":42,"key":"secret","value":"hidden","category":"personal"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("save: expected 200, got %d", rec.Code)
	}

	// Recall as a different user — must not see user 42's data
	rec = post(handler, "/v1/memory/recall", `{"user_id":99,"query":"secret"}`)
	resp := decodeResp(t, rec)
	if !resp.OK || strings.Contains(resp.Result, "hidden") {
		t.Fatalf("user isolation breach: user 99 saw user 42's memory: %+v", resp)
	}

	// List as user 99 — must be empty
	rec = post(handler, "/v1/memory/list", `{"user_id":99}`)
	resp = decodeResp(t, rec)
	if !resp.OK || strings.Contains(resp.Result, "secret") {
		t.Fatalf("user isolation breach on list: %+v", resp)
	}
}

// ── Save validation ───────────────────────────────────────────────────────────

func TestSave_EmptyKeyReturns400(t *testing.T) {
	handler := buildHandler(&healthyPinger{}, memory.NewService(setupTestDB(t)))
	rec := post(handler, "/v1/memory/save",
		`{"user_id":1,"key":"","value":"something","category":"general"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty key, got %d", rec.Code)
	}
	resp := decodeResp(t, rec)
	if resp.OK || resp.Error == nil || resp.Error.Code != "memory_save_failed" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

// ── Invalid payload cases ─────────────────────────────────────────────────────

func TestSave_InvalidJSON(t *testing.T) {
	handler := buildHandler(&healthyPinger{}, memory.NewService(setupTestDB(t)))
	rec := post(handler, "/v1/memory/save", `{bad}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	resp := decodeResp(t, rec)
	if resp.OK || resp.Error == nil || resp.Error.Code != "bad_request" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestRecall_InvalidJSON(t *testing.T) {
	handler := buildHandler(&healthyPinger{}, memory.NewService(setupTestDB(t)))
	rec := post(handler, "/v1/memory/recall", `{bad}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestDelete_InvalidJSON(t *testing.T) {
	handler := buildHandler(&healthyPinger{}, memory.NewService(setupTestDB(t)))
	rec := post(handler, "/v1/memory/delete", `{bad}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestList_InvalidJSON(t *testing.T) {
	handler := buildHandler(&healthyPinger{}, memory.NewService(setupTestDB(t)))
	rec := post(handler, "/v1/memory/list", `{bad}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

// ── Wrong method cases ────────────────────────────────────────────────────────

func TestSave_WrongMethod(t *testing.T) {
	handler := buildHandler(&healthyPinger{}, memory.NewService(setupTestDB(t)))

	req := httptest.NewRequest(http.MethodGet, "/v1/memory/save", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
	resp := decodeResp(t, rec)
	if resp.OK || resp.Error == nil || resp.Error.Code != "method_not_allowed" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestRecall_WrongMethod(t *testing.T) {
	handler := buildHandler(&healthyPinger{}, memory.NewService(setupTestDB(t)))
	req := httptest.NewRequest(http.MethodGet, "/v1/memory/recall", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}

func TestDelete_WrongMethod(t *testing.T) {
	handler := buildHandler(&healthyPinger{}, memory.NewService(setupTestDB(t)))
	req := httptest.NewRequest(http.MethodGet, "/v1/memory/delete", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}

func TestList_WrongMethod(t *testing.T) {
	handler := buildHandler(&healthyPinger{}, memory.NewService(setupTestDB(t)))
	req := httptest.NewRequest(http.MethodGet, "/v1/memory/list", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}
