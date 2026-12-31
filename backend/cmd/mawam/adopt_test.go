package main

import (
	"context"
	"os"
	"strings"
	"testing"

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
