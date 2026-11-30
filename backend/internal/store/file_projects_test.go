package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func sampleProjectData(id, name string, updatedAt int64) string {
	doc := map[string]any{
		"id":        id,
		"name":      name,
		"kind":      "backend",
		"stackId":   "express",
		"updatedAt": updatedAt,
		"elements": []any{
			map[string]any{
				"id":        "diag-main",
				"kind":      "entityDiagram",
				"name":      "MainDiagram",
				"positions": map[string]any{"ent-1": map[string]any{"x": 120, "y": 80}},
				"schemaPositions": map[string]any{
					"org": map[string]any{"ent-1": map[string]any{"x": 40, "y": 60}},
				},
				"relationshipRoutes": map[string]any{
					"rel-1": map[string]any{"axis": "x", "offset": 24},
				},
			},
			map[string]any{
				"id":     "srv-get",
				"kind":   "serverAction",
				"name":   "GetJobGradeService",
				"inputs": []any{},
				"nodes": []any{
					map[string]any{"id": "n-start", "type": "start", "name": "Start", "x": 220, "y": 40},
					map[string]any{"id": "n-check", "type": "if", "name": "CheckId", "x": 220, "y": 140, "flipped": true},
				},
				"edges": []any{
					map[string]any{"id": "e-1", "from": "n-start", "to": "n-check", "port": "out"},
				},
			},
		},
	}
	b, _ := json.Marshal(doc)
	return string(b)
}

func TestFileProjectStoreLifecycleAndSplit(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	fs, err := NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}

	now := time.Now().UTC().Truncate(time.Millisecond)
	p1 := &domain.Project{
		ID:        "erp-hr-backend",
		Name:      "ERP HR Backend",
		Kind:      "backend",
		StackID:   "express",
		Data:      sampleProjectData("erp-hr-backend", "ERP HR Backend", now.UnixMilli()),
		UpdatedAt: now,
	}
	if err := fs.CreateProject(ctx, p1); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	// Duplicate create must return ErrConflict
	if err := fs.CreateProject(ctx, p1); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}

	// Verify model.yaml has semantic content and NO canvas layout keys
	modelBytes, err := os.ReadFile(filepath.Join(dir, "erp-hr-backend", modelFileName))
	if err != nil {
		t.Fatalf("read model.yaml: %v", err)
	}
	modelText := string(modelBytes)
	if !strings.Contains(modelText, "GetJobGradeService") || !strings.Contains(modelText, "edges:") {
		t.Fatalf("model.yaml missing semantic content:\n%s", modelText)
	}
	for _, forbidden := range []string{"\n      x:", "\n      y:", "flipped:", "positions:", "schemaPositions:", "relationshipRoutes:"} {
		if strings.Contains(modelText, forbidden) {
			t.Fatalf("model.yaml should not contain layout key %q:\n%s", forbidden, modelText)
		}
	}

	// Verify layout.json has extracted coordinates
	layoutBytes, err := os.ReadFile(filepath.Join(dir, "erp-hr-backend", layoutFileName))
	if err != nil {
		t.Fatalf("read layout.json: %v", err)
	}
	var layout ProjectLayout
	if err := json.Unmarshal(layoutBytes, &layout); err != nil {
		t.Fatalf("unmarshal layout.json: %v", err)
	}
	if layout.Flows["srv-get"]["n-check"].X != 220 || layout.Flows["srv-get"]["n-check"].Y != 140 || !layout.Flows["srv-get"]["n-check"].Flipped {
		t.Fatalf("unexpected flow node layout: %+v", layout.Flows)
	}
	if layout.Diagrams["diag-main"].Positions == nil || layout.Diagrams["diag-main"].SchemaPositions == nil {
		t.Fatalf("unexpected diagram layout: %+v", layout.Diagrams)
	}

	// Round-trip ProjectByID restores coordinates & diagram positions losslessly
	got, err := fs.ProjectByID(ctx, "erp-hr-backend")
	if err != nil {
		t.Fatalf("ProjectByID: %v", err)
	}
	var gotDoc map[string]any
	if err := json.Unmarshal([]byte(got.Data), &gotDoc); err != nil {
		t.Fatalf("unmarshal merged Data: %v", err)
	}
	els := gotDoc["elements"].([]any)
	diag := els[0].(map[string]any)
	if diag["positions"] == nil || diag["schemaPositions"] == nil || diag["relationshipRoutes"] == nil {
		t.Fatalf("diagram layout not restored: %#v", diag)
	}
	srv := els[1].(map[string]any)
	checkNode := srv["nodes"].([]any)[1].(map[string]any)
	if checkNode["x"] != float64(220) || checkNode["y"] != float64(140) || checkNode["flipped"] != true {
		t.Fatalf("flow node layout not restored: %#v", checkNode)
	}

	// Create newer project and check ListProjects sort order (UpdatedAt DESC)
	newer := now.Add(5 * time.Second)
	p2 := &domain.Project{
		ID:        "erp-core-db",
		Name:      "ERP Core Database",
		Kind:      "database",
		StackID:   "postgres",
		Data:      sampleProjectData("erp-core-db", "ERP Core Database", newer.UnixMilli()),
		UpdatedAt: newer,
	}
	if err := fs.CreateProject(ctx, p2); err != nil {
		t.Fatalf("CreateProject p2: %v", err)
	}
	list, err := fs.ListProjects(ctx)
	if err != nil || len(list) != 2 || list[0].ID != "erp-core-db" || list[1].ID != "erp-hr-backend" {
		t.Fatalf("unexpected ListProjects result: err=%v list=%+v", err, list)
	}

	// SaveProject updates files
	p1Updated := &domain.Project{
		ID:        "erp-hr-backend",
		Name:      "ERP HR Backend v2",
		Kind:      "backend",
		StackID:   "express",
		Data:      sampleProjectData("erp-hr-backend", "ERP HR Backend v2", newer.Add(time.Second).UnixMilli()),
		UpdatedAt: newer.Add(time.Second),
	}
	if err := fs.SaveProject(ctx, p1Updated); err != nil {
		t.Fatalf("SaveProject: %v", err)
	}
	got2, err := fs.ProjectByID(ctx, "erp-hr-backend")
	if err != nil || got2.Name != "ERP HR Backend v2" {
		t.Fatalf("expected updated name, got err=%v p=%+v", err, got2)
	}

	// Missing layout.json still loads gracefully
	if err := os.Remove(filepath.Join(dir, "erp-hr-backend", layoutFileName)); err != nil {
		t.Fatalf("remove layout.json: %v", err)
	}
	if _, err := fs.ProjectByID(ctx, "erp-hr-backend"); err != nil {
		t.Fatalf("ProjectByID without layout.json failed: %v", err)
	}

	// Path traversal / invalid ID rejected
	if _, err := fs.ProjectByID(ctx, "../etc"); !errors.Is(err, domain.ErrInvalidProject) {
		t.Fatalf("expected ErrInvalidProject, got %v", err)
	}

	// DeleteProject removes directory and subsequent Get returns ErrNotFound
	if err := fs.DeleteProject(ctx, "erp-hr-backend"); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	if _, err := fs.ProjectByID(ctx, "erp-hr-backend"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestMigrateProjectsToFiles(t *testing.T) {
	ctx := context.Background()
	db, err := Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open sqlite: %v", err)
	}
	if err := Migrate(db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	repo := NewRepo(db)

	now := time.Now().UTC().Truncate(time.Millisecond)
	p := &domain.Project{
		ID:        "legacy-db-proj",
		Name:      "Legacy DB Project",
		Kind:      "backend",
		StackID:   "express",
		Data:      sampleProjectData("legacy-db-proj", "Legacy DB Project", now.UnixMilli()),
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := repo.CreateProject(ctx, p); err != nil {
		t.Fatalf("repo.CreateProject: %v", err)
	}

	fs, err := NewFileProjectStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}

	count, err := MigrateProjectsToFiles(ctx, repo, fs)
	if err != nil {
		t.Fatalf("MigrateProjectsToFiles: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 migrated project, got %d", count)
	}

	// Verify moved out of DB and present on disk
	dbList, err := repo.ListProjects(ctx)
	if err != nil || len(dbList) != 0 {
		t.Fatalf("expected DB projects table empty after migration, got err=%v len=%d", err, len(dbList))
	}
	if _, err := fs.ProjectByID(ctx, "legacy-db-proj"); err != nil {
		t.Fatalf("expected project in FileProjectStore: %v", err)
	}

	// Idempotent re-run
	count2, err := MigrateProjectsToFiles(ctx, repo, fs)
	if err != nil || count2 != 0 {
		t.Fatalf("expected 0 on second migration run, got err=%v count=%d", err, count2)
	}
}
