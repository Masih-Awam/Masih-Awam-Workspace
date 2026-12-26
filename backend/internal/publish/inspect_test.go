package publish

import (
	"context"
	"errors"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestDraftSnapshotAndBoundedRead(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}

	proj := &domain.Project{
		ID:      "lc-demo",
		Name:    "LowCode Demo",
		Kind:    "frontend",
		StackID: "react",
		Data: `{
			"id": "lc-demo",
			"name": "LowCode Demo",
			"kind": "frontend",
			"stackId": "react",
			"colorId": "blue",
			"version": 1,
			"updatedAt": 1700000000000,
			"elements": [
				{
					"id": "scr-1",
					"kind": "screen",
					"name": "Home",
					"route": "/",
					"widgets": []
				}
			]
		}`,
	}
	if err := projStore.CreateProject(ctx, proj); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	svc := NewService(Dependencies{
		Projects:    projStore,
		ProjectsDir: dir,
	})

	// Before generation, snapshots list is empty
	list, err := svc.Store().ListSnapshots(ctx, "lc-demo", svc.RevalidateFunc("lc-demo"))
	if err != nil || len(list) != 0 {
		t.Fatalf("expected 0 snapshots initially, got %d (err=%v)", len(list), err)
	}

	// Generate draft snapshot (no promotion to current.json)
	draft, err := svc.GenerateDraftSnapshot(ctx, "lc-demo")
	if err != nil {
		t.Fatalf("GenerateDraftSnapshot: %v", err)
	}
	if draft.Kind != "draft" || draft.Verified || draft.PublishReady || draft.FileCount == 0 {
		t.Fatalf("unexpected draft summary: %+v", draft)
	}

	list, err = svc.Store().ListSnapshots(ctx, "lc-demo", svc.RevalidateFunc("lc-demo"))
	if err != nil || len(list) != 1 || list[0].GenerationID != draft.GenerationID {
		t.Fatalf("unexpected snapshot list: %+v (err=%v)", list, err)
	}

	tree, err := svc.Store().ReadSnapshotTree(ctx, "lc-demo", draft.GenerationID)
	if err != nil || len(tree) == 0 {
		t.Fatalf("ReadSnapshotTree failed: %v", err)
	}

	fc, err := svc.Store().ReadSnapshotFile(ctx, "lc-demo", draft.GenerationID, "package.json")
	if err != nil || fc.Binary || fc.Content == "" {
		t.Fatalf("ReadSnapshotFile package.json failed: %+v, err=%v", fc, err)
	}

	// Path traversal denied
	if _, err := svc.Store().ReadSnapshotFile(ctx, "lc-demo", draft.GenerationID, "../artifact.json"); !errors.Is(err, ErrInvalidGenPath) {
		t.Fatalf("expected ErrInvalidGenPath, got %v", err)
	}

	// Search works
	matches, err := svc.Store().SearchSnapshotFiles(ctx, "lc-demo", draft.GenerationID, "react", 10)
	if err != nil || len(matches) == 0 {
		t.Fatalf("expected search matches for react, got %+v, err=%v", matches, err)
	}
}
