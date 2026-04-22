package memory

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func setupMemoryDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	schema := `
	CREATE TABLE IF NOT EXISTS memories (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL,
		key TEXT NOT NULL,
		value TEXT NOT NULL,
		category TEXT DEFAULT 'general',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);`
	if _, err := db.Exec(schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	return db
}

func TestSaveRecallDeleteLifecycle(t *testing.T) {
	db := setupMemoryDB(t)
	svc := NewService(db)
	ctx := context.Background()

	if _, err := svc.Save(ctx, 101, "city", "Jerusalem", "personal"); err != nil {
		t.Fatalf("save: %v", err)
	}

	got, err := svc.Recall(ctx, 101, "city")
	if err != nil {
		t.Fatalf("recall: %v", err)
	}
	if !strings.Contains(got, "[personal] city: Jerusalem") {
		t.Fatalf("unexpected recall output: %s", got)
	}

	msg, err := svc.Delete(ctx, 101, "city")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if msg != "Memory 'city' deleted." {
		t.Fatalf("unexpected delete output: %s", msg)
	}
}

func TestListMemoriesByUserAndCategory(t *testing.T) {
	db := setupMemoryDB(t)
	svc := NewService(db)
	ctx := context.Background()

	_, _ = svc.Save(ctx, 7, "theme", "dark", "preferences")
	_, _ = svc.Save(ctx, 7, "name", "Avir", "personal")
	_, _ = svc.Save(ctx, 8, "theme", "light", "preferences")

	category := "preferences"
	got, err := svc.List(ctx, 7, &category)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if !strings.Contains(got, "[preferences] theme: dark") {
		t.Fatalf("missing expected user category row: %s", got)
	}
	if strings.Contains(got, "light") || strings.Contains(got, "name") {
		t.Fatalf("unexpected rows in filtered list: %s", got)
	}
}
