package store_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestStoreOpenBootstrapResetAndPurge(t *testing.T) {
	ctx := context.Background()

	// File-backed SQLite with WAL + nested directory creation
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "sub", "workspace.db")
	db, err := store.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("store.Open sqlite file failed: %v", err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}

	// Open with ? query already in path
	dbQ, err := store.Open("sqlite", filepath.Join(tmp, "q.db")+"?cache=shared")
	if err != nil {
		t.Fatalf("store.Open sqlite with query failed: %v", err)
	}
	sqlQ, _ := dbQ.DB()
	_ = sqlQ.Close()

	// Unsupported driver & unwritable path
	if _, err := store.Open("oracle", "dsn"); err == nil {
		t.Fatal("expected unsupported driver error")
	}
	fileBlocker := filepath.Join(tmp, "blocker")
	if err := os.WriteFile(fileBlocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Open("sqlite", filepath.Join(fileBlocker, "w.db")); err == nil {
		t.Fatal("expected directory creation failure")
	}

	// WriteBootstrapPasswordFile success + error
	pwFile := filepath.Join(tmp, "secrets", "admin.pw")
	if err := store.WriteBootstrapPasswordFile(pwFile, "SuperSecret123!"); err != nil {
		t.Fatalf("WriteBootstrapPasswordFile failed: %v", err)
	}
	raw, err := os.ReadFile(pwFile)
	if err != nil || string(raw) != "SuperSecret123!\n" {
		t.Fatalf("bootstrap file mismatch: %q err=%v", string(raw), err)
	}
	if err := store.WriteBootstrapPasswordFile(filepath.Join(fileBlocker, "pw"), "x"); err == nil {
		t.Fatal("expected bootstrap dir creation error")
	}

	// SeedAdmin requires explicit password -> ResetAdminPassword missing & success
	repo := store.NewRepo(db)
	if created, _, err := store.SeedAdmin(ctx, repo, "admin@example.test", ""); err == nil || created {
		t.Fatalf("expected error for empty SeedAdmin password on fresh DB, got created=%v err=%v", created, err)
	}
	created, _, err := store.SeedAdmin(ctx, repo, "admin@example.test", "initial-strong-password-1234")
	if err != nil || !created {
		t.Fatalf("SeedAdmin explicit failed: created=%v err=%v", created, err)
	}
	if err := store.ResetAdminPassword(ctx, repo, "missing@example.test", "new-password-12345"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing user, got %v", err)
	}
	if err := store.ResetAdminPassword(ctx, repo, "admin@example.test", "new-password-12345"); err != nil {
		t.Fatalf("ResetAdminPassword failed: %v", err)
	}

	// PurgeExpired on active DB, then closed DB error branch
	if err := repo.PurgeExpired(ctx, time.Now().UTC()); err != nil {
		t.Fatalf("PurgeExpired failed: %v", err)
	}
	sqlDB, _ := db.DB()
	_ = sqlDB.Close()
	if err := repo.PurgeExpired(ctx, time.Now().UTC()); err == nil {
		t.Fatal("expected PurgeExpired error on closed DB")
	}
	if _, _, err := store.SeedAdmin(ctx, repo, "a@b.c", "pw"); err == nil {
		t.Fatal("expected SeedAdmin error on closed DB")
	}
}

func TestNexusLinkGenerationAndCAS(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	repo := store.NewRepo(db)
	uid := "user-1"

	// Missing generation fails CAS
	link := &domain.NexusLink{
		UserID:          uid,
		Subject:         "sub-1",
		Email:           "u@example.test",
		AccessSealed:    "v1.a.b",
		RefreshSealed:   "v1.c.d",
		AccessExpiresAt: time.Now().UTC().Add(time.Hour),
	}
	if err := repo.SaveNexusLinkIfGeneration(ctx, 1, link); !errors.Is(err, store.ErrNexusLinkConflict) {
		t.Fatalf("expected ErrNexusLinkConflict on missing generation, got %v", err)
	}

	// Advance generation, fail stale expectedGen, succeed matching expectedGen
	gen, err := repo.AdvanceNexusLinkGeneration(ctx, uid)
	if err != nil || gen != 1 {
		t.Fatalf("AdvanceNexusLinkGeneration failed: gen=%d err=%v", gen, err)
	}
	if err := repo.SaveNexusLinkIfGeneration(ctx, 99, link); !errors.Is(err, store.ErrNexusLinkConflict) {
		t.Fatalf("expected conflict for stale generation, got %v", err)
	}
	if err := repo.SaveNexusLinkIfGeneration(ctx, gen, link); err != nil {
		t.Fatalf("SaveNexusLinkIfGeneration failed: %v", err)
	}

	// SaveNexusLink bumps existing generation and version cleanly
	if err := repo.SaveNexusLink(ctx, link); err != nil {
		t.Fatalf("SaveNexusLink failed: %v", err)
	}
	got, err := repo.NexusLinkByUser(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}

	// CAS with wrong version conflicts; CAS with exact version succeeds
	if err := repo.CompareAndSwapNexusLink(ctx, got.Version+5, link); !errors.Is(err, store.ErrNexusLinkConflict) {
		t.Fatalf("expected CAS conflict, got %v", err)
	}
	link.AccessSealed = "v1.new.body"
	if err := repo.CompareAndSwapNexusLink(ctx, got.Version, link); err != nil {
		t.Fatalf("CompareAndSwapNexusLink failed: %v", err)
	}

	// DeleteNexusLink removes row and advances durable generation
	if err := repo.DeleteNexusLink(ctx, uid); err != nil {
		t.Fatalf("DeleteNexusLink failed: %v", err)
	}
	if _, err := repo.NexusLinkByUser(ctx, uid); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
	if err := repo.SaveNexusLinkIfGeneration(ctx, link.Version, link); !errors.Is(err, store.ErrNexusLinkConflict) {
		t.Fatalf("expected conflict after delete generation advance, got %v", err)
	}

	// WriteBootstrapPasswordFile error branches (parent is file, target is directory)
	tmp := t.TempDir()
	blocker := filepath.Join(tmp, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteBootstrapPasswordFile(filepath.Join(blocker, "pw"), "secret"); err == nil {
		t.Fatal("expected mkdir error when parent is a file")
	}
	dirTarget := filepath.Join(tmp, "dir-target")
	if err := os.MkdirAll(dirTarget, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteBootstrapPasswordFile(dirTarget, "secret"); err == nil {
		t.Fatal("expected open error when target is a directory")
	}

	// openSQLite error when parent is a file & DSN already containing '?'
	if _, err := store.Open("sqlite", filepath.Join(blocker, "db.sqlite")); err == nil {
		t.Fatal("expected Open error when db parent is a file")
	}
	dbWithQuery := filepath.Join(tmp, "q.db") + "?cache=shared"
	qdb, err := store.Open("sqlite", dbWithQuery)
	if err != nil {
		t.Fatalf("Open sqlite with query params failed: %v", err)
	}
	if sqlDB, dbErr := qdb.DB(); dbErr == nil {
		_ = sqlDB.Close()
	}
}
