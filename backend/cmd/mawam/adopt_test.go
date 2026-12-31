package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestRunAdoptUnownedProjectsVerifiedPrincipalAndSafeSelection(t *testing.T) {
	home := t.TempDir()
	t.Setenv("MAWAM_HOME", home)
	for _, key := range []string{"DB_DRIVER", "DB_DSN", "PROJECTS_DIR", "PROJECT_DB_DIR", "SANDBOX_STATE_DIR", "ISSUER", "ADMIN_EMAIL", "ADMIN_PASSWORD"} {
		t.Setenv(key, "")
	}
	if _, err := launch.ApplyConfigDefaults(launch.ServeFlags{}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	if sqlDB, err := db.DB(); err == nil {
		defer func() { _ = sqlDB.Close() }()
	}
	repo := store.NewRepo(db)
	owner := &domain.User{ID: "owner-cli-1", Email: "owner-cli@example.com", Name: "Owner", PasswordHash: "hash"}
	if err := repo.CreateUser(context.Background(), owner); err != nil {
		t.Fatal(err)
	}
	projects, err := store.NewFileProjectStore(cfg.ProjectsDir)
	if err != nil {
		t.Fatal(err)
	}
	data := `{"id":"legacy-cli","name":"Legacy CLI","kind":"frontend","stackId":"react","version":1,"elements":[]}`
	if err := projects.CreateProject(context.Background(), &domain.Project{ID: "legacy-cli", Name: "Legacy CLI", Kind: "frontend", StackID: "react", Data: data}); err != nil {
		t.Fatal(err)
	}
	if err := runAdoptUnownedProjects([]string{"--owner-email", "missing@example.com", "--id", "legacy-cli"}); err == nil {
		t.Fatal("unknown owner email must fail")
	}
	if err := runAdoptUnownedProjects([]string{"--owner-email", "owner-cli@example.com", "--id", "unknown-project"}); err == nil {
		t.Fatal("unknown project ID must fail")
	}
	got, err := projects.ProjectByID(context.Background(), "legacy-cli")
	if err != nil || got.OwnerID != "" {
		t.Fatalf("failed adoption must not mutate ownership: %+v err=%v", got, err)
	}
	if err := runAdoptUnownedProjects([]string{"--owner-email", "owner-cli@example.com"}); err == nil {
		t.Fatal("bulk adoption without --all must fail")
	}
	if err := runAdoptUnownedProjects([]string{"--owner-email", "owner-cli@example.com", "--id", "legacy-cli"}); err != nil {
		t.Fatalf("verified explicit adoption failed: %v", err)
	}
	got, err = projects.ProjectByID(context.Background(), "legacy-cli")
	if err != nil || got.OwnerID != "owner-cli-1" {
		t.Fatalf("owner not persisted: %+v err=%v", got, err)
	}
	if !strings.Contains(got.Data, `"ownerId":"owner-cli-1"`) {
		t.Fatalf("model ownerId missing: %s", got.Data)
	}
	// Repeated adoption is idempotent and never reassigns.
	if err := runAdoptUnownedProjects([]string{"--owner-id", "owner-cli-1", "--all"}); err != nil {
		t.Fatalf("idempotent re-run failed: %v", err)
	}
	got, _ = projects.ProjectByID(context.Background(), "legacy-cli")
	if got.OwnerID != "owner-cli-1" {
		t.Fatalf("owner changed on rerun: %q", got.OwnerID)
	}
	_ = os.RemoveAll(home)
}

func snapshotProjectFiles(t *testing.T, projectDir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.Walk(projectDir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[p] = info.Mode().String() + "|" + info.ModTime().UTC().Format(time.RFC3339Nano) + "|" + string(raw)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func assertSnapshotEqual(t *testing.T, before, after map[string]string) {
	t.Helper()
	if len(before) != len(after) {
		t.Fatalf("denied operation changed project file set: before=%d after=%d", len(before), len(after))
	}
	for p, v := range before {
		if after[p] != v {
			t.Fatalf("denied operation changed file/metadata %s", p)
		}
	}
}

func TestAdoptDeniedOperationsDoNotChangeProjectFilesOrMetadata(t *testing.T) {
	home := t.TempDir()
	t.Setenv("MAWAM_HOME", home)
	for _, key := range []string{"DB_DRIVER", "DB_DSN", "PROJECTS_DIR", "PROJECT_DB_DIR", "SANDBOX_STATE_DIR", "ISSUER", "ADMIN_EMAIL", "ADMIN_PASSWORD"} {
		t.Setenv(key, "")
	}
	paths, err := launch.ApplyConfigDefaults(launch.ServeFlags{})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	if sqlDB, err := db.DB(); err == nil {
		defer func() { _ = sqlDB.Close() }()
	}
	repo := store.NewRepo(db)
	owner := &domain.User{ID: "owner-deny-1", Email: "owner-deny@example.com", Name: "Owner", PasswordHash: "hash"}
	if err := repo.CreateUser(context.Background(), owner); err != nil {
		t.Fatal(err)
	}
	projects, err := store.NewFileProjectStore(cfg.ProjectsDir)
	if err != nil {
		t.Fatal(err)
	}
	data := `{"id":"legacy-deny","name":"Legacy Deny","kind":"frontend","stackId":"react","version":1,"elements":[]}`
	if err := projects.CreateProject(context.Background(), &domain.Project{ID: "legacy-deny", Name: "Legacy Deny", Kind: "frontend", StackID: "react", Data: data}); err != nil {
		t.Fatal(err)
	}
	projectDir := filepath.Join(paths.ProjectsDir, "legacy-deny")
	for _, args := range [][]string{
		{"--owner-email", "missing@example.com", "--id", "legacy-deny"},
		{"--owner-email", "owner-deny@example.com", "--id", "unknown-project"},
		{"--owner-email", "owner-deny@example.com", "--id", "_invalid"},
		{"--owner-id", "missing-user-id", "--all"},
		{"--owner-email", "owner-deny@example.com"},
	} {
		before := snapshotProjectFiles(t, projectDir)
		if err := runAdoptUnownedProjects(args); err == nil {
			t.Fatalf("expected denial for args %v", args)
		}
		after := snapshotProjectFiles(t, projectDir)
		assertSnapshotEqual(t, before, after)
	}
}

func TestAdoptLifecycleLockExcludesServingInstanceOrOtherProcess(t *testing.T) {
	home := t.TempDir()
	t.Setenv("MAWAM_HOME", home)
	for _, key := range []string{"DB_DRIVER", "DB_DSN", "PROJECTS_DIR", "PROJECT_DB_DIR", "SANDBOX_STATE_DIR", "ISSUER", "ADMIN_EMAIL", "ADMIN_PASSWORD"} {
		t.Setenv(key, "")
	}
	paths, err := launch.ApplyConfigDefaults(launch.ServeFlags{})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	if sqlDB, err := db.DB(); err == nil {
		defer func() { _ = sqlDB.Close() }()
	}
	repo := store.NewRepo(db)
	owner := &domain.User{ID: "owner-lock-1", Email: "owner-lock@example.com", Name: "Owner", PasswordHash: "hash"}
	if err := repo.CreateUser(context.Background(), owner); err != nil {
		t.Fatal(err)
	}
	projects, err := store.NewFileProjectStore(cfg.ProjectsDir)
	if err != nil {
		t.Fatal(err)
	}
	data := `{"id":"legacy-lock","name":"Legacy Lock","kind":"frontend","stackId":"react","version":1,"elements":[]}`
	if err := projects.CreateProject(context.Background(), &domain.Project{ID: "legacy-lock", Name: "Legacy Lock", Kind: "frontend", StackID: "react", Data: data}); err != nil {
		t.Fatal(err)
	}

	readyFile := filepath.Join(home, "child-ready")
	cmd := exec.Command(os.Args[0], "-test.run=^TestAdoptLockHolderHelper$")
	cmd.Env = append(os.Environ(), "MAWAM_ADOPT_LOCK_HELPER=1", "MAWAM_ADOPT_READY_FILE="+readyFile)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(readyFile); err == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if _, err := os.Stat(readyFile); err != nil {
		t.Fatalf("lock holder helper did not become ready: %v", err)
	}
	before := snapshotProjectFiles(t, filepath.Join(paths.ProjectsDir, "legacy-lock"))
	if err := runAdoptUnownedProjects([]string{"--owner-id", "owner-lock-1", "--id", "legacy-lock"}); err == nil || !strings.Contains(err.Error(), "running or another adoption process") {
		t.Fatalf("adoption must refuse while another process holds lifecycle lock, got %v", err)
	}
	assertSnapshotEqual(t, before, snapshotProjectFiles(t, filepath.Join(paths.ProjectsDir, "legacy-lock")))
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_, _ = cmd.Process.Wait()
	waitRelease := time.Now().Add(3 * time.Second)
	for {
		if err := runAdoptUnownedProjects([]string{"--owner-id", "owner-lock-1", "--id", "legacy-lock"}); err == nil {
			break
		} else if !strings.Contains(err.Error(), "running or another adoption process") || time.Now().After(waitRelease) {
			t.Fatalf("adoption after lock holder exit failed: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	got, err := projects.ProjectByID(context.Background(), "legacy-lock")
	if err != nil || got.OwnerID != "owner-lock-1" {
		t.Fatalf("adoption after lock release failed: %+v err=%v", got, err)
	}
}

func TestAdoptLockHolderHelper(t *testing.T) {
	if os.Getenv("MAWAM_ADOPT_LOCK_HELPER") != "1" {
		t.Skip("helper process only")
	}
	paths := config.ResolveXDGPaths()
	release, err := launch.AcquireStartLock(paths.LockFile)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := os.WriteFile(os.Getenv("MAWAM_ADOPT_READY_FILE"), []byte("ready"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {}
}
