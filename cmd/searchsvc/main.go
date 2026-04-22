package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/AviramPiletzki/ai-assistant/internal/contracts"
	"github.com/AviramPiletzki/ai-assistant/internal/platform/httpapi"
	"github.com/AviramPiletzki/ai-assistant/internal/search"
)

type searchService interface {
	WebSearch(ctx context.Context, query string, maxResults int) (string, error)
}

func buildHandler(svc searchService) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			httpapi.WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Only GET is supported", false)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("/v1/web-search", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			httpapi.WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Only POST is supported", false)
			return
		}

		var req contracts.WebSearchRequest
		if err := httpapi.DecodeJSON(r, &req); err != nil {
			httpapi.WriteError(w, http.StatusBadRequest, "bad_request", "Invalid request body", false)
			return
		}
		if strings.TrimSpace(req.Query) == "" {
			httpapi.WriteError(w, http.StatusBadRequest, "bad_request", "query must not be empty", false)
			return
		}

		result, err := svc.WebSearch(r.Context(), req.Query, req.MaxResults)
		if err != nil {
			httpapi.WriteError(w, http.StatusBadGateway, "search_failed", err.Error(), true)
			return
		}

		httpapi.WriteJSON(w, http.StatusOK, contracts.ServiceResponse{
			OK:     true,
			Result: result,
		})
	})

	return httpapi.WithRequestLogging("searchsvc", mux)
}

func main() {
	apiKey := os.Getenv("TAVILY_API_KEY")
	if apiKey == "" {
		log.Fatal("TAVILY_API_KEY is required")
	}

	client := search.NewClient(apiKey)

	port := os.Getenv("GO_WEB_SEARCH_PORT")
	if port == "" {
		port = "8081"
	}
	if _, err := strconv.Atoi(port); err != nil {
		log.Fatalf("invalid GO_WEB_SEARCH_PORT: %s", port)
	}

	log.Printf("search service listening on :%s", port)
	handler := buildHandler(client)
	if err := http.ListenAndServe(":"+port, handler); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
