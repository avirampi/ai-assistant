package conversation

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"

	_ "modernc.org/sqlite"
)

func setupDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS conversations (
			user_id    INTEGER PRIMARY KEY,
			messages   TEXT    NOT NULL DEFAULT '[]',
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`)
	if err != nil {
		t.Fatalf("create schema: %v", err)
	}
	return db
}

func textMsg(role, text string) Message {
	content, _ := json.Marshal(text)
	return Message{Role: role, Content: content}
}

func blocksMsg(role string, blocks []map[string]any) Message {
	content, _ := json.Marshal(blocks)
	return Message{Role: role, Content: content}
}

// ── Load/Save/Clear ───────────────────────────────────────────────────────────

func TestLoadEmpty(t *testing.T) {
	store := NewStore(setupDB(t))
	msgs, err := store.Load(context.Background(), 1)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(msgs) != 0 {
		t.Fatalf("expected empty, got %d messages", len(msgs))
	}
}

func TestSaveAndLoad(t *testing.T) {
	store := NewStore(setupDB(t))
	ctx := context.Background()

	msgs := []Message{
		textMsg("user", "hello"),
		textMsg("assistant", "hi"),
	}
	if err := store.Save(ctx, 42, msgs); err != nil {
		t.Fatalf("save: %v", err)
	}

	loaded, err := store.Load(ctx, 42)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(loaded))
	}
	if loaded[0].Role != "user" || loaded[1].Role != "assistant" {
		t.Fatalf("unexpected roles: %v", loaded)
	}
}

func TestClear(t *testing.T) {
	store := NewStore(setupDB(t))
	ctx := context.Background()

	_ = store.Save(ctx, 7, []Message{textMsg("user", "hello")})
	if err := store.Clear(ctx, 7); err != nil {
		t.Fatalf("clear: %v", err)
	}

	msgs, _ := store.Load(ctx, 7)
	if len(msgs) != 0 {
		t.Fatalf("expected empty after clear, got %d", len(msgs))
	}
}

func TestSaveTrimsToMaxTurns(t *testing.T) {
	store := NewStore(setupDB(t))
	ctx := context.Background()

	// Build 50 plain user messages
	big := make([]Message, 50)
	for i := range big {
		big[i] = textMsg("user", "msg")
	}
	_ = store.Save(ctx, 1, big)

	loaded, _ := store.Load(ctx, 1)
	if len(loaded) > maxTurns {
		t.Fatalf("expected at most %d messages, got %d", maxTurns, len(loaded))
	}
}

// ── Sanitize ──────────────────────────────────────────────────────────────────

func toolUseMsg() Message {
	return blocksMsg("assistant", []map[string]any{
		{"type": "tool_use", "id": "abc", "name": "search", "input": map[string]any{"q": "x"}},
	})
}

func toolResultMsg() Message {
	return blocksMsg("user", []map[string]any{
		{"type": "tool_result", "tool_use_id": "abc", "content": "result"},
	})
}

func TestSanitizeStripsLeadingToolResult(t *testing.T) {
	msgs := []Message{
		toolResultMsg(), // orphaned — no preceding tool_use
		textMsg("user", "hello"),
	}
	out := sanitize(msgs)
	if len(out) != 1 || out[0].Role != "user" {
		t.Fatalf("expected 1 user message after stripping orphan, got %v", out)
	}
}

func TestSanitizeStripsLeadingAssistant(t *testing.T) {
	msgs := []Message{
		textMsg("assistant", "hello"),
		textMsg("user", "world"),
	}
	out := sanitize(msgs)
	if len(out) != 1 || out[0].Role != "user" {
		t.Fatalf("expected leading assistant dropped, got %v", out)
	}
}

func TestSanitizeStripsTrailingToolUse(t *testing.T) {
	msgs := []Message{
		textMsg("user", "hello"),
		toolUseMsg(), // trailing tool_use with no following tool_result
	}
	out := sanitize(msgs)
	if len(out) != 1 || out[0].Role != "user" {
		t.Fatalf("expected trailing tool_use dropped, got %v", out)
	}
}

func TestSanitizeKeepsValidToolRound(t *testing.T) {
	msgs := []Message{
		textMsg("user", "search for x"),
		toolUseMsg(),
		toolResultMsg(),
		textMsg("assistant", "found it"),
	}
	out := sanitize(msgs)
	if len(out) != 4 {
		t.Fatalf("expected 4 messages preserved, got %d", len(out))
	}
}

func TestSanitizeEmptyInput(t *testing.T) {
	out := sanitize(nil)
	if len(out) != 0 {
		t.Fatalf("expected empty, got %v", out)
	}
}
