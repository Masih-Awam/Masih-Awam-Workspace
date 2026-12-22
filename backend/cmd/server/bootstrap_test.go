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

func TestBootstrapAdminSkipsAutoCreateWithoutPasswordAndSeedsWhenExplicit(t *testing.T) {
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
		t.Fatalf("bootstrapAdmin without password failed: %v", err)
	}
	if _, err := os.Stat(bootstrapPath); !os.IsNotExist(err) {
		t.Fatalf("expected no bootstrap password file to be created, got err=%v", err)
	}
	if n, err := repo.CountUsers(context.Background()); err != nil || n != 0 {
		t.Fatalf("expected 0 users when ADMIN_PASSWORD is unset, got n=%d err=%v", n, err)
	}

	// Explicit ADMIN_PASSWORD provisions the admin account and never logs the password.
	const explicitPass = "ExplicitAdminPass!2026"
	cfg.AdminPassword = explicitPass
	if err := bootstrapAdmin(context.Background(), repo, cfg); err != nil {
		t.Fatalf("bootstrapAdmin with explicit password failed: %v", err)
	}
	if strings.Contains(logBuf.String(), explicitPass) {
		t.Fatalf("admin password leaked into application logs: %s", logBuf.String())
	}

	u, err := repo.UserByEmail(context.Background(), cfg.AdminEmail)
	if err != nil {
		t.Fatal(err)
	}
	if !security.VerifyPassword(u.PasswordHash, explicitPass) {
		t.Fatalf("stored admin hash did not verify against explicit password")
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
	if security.VerifyPassword(uAfter.PasswordHash, explicitPass) {
		t.Fatalf("old password should no longer verify after rotation")
	}
}
