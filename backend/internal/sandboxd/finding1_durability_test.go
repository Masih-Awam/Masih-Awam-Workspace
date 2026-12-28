package sandboxd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func r74SeedStackDir(t *testing.T, dir, marker, version, revision string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "marker.txt"), []byte(marker), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeRevisionMetaAtomic(dir, version, nil, revision, true, version, "2026-12-28T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
}

func r74WriteToolchainState(t *testing.T, stateDir string, st map[string]toolchainState) {
	t.Helper()
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "toolchains.json"), raw, 0o640); err != nil {
		t.Fatal(err)
	}
}

func TestToolchainRollbackFailurePreservesBackupAndRestartRestores(t *testing.T) {
	stateDir := t.TempDir()
	store, err := NewToolchainStore(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(stateDir, "toolchains")
	target := filepath.Join(root, "go-lsp")
	r74SeedStackDir(t, target, "old-healthy", "0.25.0", "rev-old")
	r74WriteToolchainState(t, stateDir, map[string]toolchainState{
		"go-lsp": {Installed: "0.25.0", Verified: true, ProbeVersion: "0.25.0", Revision: "rev-old", HealthCheckedAt: "2026-12-28T00:00:00Z"},
	})

	staging := filepath.Join(root, ".staging-go-lsp-review")
	r74SeedStackDir(t, staging, "new-uncommitted", "0.26.0", "rev-new")
	act, err := store.activateStackDir("go-lsp", staging, "rev-new")
	if err != nil {
		t.Fatal(err)
	}
	if !act.hadExisting {
		t.Fatal("expected previous healthy activation to be backed up")
	}
	store.renameFunc = func(oldpath, newpath string) error {
		if oldpath == act.backup && newpath == act.target {
			return errors.New("injected restore rename failure")
		}
		return os.Rename(oldpath, newpath)
	}
	if err := act.Restore(); err == nil {
		t.Fatal("expected injected restore failure")
	}
	if b, err := os.ReadFile(filepath.Join(act.backup, "marker.txt")); err != nil || string(b) != "old-healthy" {
		t.Fatalf("healthy backup was not preserved after rollback failure: %q err=%v", string(b), err)
	}
	if b, err := os.ReadFile(filepath.Join(target, "marker.txt")); err != nil || string(b) != "new-uncommitted" {
		t.Fatalf("expected uncommitted target left intact for restart reconciliation: %q err=%v", string(b), err)
	}

	restarted, err := NewToolchainStore(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(restarted.stackDir("go-lsp"), "marker.txt")); err != nil || string(b) != "old-healthy" {
		t.Fatalf("restart reconciliation did not restore healthy backup: %q err=%v", string(b), err)
	}
	m, err := restarted.load()
	if err != nil {
		t.Fatal(err)
	}
	if m["go-lsp"].Revision != "rev-old" || m["go-lsp"].Installed != "0.25.0" {
		t.Fatalf("reconciled state does not match restored backup: %+v", m["go-lsp"])
	}
	r74AssertNoToolchainTransientDirs(t, root)
}

func TestToolchainReconcileBackupOnlyAndCommittedCleanup(t *testing.T) {
	t.Run("backup_only_restores_target", func(t *testing.T) {
		stateDir := t.TempDir()
		root := filepath.Join(stateDir, "toolchains")
		backup := filepath.Join(root, ".backup-go-lsp-interrupted")
		r74SeedStackDir(t, backup, "healthy-old", "0.25.0", "rev-old")
		r74WriteToolchainState(t, stateDir, map[string]toolchainState{
			"go-lsp": {Installed: "0.25.0", Verified: true, ProbeVersion: "0.25.0", Revision: "rev-old"},
		})
		restarted, err := NewToolchainStore(stateDir)
		if err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(filepath.Join(restarted.stackDir("go-lsp"), "marker.txt")); err != nil || string(b) != "healthy-old" {
			t.Fatalf("backup-only interrupted swap was not restored: %q err=%v", string(b), err)
		}
		r74AssertNoToolchainTransientDirs(t, root)
	})

	t.Run("committed_backup_is_removed_without_changing_active", func(t *testing.T) {
		stateDir := t.TempDir()
		root := filepath.Join(stateDir, "toolchains")
		target := filepath.Join(root, "go-lsp")
		r74SeedStackDir(t, target, "active-committed", "0.26.0", "rev-new")
		backup := filepath.Join(root, ".backup-go-lsp-old")
		r74SeedStackDir(t, backup, "old-backup", "0.25.0", "rev-old")
		r74WriteToolchainState(t, stateDir, map[string]toolchainState{
			"go-lsp": {Installed: "0.26.0", Verified: true, ProbeVersion: "0.26.0", Revision: "rev-new"},
		})
		if _, err := NewToolchainStore(stateDir); err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(filepath.Join(target, "marker.txt")); err != nil || string(b) != "active-committed" {
			t.Fatalf("committed active revision changed during reconciliation: %q err=%v", string(b), err)
		}
		r74AssertNoToolchainTransientDirs(t, root)
	})
}

func r74AssertNoToolchainTransientDirs(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".backup-") || strings.HasPrefix(e.Name(), ".failed-") || strings.HasPrefix(e.Name(), ".staging-") {
			t.Fatalf("leftover transient toolchain directory: %s", e.Name())
		}
	}
}

func TestWriteRevisionMetaAtomicFailureKeepsCleanState(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "target")
	// A non-empty directory at the destination makes the atomic rename fail.
	blocked := filepath.Join(dir, ".revision.json")
	if err := os.MkdirAll(filepath.Join(blocked, "occupied"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := writeRevisionMetaAtomic(dir, "1.2.3", nil, "rev-1", true, "1.2.3", "2026-12-28T00:00:00Z")
	if err == nil {
		t.Fatal("expected metadata rename failure when destination is a directory")
	}
	tmpMatches, _ := filepath.Glob(filepath.Join(dir, ".revision.json.tmp-*"))
	if len(tmpMatches) != 0 {
		t.Fatalf("failed metadata write left temporary files: %v", tmpMatches)
	}
	if _, err := os.Stat(filepath.Join(blocked, "occupied")); err != nil {
		t.Fatalf("existing destination was damaged by failed metadata write: %v", err)
	}

	okDir := filepath.Join(root, "ok")
	if err := writeRevisionMetaAtomic(okDir, "1.2.3", []string{"backend"}, "rev-ok", true, "1.2.3", "2026-12-28T00:00:00Z"); err != nil {
		t.Fatalf("valid metadata write failed: %v", err)
	}
	meta, ok := readRevisionMeta(okDir)
	if !ok || meta.Revision != "rev-ok" || meta.Version != "1.2.3" || strings.Join(meta.Profiles, ",") != "backend" {
		t.Fatalf("valid metadata not readable after atomic write: %+v ok=%v", meta, ok)
	}
}

func TestNodeInstallRollbackFailureReturnsRollbackFailedAndRestartReconciles(t *testing.T) {
	ctx := context.Background()
	tarBytes, sumHex := buildFakeNodeTarGz(t, nodeJSVersion, defaultFakeToolVersions(nodeJSVersion), "")
	stateDir := t.TempDir()
	store := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, tarBytes, sumHex)
	if _, err := store.InstallWithProfiles(ctx, "nodejs", []string{toolchain.ProfileBackend}); err != nil {
		t.Fatalf("initial install: %v", err)
	}
	oldTarget, err := os.Readlink(store.stackDir("nodejs"))
	if err != nil {
		t.Fatal(err)
	}
	oldRev := filepath.Base(oldTarget)
	sentinel := filepath.Join(store.stackDir("nodejs"), ".old-revision-sentinel")
	if err := os.WriteFile(sentinel, []byte("healthy-old"), 0o644); err != nil {
		t.Fatal(err)
	}
	store.afterSymlinkSwitchHook = func() error {
		store.renameFunc = func(oldpath, newpath string) error {
			if newpath == store.stackDir("nodejs") && strings.HasPrefix(filepath.Base(oldpath), ".tmp-link-nodejs-") {
				return errors.New("injected restore link failure")
			}
			return os.Rename(oldpath, newpath)
		}
		return errors.New("injected crash after symlink switch")
	}
	_, err = store.InstallWithProfiles(ctx, "nodejs", []string{toolchain.ProfileFrontend})
	de := dependency.AsError(err)
	if de == nil || de.Code != dependency.CodeRollbackFailed {
		t.Fatalf("expected rollback_failed when active link restore fails, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(store.nodeRevisionsDir(), oldRev, ".old-revision-sentinel")); err != nil {
		t.Fatalf("previous healthy Node.js revision was not preserved: %v", err)
	}

	restarted := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, tarBytes, sumHex)
	if b, err := os.ReadFile(filepath.Join(restarted.stackDir("nodejs"), ".old-revision-sentinel")); err != nil || string(b) != "healthy-old" {
		t.Fatalf("restart reconciliation did not restore previous Node.js revision: %q err=%v", string(b), err)
	}
	m, err := restarted.load()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(m["nodejs"].Profiles, ",") != toolchain.ProfileBackend {
		t.Fatalf("restart reconciliation lost committed profile: %+v", m["nodejs"])
	}
	revs, err := os.ReadDir(restarted.nodeRevisionsDir())
	if err != nil || len(revs) != 1 || revs[0].Name() != oldRev {
		t.Fatalf("expected only previous healthy revision after reconciliation, got %v err=%v", revs, err)
	}
}

func r74WriteConnectorVersion(t *testing.T, bundle, version string) map[string]Bundled {
	t.Helper()
	writeTestConnectorScript(t, filepath.Join(bundle, "sqlite", "connector"), version)
	bundled, err := Scan(context.Background(), bundle)
	if err != nil {
		t.Fatal(err)
	}
	return bundled
}

func TestExternalConnectorRollbackFailurePreservesBackupAndRestartRestores(t *testing.T) {
	ctx := context.Background()
	bundle, stateDir := t.TempDir(), t.TempDir()
	bundledV1 := r74WriteConnectorVersion(t, bundle, "1.0.0")
	store, err := NewStore(stateDir, bundledV1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.InstallAction(ctx, "sqlite", dependency.ActionInstall); err != nil {
		t.Fatalf("initial connector install: %v", err)
	}

	bundledV2 := r74WriteConnectorVersion(t, bundle, "1.1.0")
	store2, err := NewStore(stateDir, bundledV2)
	if err != nil {
		t.Fatal(err)
	}
	store2.saveFunc = func(map[string]state) error { return errors.New("injected disk full during connector metadata save") }
	var preservedBackup string
	store2.renameFunc = func(oldpath, newpath string) error {
		if strings.HasPrefix(filepath.Base(oldpath), ".backup-") && filepath.Base(newpath) == "connector" {
			preservedBackup = oldpath
			return errors.New("injected connector backup restore failure")
		}
		return os.Rename(oldpath, newpath)
	}
	_, err = store2.InstallAction(ctx, "sqlite", dependency.ActionUpdate)
	de := dependency.AsError(err)
	if de == nil || de.Code != dependency.CodeRollbackFailed {
		t.Fatalf("expected connector rollback_failed, got %v", err)
	}
	if preservedBackup == "" {
		t.Fatal("expected rollback to attempt backup restoration")
	}
	if b, err := os.ReadFile(preservedBackup); err != nil || !strings.Contains(string(b), "1.0.0") {
		t.Fatalf("previous healthy connector backup was not preserved: %q err=%v", string(b), err)
	}

	restarted, err := NewStore(stateDir, bundledV2)
	if err != nil {
		t.Fatal(err)
	}
	active, err := os.ReadFile(restarted.binPath("sqlite"))
	if err != nil || !strings.Contains(string(active), "1.0.0") {
		t.Fatalf("restart reconciliation did not restore previous connector: %q err=%v", string(active), err)
	}
	items, err := restarted.List()
	if err != nil || len(items) != 1 || items[0].Installed != "1.0.0" || !items[0].Healthy {
		t.Fatalf("restored connector is not healthy at committed state: %+v err=%v", items, err)
	}
	dir := filepath.Join(stateDir, "bin", "sqlite")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".backup-") || strings.HasPrefix(e.Name(), ".failed-") || strings.HasPrefix(e.Name(), ".staging-") {
			t.Fatalf("leftover connector transient entry after reconciliation: %s", e.Name())
		}
	}
}

func TestConnectorReconcilePreservesBackupWhenStateUnreadableOrRestoreFails(t *testing.T) {
	t.Run("unreadable_state_preserves_backup_and_active", func(t *testing.T) {
		stateDir := t.TempDir()
		engineDir := filepath.Join(stateDir, "bin", "sqlite")
		if err := os.MkdirAll(engineDir, 0o755); err != nil {
			t.Fatal(err)
		}
		backup := filepath.Join(engineDir, ".backup-review")
		if err := os.WriteFile(backup, []byte("old-backup"), 0o755); err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(engineDir, "connector")
		if err := os.WriteFile(dest, []byte("new-active"), 0o755); err != nil {
			t.Fatal(err)
		}
		// A directory at connectors.json makes loadRaw fail with a read error (not corrupt JSON).
		if err := os.MkdirAll(filepath.Join(stateDir, "connectors.json"), 0o755); err != nil {
			t.Fatal(err)
		}
		s := &Store{dir: stateDir}
		s.reconcileFiles()
		if b, err := os.ReadFile(backup); err != nil || string(b) != "old-backup" {
			t.Fatalf("backup was removed while state was unreadable: %q err=%v", string(b), err)
		}
		if b, err := os.ReadFile(dest); err != nil || string(b) != "new-active" {
			t.Fatalf("active connector changed while state was unreadable: %q err=%v", string(b), err)
		}
	})

	t.Run("failed_restore_preserves_backup_and_active", func(t *testing.T) {
		stateDir := t.TempDir()
		engineDir := filepath.Join(stateDir, "bin", "sqlite")
		if err := os.MkdirAll(engineDir, 0o755); err != nil {
			t.Fatal(err)
		}
		backup := filepath.Join(engineDir, ".backup-review")
		if err := os.WriteFile(backup, []byte("old-backup"), 0o755); err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(engineDir, "connector")
		if err := os.WriteFile(dest, []byte("new-active"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(stateDir, "connectors.json"), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		s := &Store{dir: stateDir}
		s.renameFunc = func(oldpath, newpath string) error {
			if strings.HasPrefix(filepath.Base(oldpath), ".backup-") && filepath.Base(newpath) == "connector" {
				return errors.New("injected restore failure")
			}
			return os.Rename(oldpath, newpath)
		}
		s.reconcileFiles()
		if b, err := os.ReadFile(backup); err != nil || string(b) != "old-backup" {
			t.Fatalf("backup was removed after failed restore: %q err=%v", string(b), err)
		}
		if b, err := os.ReadFile(dest); err != nil || string(b) != "new-active" {
			t.Fatalf("active connector was not preserved after failed restore: %q err=%v", string(b), err)
		}
		entries, _ := os.ReadDir(engineDir)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".failed-") {
				t.Fatalf("failed restore left temporary failed directory: %s", e.Name())
			}
		}
	})
}

func TestConnectorReconcileBackupOnlyAndCommittedCleanup(t *testing.T) {
	t.Run("backup_only_is_restored", func(t *testing.T) {
		stateDir := t.TempDir()
		engineDir := filepath.Join(stateDir, "bin", "sqlite")
		if err := os.MkdirAll(engineDir, 0o755); err != nil {
			t.Fatal(err)
		}
		backup := filepath.Join(engineDir, ".backup-only")
		backupScript := "#!/bin/sh\necho 1.0.0\n"
		if err := os.WriteFile(backup, []byte(backupScript), 0o755); err != nil {
			t.Fatal(err)
		}
		sum := r74SHA256String(backupScript)
		st := map[string]state{"sqlite": {Installed: "1.0.0", SHA256: sum}}
		raw, _ := json.MarshalIndent(st, "", "  ")
		if err := os.WriteFile(filepath.Join(stateDir, "connectors.json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
		s := &Store{dir: stateDir}
		s.reconcileFiles()
		dest := filepath.Join(engineDir, "connector")
		if b, err := os.ReadFile(dest); err != nil || string(b) != backupScript {
			t.Fatalf("backup-only connector was not restored: %q err=%v", string(b), err)
		}
		if _, err := os.Stat(backup); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("backup path still exists after restore: %v", err)
		}
	})

	t.Run("committed_backup_is_removed", func(t *testing.T) {
		stateDir := t.TempDir()
		engineDir := filepath.Join(stateDir, "bin", "sqlite")
		if err := os.MkdirAll(engineDir, 0o755); err != nil {
			t.Fatal(err)
		}
		activeScript := "#!/bin/sh\necho 1.1.0\n"
		if err := os.WriteFile(filepath.Join(engineDir, "connector"), []byte(activeScript), 0o755); err != nil {
			t.Fatal(err)
		}
		backup := filepath.Join(engineDir, ".backup-old")
		if err := os.WriteFile(backup, []byte("old"), 0o755); err != nil {
			t.Fatal(err)
		}
		st := map[string]state{"sqlite": {Installed: "1.1.0", SHA256: r74SHA256String(activeScript)}}
		raw, _ := json.MarshalIndent(st, "", "  ")
		if err := os.WriteFile(filepath.Join(stateDir, "connectors.json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
		s := &Store{dir: stateDir}
		s.reconcileFiles()
		if b, err := os.ReadFile(filepath.Join(engineDir, "connector")); err != nil || string(b) != activeScript {
			t.Fatalf("committed active connector changed during reconcile: %q err=%v", string(b), err)
		}
		if _, err := os.Stat(backup); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("committed backup was not cleaned up: %v", err)
		}
	})
}

func r74SHA256String(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func TestNodeMetadataWriteFailurePreservesActiveRevisionAndCleansStaging(t *testing.T) {
	ctx := context.Background()
	tarBytes, sumHex := buildFakeNodeTarGz(t, nodeJSVersion, defaultFakeToolVersions(nodeJSVersion), "")
	stateDir := t.TempDir()
	store := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, tarBytes, sumHex)
	if _, err := store.InstallWithProfiles(ctx, "nodejs", []string{toolchain.ProfileBackend}); err != nil {
		t.Fatalf("initial install: %v", err)
	}
	oldTarget, err := os.Readlink(store.stackDir("nodejs"))
	if err != nil {
		t.Fatal(err)
	}
	store.writeRevisionMetaFunc = func(string, string, []string, string, bool, string, string) error {
		return errors.New("injected revision metadata write failure")
	}
	if _, err := store.InstallWithProfiles(ctx, "nodejs", []string{toolchain.ProfileFrontend}); err == nil || !strings.Contains(err.Error(), "write revision metadata") {
		t.Fatalf("expected revision metadata write failure, got %v", err)
	}
	if current, err := os.Readlink(store.stackDir("nodejs")); err != nil || current != oldTarget {
		t.Fatalf("active Node.js revision changed after metadata failure: current=%q want=%q err=%v", current, oldTarget, err)
	}
	r74AssertNoToolchainTransientDirs(t, filepath.Join(stateDir, "toolchains"))
}
