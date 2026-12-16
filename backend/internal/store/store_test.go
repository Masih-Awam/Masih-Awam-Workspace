package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/security"
)

func openTemp(t *testing.T) (*Repo, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "nested", "test.db")
	db, err := Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return NewRepo(db), path
}

func TestSQLiteUsesWAL(t *testing.T) {
	repo, path := openTemp(t)

	var mode string
	sqlDB, _ := repo.db.DB()
	if err := sqlDB.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || !strings.EqualFold(mode, "wal") {
		t.Fatalf("journal_mode = %q (err %v), want wal", mode, err)
	}
	var fk int
	if err := sqlDB.QueryRow("PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign_keys = %d (err %v), want 1", fk, err)
	}
	// A write goes through the log first, so the -wal file must exist while the connection is open.
	if _, _, err := SeedAdmin(context.Background(), repo, "a@b.co", "a-long-enough-password"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + "-wal"); err != nil {
		t.Fatalf("expected a -wal file next to the database: %v", err)
	}
}

func TestSeedAdminIsIdempotentAndHashed(t *testing.T) {
	ctx := context.Background()
	repo, _ := openTemp(t)
	const testPassword = "test-admin-password-123456"

	created, generated, err := SeedAdmin(ctx, repo, config.DefaultAdminEmail, testPassword)
	if err != nil || !created || generated != "" {
		t.Fatalf("first seed: created=%v generated=%q err=%v", created, generated, err)
	}
	u, err := repo.UserByEmail(ctx, config.DefaultAdminEmail)
	if err != nil {
		t.Fatal(err)
	}
	if u.PasswordHash == testPassword || strings.Contains(u.PasswordHash, "test-admin-password") {
		t.Fatal("the password must be stored hashed")
	}
	if !security.VerifyPassword(u.PasswordHash, testPassword) {
		t.Fatal("seeded password must verify")
	}

	created, generated, err = SeedAdmin(ctx, repo, "other@masihawam.com", "another-long-password")
	if err != nil || created || generated != "" {
		t.Fatalf("second seed must be a no-op: created=%v generated=%q err=%v", created, generated, err)
	}
	if n, _ := repo.CountUsers(ctx); n != 1 {
		t.Fatalf("users = %d, want 1", n)
	}
}

func TestSeedAdminRequiresExplicitPasswordAndAtomicInitialUser(t *testing.T) {
	ctx := context.Background()
	repo1, _ := openTemp(t)

	// Fresh install must not auto-generate a password when password is empty.
	created, pw1, err := SeedAdmin(ctx, repo1, config.DefaultAdminEmail, "")
	if err == nil || created || pw1 != "" {
		t.Fatalf("empty password must fail on fresh DB: created=%v pw=%q err=%v", created, pw1, err)
	}
	if n, err := repo1.CountUsers(ctx); err != nil || n != 0 {
		t.Fatalf("expected 0 users after rejected empty seed, got n=%d err=%v", n, err)
	}

	// Explicit password creates initial user, and subsequent calls are idempotent no-ops.
	created, pw1, err = SeedAdmin(ctx, repo1, config.DefaultAdminEmail, "ExplicitStrongPassword!2026")
	if err != nil || !created || pw1 != "" {
		t.Fatalf("explicit seed failed: created=%v pw=%q err=%v", created, pw1, err)
	}
	created2, pw2, err := SeedAdmin(ctx, repo1, config.DefaultAdminEmail, "")
	if err != nil || created2 || pw2 != "" {
		t.Fatalf("repeat seed on configured DB must be a no-op: created=%v pw=%q err=%v", created2, pw2, err)
	}
}

func TestSeedClientUpsertsAndHashesSecret(t *testing.T) {
	ctx := context.Background()
	repo, _ := openTemp(t)
	secret := strings.Repeat("s", 40)
	if err := SeedClient(ctx, repo, "app", "App", secret, []string{"https://a.example/cb"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := SeedClient(ctx, repo, "app", "App", "", []string{"https://b.example/cb"}, []string{"https://b.example/"}); err != nil {
		t.Fatal(err)
	}
	c, err := repo.ClientByID(ctx, "app")
	if err != nil {
		t.Fatal(err)
	}
	if !c.IsPublic() || len(c.RedirectURIs) != 1 || c.RedirectURIs[0] != "https://b.example/cb" || !c.HasPostLogoutURI("https://b.example/") {
		t.Fatalf("client not updated on re-seed: %+v", c)
	}
	if err := SeedClient(ctx, repo, "svc", "Svc", secret, []string{"https://a.example/cb"}, nil); err != nil {
		t.Fatal(err)
	}
	svc, _ := repo.ClientByID(ctx, "svc")
	if svc.SecretHash == "" || svc.SecretHash == secret || !security.EqualHashes(svc.SecretHash, security.HashToken(secret)) {
		t.Fatal("the client secret must be stored hashed")
	}
}

func TestOpenRejectsUnknownDriver(t *testing.T) {
	if _, err := Open("oracle", "x"); err == nil {
		t.Fatal("unknown driver must fail")
	}
}
