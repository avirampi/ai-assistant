package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/AviramPiletzki/ai-assistant/internal/contracts"
)

const RequestIDHeader = "X-Request-ID"

const maxRequestBodyBytes = 1 << 20 // 1 MB

func DecodeJSON(r *http.Request, out any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, maxRequestBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(out)
}

func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func WriteError(w http.ResponseWriter, status int, code string, message string, retryable bool) {
	WriteJSON(w, status, contracts.ServiceResponse{
		OK: false,
		Error: &contracts.ServiceError{
			Code:      code,
			Message:   message,
			Retryable: retryable,
		},
	})
}

func EnsureRequestID(r *http.Request) string {
	requestID := r.Header.Get(RequestIDHeader)
	if requestID != "" {
		return requestID
	}
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "rid-fallback"
	}
	return hex.EncodeToString(buf)
}

func WithRequestLogging(service string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID := EnsureRequestID(r)

		w.Header().Set(RequestIDHeader, requestID)
		next.ServeHTTP(w, r)

		log.Printf(
			"service=%s request_id=%s method=%s path=%s duration_ms=%d",
			service,
			requestID,
			r.Method,
			r.URL.Path,
			time.Since(start).Milliseconds(),
		)
	})
}
