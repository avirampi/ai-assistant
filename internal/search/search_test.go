package search

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWebSearchFormatsResults(t *testing.T) {
	origURL := tavilySearchURL
	defer func() { tavilySearchURL = origURL }()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("expected POST, got %s", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"title":"Result A","url":"https://a.test","content":"first"},{"title":"Result B","url":"https://b.test","content":"second"}]}`))
	}))
	defer server.Close()

	tavilySearchURL = server.URL
	client := NewClient("test-key")
	got, err := client.WebSearch(context.Background(), "golang", 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(got, "**Result A**") || !strings.Contains(got, "**Result B**") {
		t.Fatalf("unexpected formatted output: %s", got)
	}
}

func TestWebSearchNoResultsMessage(t *testing.T) {
	origURL := tavilySearchURL
	defer func() { tavilySearchURL = origURL }()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[]}`))
	}))
	defer server.Close()

	tavilySearchURL = server.URL
	client := NewClient("test-key")
	got, err := client.WebSearch(context.Background(), "nothing", 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got != "No results found for 'nothing'." {
		t.Fatalf("unexpected empty-result response: %s", got)
	}
}

func TestWebSearchRejectsEmptyQuery(t *testing.T) {
	client := NewClient("test-key")
	_, err := client.WebSearch(context.Background(), "   ", 1)
	if err == nil {
		t.Fatal("expected error for empty query")
	}
}
