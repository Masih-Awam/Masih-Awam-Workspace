package execbroker

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

func writeManagedTrustStateForTest(t *testing.T, root, revision string) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"go-sdk": map[string]any{
			"installed": "1.27.5", "revision": revision, "verified": true, "probeVersion": "1.27.5",
			"platformOs": "linux", "platformArch": "amd64",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "toolchains.json"), raw, 0o640); err != nil {
		t.Fatal(err)
	}
}

func TestLSPTrustIdentityTracksStateAndOverrideChanges(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SANDBOX_TOOLCHAINS_DIR", root)
	t.Setenv("SANDBOX_STATE_DIR", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("MAWAM_GO_BIN", "")
	t.Setenv("MAWAM_GO_HOST_OVERRIDE", "")
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", "")
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_FILE", "")
	spec := lspSpecs["go"]
	idAbsent := lspTrustIdentity(spec)
	writeManagedTrustStateForTest(t, root, "rev-1")
	id1 := lspTrustIdentity(spec)
	writeManagedTrustStateForTest(t, root, "rev-2")
	id2 := lspTrustIdentity(spec)
	if idAbsent == id1 || id1 == id2 {
		t.Fatalf("trust identity must change across absent/rev-1/rev-2 state: %s %s %s", idAbsent, id1, id2)
	}
	t.Setenv("MAWAM_GO_BIN", "/opt/other/go")
	id3 := lspTrustIdentity(spec)
	if id3 == id2 {
		t.Fatal("trust identity must change when explicit host override changes")
	}
}

func TestActiveLSPSessionInvalidatedOnTrustIdentityChange(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	t.Setenv("SANDBOX_TOOLCHAINS_DIR", root)
	t.Setenv("SANDBOX_STATE_DIR", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("MAWAM_GO_BIN", "")
	t.Setenv("MAWAM_GO_HOST_OVERRIDE", "")
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", "")
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_FILE", "")
	writeManagedTrustStateForTest(t, root, "rev-1")

	src := sourcefiles.NewService(t.TempDir(), nil)
	if _, err := src.InitBlank(ctx, "proj", "LSP Trust", "u"); err != nil {
		t.Fatal(err)
	}
	if _, err := src.ApplyChangeset(ctx, "proj", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "go file",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "go.mod", Content: "module example.com/lsptrust\n\ngo 1.22\n"},
			{Op: "upsert", Path: "main.go", Content: "package main\n\nfunc main() {}\n"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	tree, err := src.Tree(ctx, "proj")
	if err != nil {
		t.Fatal(err)
	}
	m := NewLSPManager(src, t.TempDir(), nil)
	defer m.Shutdown()
	key := "actor-1:session:actor-1:proj:go"
	oldIdentity := lspTrustIdentity(lspSpecs["go"])
	sess := &lspSession{
		key: key, actorID: "actor-1", credentialID: "session:actor-1", projectID: "proj", language: "go",
		revision: tree.Revision, treeDigest: tree.TreeDigest, trustIdentity: oldIdentity,
		docs: map[string]int{}, docSeq: map[string]int{}, pending: map[int64]chan rpcResponse{},
		diags: map[string][]LSPDiagnostic{}, diagVersions: map[string]int{}, diagSeqs: map[string]int{}, diagWait: map[string][]diagWaiter{},
	}
	m.mu.Lock()
	m.sessions[key] = sess
	m.mu.Unlock()
	// Simulate toolchain activation changing persisted trust identity.
	writeManagedTrustStateForTest(t, root, "rev-2")
	if lspTrustIdentity(lspSpecs["go"]) == oldIdentity {
		t.Fatal("expected trust identity change after activation state update")
	}
	if _, err := m.getOrStartSessionAt(ctx, "actor-1", "session:actor-1", "proj", "go", "", true, "main.go", ""); err == nil {
		t.Fatal("expected old session to be invalidated before starting a replacement")
	}
	sess.mu.Lock()
	closed := sess.closed
	sess.mu.Unlock()
	if !closed {
		t.Fatal("stale active LSP session was not closed after trust identity change")
	}
	m.mu.Lock()
	_, stillPresent := m.sessions[key]
	m.mu.Unlock()
	if stillPresent {
		t.Fatal("stale active LSP session remains registered after trust identity change")
	}
}
