package memory

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// ValidationError signals a caller-supplied input problem (maps to HTTP 400).
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func (s *Service) Save(ctx context.Context, userID int64, key string, value string, category string) (string, error) {
	if strings.TrimSpace(key) == "" || strings.TrimSpace(value) == "" {
		return "", &ValidationError{Msg: "key and value are required"}
	}
	if category == "" {
		category = "general"
	}

	_, err := s.db.ExecContext(
		ctx,
		`INSERT INTO memories (user_id, key, value, category) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		userID, key, value, category,
	)
	if err != nil {
		return "", fmt.Errorf("insert memory: %w", err)
	}

	_, err = s.db.ExecContext(
		ctx,
		`UPDATE memories SET value = ?, category = ? WHERE user_id = ? AND key = ?`,
		value, category, userID, key,
	)
	if err != nil {
		return "", fmt.Errorf("update memory: %w", err)
	}
	return fmt.Sprintf("Remembered: %s = %s", key, value), nil
}

func (s *Service) Recall(ctx context.Context, userID int64, query string) (string, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT key, value, category FROM memories
		 WHERE user_id = ? AND (key LIKE ? OR value LIKE ?)
		 ORDER BY created_at DESC`,
		userID, "%"+query+"%", "%"+query+"%",
	)
	if err != nil {
		return "", fmt.Errorf("query memories: %w", err)
	}
	defer rows.Close()

	var lines []string
	for rows.Next() {
		var key, value, category string
		if err := rows.Scan(&key, &value, &category); err != nil {
			return "", fmt.Errorf("scan memory: %w", err)
		}
		lines = append(lines, fmt.Sprintf("[%s] %s: %s", category, key, value))
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("iterate memories: %w", err)
	}
	if len(lines) == 0 {
		return fmt.Sprintf("No memories found matching '%s'.", query), nil
	}
	return strings.Join(lines, "\n"), nil
}

func (s *Service) Delete(ctx context.Context, userID int64, key string) (string, error) {
	result, err := s.db.ExecContext(
		ctx,
		`DELETE FROM memories WHERE user_id = ? AND key = ?`,
		userID, key,
	)
	if err != nil {
		return "", fmt.Errorf("delete memory: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return "", fmt.Errorf("rows affected: %w", err)
	}
	if affected == 0 {
		return fmt.Sprintf("No memory found with key '%s'.", key), nil
	}
	return fmt.Sprintf("Memory '%s' deleted.", key), nil
}

func (s *Service) List(ctx context.Context, userID int64, category *string) (string, error) {
	var rows *sql.Rows
	var err error
	if category != nil && *category != "" {
		rows, err = s.db.QueryContext(
			ctx,
			`SELECT key, value, category FROM memories
			 WHERE user_id = ? AND category = ? ORDER BY created_at DESC`,
			userID, *category,
		)
	} else {
		rows, err = s.db.QueryContext(
			ctx,
			`SELECT key, value, category FROM memories
			 WHERE user_id = ? ORDER BY category, created_at DESC`,
			userID,
		)
	}
	if err != nil {
		return "", fmt.Errorf("list memories: %w", err)
	}
	defer rows.Close()

	var lines []string
	for rows.Next() {
		var key, value, cat string
		if err := rows.Scan(&key, &value, &cat); err != nil {
			return "", fmt.Errorf("scan memory: %w", err)
		}
		lines = append(lines, fmt.Sprintf("[%s] %s: %s", cat, key, value))
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("iterate memories: %w", err)
	}
	if len(lines) == 0 {
		return "No memories stored yet.", nil
	}
	return strings.Join(lines, "\n"), nil
}
