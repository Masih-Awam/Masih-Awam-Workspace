package sandboxd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
)

func writeFakeGoplsStateFixture(t *testing.T, store *ToolchainStore, sdkRev string) map[string]toolchainState {
	t.Helper()
	createFakeGoSDKLayout(t, store.stackDir("go-sdk"), false)
	sdkComp, err := computeComponentDigests("go-sdk", store.stackDir("go-sdk"), "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	createFakeGoplsLayout(t, store.stackDir("go-lsp"))
	lspComp, err := computeComponentDigests("go-lsp", store.stackDir("go-lsp"), "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	lspState := toolchainState{Installed: "v0.25.0", Components: lspComp, Revision: "rev-lsp", Verified: true, ProbeVersion: "v0.25.0", PlatformOS: "linux", PlatformArch: "amd64", HealthCheckedAt: "2026-12-28T00:00:00Z"}
	managedLSPBinding("go-sdk", "1.27.5", sdkRev).applyTo(&lspState)
	return map[string]toolchainState{
		"go-sdk": {Installed: "1.27.5", Components: sdkComp, Revision: "rev-sdk", Verified: true, ProbeVersion: "1.27.5", PlatformOS: "linux", PlatformArch: "amd64", HealthCheckedAt: "2026-12-28T00:00:00Z"},
		"go-lsp": lspState,
	}
}

func writeScriptForTest(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestToolchainListIsMetadataOnlyAndDoesNotExecuteHostBinaries(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake POSIX shell toolchain scripts")
	}
	store := mustTestToolchains(t, t.TempDir())
	store.currentPlatformFunc = func() (string, string) { return "linux", "amd64" }
	t.Setenv("MAWAM_GO_BIN", "")
	t.Setenv("MAWAM_GO_HOST_OVERRIDE", "")
	t.Setenv("MAWAM_RUST_HOST_OVERRIDE", "")
	createFakeGoSDKLayout(t, store.stackDir("go-sdk"), false)
	createFakeGoplsLayout(t, store.stackDir("go-lsp"))
	goTool := "pkg/tool/linux_amd64/"
	fakeSDK := map[string]string{}
	for _, rel := range []string{"bin/go", "bin/gofmt", goTool + "compile", goTool + "link", goTool + "asm"} {
		fakeSDK[rel] = strings.Repeat("a", 64)
	}
	writeToolchainStateFile(t, store, map[string]toolchainState{
		"go-sdk": {Installed: "1.27.5", Components: fakeSDK, Revision: "rev-sdk", Verified: true, ProbeVersion: "1.27.5", PlatformOS: "linux", PlatformArch: "amd64", HealthCheckedAt: "2026-12-28T00:00:00Z"},
		"go-lsp": {Installed: "v0.25.0", Components: map[string]string{"bin/gopls": strings.Repeat("b", 64)}, Revision: "rev-lsp", Verified: true, ProbeVersion: "v0.25.0", PlatformOS: "linux", PlatformArch: "amd64", SDKStack: "go-sdk", SDKVersion: "1.27.5", SDKRevision: "rev-sdk", SDKIdentity: "managed:go-sdk:1.27.5:rev-sdk", HealthCheckedAt: "2026-12-28T00:00:00Z"},
	})
	for i := 0; i < 25; i++ {
		items, err := store.List()
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range items {
			if (it.Stack == "go-sdk" || it.Stack == "go-lsp") && (it.State != "ready" || !it.Healthy || it.HealthEvidence != "last_verified_metadata") {
				t.Fatalf("metadata-only list must not hash components or execute probes: %+v", it)
			}
		}
	}
	// The persisted hashes are deliberately wrong, proving List performed only presence checks.
	if err := verifyStackComponentsForPlatform("go-sdk", store.stackDir("go-sdk"), fakeSDK, "linux", "amd64"); err == nil {
		t.Fatal("full verification should reject mismatched component digests")
	}
	if store.IsInstalled("go-sdk") {
		t.Fatal("runtime readiness must still perform full integrity verification")
	}

	// Host override listing must not execute the host binary.
	goroot := t.TempDir()
	if err := os.Chmod(goroot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(goroot, "src", "runtime"), 0o755); err != nil {
		t.Fatal(err)
	}
	hostGo := filepath.Join(goroot, "bin", "go")
	marker := filepath.Join(t.TempDir(), "host-go-executed")
	writeScriptForTest(t, hostGo, "#!/bin/sh\ntouch "+marker+"\necho 'go version go1.27.5 linux/amd64'\n")
	sum, err := fileSHA256(hostGo)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MAWAM_GO_BIN", hostGo)
	t.Setenv("MAWAM_GO_HOST_OVERRIDE", "true")
	if _, _, locErr := validateTrustedGoLocationMetadata(hostGo); locErr != nil {
		t.Fatalf("fixture host Go must pass metadata location validation: %v", locErr)
	}
	writeToolchainStateFile(t, store, map[string]toolchainState{
		"go-lsp": {Installed: "v0.25.0", Components: map[string]string{"bin/gopls": strings.Repeat("b", 64)}, Revision: "rev-lsp", Verified: true, ProbeVersion: "v0.25.0", PlatformOS: "linux", PlatformArch: "amd64", SDKStack: "host-go", SDKVersion: "go version go1.27.5 linux/amd64", SDKRevision: sum, SDKIdentity: "host-go:" + sum + ":" + goroot + ":go version go1.27.5 linux/amd64", SDKHostPath: hostGo, SDKHostRoot: goroot, HealthCheckedAt: "2026-12-28T00:00:00Z"},
	})
	for i := 0; i < 5; i++ {
		items, err := store.List()
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, it := range items {
			if it.Stack == "go-lsp" {
				found = true
				if it.State != "ready" || !it.Healthy || it.HealthEvidence != "last_verified_metadata" || it.SDKCompatible == nil || !*it.SDKCompatible {
					t.Fatalf("host-bound metadata list unexpected: %+v", it)
				}
			}
		}
		if !found {
			t.Fatal("go-lsp item missing")
		}
	}
	if _, statErr := os.Stat(marker); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("List executed host Go binary despite metadata-only contract: %v", statErr)
	}
}

func TestRuntimeReadinessAndOrdinaryInstallRequireMatchingLSPPair(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake POSIX shell toolchain scripts")
	}
	ctx := context.Background()
	store := mustTestToolchains(t, t.TempDir())
	store.currentPlatformFunc = func() (string, string) { return "linux", "amd64" }
	t.Setenv("MAWAM_GO_BIN", "")
	t.Setenv("MAWAM_GO_HOST_OVERRIDE", "")
	t.Setenv("MAWAM_RUST_HOST_OVERRIDE", "")
	states := writeFakeGoplsStateFixture(t, store, "rev-old")
	writeToolchainStateFile(t, store, states)
	// Low-level disk-only health stays true for rollback/recovery.
	if !store.onDiskHealthy("go-lsp", states["go-lsp"]) {
		t.Fatal("disk-only health must remain available independently of pairing")
	}
	if store.IsInstalled("go-lsp") {
		t.Fatal("IsInstalled must reject stale LSP pairing")
	}
	if _, err := store.RuntimeDir("go-lsp"); !errors.Is(err, ErrToolchainNotInstalled) {
		t.Fatalf("RuntimeDir must reject stale LSP pairing, got %v", err)
	}
	// Ordinary Install must not no-op a stale pair; it stages and records the current binding.
	stageCalls := 0
	store.stageLSPFunc = func(_ context.Context, stack, targetVer string) (string, string, error) {
		stageCalls++
		if stack != "go-lsp" {
			t.Fatalf("unexpected stack %s", stack)
		}
		staging := filepath.Join(store.dir, "toolchains", ".staging-test-lsp-"+randHex(4))
		if err := os.MkdirAll(filepath.Join(staging, "bin"), 0o755); err != nil {
			return "", "", err
		}
		if err := os.WriteFile(filepath.Join(staging, "bin", "gopls"), []byte("#!/bin/sh\necho gopls-reinstalled\n"), 0o755); err != nil {
			return "", "", err
		}
		rev := "rev-lsp-reinstalled"
		if err := store.writeRevisionMeta(staging, targetVer, nil, rev, true, targetVer, nowRFC3339()); err != nil {
			return "", "", err
		}
		return staging, rev, nil
	}
	item, err := store.InstallAction(ctx, "go-lsp", nil, dependency.ActionInstall)
	if err != nil {
		t.Fatalf("ordinary install of stale pair failed: %v", err)
	}
	if stageCalls != 1 || item.State != "ready" || !item.Healthy || item.SDKRevision != "rev-sdk" || item.SDKCompatible == nil || !*item.SDKCompatible {
		t.Fatalf("ordinary install must rebind stale pair, got item=%+v stages=%d", item, stageCalls)
	}
	if !store.IsInstalled("go-lsp") {
		t.Fatal("reinstalled compatible pair must be installed")
	}
	if dir, err := store.RuntimeDir("go-lsp"); err != nil || dir != store.stackDir("go-lsp") {
		t.Fatalf("RuntimeDir after compatible rebind: dir=%q err=%v", dir, err)
	}
	// Compatible ordinary Install is now an idempotent no-op.
	item2, err := store.InstallAction(ctx, "go-lsp", nil, dependency.ActionInstall)
	if err != nil || stageCalls != 1 || item2.State != "ready" || !item2.Healthy {
		t.Fatalf("compatible ordinary install should no-op, item=%+v stages=%d err=%v", item2, stageCalls, err)
	}
	// SDK removal invalidates runtime readiness and inventory pairing without deleting LSP files.
	m, err := store.load()
	if err != nil {
		t.Fatal(err)
	}
	if !store.onDiskHealthy("go-lsp", m["go-lsp"]) {
		t.Fatal("LSP disk files should remain intact after SDK removal")
	}
	delete(m, "go-sdk")
	writeToolchainStateFile(t, store, m)
	if store.IsInstalled("go-lsp") {
		t.Fatal("IsInstalled must be false after prerequisite SDK removal")
	}
	if _, err := store.RuntimeDir("go-lsp"); !errors.Is(err, ErrToolchainNotInstalled) {
		t.Fatalf("RuntimeDir must fail after SDK removal, got %v", err)
	}
	items, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Stack == "go-lsp" && (it.State == "ready" || it.Healthy) {
			t.Fatalf("list must not report removed-SDK LSP ready: %+v", it)
		}
	}
}
