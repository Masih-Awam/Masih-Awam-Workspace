package sourcefiles

import (
	"context"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/workspace"
)

func TestDiscoverWorkspaceIsRevisionBoundAndCacheInvalidatesOnCommit(t *testing.T) {
	ctx := context.Background()
	svc := NewService(t.TempDir(), nil)
	if _, err := svc.InitWithTemplate(ctx, "ws-cache", "Workspace Cache", "node_stdlib_api", "u"); err != nil {
		t.Fatal(err)
	}
	first, err := svc.DiscoverWorkspace(ctx, "ws-cache", WorkspaceDiscoverRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if first.Revision != 1 || len(first.Project.Components) != 1 || first.Project.Components[0].ID != "apps/api" {
		t.Fatalf("unexpected first snapshot: %+v", first)
	}
	if len(first.Instructions.Agents) != 1 || first.Instructions.Agents[0].Path != "AGENTS.md" {
		t.Fatalf("expected generated AGENTS.md discovered: %+v", first.Instructions)
	}
	// Same revision/digest is served from cache with identical values.
	again, err := svc.DiscoverWorkspace(ctx, "ws-cache", WorkspaceDiscoverRequest{})
	if err != nil || again.Revision != first.Revision || again.TreeDigest != first.TreeDigest {
		t.Fatalf("cache roundtrip failed: %+v %v", again, err)
	}
	// Input validation errors propagate instead of stale cache hits.
	if _, err := svc.DiscoverWorkspace(ctx, "ws-cache", WorkspaceDiscoverRequest{Target: "../escape"}); err == nil {
		t.Fatal("expected invalid target rejection")
	}
	if _, err := svc.DiscoverWorkspace(ctx, "ws-cache", WorkspaceDiscoverRequest{Component: "missing"}); err == nil {
		t.Fatal("expected unknown component rejection")
	}
	// Commit a new revision with a second workspace member; cache must invalidate by revision/digest.
	if _, err := svc.ApplyChangeset(ctx, "ws-cache", ChangesetRequest{
		ExpectedRevision: 1,
		Author:           "u",
		Message:          "add worker workspace member",
		Ops: []ChangeOp{
			{Op: "upsert", Path: "apps/worker/package.json", Content: `{"name":"@mawam/worker","private":true,"type":"module","version":"0.1.0"}` + "\n"},
			{Op: "upsert", Path: "apps/worker/src/index.mjs", Content: "console.log('ok');\n"},
			{Op: "upsert", Path: "package.json", Content: `{"name":"ws-cache","private":true,"version":"0.1.0","workspaces":["apps/*"],"scripts":{"test":"node --test"}}` + "\n"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	second, err := svc.DiscoverWorkspace(ctx, "ws-cache", WorkspaceDiscoverRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if second.Revision != 2 || len(second.Project.Components) != 2 {
		t.Fatalf("expected fresh discovery for revision 2 with 2 components, got %+v", second)
	}
	if _, err := svc.DiscoverWorkspace(ctx, "ws-cache", WorkspaceDiscoverRequest{Revision: 1}); err != nil {
		t.Fatalf("historical revision discovery failed: %v", err)
	}
	// Instruction resolution for nested target is scoped root-to-target independently.
	nested, err := svc.DiscoverWorkspace(ctx, "ws-cache", WorkspaceDiscoverRequest{Target: "apps/api/src/features/health/health.mjs"})
	if err != nil {
		t.Fatal(err)
	}
	if len(nested.Instructions.ScopeChain) == 0 || nested.Instructions.ScopeChain[0] != "apps" {
		t.Fatalf("unexpected nested scope chain: %+v", nested.Instructions.ScopeChain)
	}
	_ = workspace.AuthorityBoundary
}

func TestDiscoverWorkspaceCacheDoesNotLeakComponentSelection(t *testing.T) {
	ctx := context.Background()
	svc := NewService(t.TempDir(), nil)
	if _, err := svc.InitWithTemplate(ctx, "ws-leak", "Workspace Leak", "fullstack_react_api", "u"); err != nil {
		t.Fatal(err)
	}
	check := func(label string, req WorkspaceDiscoverRequest, wantSelected string) {
		t.Helper()
		snap, err := svc.DiscoverWorkspace(ctx, "ws-leak", req)
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		got := ""
		if snap.Selected != nil {
			got = snap.Selected.ID
		}
		if got != wantSelected {
			t.Fatalf("%s: Selected=%q want %q", label, got, wantSelected)
		}
	}
	check("first api", WorkspaceDiscoverRequest{Component: "apps/api"}, "apps/api")
	check("no selection after api", WorkspaceDiscoverRequest{}, "")
	check("then web", WorkspaceDiscoverRequest{Component: "apps/web"}, "apps/web")
	check("no selection after web", WorkspaceDiscoverRequest{}, "")
	// Concurrent mixed selections must not leak into each other.
	errCh := make(chan error, 40)
	for i := 0; i < 20; i++ {
		go func(i int) {
			want := ""
			req := WorkspaceDiscoverRequest{}
			switch i % 3 {
			case 0:
				req.Component = "apps/api"
				want = "apps/api"
			case 1:
				req.Component = "apps/web"
				want = "apps/web"
			}
			snap, err := svc.DiscoverWorkspace(ctx, "ws-leak", req)
			if err != nil {
				errCh <- err
				return
			}
			got := ""
			if snap.Selected != nil {
				got = snap.Selected.ID
			}
			if got != want {
				errCh <- &selectionMismatch{got: got, want: want}
				return
			}
			errCh <- nil
		}(i)
	}
	for i := 0; i < 20; i++ {
		if err := <-errCh; err != nil {
			t.Fatalf("concurrent selection leak: %v", err)
		}
	}
	// Invalid component selections never mutate cached snapshot state.
	if _, err := svc.DiscoverWorkspace(ctx, "ws-leak", WorkspaceDiscoverRequest{Component: "missing"}); err == nil {
		t.Fatal("expected error for unknown component")
	}
	check("no selection after invalid", WorkspaceDiscoverRequest{}, "")
}

type selectionMismatch struct{ got, want string }

func (e *selectionMismatch) Error() string {
	return "selected " + e.got + " want " + e.want
}
