package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/AviramPiletzki/ai-assistant/internal/contracts"
	"github.com/AviramPiletzki/ai-assistant/internal/memory"
	"github.com/AviramPiletzki/ai-assistant/internal/platform/httpapi"
	"github.com/AviramPiletzki/ai-assistant/internal/platform/sqlite"
)

type memoryService interface {
	Save(ctx context.Context, userID int64, key, value, category string) (string, error)
	Recall(ctx context.Context, userID int64, query string) (string, error)
	Delete(ctx context.Context, userID int64, key string) (string, error)
	List(ctx context.Context, userID int64, category *string) (string, error)
}

type dbPinger interface {
	PingContext(ctx context.Context) error
}

func buildHandler(pinger dbPinger, mem memoryService) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			httpapi.WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Only GET is supported", false)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pinger.PingContext(ctx); err != nil {
			httpapi.WriteError(w, http.StatusServiceUnavailable, "db_unhealthy", "Database ping failed", true)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("/v1/memory/save", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			httpapi.WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Only POST is supported", false)
			return
		}
		var req contracts.MemorySaveRequest
		if err := httpapi.DecodeJSON(r, &req); err != nil {
			httpapi.WriteError(w, http.StatusBadRequest, "bad_request", "Invalid request body", false)
			return
		}
		result, err := mem.Save(r.Context(), req.UserID, req.Key, req.Value, req.Category)
		if err != nil {
			var ve *memory.ValidationError
			if errors.As(err, &ve) {
				httpapi.WriteError(w, http.StatusBadRequest, "memory_save_failed", err.Error(), false)
			} else {
				httpapi.WriteError(w, http.StatusInternalServerError, "memory_save_failed", err.Error(), true)
			}
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, contracts.ServiceResponse{OK: true, Result: result})
	})

	mux.HandleFunc("/v1/memory/recall", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			httpapi.WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Only POST is supported", false)
			return
		}
		var req contracts.MemoryRecallRequest
		if err := httpapi.DecodeJSON(r, &req); err != nil {
			httpapi.WriteError(w, http.StatusBadRequest, "bad_request", "Invalid request body", false)
			return
		}
		result, err := mem.Recall(r.Context(), req.UserID, req.Query)
		if err != nil {
			httpapi.WriteError(w, http.StatusInternalServerError, "memory_recall_failed", err.Error(), true)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, contracts.ServiceResponse{OK: true, Result: result})
	})

	mux.HandleFunc("/v1/memory/delete", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			httpapi.WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Only POST is supported", false)
			return
		}
		var req contracts.MemoryDeleteRequest
		if err := httpapi.DecodeJSON(r, &req); err != nil {
			httpapi.WriteError(w, http.StatusBadRequest, "bad_request", "Invalid request body", false)
			return
		}
		result, err := mem.Delete(r.Context(), req.UserID, req.Key)
		if err != nil {
			httpapi.WriteError(w, http.StatusInternalServerError, "memory_delete_failed", err.Error(), true)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, contracts.ServiceResponse{OK: true, Result: result})
	})

	mux.HandleFunc("/v1/memory/list", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			httpapi.WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Only POST is supported", false)
			return
		}
		var req contracts.MemoryListRequest
		if err := httpapi.DecodeJSON(r, &req); err != nil {
			httpapi.WriteError(w, http.StatusBadRequest, "bad_request", "Invalid request body", false)
			return
		}
		result, err := mem.List(r.Context(), req.UserID, req.Category)
		if err != nil {
			httpapi.WriteError(w, http.StatusInternalServerError, "memory_list_failed", err.Error(), true)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, contracts.ServiceResponse{OK: true, Result: result})
	})

	return httpapi.WithRequestLogging("memorysvc", mux)
}

func main() {
	dbPath := os.Getenv("GO_MEMORY_DB_PATH")
	if dbPath == "" {
		dbPath = "data/assistant.db"
	}

	db, err := sqlite.Open(dbPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	port := os.Getenv("GO_MEMORY_PORT")
	if port == "" {
		port = "8082"
	}
	if _, err := strconv.Atoi(port); err != nil {
		log.Fatalf("invalid GO_MEMORY_PORT: %s", port)
	}

	log.Printf("memory service listening on :%s", port)
	handler := buildHandler(db, memory.NewService(db))
	if err := http.ListenAndServe(":"+port, handler); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
