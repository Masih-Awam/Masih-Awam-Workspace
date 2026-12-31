package sandboxd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

func snapshotOwnership(t *testing.T, conns *Connections) map[string][]string {
	t.Helper()
	var out map[string][]string
	if err := conns.withOwnershipSnapshot(func(refs map[string][]string) error {
		out = refs
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestLegacyOwnershipInventoryIsFrozenOnceAndTamperEvident(t *testing.T) {
	state := t.TempDir()
	conns, err := NewConnections(state)
	if err != nil {
		t.Fatal(err)
	}
	// Before freeze, connections exist only as encrypted storage; they are captured exactly once.
	if _, err := conns.Save("project-a", projectdb.SaveConnection{Request: projectdb.Request{Engine: "sqlite", Database: "app.db"}}); err != nil {
		t.Fatal(err)
	}
	if err := conns.FreezeLegacyOwnership(); err != nil {
		t.Fatal(err)
	}
	invPath := filepath.Join(state, "sqlite-legacy-ownership.enc")
	before, err := os.ReadFile(invPath)
	if err != nil {
		t.Fatal(err)
	}
	// Ordinary post-freeze create/edit/delete operations update encrypted connections only.
	if _, err := conns.Save("project-b", projectdb.SaveConnection{Request: projectdb.Request{Engine: "sqlite", Database: "app.db"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := conns.Save("project-a", projectdb.SaveConnection{Request: projectdb.Request{Engine: "sqlite", Database: "changed.db"}}); err != nil {
		t.Fatal(err)
	}
	if err := conns.Delete("project-b"); err != nil {
		t.Fatal(err)
	}
	if err := conns.FreezeLegacyOwnership(); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(invPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("frozen ownership inventory was rewritten by connection mutations or repeated freeze")
	}
	got := snapshotOwnership(t, conns)
	if len(got) != 1 || len(got["app.db"]) != 1 || got["app.db"][0] != "project-a" {
		t.Fatalf("unexpected ownership snapshot: %#v", got)
	}
	// Damaged/tampered inventory must fail closed and never re-freeze from mutable connections.
	tampered := append([]byte(nil), before...)
	tampered[len(tampered)-1] ^= 0x40
	if err := os.WriteFile(invPath, tampered, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := conns.FreezeLegacyOwnership(); err == nil {
		t.Fatal("FreezeLegacyOwnership accepted tampered inventory")
	}
	if err := conns.withOwnershipSnapshot(func(map[string][]string) error { return nil }); err == nil {
		t.Fatal("ownership snapshot accepted tampered inventory")
	}
}

func TestOfflineAdoptionValidationAndForceSemantics(t *testing.T) {
	state := t.TempDir()
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "app.db"), []byte("legacy"), 0o600); err != nil {
		t.Fatal(err)
	}
	conns, err := NewConnections(state)
	if err != nil {
		t.Fatal(err)
	}
	// Adoption requires a frozen inventory first.
	if err := conns.AdoptLegacyOwnership("project-a", "app.db", false, "operator", "test"); !errors.Is(err, errSQLiteLegacyConflict) {
		t.Fatalf("adoption before freeze must fail, got %v", err)
	}
	if err := conns.FreezeLegacyOwnership(); err != nil {
		t.Fatal(err)
	}
	if err := AdoptLegacySQLite(state, base, "project-a", "app.db", false, "operator-a", "operator verified legacy file"); err != nil {
		t.Fatal(err)
	}
	if got := snapshotOwnership(t, conns)["app.db"]; len(got) != 1 || got[0] != "project-a" {
		t.Fatalf("adopted ownership = %#v", got)
	}
	if got, _ := os.ReadFile(filepath.Join(base, "app.db")); string(got) != "legacy" {
		t.Fatal("adoption mutated legacy database bytes")
	}
	// Explicit force is required to replace another project's adopted ownership.
	if err := conns.AdoptLegacyOwnership("project-b", "app.db", false, "operator-b", "steal"); !errors.Is(err, errSQLiteLegacyConflict) {
		t.Fatalf("adoption over existing owner without force must fail, got %v", err)
	}
	if err := conns.AdoptLegacyOwnership("project-a", "app.db", false, "operator-a", "idempotent"); err != nil {
		t.Fatalf("idempotent adoption failed: %v", err)
	}
	if err := conns.AdoptLegacyOwnership("project-b", "app.db", true, "operator-b", "explicit reassignment"); err != nil {
		t.Fatal(err)
	}
	if got := snapshotOwnership(t, conns)["app.db"]; len(got) != 1 || got[0] != "project-b" {
		t.Fatalf("reassigned ownership = %#v", got)
	}

	// Unsafe paths, missing files, symlinks, and already-scoped conflicts fail closed.
	for _, bad := range []string{"../escape.db", "/etc/passwd", ".mawam-projects/project-a/app.db", "a:b.db", ""} {
		if err := AdoptLegacySQLite(state, base, "project-c", bad, false, "op", "bad"); err == nil {
			t.Fatalf("adoption accepted unsafe path %q", bad)
		}
	}
	if err := AdoptLegacySQLite(state, base, "project-c", "missing.db", false, "op", "missing"); !errors.Is(err, errSQLiteLegacyConflict) {
		t.Fatalf("adoption of missing file must fail, got %v", err)
	}
	outside := filepath.Join(t.TempDir(), "outside.db")
	if err := os.WriteFile(outside, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(base, "link.db")); err == nil {
		if err := AdoptLegacySQLite(state, base, "project-c", "link.db", false, "op", "symlink"); err == nil {
			t.Fatal("adoption accepted symlinked legacy database")
		}
	}
	if err := os.MkdirAll(filepath.Join(base, sqliteProjectStoreDir, "project-c"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, sqliteProjectStoreDir, "project-c", "app.db"), []byte("scoped"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := AdoptLegacySQLite(state, base, "project-c", "app.db", false, "op", "conflict"); !errors.Is(err, errSQLiteLegacyConflict) {
		t.Fatalf("adoption with existing scoped file must fail, got %v", err)
	}
}
