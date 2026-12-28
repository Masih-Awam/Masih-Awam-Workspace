package sandboxd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

type r74ReconcileSyncCase struct {
	name    string
	prepare func(t *testing.T, stateDir string) (backupRetained func() bool, reconcile func())
}

func r74SeedVideoDirForSync(t *testing.T, stateDir, dir, marker, version, revision string) {
	t.Helper()
	nodeBin := filepath.Join(stateDir, "toolchains", "nodejs", "runtime", "bin", "node")
	if err := os.MkdirAll(filepath.Dir(nodeBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nodeBin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	goos, goarch := runtime.GOOS, runtime.GOARCH
	paths, err := videoExecutablePaths(dir, goos, goarch)
	if err != nil {
		t.Skipf("video fixture unsupported on %s/%s: %v", goos, goarch, err)
	}
	for _, rel := range []string{
		"node_modules/.bin/remotion",
		"node_modules/playwright-core/package.json",
		"node_modules/@remotion/renderer/package.json",
	} {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	remotionPkg := filepath.Join(dir, "node_modules", "remotion", "package.json")
	if err := os.MkdirAll(filepath.Dir(remotionPkg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(remotionPkg, []byte(`{"version":"`+version+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, binPath := range []string{paths.Browser, paths.FFmpeg, paths.FFprobe} {
		if err := os.MkdirAll(filepath.Dir(binPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(binPath, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "marker.txt"), []byte(marker), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeRevisionMetaAtomic(dir, version, nil, revision, true, version, "2026-12-28T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
}

func r74PrepareLSPReconcileSync(t *testing.T, stateDir string) (func() bool, func()) {
	t.Helper()
	root := filepath.Join(stateDir, "toolchains")
	target := filepath.Join(root, "go-lsp")
	r74SeedStackDir(t, target, "active-committed", "v0.25.0", "rev-new")
	backup := filepath.Join(root, ".backup-go-lsp-old")
	r74SeedStackDir(t, backup, "healthy-old", "v0.24.0", "rev-old")
	r74WriteToolchainState(t, stateDir, map[string]toolchainState{
		"go-lsp": {Installed: "v0.25.0", Verified: true, ProbeVersion: "v0.25.0", Revision: "rev-new"},
	})
	return func() bool {
			_, err := os.Stat(filepath.Join(backup, "marker.txt"))
			return err == nil
		}, func() {
			if _, err := NewToolchainStore(stateDir); err != nil {
				t.Fatal(err)
			}
		}
}

func r74PrepareVideoReconcileSync(t *testing.T, stateDir string) (func() bool, func()) {
	t.Helper()
	root := filepath.Join(stateDir, "toolchains")
	target := filepath.Join(root, "video")
	r74SeedVideoDirForSync(t, stateDir, target, "video-active", pinnedVideoVersion, "rev-new")
	backup := filepath.Join(root, ".backup-video-old")
	r74SeedVideoDirForSync(t, stateDir, backup, "video-old", pinnedVideoVersion, "rev-old")
	r74WriteToolchainState(t, stateDir, map[string]toolchainState{
		"video": {Installed: pinnedVideoVersion, Verified: true, ProbeVersion: pinnedVideoVersion, Revision: "rev-new"},
	})
	return func() bool {
			_, err := os.Stat(filepath.Join(backup, "marker.txt"))
			return err == nil
		}, func() {
			if _, err := NewToolchainStore(stateDir); err != nil {
				t.Fatal(err)
			}
		}
}

func r74PrepareNodeReconcileSync(t *testing.T, stateDir string) (func() bool, func()) {
	t.Helper()
	ctx := context.Background()
	tarBytes, sumHex := buildFakeNodeTarGz(t, nodeJSVersion, defaultFakeToolVersions(nodeJSVersion), "")
	store := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, tarBytes, sumHex)
	if _, err := store.InstallWithProfiles(ctx, "nodejs", []string{toolchain.ProfileBackend}); err != nil {
		t.Fatalf("initial Node.js install: %v", err)
	}
	oldTarget, err := os.Readlink(store.stackDir("nodejs"))
	if err != nil {
		t.Fatal(err)
	}
	oldRev := filepath.Base(oldTarget)
	origSync := syncDirFunc
	syncDirFunc = func(path string) error {
		if filepath.Clean(path) == filepath.Clean(stateDir) {
			return errors.New("setup injected state-directory sync failure")
		}
		return origSync(path)
	}
	_, installErr := store.InstallWithProfiles(ctx, "nodejs", []string{toolchain.ProfileFrontend})
	syncDirFunc = origSync
	if !errors.Is(installErr, errStateCommitUncertain) {
		t.Fatalf("expected Node.js setup commit uncertainty, got %v", installErr)
	}
	return func() bool {
			_, err := os.Stat(filepath.Join(stateDir, "toolchains", "nodejs-revisions", oldRev, "runtime", "bin", "node"))
			return err == nil
		}, func() {
			reloaded := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, tarBytes, sumHex)
			if current, err := os.Readlink(reloaded.stackDir("nodejs")); err != nil || current == oldTarget {
				t.Fatalf("active Node.js revision changed during durability reconciliation: current=%q old=%q err=%v", current, oldTarget, err)
			}
		}
}

func r74PrepareConnectorReconcileSync(t *testing.T, stateDir string) (func() bool, func()) {
	t.Helper()
	ctx := context.Background()
	bundle := t.TempDir()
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
	origSync := syncDirFunc
	syncDirFunc = func(path string) error {
		if filepath.Clean(path) == filepath.Clean(stateDir) {
			return errors.New("setup injected state-directory sync failure")
		}
		return origSync(path)
	}
	_, installErr := store2.InstallAction(ctx, "sqlite", dependency.ActionUpdate)
	syncDirFunc = origSync
	if !errors.Is(installErr, errStateCommitUncertain) {
		t.Fatalf("expected connector setup commit uncertainty, got %v", installErr)
	}
	engineDir := filepath.Join(stateDir, "bin", "sqlite")
	return func() bool {
			entries, err := os.ReadDir(engineDir)
			if err != nil {
				return false
			}
			for _, e := range entries {
				if filepath.Base(e.Name())[:min(8, len(e.Name()))] == ".backup-" {
					return true
				}
			}
			return false
		}, func() {
			if _, err := NewStore(stateDir, bundledV2); err != nil {
				t.Fatal(err)
			}
		}
}

func TestStartupReconciliationRetainsBackupsUntilDurabilitySyncSucceeds(t *testing.T) {
	cases := []r74ReconcileSyncCase{
		{name: "lsp", prepare: r74PrepareLSPReconcileSync},
		{name: "video", prepare: r74PrepareVideoReconcileSync},
		{name: "nodejs", prepare: r74PrepareNodeReconcileSync},
		{name: "external_connector", prepare: r74PrepareConnectorReconcileSync},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stateDir := t.TempDir()
			backupRetained, reconcile := tc.prepare(t, stateDir)
			if !backupRetained() {
				t.Fatal("setup did not leave a retained backup/revision")
			}
			origSync := syncDirFunc
			t.Cleanup(func() { syncDirFunc = origSync })
			syncDirFunc = func(string) error {
				return errors.New("injected persistent directory sync I/O failure")
			}

			reconcile()
			if !backupRetained() {
				t.Fatal("backup/revision retired despite continuing directory sync failure (first restart)")
			}
			reconcile()
			if !backupRetained() {
				t.Fatal("backup/revision retired despite continuing directory sync failure (second restart)")
			}

			// Once storage durability succeeds again, existing reconciliation cleanup retires it.
			syncDirFunc = origSync
			reconcile()
			if backupRetained() {
				t.Fatal("backup/revision was not retired after directory sync recovered")
			}
		})
	}
}
