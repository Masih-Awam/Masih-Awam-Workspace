package store

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestFileProjectStoreCrashRecoveryAndLegacyMigration(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}

	v1Data := `{"id":"p-crash","name":"CrashApp","kind":"frontend","stackId":"react","version":1,"elements":[{"id":"sc-1","kind":"screen","name":"Home","route":"/","widgets":[]}]}`
	if err := st.CreateProject(ctx, &domain.Project{ID: "p-crash", Name: "CrashApp", Kind: "frontend", StackID: "react", Data: v1Data}); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	projDir := filepath.Join(dir, "p-crash")
	// Simulate an interrupted v2 write: corrupt top-level layout.json AND leave orphaned .revisions/.tmp-v2
	if err := os.WriteFile(filepath.Join(projDir, layoutFileName), []byte("{corrupt-torn-write"), 0o600); err != nil {
		t.Fatalf("corrupt layout.json: %v", err)
	}
	tmpRev := filepath.Join(projDir, revisionsDirName, ".tmp-v2")
	if err := os.MkdirAll(tmpRev, 0o750); err != nil {
		t.Fatalf("mkdir tmpRev: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tmpRev, modelFileName), []byte("corrupt: true\n"), 0o600); err != nil {
		t.Fatalf("write tmpRev model: %v", err)
	}

	// Reader must recover coherent committed v1 from .revisions/v1 via .revision.json
	loaded, err := st.ProjectByID(ctx, "p-crash")
	if err != nil {
		t.Fatalf("ProjectByID after torn write: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(loaded.Data), &doc); err != nil {
		t.Fatalf("unmarshal recovered data: %v", err)
	}
	if doc["name"] != "CrashApp" {
		t.Fatalf("expected recovered name CrashApp, got %v", doc["name"])
	}

	// Next save cleans up .tmp-v2 and commits v2 cleanly
	if _, ver, err := st.SaveProjectWithRevision(ctx, *loaded, nil); err != nil || ver != 2 {
		t.Fatalf("SaveProjectWithRevision: ver=%d err=%v", ver, err)
	}
	if _, statErr := os.Stat(tmpRev); !os.IsNotExist(statErr) {
		t.Fatalf("expected orphaned .tmp-v2 to be cleaned up")
	}

	// Legacy project without .revisions/ loads cleanly and upgrades on save
	legacyDir := filepath.Join(dir, "p-legacy")
	if err := os.MkdirAll(legacyDir, 0o750); err != nil {
		t.Fatalf("mkdir legacy: %v", err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, modelFileName), []byte("id: p-legacy\nname: Legacy\nkind: backend\nstackId: nodejs\nversion: 1\n"), 0o600); err != nil {
		t.Fatalf("write legacy model: %v", err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, layoutFileName), []byte(`{"version":1}`), 0o600); err != nil {
		t.Fatalf("write legacy layout: %v", err)
	}
	leg, err := st.ProjectByID(ctx, "p-legacy")
	if err != nil || leg.Name != "Legacy" {
		t.Fatalf("load legacy project: leg=%+v err=%v", leg, err)
	}
	if _, ver, err := st.SaveProjectWithRevision(ctx, *leg, nil); err != nil || ver != 2 {
		t.Fatalf("upgrade legacy project: ver=%d err=%v", ver, err)
	}
	if _, err := os.Stat(filepath.Join(legacyDir, revisionsDirName, "v2", modelFileName)); err != nil {
		t.Fatalf("expected legacy project to upgrade to .revisions/v2: %v", err)
	}

	// Watcher does not emit SSE events for staged .tmp-v* dirs; only committed .revision.json triggers update
	bus := studio.NewEventBus()
	ch, cancelSub := bus.Subscribe("p-crash")
	defer cancelSub()
	w := NewProjectWatcher(dir, bus, 10*time.Millisecond)
	w.PollOnce() // initializes lastSeen=2 (may emit catch-up event for v2)
	select {
	case <-ch:
	default:
	}
	if err := os.MkdirAll(filepath.Join(projDir, revisionsDirName, ".tmp-v3"), 0o750); err != nil {
		t.Fatalf("mkdir .tmp-v3: %v", err)
	}
	w.PollOnce()
	select {
	case ev := <-ch:
		t.Fatalf("unexpected watcher event for staged .tmp-v3: %+v", ev)
	default:
	}

	// Uncommitted .revisions/v3 (missing committed.json) must be ignored during recovery
	uncommittedV3 := filepath.Join(projDir, revisionsDirName, "v3")
	if err := os.MkdirAll(uncommittedV3, 0o750); err != nil {
		t.Fatalf("mkdir uncommitted v3: %v", err)
	}
	if err := os.WriteFile(filepath.Join(uncommittedV3, modelFileName), []byte("id: p-crash\nname: UncommittedV3\nkind: frontend\nstackId: react\nversion: 3\n"), 0o600); err != nil {
		t.Fatalf("write uncommitted v3 model: %v", err)
	}
	if err := os.WriteFile(filepath.Join(uncommittedV3, layoutFileName), []byte(`{"version":3}`), 0o600); err != nil {
		t.Fatalf("write uncommitted v3 layout: %v", err)
	}

	// Corrupt v2 revision falls back to coherent committed v1 (ignoring uncommitted v3 and torn top-level files)
	if err := os.WriteFile(filepath.Join(projDir, revisionsDirName, "v2", modelFileName), []byte(":::\n\t["), 0o600); err != nil {
		t.Fatalf("corrupt v2 model: %v", err)
	}
	recovered, err := st.ProjectByID(ctx, "p-crash")
	if err != nil || recovered.Name != "CrashApp" {
		t.Fatalf("expected recovery to coherent v1, got proj=%+v err=%v", recovered, err)
	}
}

func TestFileProjectStoreFailedCommitNotRecovered(t *testing.T) {
	dir := t.TempDir()
	st, err := NewFileProjectStore(dir)
	if err != nil {
		t.Fatalf("NewFileProjectStore: %v", err)
	}
	ctx := context.Background()
	p := &domain.Project{
		ID:      "p-fail",
		Name:    "V1App",
		Kind:    "frontend",
		StackID: "react",
		Data:    `{"id":"p-fail","name":"V1App","kind":"frontend","stackId":"react","version":1,"elements":[]}`,
	}
	if err := st.CreateProject(ctx, p); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	t.Cleanup(func() { commitFailHook = nil })
	bus := studio.NewEventBus()
	ch, cancelSub := bus.Subscribe("p-fail")
	defer cancelSub()
	w := NewProjectWatcher(dir, bus, 10*time.Millisecond)
	w.PollOnce()
	select {
	case <-ch:
	default:
	}

	// 1. Failures BEFORE .revision.json must fail the save, keep v1 on reload, keep OCC at v1, and emit no SSE event.
	for _, stage := range []string{"before_top_model", "before_revision_marker"} {
		commitFailHook = func(got string) error {
			if got == stage {
				return os.ErrPermission
			}
			return nil
		}
		v1 := int64(1)
		_, _, saveErr := st.SaveProjectWithRevision(ctx, domain.Project{
			ID:      "p-fail",
			Name:    "FailedV2",
			Kind:    "frontend",
			StackID: "react",
			Data:    `{"id":"p-fail","name":"FailedV2","kind":"frontend","stackId":"react","version":1,"elements":[]}`,
		}, &v1)
		if saveErr == nil {
			t.Fatalf("expected save failure at stage %s", stage)
		}
		commitFailHook = nil

		reloaded, err := st.ProjectByID(ctx, "p-fail")
		if err != nil || reloaded.Name != "V1App" {
			t.Fatalf("stage %s: expected V1App after failed save, got proj=%+v err=%v", stage, reloaded, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "p-fail", revisionsDirName, "v2", committedFileName)); !os.IsNotExist(err) {
			t.Fatalf("stage %s: uncommitted v2 must not have committed.json", stage)
		}
		w.PollOnce()
		select {
		case ev := <-ch:
			t.Fatalf("stage %s: unexpected SSE event for failed save: %+v", stage, ev)
		default:
		}
	}

	// 2. Post-rename syncDir failure: save returns error, and v2 directory referenced by .revision.json is NOT deleted.
	commitFailHook = func(got string) error {
		if got == "after_revision_rename_sync" {
			return os.ErrPermission
		}
		return nil
	}
	v1 := int64(1)
	_, _, syncErr := st.SaveProjectWithRevision(ctx, domain.Project{
		ID:      "p-fail",
		Name:    "SyncErrV2",
		Kind:    "frontend",
		StackID: "react",
		Data:    `{"id":"p-fail","name":"SyncErrV2","kind":"frontend","stackId":"react","version":1,"elements":[]}`,
	}, &v1)
	commitFailHook = nil
	if syncErr == nil {
		t.Fatal("expected error when syncDir fails after .revision.json rename")
	}
	if _, err := os.Stat(filepath.Join(dir, "p-fail", revisionsDirName, "v2", committedFileName)); err != nil {
		t.Fatalf("post-rename failure must NOT delete v2 already referenced by .revision.json: %v", err)
	}
	// Reloading after post-rename marker swap preserves coherent v2 (now at version 2).
	afterSyncReload, err := st.ProjectByID(ctx, "p-fail")
	if err != nil || afterSyncReload.Name != "SyncErrV2" {
		t.Fatalf("expected SyncErrV2 after post-rename .revision.json, got proj=%+v err=%v", afterSyncReload, err)
	}
	w.PollOnce()
	select {
	case ev := <-ch:
		if ev.Version != 2 {
			t.Fatalf("expected SSE event version 2, got %+v", ev)
		}
	default:
		t.Fatal("expected SSE event for v2")
	}

	// 3. Cleanly acknowledged save to v3 (reload=v3, OCC=v3, SSE=v3) MUST be preserved on marker corruption (never rolled back to v2/v1 or torn top-level).
	v2 := int64(2)
	saved, newVer, err := st.SaveProjectWithRevision(ctx, domain.Project{
		ID:      "p-fail",
		Name:    "ValidV3",
		Kind:    "frontend",
		StackID: "react",
		Data:    `{"id":"p-fail","name":"ValidV3","kind":"frontend","stackId":"react","version":2,"elements":[]}`,
	}, &v2)
	if err != nil || newVer != 3 || saved.Name != "ValidV3" {
		t.Fatalf("expected clean save to v3, got ver=%d err=%v proj=%+v", newVer, err, saved)
	}
	reloadedV3, err := st.ProjectByID(ctx, "p-fail")
	if err != nil || reloadedV3.Name != "ValidV3" {
		t.Fatalf("expected ValidV3 on reload, got proj=%+v err=%v", reloadedV3, err)
	}
	if _, _, staleErr := st.SaveProjectWithRevision(ctx, *reloadedV3, &v2); staleErr == nil || !strings.Contains(staleErr.Error(), "version conflict") {
		t.Fatalf("expected OCC version conflict for stale v2 after v3 commit, got %v", staleErr)
	}
	w.PollOnce()
	select {
	case ev := <-ch:
		if ev.Version != 3 {
			t.Fatalf("expected SSE event version 3, got %+v", ev)
		}
	default:
		t.Fatal("expected SSE event for committed v3")
	}

	// Corrupt .revision.json AND write torn top-level model.yaml: recovery MUST return last acknowledged revision v3 (ValidV3).
	projDir := filepath.Join(dir, "p-fail")
	if err := os.WriteFile(filepath.Join(projDir, revisionFileName), []byte("{corrupt-json"), 0o600); err != nil {
		t.Fatalf("corrupt .revision.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(projDir, modelFileName), []byte("id: p-fail\nname: TornTopLevel\nkind: frontend\nstackId: react\nversion: 99\n"), 0o600); err != nil {
		t.Fatalf("write torn top-level model.yaml: %v", err)
	}
	recovered, err := st.ProjectByID(ctx, "p-fail")
	if err != nil || recovered.Name != "ValidV3" {
		t.Fatalf("expected recovery to last acknowledged ValidV3 (never v2/v1 or TornTopLevel), got proj=%+v err=%v", recovered, err)
	}

	// Only if v3's own files are damaged does recovery fall back to the preceding coherent committed revision (v2).
	if err := os.WriteFile(filepath.Join(projDir, revisionsDirName, "v3", modelFileName), []byte(":::\n\t["), 0o600); err != nil {
		t.Fatalf("corrupt v3 model: %v", err)
	}
	recoveredV2, err := st.ProjectByID(ctx, "p-fail")
	if err != nil || recoveredV2.Name != "SyncErrV2" {
		t.Fatalf("expected fallback to coherent v2 when v3 itself is damaged, got proj=%+v err=%v", recoveredV2, err)
	}
}
