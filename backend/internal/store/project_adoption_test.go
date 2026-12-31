package store

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func TestAdoptUnownedProjectsExplicitIdempotentNonDestructive(t *testing.T) {
	dir := t.TempDir()
	fs, err := NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	legacyData := `{"id":"legacy-one","name":"Legacy One","kind":"frontend","stackId":"react","version":1,"elements":[]}`
	if err := fs.CreateProject(ctx, &domain.Project{ID: "legacy-one", Name: "Legacy One", Kind: "frontend", StackID: "react", Data: legacyData}); err != nil {
		t.Fatal(err)
	}
	ownedData := `{"id":"owned-one","name":"Owned One","kind":"frontend","stackId":"react","ownerId":"other-user","version":1,"elements":[]}`
	if err := fs.CreateProject(ctx, &domain.Project{ID: "owned-one", Name: "Owned One", Kind: "frontend", StackID: "react", OwnerID: "other-user", Data: ownedData}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := fs.AdoptUnownedProjects(ctx, "", []string{"legacy-one"}, false); err == nil {
		t.Fatal("empty owner must be rejected")
	}
	adopted, skipped, err := fs.AdoptUnownedProjects(ctx, "owner-a", []string{"legacy-one", "owned-one"}, false)
	if err != nil || len(adopted) != 1 || adopted[0] != "legacy-one" || len(skipped) != 1 || skipped[0] != "owned-one" {
		t.Fatalf("adoption result adopted=%v skipped=%v err=%v", adopted, skipped, err)
	}
	got, err := fs.ProjectByID(ctx, "legacy-one")
	if err != nil || got.OwnerID != "owner-a" {
		t.Fatalf("legacy owner not persisted: %+v err=%v", got, err)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(got.Data), &doc); err != nil || doc["ownerId"] != "owner-a" {
		t.Fatalf("legacy model ownerId missing: %s err=%v", got.Data, err)
	}
	other, err := fs.ProjectByID(ctx, "owned-one")
	if err != nil || other.OwnerID != "other-user" {
		t.Fatalf("already-owned project reassigned: %+v err=%v", other, err)
	}
	// Idempotent second run: nothing adopted, owned projects skipped.
	adopted2, skipped2, err := fs.AdoptUnownedProjects(ctx, "owner-b", []string{"legacy-one", "owned-one"}, false)
	if err != nil || len(adopted2) != 0 || len(skipped2) != 2 {
		t.Fatalf("second adoption must be idempotent: adopted=%v skipped=%v err=%v", adopted2, skipped2, err)
	}
}

func TestAdoptUnownedProjectsSelectionValidationAndNoReassignment(t *testing.T) {
	dir := t.TempDir()
	fs, err := NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	data := `{"id":"legacy-two","name":"Legacy Two","kind":"frontend","stackId":"react","version":1,"elements":[]}`
	if err := fs.CreateProject(ctx, &domain.Project{ID: "legacy-two", Name: "Legacy Two", Kind: "frontend", StackID: "react", Data: data}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := fs.AdoptUnownedProjects(ctx, "owner-a", nil, false); err == nil {
		t.Fatal("unselected bulk adoption must fail closed")
	}
	if _, _, err := fs.AdoptUnownedProjects(ctx, "owner-a", []string{"legacy-two", "no-such-project"}, false); err == nil {
		t.Fatal("unknown project ID must fail")
	}
	got, _ := fs.ProjectByID(ctx, "legacy-two")
	if got.OwnerID != "" {
		t.Fatalf("unknown-ID failure must not partially mutate owners: %q", got.OwnerID)
	}
	adopted, skipped, err := fs.AdoptUnownedProjects(ctx, "owner-a", nil, true)
	if err != nil || len(adopted) != 1 || adopted[0] != "legacy-two" || len(skipped) != 0 {
		t.Fatalf("explicit bulk adoption failed: adopted=%v skipped=%v err=%v", adopted, skipped, err)
	}
	// A concurrent/second claim cannot reassign an already-owned project.
	claimed, err := fs.AdoptUnownedProject(ctx, "legacy-two", "owner-b")
	if err != nil || claimed {
		t.Fatalf("reassignment must be skipped atomically: claimed=%v err=%v", claimed, err)
	}
	got, _ = fs.ProjectByID(ctx, "legacy-two")
	if got.OwnerID != "owner-a" {
		t.Fatalf("owned project was reassigned to %q", got.OwnerID)
	}
}
