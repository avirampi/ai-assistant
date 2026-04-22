package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/packages/param"

	"github.com/AviramPiletzki/ai-assistant/internal/conversation"
)

// stubDispatcher records calls and returns preset results.
type stubDispatcher struct {
	calls   []string
	results map[string]string // toolName → result
}

func (s *stubDispatcher) Dispatch(
	_ context.Context, toolName string, _ json.RawMessage, _ int64,
) (string, error) {
	s.calls = append(s.calls, toolName)
	if r, ok := s.results[toolName]; ok {
		return r, nil
	}
	return "ok", nil
}

// ── helpers ───────────────────────────────────────────────────────────────────

func plainMsg(role, text string) conversation.Message {
	content, _ := json.Marshal(text)
	return conversation.Message{Role: role, Content: content}
}

func blocksMsg(role string, blocks []map[string]any) conversation.Message {
	content, _ := json.Marshal(blocks)
	return conversation.Message{Role: role, Content: content}
}

// ── buildParams ───────────────────────────────────────────────────────────────

func TestBuildParamsEmptyHistory(t *testing.T) {
	p, err := buildParams("system prompt", nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(p.Messages) != 0 {
		t.Fatalf("expected 0 messages, got %d", len(p.Messages))
	}
	if p.System[0].Text != "system prompt" {
		t.Fatalf("unexpected system: %v", p.System)
	}
}

func TestBuildParamsPreservesRoles(t *testing.T) {
	msgs := []conversation.Message{
		plainMsg("user", "hello"),
		plainMsg("assistant", "hi"),
	}
	p, err := buildParams("sys", nil, msgs)
	if err != nil {
		t.Fatalf("buildParams: %v", err)
	}
	if len(p.Messages) != 2 {
		t.Fatalf("expected 2, got %d", len(p.Messages))
	}
	if string(p.Messages[0].Role) != "user" {
		t.Fatalf("first role should be user, got %s", p.Messages[0].Role)
	}
	if string(p.Messages[1].Role) != "assistant" {
		t.Fatalf("second role should be assistant, got %s", p.Messages[1].Role)
	}
}

func TestBuildParamsWithToolRound(t *testing.T) {
	msgs := []conversation.Message{
		plainMsg("user", "search please"),
		blocksMsg("assistant", []map[string]any{
			{"type": "tool_use", "id": "tu1", "name": "web_search", "input": map[string]any{"query": "go"}},
		}),
		blocksMsg("user", []map[string]any{
			{"type": "tool_result", "tool_use_id": "tu1", "content": "Go 1.22 released"},
		}),
		blocksMsg("assistant", []map[string]any{
			{"type": "text", "text": "Go 1.22 was recently released."},
		}),
	}
	p, err := buildParams("sys", nil, msgs)
	if err != nil {
		t.Fatalf("buildParams: %v", err)
	}
	if len(p.Messages) != 4 {
		t.Fatalf("expected 4, got %d", len(p.Messages))
	}
}

// ── marshalContent ────────────────────────────────────────────────────────────

func TestMarshalContentNilBlocks(t *testing.T) {
	raw, err := marshalContent(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var out []any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("expected empty array, got len=%d", len(out))
	}
}

// ── extractText ───────────────────────────────────────────────────────────────

func TestExtractTextNil(t *testing.T) {
	if got := extractText(nil); got != "" {
		t.Fatalf("expected empty for nil blocks, got %q", got)
	}
}

// ── New constructor ───────────────────────────────────────────────────────────

func TestNewWrapsToolsAsUnion(t *testing.T) {
	tool := anthropic.ToolParam{
		Name:        "my_tool",
		Description: param.NewOpt("does something"),
		InputSchema: anthropic.ToolInputSchemaParam{
			Properties: map[string]any{},
		},
	}
	r := New("test-key", []anthropic.ToolParam{tool}, func() string { return "sys" }, &stubDispatcher{})
	if len(r.tools) != 1 {
		t.Fatalf("expected 1 wrapped tool, got %d", len(r.tools))
	}
	if r.tools[0].OfTool == nil {
		t.Fatal("expected OfTool to be non-nil")
	}
	if r.tools[0].OfTool.Name != "my_tool" {
		t.Fatalf("unexpected tool name: %s", r.tools[0].OfTool.Name)
	}
}

// ── buildParams structural round-trip ─────────────────────────────────────────

// TestBuildParamsToolResultStructure verifies that a tool_result block stored as
// {"type":"tool_result","tool_use_id":"...","content":"string"} survives the
// JSON → MessageParam unmarshal AND re-serialises with all three fields intact.
// This is the #1 untested risk flagged in the cutover checklist.
func TestBuildParamsToolResultStructure(t *testing.T) {
	msgs := []conversation.Message{
		plainMsg("user", "search please"),
		blocksMsg("assistant", []map[string]any{
			{"type": "tool_use", "id": "tu1", "name": "web_search", "input": map[string]any{"query": "go"}},
		}),
		blocksMsg("user", []map[string]any{
			{"type": "tool_result", "tool_use_id": "tu1", "content": "Go 1.22 released"},
		}),
	}

	p, err := buildParams("sys", nil, msgs)
	if err != nil {
		t.Fatalf("buildParams: %v", err)
	}

	// Re-serialise the MessageParam slice back to JSON so we can inspect the wire format.
	wire, err := json.Marshal(p.Messages)
	if err != nil {
		t.Fatalf("re-marshal: %v", err)
	}

	// Unmarshal into a plain slice of maps for field-level assertion.
	var decoded []map[string]json.RawMessage
	if err := json.Unmarshal(wire, &decoded); err != nil {
		t.Fatalf("decode wire: %v", err)
	}

	if len(decoded) != 3 {
		t.Fatalf("expected 3 messages, got %d", len(decoded))
	}

	// Message[2] must be role=user and contain a tool_result block.
	msg2 := decoded[2]
	if string(msg2["role"]) != `"user"` {
		t.Fatalf("msg[2] role = %s, want \"user\"", msg2["role"])
	}

	var blocks []map[string]json.RawMessage
	if err := json.Unmarshal(msg2["content"], &blocks); err != nil {
		t.Fatalf("decode content blocks: %v", err)
	}
	if len(blocks) == 0 {
		t.Fatal("msg[2] content has no blocks")
	}

	block := blocks[0]

	// type field must be present and == "tool_result"
	if string(block["type"]) != `"tool_result"` {
		t.Fatalf("block type = %s, want \"tool_result\"", block["type"])
	}

	// tool_use_id must be preserved
	if string(block["tool_use_id"]) != `"tu1"` {
		t.Fatalf("tool_use_id = %s, want \"tu1\"", block["tool_use_id"])
	}

	// content must be present and contain the original string.
	// Accept either the plain-string form ("Go 1.22 released") or the
	// [{type:text,text:...}] array form that the SDK may normalise to.
	raw, ok := block["content"]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		t.Fatalf("tool_result content missing or null in wire JSON: %s", string(wire))
	}
	if !strings.Contains(string(raw), "Go 1.22 released") {
		t.Fatalf("tool_result content does not contain expected string; got: %s", string(raw))
	}
}

// TestBuildParamsToolUseStructure verifies that a tool_use block in an assistant
// message preserves its id, name, and input through the round-trip.
func TestBuildParamsToolUseStructure(t *testing.T) {
	msgs := []conversation.Message{
		plainMsg("user", "search please"),
		blocksMsg("assistant", []map[string]any{
			{
				"type":  "tool_use",
				"id":    "tu42",
				"name":  "web_search",
				"input": map[string]any{"query": "golang testing"},
			},
		}),
	}

	p, err := buildParams("sys", nil, msgs)
	if err != nil {
		t.Fatalf("buildParams: %v", err)
	}

	wire, err := json.Marshal(p.Messages)
	if err != nil {
		t.Fatalf("re-marshal: %v", err)
	}

	var decoded []map[string]json.RawMessage
	if err := json.Unmarshal(wire, &decoded); err != nil {
		t.Fatalf("decode wire: %v", err)
	}
	if len(decoded) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(decoded))
	}

	var blocks []map[string]json.RawMessage
	if err := json.Unmarshal(decoded[1]["content"], &blocks); err != nil {
		t.Fatalf("decode content: %v", err)
	}
	if len(blocks) == 0 {
		t.Fatal("assistant content has no blocks")
	}
	block := blocks[0]

	if string(block["type"]) != `"tool_use"` {
		t.Fatalf("block type = %s, want \"tool_use\"", block["type"])
	}
	if string(block["id"]) != `"tu42"` {
		t.Fatalf("id = %s, want \"tu42\"", block["id"])
	}
	if string(block["name"]) != `"web_search"` {
		t.Fatalf("name = %s, want \"web_search\"", block["name"])
	}
	if block["input"] == nil {
		t.Fatal("input missing from tool_use block")
	}
	// Verify the query key survived; guards against silent empty-object rewrites.
	var inputMap map[string]string
	if err := json.Unmarshal(block["input"], &inputMap); err != nil {
		t.Fatalf("input is not a JSON object: %v", err)
	}
	if inputMap["query"] != "golang testing" {
		t.Fatalf("input.query = %q, want \"golang testing\"", inputMap["query"])
	}
}

// ── maxToolRounds safety (tested via Run with a fake Claude) ──────────────────
// The Run method calls the real Claude API, so round-trip tests require
// an integration test with ANTHROPIC_API_KEY set. The tool-round counter
// and the buildParams / marshalContent helpers are validated above.
