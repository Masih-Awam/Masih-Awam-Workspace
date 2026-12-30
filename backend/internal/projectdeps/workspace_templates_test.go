package projectdeps

import (
	"context"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

func TestGeneratedNPMWorkspaceGraphUsesRootLockAndMembers(t *testing.T) {
	ctx := context.Background()
	projectsDir := t.TempDir()
	src := sourcefiles.NewService(projectsDir, nil)
	if _, err := src.InitWithTemplate(ctx, "tpl-deps-node", "Deps Node", "node_stdlib_api", "u"); err != nil {
		t.Fatalf("InitWithTemplate: %v", err)
	}
	svc := NewService(src, projectsDir)
	graph, err := svc.Build(ctx, "tpl-deps-node", "highcode", 1)
	if err != nil {
		t.Fatalf("Build graph on generated npm workspace: %v", err)
	}
	if len(graph.Roots) == 0 {
		t.Fatalf("expected npm workspace root in dependency graph")
	}
	foundRoot := false
	for _, root := range graph.Roots {
		if root.Ecosystem != "npm" {
			continue
		}
		if root.ManifestPath == "package.json" && root.LockfilePath == "package-lock.json" && root.ResolutionSource == ResolutionLockfile {
			foundRoot = true
			hasMember := false
			for _, m := range root.MemberManifests {
				if m == "apps/api/package.json" {
					hasMember = true
				}
			}
			if !hasMember {
				t.Fatalf("workspace root missing member manifest: %+v", root)
			}
		}
	}
	if !foundRoot {
		t.Fatalf("expected root package.json with canonical root package-lock.json, got roots %+v", graph.Roots)
	}
	// A committed revision change invalidates the dependency graph cache and re-discovers members.
	meta, err := src.ApplyChangeset(ctx, "tpl-deps-node", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Author:           "u",
		Message:          "add workspace package",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "apps/api/package.json", Content: `{"name":"@mawam/api-fixture","private":true,"type":"module","version":"0.1.0","scripts":{"test":"node --test"}}` + "\n"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	svc.InvalidateProject("tpl-deps-node")
	_ = meta
	graph2, err := svc.Build(ctx, "tpl-deps-node", "highcode", 2)
	if err != nil {
		t.Fatalf("Build graph revision 2: %v", err)
	}
	if len(graph2.Roots) == 0 {
		t.Fatalf("expected graph roots after revision change")
	}
}
