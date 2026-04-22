package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AviramPiletzki/ai-assistant/internal/contracts"
)

// stubSearchSvc is a controllable searchService for endpoint tests.
type stubSearchSvc struct {
	result string
	err    error
}

func (s *stubSearchSvc) WebSearch(_ context.Context, _ string, _ int) (string, error) {
	return s.result, s.err
}

func decodeResp(t *testing.T, rec *httptest.ResponseRecorder) contracts.ServiceResponse {
	t.Helper()
	var resp contracts.ServiceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return resp
}

func TestSearchEndpoint_ValidRequest(t *testing.T) {
	svc := &stubSearchSvc{result: "some result text"}
	handler := buildHandler(svc)

	body := bytes.NewBufferString(`{"query":"golang","max_results":3}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/web-search", body)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	resp := decodeResp(t, rec)
	if !resp.OK || !strings.Contains(resp.Result, "some result text") {
		t.Fatalf("unexpected result: %+v", resp)
	}
}

func TestSearchEndpoint_InvalidJSON(t *testing.T) {
	handler := buildHandler(&stubSearchSvc{})

	req := httptest.NewRequest(http.MethodPost, "/v1/web-search", bytes.NewBufferString(`{bad json`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	resp := decodeResp(t, rec)
	if resp.OK || resp.Error == nil || resp.Error.Code != "bad_request" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestSearchEndpoint_EmptyQuery(t *testing.T) {
	handler := buildHandler(&stubSearchSvc{result: "should not reach"})

	req := httptest.NewRequest(http.MethodPost, "/v1/web-search",
		bytes.NewBufferString(`{"query":"   ","max_results":1}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty query, got %d", rec.Code)
	}
	resp := decodeResp(t, rec)
	if resp.OK || resp.Error == nil || resp.Error.Code != "bad_request" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestSearchEndpoint_WrongMethod(t *testing.T) {
	handler := buildHandler(&stubSearchSvc{})

	req := httptest.NewRequest(http.MethodGet, "/v1/web-search", nil)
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

func TestSearchEndpoint_ServiceError(t *testing.T) {
	svc := &stubSearchSvc{err: errors.New("upstream timeout")}
	handler := buildHandler(svc)

	body := bytes.NewBufferString(`{"query":"fail","max_results":1}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/web-search", body)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", rec.Code)
	}
	resp := decodeResp(t, rec)
	if resp.OK || resp.Error == nil || resp.Error.Code != "search_failed" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestSearchHealthz(t *testing.T) {
	handler := buildHandler(&stubSearchSvc{})

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

func TestSearchHealthz_WrongMethod(t *testing.T) {
	handler := buildHandler(&stubSearchSvc{})

	req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}
}
