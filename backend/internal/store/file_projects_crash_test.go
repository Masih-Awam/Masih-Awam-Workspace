package store

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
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
}
