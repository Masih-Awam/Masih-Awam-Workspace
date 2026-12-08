package main

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestBootstrapAdminWritesMode0600FileAndNeverLogsPassword(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	repo := store.NewRepo(db)

	bootstrapPath := filepath.Join(dir, ".admin-bootstrap-password")
	cfg := &config.Config{
		AdminEmail:         config.DefaultAdminEmail,
		AdminBootstrapFile: bootstrapPath,
	}

	var logBuf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logBuf, nil)))
	defer slog.SetDefault(prev)

	if err := bootstrapAdmin(context.Background(), repo, cfg); err != nil {
		t.Fatalf("bootstrapAdmin failed: %v", err)
	}

	info, err := os.Stat(bootstrapPath)
	if err != nil {
		t.Fatalf("expected bootstrap file to exist: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected bootstrap file mode 0600, got %o", perm)
	}
	rawPass, err := os.ReadFile(bootstrapPath)
	if err != nil {
		t.Fatal(err)
	}
	pass := strings.TrimSpace(string(rawPass))
	if len(pass) < 16 {
		t.Fatalf("expected CSPRNG bootstrap password, got len=%d", len(pass))
	}

	logs := logBuf.String()
	if strings.Contains(logs, pass) {
		t.Fatalf("bootstrap password leaked into application logs: %s", logs)
	}
	if !strings.Contains(logs, bootstrapPath) {
		t.Fatalf("expected log to reference bootstrap_file path %q, got: %s", bootstrapPath, logs)
	}

	u, err := repo.UserByEmail(context.Background(), cfg.AdminEmail)
	if err != nil {
		t.Fatal(err)
	}
	if !security.VerifyPassword(u.PasswordHash, pass) {
		t.Fatalf("stored admin hash did not verify against bootstrap file password")
	}

	// Verify ResetAdminPassword rotates the existing admin account.
	const newPass = "RotatedStrongAdminPass!2026"
	if err := store.ResetAdminPassword(context.Background(), repo, cfg.AdminEmail, newPass); err != nil {
		t.Fatalf("ResetAdminPassword failed: %v", err)
	}
	uAfter, err := repo.UserByEmail(context.Background(), cfg.AdminEmail)
	if err != nil {
		t.Fatal(err)
	}
	if !security.VerifyPassword(uAfter.PasswordHash, newPass) {
		t.Fatalf("rotated admin hash did not verify against new password")
	}
	if security.VerifyPassword(uAfter.PasswordHash, pass) {
		t.Fatalf("old bootstrap password should no longer verify after rotation")
	}
}
