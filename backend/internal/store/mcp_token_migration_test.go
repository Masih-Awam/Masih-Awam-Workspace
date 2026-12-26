package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestLegacyMCPTokenMigrationPreservesExistingRows(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	_, err = rawDB.Exec(`
		CREATE TABLE mcp_tokens (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			token_hash TEXT NOT NULL,
			token_prefix TEXT NOT NULL,
			expires_at DATETIME NOT NULL,
			revoked_at DATETIME,
			created_at DATETIME
		);
		INSERT INTO mcp_tokens (id, user_id, token_hash, token_prefix, expires_at, created_at)
		VALUES ('tok-legacy-1', 'user-1', 'deadbeef', 'mawam_mcp_dead', '2099-01-01T00:00:00Z', '2026-01-01T00:00:00Z');
	`)
	if err != nil {
		_ = rawDB.Close()
		t.Fatalf("seed legacy mcp_tokens: %v", err)
	}
	_ = rawDB.Close()

	db, err := Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("store.Open failed: %v", err)
	}
	if sqlDB, sErr := db.DB(); sErr == nil {
		defer func() { _ = sqlDB.Close() }()
	}
	if err := Migrate(db); err != nil {
		t.Fatalf("store.Migrate failed on legacy mcp_tokens: %v", err)
	}

	var id, enc string
	if err := db.Raw("SELECT id, encrypted_token FROM mcp_tokens WHERE id = ?", "tok-legacy-1").Row().Scan(&id, &enc); err != nil {
		t.Fatalf("query migrated row: %v", err)
	}
	if id != "tok-legacy-1" || enc != "" {
		t.Fatalf("unexpected migrated row: id=%q encrypted_token=%q", id, enc)
	}
}
