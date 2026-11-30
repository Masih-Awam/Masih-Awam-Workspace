package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func TestProjectCRUDAndOrdering(t *testing.T) {
	ctx := context.Background()
	repo, _ := openTemp(t)

	items, err := repo.ListProjects(ctx)
	if err != nil {
		t.Fatalf("initial list: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("expected empty list, got %d", len(items))
	}

	older := &domain.Project{
		ID:        "proj-1",
		Name:      "First",
		Kind:      "frontend",
		StackID:   "react",
		Data:      `{"id":"proj-1","name":"First"}`,
		CreatedAt: time.Now().UTC().Add(-time.Hour),
		UpdatedAt: time.Now().UTC().Add(-time.Hour),
	}
	newer := &domain.Project{
		ID:        "proj-2",
		Name:      "Second",
		Kind:      "backend",
		StackID:   "nodejs",
		Data:      `{"id":"proj-2","name":"Second"}`,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}

	if err := repo.CreateProject(ctx, older); err != nil {
		t.Fatalf("create older: %v", err)
	}
	if err := repo.CreateProject(ctx, newer); err != nil {
		t.Fatalf("create newer: %v", err)
	}
	if err := repo.CreateProject(ctx, older); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("duplicate create: got %v, want ErrConflict", err)
	}

	list, err := repo.ListProjects(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 2 || list[0].ID != "proj-2" || list[1].ID != "proj-1" {
		t.Fatalf("unexpected list order: %+v", list)
	}

	got, err := repo.ProjectByID(ctx, "proj-1")
	if err != nil || got.Name != "First" {
		t.Fatalf("get proj-1: %+v %v", got, err)
	}

	older.Name = "First Renamed"
	older.Data = `{"id":"proj-1","name":"First Renamed"}`
	older.UpdatedAt = time.Now().UTC().Add(time.Minute)
	if err := repo.SaveProject(ctx, older); err != nil {
		t.Fatalf("save: %v", err)
	}

	list, err = repo.ListProjects(ctx)
	if err != nil || list[0].ID != "proj-1" || list[0].Name != "First Renamed" {
		t.Fatalf("after save order: %+v %v", list, err)
	}

	missing := &domain.Project{ID: "nope", Name: "Nope", Kind: "frontend", StackID: "react", Data: "{}"}
	if err := repo.SaveProject(ctx, missing); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("save missing: got %v, want ErrNotFound", err)
	}

	if err := repo.DeleteProject(ctx, "proj-1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := repo.ProjectByID(ctx, "proj-1"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("get deleted: got %v, want ErrNotFound", err)
	}
	if err := repo.DeleteProject(ctx, "proj-1"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("delete missing: got %v, want ErrNotFound", err)
	}
}
