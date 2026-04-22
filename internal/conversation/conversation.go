// Package conversation handles loading, saving, and sanitizing per-user
// conversation history stored as a JSON array in the SQLite conversations table.
// It mirrors the logic in bot/conversation.py.
package conversation

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// Message is one turn in the conversation history. Content can be a plain
// string (user text) or a list of content blocks (assistant tool-use turns).
// We keep it as raw JSON so Go doesn't have to know about every block type.
type Message struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

const maxTurns = 40

// Store manages conversation history in SQLite.
type Store struct {
	db *sql.DB
}

// NewStore wraps an open *sql.DB. Call sqlite.Open before this.
func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// Load returns the sanitized conversation history for user, or an empty slice.
func (s *Store) Load(ctx context.Context, userID int64) ([]Message, error) {
	var raw string
	err := s.db.QueryRowContext(
		ctx,
		"SELECT messages FROM conversations WHERE user_id = ?",
		userID,
	).Scan(&raw)
	if err == sql.ErrNoRows {
		return []Message{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load conversation: %w", err)
	}

	var msgs []Message
	if err := json.Unmarshal([]byte(raw), &msgs); err != nil {
		return []Message{}, nil // corrupt row — treat as empty
	}
	return sanitize(msgs), nil
}

// Save trims to maxTurns, sanitizes, and upserts the history.
func (s *Store) Save(ctx context.Context, userID int64, msgs []Message) error {
	if len(msgs) > maxTurns {
		msgs = msgs[len(msgs)-maxTurns:]
	}
	msgs = sanitize(msgs)

	data, err := json.Marshal(msgs)
	if err != nil {
		return fmt.Errorf("marshal conversation: %w", err)
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO conversations (user_id, messages, updated_at)
		VALUES (?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(user_id) DO UPDATE SET
			messages   = excluded.messages,
			updated_at = excluded.updated_at`,
		userID, string(data),
	)
	if err != nil {
		return fmt.Errorf("save conversation: %w", err)
	}
	return nil
}

// Clear wipes the history for user.
func (s *Store) Clear(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO conversations (user_id, messages)
		VALUES (?, '[]')
		ON CONFLICT(user_id) DO UPDATE SET messages = '[]', updated_at = CURRENT_TIMESTAMP`,
		userID,
	)
	if err != nil {
		return fmt.Errorf("clear conversation: %w", err)
	}
	return nil
}

// sanitize removes leading orphaned tool-result/assistant messages and trailing
// unresolved tool-use turns. Mirrors bot/conversation.py::_sanitize.
func sanitize(msgs []Message) []Message {
	// Drop leading messages that would make an invalid conversation.
	for len(msgs) > 0 {
		first := msgs[0]
		if first.Role == "user" && isToolResultMessage(first) {
			msgs = msgs[1:]
			continue
		}
		if first.Role == "assistant" {
			msgs = msgs[1:]
			continue
		}
		break
	}

	// Drop trailing assistant tool-use messages with no following tool-result.
	for len(msgs) > 0 && isToolUseMessage(msgs[len(msgs)-1]) {
		msgs = msgs[:len(msgs)-1]
	}

	return msgs
}

// isToolResultMessage returns true when every content block is a tool_result.
func isToolResultMessage(msg Message) bool {
	if msg.Role != "user" {
		return false
	}
	var blocks []map[string]any
	if err := json.Unmarshal(msg.Content, &blocks); err != nil || len(blocks) == 0 {
		return false
	}
	for _, b := range blocks {
		if t, _ := b["type"].(string); t != "tool_result" {
			return false
		}
	}
	return true
}

// isToolUseMessage returns true when the assistant content contains any tool_use block.
func isToolUseMessage(msg Message) bool {
	if msg.Role != "assistant" {
		return false
	}
	var blocks []map[string]any
	if err := json.Unmarshal(msg.Content, &blocks); err != nil {
		return false
	}
	for _, b := range blocks {
		if t, _ := b["type"].(string); t == "tool_use" {
			return true
		}
	}
	return false
}
