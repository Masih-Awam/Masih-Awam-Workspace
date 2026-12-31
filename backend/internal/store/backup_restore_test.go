package store

import (
	"database/sql"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func copyFileForBackupTest(t *testing.T, src, dst string) {
	t.Helper()
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close() }()
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		t.Fatal(err)
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestGracefulSQLiteBackupRestoreAndIdempotentMigratePreserveState(t *testing.T) {
	root := t.TempDir()
	liveDir := filepath.Join(root, "live", "data")
	if err := os.MkdirAll(liveDir, 0o700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(liveDir, "masihawam.db")
	db, err := Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	user := domain.User{ID: "11111111-1111-4111-8111-111111111111", Email: "backup@example.com", Name: "Backup User", PasswordHash: "synthetic-hash", CreatedAt: now, UpdatedAt: now}
	project := domain.Project{ID: "backup-project", Name: "Backup Project", Kind: "frontend", StackID: "react", OwnerID: user.ID, Data: `{"id":"backup-project","name":"Backup Project"}`, CreatedAt: now, UpdatedAt: now}
	conn := domain.GitHubConnection{UserID: user.ID, GitHubUserID: 4242, GitHubLogin: "backup-gh", GitHubName: "Backup GH", EncryptedAccessToken: "sealed-access-token-synthetic", EncryptedRefreshToken: "sealed-refresh-token-synthetic", Status: "connected", CreatedAt: now, UpdatedAt: now}
	token := domain.MCPToken{ID: "token-1", UserID: user.ID, Name: "Backup token", TokenHash: "synthetic-token-hash", Prefix: "mawam_mcp_syn", EncryptedToken: "sealed-token-synthetic", AllowedProjects: []string{project.ID}, CreatedAt: now, ExpiresAt: now.Add(24 * time.Hour)}
	for _, row := range []any{&user, &project, &conn, &token} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := Close(db); err != nil {
		t.Fatal(err)
	}

	// Supported quiescent snapshot: service is stopped, SQLite checkpointed the WAL,
	// and the complete data directory is copied as one unit.
	backupDir := filepath.Join(root, "backup", "data")
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(liveDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		copyFileForBackupTest(t, filepath.Join(liveDir, entry.Name()), filepath.Join(backupDir, entry.Name()))
	}
	if _, err := os.Stat(filepath.Join(backupDir, "masihawam.db")); err != nil {
		t.Fatalf("backup missing database: %v", err)
	}

	// Simulate restoring the snapshot onto a fresh release/upgrade path and
	// running migrations twice (idempotent upgrade).
	restoreDir := filepath.Join(root, "restored", "data")
	if err := os.MkdirAll(restoreDir, 0o700); err != nil {
		t.Fatal(err)
	}
	restoreEntries, err := os.ReadDir(backupDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range restoreEntries {
		if entry.IsDir() {
			continue
		}
		copyFileForBackupTest(t, filepath.Join(backupDir, entry.Name()), filepath.Join(restoreDir, entry.Name()))
	}
	restored, err := Open("sqlite", filepath.Join(restoreDir, "masihawam.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(restored); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(restored); err != nil {
		t.Fatal(err)
	}
	var gotUser domain.User
	if err := restored.First(&gotUser, "id = ?", user.ID).Error; err != nil || gotUser.Email != user.Email || gotUser.PasswordHash != user.PasswordHash {
		t.Fatalf("user not preserved: %+v err=%v", gotUser, err)
	}
	var gotProject domain.Project
	if err := restored.First(&gotProject, "id = ?", project.ID).Error; err != nil || gotProject.OwnerID != user.ID || gotProject.Data != project.Data {
		t.Fatalf("project ownership/content not preserved: %+v err=%v", gotProject, err)
	}
	var gotConn domain.GitHubConnection
	if err := restored.First(&gotConn, "user_id = ?", user.ID).Error; err != nil || gotConn.EncryptedAccessToken != conn.EncryptedAccessToken || gotConn.EncryptedRefreshToken != conn.EncryptedRefreshToken {
		t.Fatalf("encrypted GitHub credentials not preserved: %+v err=%v", gotConn, err)
	}
	var gotToken domain.MCPToken
	if err := restored.First(&gotToken, "id = ?", token.ID).Error; err != nil || gotToken.UserID != user.ID || gotToken.EncryptedToken != token.EncryptedToken || len(gotToken.AllowedProjects) != 1 || gotToken.AllowedProjects[0] != project.ID {
		t.Fatalf("MCP token state not preserved: %+v err=%v", gotToken, err)
	}
	if err := Close(restored); err != nil {
		t.Fatal(err)
	}
}

func TestLegacySchemaAutoMigratePreservesRowsIdempotently(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")
	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`CREATE TABLE users (id varchar(36) primary key, email varchar(255) not null unique, name varchar(255) not null, password_hash varchar(255) not null, created_at datetime, updated_at datetime)`); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO users (id, email, name, password_hash, created_at, updated_at) VALUES ('legacy-user','legacy@example.com','Legacy User','legacy-hash',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	var got domain.User
	if err := db.First(&got, "id = ?", "legacy-user").Error; err != nil || got.Email != "legacy@example.com" || got.PasswordHash != "legacy-hash" {
		t.Fatalf("legacy user lost or modified by migration: %+v err=%v", got, err)
	}
	var count int64
	if err := db.Model(&domain.User{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("legacy user count = %d err=%v, want 1", count, err)
	}
	if err := Close(db); err != nil {
		t.Fatal(err)
	}
}
