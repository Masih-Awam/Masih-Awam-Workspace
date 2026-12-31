package execbroker

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestInspectOpenAPIAndSQLArePinnedToRequestedRevision(t *testing.T) {
	dir := t.TempDir()
	src := sourcefiles.NewService(dir, studio.NewEventBus())
	ctx := context.Background()

	if _, err := src.InitWithTemplate(ctx, "p-rev-api", "Rev API", "go_stdlib_api", "owner"); err != nil {
		t.Fatal(err)
	}
	tree1, err := src.Tree(ctx, "p-rev-api")
	if err != nil {
		t.Fatal(err)
	}
	specPath := ""
	for _, f := range tree1.Files {
		if filepath.Base(f.Path) == "openapi.json" {
			specPath = f.Path
			break
		}
	}
	if specPath == "" {
		t.Fatal("openapi.json not found in template")
	}
	oldSpec, err := src.ReadFile(ctx, "p-rev-api", specPath, tree1.Revision)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(oldSpec.Content), &doc); err != nil {
		t.Fatal(err)
	}
	info, _ := doc["info"].(map[string]any)
	info["title"] = "Changed Title Rev2"
	doc["info"] = info
	updated, _ := json.Marshal(doc)
	if _, err := src.ApplyChangeset(ctx, "p-rev-api", sourcefiles.ChangesetRequest{
		ExpectedRevision: tree1.Revision,
		Message:          "update spec",
		Author:           "owner",
		Source:           "test",
		Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: specPath, Content: string(updated)}},
	}); err != nil {
		t.Fatal(err)
	}
	oai1, _, err := InspectOpenAPI(ctx, src, "p-rev-api", tree1.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if oai1.Revision != tree1.Revision || oai1.TreeDigest != tree1.TreeDigest || oai1.Title == "Changed Title Rev2" {
		t.Fatalf("revision 1 inspection mixed newer data: %+v tree=%+v", oai1, tree1)
	}
	latest, err := src.Tree(ctx, "p-rev-api")
	if err != nil {
		t.Fatal(err)
	}
	oai2, _, err := InspectOpenAPI(ctx, src, "p-rev-api", latest.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if oai2.Revision != latest.Revision || oai2.TreeDigest != latest.TreeDigest || oai2.Title != "Changed Title Rev2" {
		t.Fatalf("revision 2 inspection mismatch: %+v latest=%+v", oai2, latest)
	}

	if _, err := src.InitWithTemplate(ctx, "p-rev-sql", "Rev SQL", "sql", "owner"); err != nil {
		t.Fatal(err)
	}
	sqlTree1, err := src.Tree(ctx, "p-rev-sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.ApplyChangeset(ctx, "p-rev-sql", sourcefiles.ChangesetRequest{
		ExpectedRevision: sqlTree1.Revision,
		Message:          "add table",
		Author:           "owner",
		Source:           "test",
		Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "rev2.sql", Content: "CREATE TABLE Rev2Only (Id TEXT PRIMARY KEY);\n"}},
	}); err != nil {
		t.Fatal(err)
	}
	sql1, err := InspectSQLWorkspace(ctx, src, "p-rev-sql", sqlTree1.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if sql1.Revision != sqlTree1.Revision || sql1.TreeDigest != sqlTree1.TreeDigest {
		t.Fatalf("SQL inspection revision mismatch: %+v", sql1)
	}
	for _, mig := range sql1.Migrations {
		if mig.Path == "rev2.sql" {
			t.Fatalf("revision 1 SQL inspection included rev2 file: %+v", sql1.Migrations)
		}
	}
}
