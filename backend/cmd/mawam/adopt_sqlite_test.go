package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestRunAdoptLegacySQLiteOfflineVerifiedAndLifecycleLocked(t *testing.T) {
	home := t.TempDir()
	t.Setenv("MAWAM_HOME", home)
	for _, key := range []string{"DB_DRIVER", "DB_DSN", "PROJECTS_DIR", "PROJECT_DB_DIR", "SANDBOX_STATE_DIR", "ISSUER"} {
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
	projects, err := store.NewFileProjectStore(cfg.ProjectsDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"legacy-owner", "other-project"} {
		data := `{"id":"` + id + `","name":"` + id + `","kind":"frontend","stackId":"react","version":1,"elements":[]}`
		if err := projects.CreateProject(context.Background(), &domain.Project{ID: id, Name: id, Kind: "frontend", StackID: "react", Data: data}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(paths.ProjectDBDir, 0o750); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(paths.ProjectDBDir, "app.db")
	if err := os.WriteFile(legacy, []byte("LEGACY_BYTES"), 0o600); err != nil {
		t.Fatal(err)
	}
	baseArgs := []string{"--project", "legacy-owner", "--database", "app.db", "--operator", "offline-test", "--reason", "verified legacy file"}
	if err := runAdoptLegacySQLite([]string{"--project", "missing-project", "--database", "app.db"}); err == nil {
		t.Fatal("adoption for missing project must fail")
	}
	if err := runAdoptLegacySQLite([]string{"--project", "legacy-owner", "--database", "missing.db"}); err == nil {
		t.Fatal("adoption for missing database must fail")
	}
	if err := runAdoptLegacySQLite([]string{"--project", "legacy-owner", "--database", "../escape.db"}); err == nil {
		t.Fatal("adoption for unsafe path must fail")
	}
	// Serving/lifecycle lock must exclude offline adoption.
	release, acquired, lockErr := launch.TryAcquireStartLock(paths.LockFile)
	if lockErr != nil || !acquired {
		t.Fatalf("acquire lifecycle lock: acquired=%v err=%v", acquired, lockErr)
	}
	if err := runAdoptLegacySQLite(baseArgs); err == nil {
		release()
		t.Fatal("adoption must fail while workspace lifecycle lock is held")
	}
	release()
	if err := runAdoptLegacySQLite(baseArgs); err != nil {
		t.Fatalf("offline operator adoption failed: %v", err)
	}
	if got, _ := os.ReadFile(legacy); string(got) != "LEGACY_BYTES" {
		t.Fatal("adoption modified legacy database bytes")
	}
	conns, err := sandboxd.NewConnections(paths.SandboxStateDir)
	if err != nil {
		t.Fatal(err)
	}
	refs, err := conns.DatabaseRefs()
	if err != nil {
		t.Fatal(err)
	}
	if owners := refs["app.db"]; len(owners) != 1 || owners[0] != "legacy-owner" {
		t.Fatalf("adopted ownership refs = %#v", refs)
	}
	if err := runAdoptLegacySQLite([]string{"--project", "other-project", "--database", "app.db"}); err == nil {
		t.Fatal("replacing a unique/adopted owner without --force must fail")
	}
}
