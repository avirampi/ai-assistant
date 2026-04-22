package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/AviramPiletzki/ai-assistant/internal/contracts"
)

const (
	dispatchTimeout     = 30 * time.Second
	maxResponseBodySize = 10 << 20 // 10 MB
)

// HTTPDispatcher routes tool calls to their backing HTTP services.
// Memory and web-search go to Go microservices.
// Google tools (Calendar, Gmail, Tasks) go to the Python toolsvc bridge.
type HTTPDispatcher struct {
	memoryURL  string // e.g. http://localhost:8082
	searchURL  string // e.g. http://localhost:8081
	toolsvcURL string // e.g. http://localhost:8083
	client     *http.Client
}

// NewHTTPDispatcher creates a dispatcher. URLs are the base URLs of each service.
func NewHTTPDispatcher(memoryURL, searchURL, toolsvcURL string) *HTTPDispatcher {
	return &HTTPDispatcher{
		memoryURL:  memoryURL,
		searchURL:  searchURL,
		toolsvcURL: toolsvcURL,
		client:     &http.Client{Timeout: dispatchTimeout},
	}
}

// Dispatch routes a tool call by name and returns the string result.
func (d *HTTPDispatcher) Dispatch(
	ctx context.Context,
	toolName string,
	input json.RawMessage,
	userID int64,
) (string, error) {
	switch toolName {
	// ── Memory tools (Go memorysvc) ───────────────────────────────────────────
	case "save_memory":
		var req struct {
			Key      string `json:"key"`
			Value    string `json:"value"`
			Category string `json:"category"`
		}
		if err := json.Unmarshal(input, &req); err != nil {
			return "", fmt.Errorf("decode input: %w", err)
		}
		return d.callService(ctx, d.memoryURL+"/v1/memory/save", contracts.MemorySaveRequest{
			UserID:   userID,
			Key:      req.Key,
			Value:    req.Value,
			Category: req.Category,
		})

	case "recall_memory":
		var req struct {
			Query string `json:"query"`
		}
		if err := json.Unmarshal(input, &req); err != nil {
			return "", fmt.Errorf("decode input: %w", err)
		}
		return d.callService(ctx, d.memoryURL+"/v1/memory/recall", contracts.MemoryRecallRequest{
			UserID: userID,
			Query:  req.Query,
		})

	case "delete_memory":
		var req struct {
			Key string `json:"key"`
		}
		if err := json.Unmarshal(input, &req); err != nil {
			return "", fmt.Errorf("decode input: %w", err)
		}
		return d.callService(ctx, d.memoryURL+"/v1/memory/delete", contracts.MemoryDeleteRequest{
			UserID: userID,
			Key:    req.Key,
		})

	case "list_memories":
		var req struct {
			Category *string `json:"category"`
		}
		if err := json.Unmarshal(input, &req); err != nil {
			return "", fmt.Errorf("decode input: %w", err)
		}
		return d.callService(ctx, d.memoryURL+"/v1/memory/list", contracts.MemoryListRequest{
			UserID:   userID,
			Category: req.Category,
		})

	// ── Web search (Go searchsvc) ─────────────────────────────────────────────
	case "web_search":
		var req struct {
			Query      string `json:"query"`
			MaxResults int    `json:"max_results"`
		}
		if err := json.Unmarshal(input, &req); err != nil {
			return "", fmt.Errorf("decode input: %w", err)
		}
		return d.callService(ctx, d.searchURL+"/v1/web-search", contracts.WebSearchRequest{
			Query:      req.Query,
			MaxResults: req.MaxResults,
		})

	// ── Google Calendar (Python toolsvc) ──────────────────────────────────────
	case "get_upcoming_events":
		return d.callToolsvc(ctx, "/v1/calendar/get-events", input)
	case "create_event":
		return d.callToolsvc(ctx, "/v1/calendar/create-event", input)
	case "update_event":
		return d.callToolsvc(ctx, "/v1/calendar/update-event", input)
	case "delete_event":
		return d.callToolsvc(ctx, "/v1/calendar/delete-event", input)

	// ── Gmail (Python toolsvc) ────────────────────────────────────────────────
	case "search_emails":
		return d.callToolsvc(ctx, "/v1/gmail/search", input)
	case "read_email":
		return d.callToolsvc(ctx, "/v1/gmail/read", input)
	case "send_email":
		return d.callToolsvc(ctx, "/v1/gmail/send", input)
	case "create_draft":
		return d.callToolsvc(ctx, "/v1/gmail/draft", input)

	// ── Tasks (Python toolsvc) ────────────────────────────────────────────────
	case "get_tasks":
		return d.callToolsvc(ctx, "/v1/tasks/get", input)
	case "create_task":
		return d.callToolsvc(ctx, "/v1/tasks/create", input)
	case "complete_task":
		return d.callToolsvc(ctx, "/v1/tasks/complete", input)
	case "delete_task":
		return d.callToolsvc(ctx, "/v1/tasks/delete", input)

	default:
		return fmt.Sprintf("Tool '%s' is not yet implemented.", toolName), nil
	}
}

// callService POSTs body to url and extracts the result string from ServiceResponse.
func (d *HTTPDispatcher) callService(ctx context.Context, url string, body any) (string, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	return d.post(ctx, url, data)
}

// callToolsvc forwards raw input JSON directly to the Python toolsvc.
func (d *HTTPDispatcher) callToolsvc(ctx context.Context, path string, input json.RawMessage) (string, error) {
	return d.post(ctx, d.toolsvcURL+path, []byte(input))
}

func (d *HTTPDispatcher) post(ctx context.Context, url string, body []byte) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := d.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("http post %s: %w", url, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodySize))
	if err != nil {
		return "", fmt.Errorf("read body: %w", err)
	}

	var svc contracts.ServiceResponse
	if err := json.Unmarshal(raw, &svc); err != nil {
		return "", fmt.Errorf("decode response from %s: %w", url, err)
	}
	if !svc.OK {
		if svc.Error != nil {
			return "", fmt.Errorf("service error [%s]: %s", svc.Error.Code, svc.Error.Message)
		}
		return "", fmt.Errorf("service returned ok=false from %s", url)
	}
	return svc.Result, nil
}
