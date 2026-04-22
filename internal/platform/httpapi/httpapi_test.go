package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AviramPiletzki/ai-assistant/internal/contracts"
)

func TestDecodeJSONRejectsUnknownFields(t *testing.T) {
	body := bytes.NewBufferString(`{"known":"v","extra":"x"}`)
	req := httptest.NewRequest(http.MethodPost, "/x", body)
	var payload struct {
		Known string `json:"known"`
	}

	err := DecodeJSON(req, &payload)
	if err == nil {
		t.Fatal("expected error for unknown field")
	}
}

func TestWriteErrorShape(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteError(rec, http.StatusBadRequest, "bad_request", "Invalid input", false)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
	var out contracts.ServiceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if out.OK {
		t.Fatal("expected ok=false")
	}
	if out.Error == nil || out.Error.Code != "bad_request" {
		t.Fatalf("unexpected error payload: %+v", out.Error)
	}
}

func TestWithRequestLoggingSetsRequestIDHeader(t *testing.T) {
	handler := WithRequestLogging("svc", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	handler.ServeHTTP(rec, req)

	requestID := rec.Header().Get(RequestIDHeader)
	if requestID == "" {
		t.Fatal("expected request id header")
	}
}
