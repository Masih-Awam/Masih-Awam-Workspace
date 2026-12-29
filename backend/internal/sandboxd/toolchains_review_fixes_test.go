package sandboxd

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

type fakeToolVersions struct {
	node   string
	tsc    string
	biome  string
	vitest string
}

func defaultFakeToolVersions(nodeVer string) fakeToolVersions {
	return fakeToolVersions{
		node:   "v" + nodeVer,
		tsc:    "Version " + toolchain.PinnedVersions["typescript"],
		biome:  "Version: " + toolchain.PinnedVersions["@biomejs/biome"],
		vitest: "vitest/" + toolchain.PinnedVersions["vitest"] + " linux-x64 node-v" + nodeVer,
	}
}

func buildFakeNodeTarGz(t *testing.T, nodeVer string, vers fakeToolVersions, npmExtra string) ([]byte, string) {
	t.Helper()
	fakeNpm := fmt.Sprintf(`#!/bin/sh
set -eu
printf '%%s\n' "$*" >> .npm-invocations.log
%s
case "$1" in
  ci)
    test -f package-lock.json
    ;;
  rebuild)
    exit 0
    ;;
  *)
    echo "unexpected npm subcommand: $1" >&2
    exit 1
    ;;
esac
mkdir -p node_modules/.bin
printf '#!/bin/sh\necho %s\n' > node_modules/.bin/tsc
printf '#!/bin/sh\necho %s\n' > node_modules/.bin/biome
printf '#!/bin/sh\necho %s\n' > node_modules/.bin/vitest
chmod +x node_modules/.bin/tsc node_modules/.bin/biome node_modules/.bin/vitest
`, npmExtra, vers.tsc, vers.biome, vers.vitest)

	var gzBuf bytes.Buffer
	gzw := gzip.NewWriter(&gzBuf)
	tw := tar.NewWriter(gzw)
	prefix := fmt.Sprintf("node-v%s-darwin-arm64", nodeVer)
	addFile := func(rel, content string, mode int64) {
		if err := tw.WriteHeader(&tar.Header{
			Name:     prefix + "/" + rel,
			Typeflag: tar.TypeReg,
			Mode:     mode,
			Size:     int64(len(content)),
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	addFile("bin/node", fmt.Sprintf("#!/bin/sh\necho %s\n", vers.node), 0o755)
	addFile("bin/npm", fakeNpm, 0o755)
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatal(err)
	}
	raw := gzBuf.Bytes()
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:])
}

func newTestNodeToolchainStore(t *testing.T, stateDir, nodeVer string, tarBytes []byte, sumHex string) *ToolchainStore {
	t.Helper()
	store, err := NewToolchainStore(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	tarName := fmt.Sprintf("node-v%s-darwin-arm64.tar.gz", nodeVer)
	store.currentPlatformFunc = func() (string, string) { return "darwin", "arm64" }
	store.freeDiskSpaceFunc = func(string) (uint64, error) { return 2 << 30, nil }
	store.lookupFunc = func(_ context.Context, _ string) (string, error) { return nodeVer, nil }
	// The fake tar fixture uses a test-only digest for the reviewed darwin/arm64 pin.
	originalPin := nodeArchivePins["darwin/arm64/tar.gz"]
	nodeArchivePins["darwin/arm64/tar.gz"] = pinnedAsset{Platform: "darwin/arm64", Name: tarName, URL: "https://nodejs.org/dist/v" + nodeVer + "/" + tarName, SHA256: sumHex}
	t.Cleanup(func() { nodeArchivePins["darwin/arm64/tar.gz"] = originalPin })
	store.httpClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if strings.HasSuffix(req.URL.Path, "/SHASUMS256.txt") {
				body := fmt.Sprintf("%s  %s\n", sumHex, tarName)
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
			}
			if strings.HasSuffix(req.URL.Path, tarName) {
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(tarBytes)), Header: make(http.Header)}, nil
			}
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader("not found")), Header: make(http.Header)}, nil
		}),
	}
	return store
}

func TestMA18_EndToEndProfileWiringAndPreservation(t *testing.T) {
	stateDir := t.TempDir()
	tarBytes, sumHex := buildFakeNodeTarGz(t, nodeJSVersion, defaultFakeToolVersions(nodeJSVersion), "")
	ts := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, tarBytes, sumHex)

	d := New(Config{Token: "tok-ma18"}, nil, nil)
	d.SetToolchains(ts)
	srv := httptest.NewServer(d.Handler())
	defer srv.Close()

	client := sandbox.New(srv.URL, "", "tok-ma18")
	local := NewLocalSandbox(d)
	ctx := context.Background()

	// 1. Install backend profile via HTTP client -> Daemon -> ToolchainStore.
	item, err := client.InstallToolchain(ctx, "nodejs", toolchain.ProfileBackend)
	if err != nil {
		t.Fatalf("InstallToolchain(backend): %v", err)
	}
	if strings.Join(item.Profiles, ",") != "backend" {
		t.Fatalf("expected profiles [backend], got %v", item.Profiles)
	}
	pkg1, _ := os.ReadFile(filepath.Join(ts.stackDir("nodejs"), "package.json"))
	if !strings.Contains(string(pkg1), `"express"`) {
		t.Fatalf("expected express in backend package.json:\n%s", pkg1)
	}

	// 2. Switch to frontend via LocalSandbox -> must preserve backend profile!
	item, err = local.InstallToolchain(ctx, "nodejs", toolchain.ProfileFrontend)
	if err != nil {
		t.Fatalf("InstallToolchain(frontend): %v", err)
	}
	if strings.Join(item.Profiles, ",") != "backend,frontend" {
		t.Fatalf("expected preserved profiles [backend,frontend], got %v", item.Profiles)
	}
	pkg2, _ := os.ReadFile(filepath.Join(ts.stackDir("nodejs"), "package.json"))
	if !strings.Contains(string(pkg2), `"express"`) || !strings.Contains(string(pkg2), `"react"`) {
		t.Fatalf("expected both express and react preserved:\n%s", pkg2)
	}

	// 3. Switch to fullstack (frontend + fullstack) via HTTP client -> preserves all 3!
	item, err = client.InstallToolchain(ctx, "nodejs", toolchain.ProfileFrontend, toolchain.ProfileFullstack)
	if err != nil {
		t.Fatalf("InstallToolchain(frontend, fullstack): %v", err)
	}
	if strings.Join(item.Profiles, ",") != "backend,frontend,fullstack" {
		t.Fatalf("expected preserved profiles [backend,frontend,fullstack], got %v", item.Profiles)
	}
	pkg3, _ := os.ReadFile(filepath.Join(ts.stackDir("nodejs"), "package.json"))
	for _, wantPkg := range []string{`"express"`, `"react"`, `"next"`, `"zod"`} {
		if !strings.Contains(string(pkg3), wantPkg) {
			t.Fatalf("expected %s in merged fullstack package.json:\n%s", wantPkg, pkg3)
		}
	}

	// 4. Unknown profile via HTTP client returns ErrBadRequest.
	if _, err := client.InstallToolchain(ctx, "nodejs", "nonexistent"); !errors.Is(err, sandbox.ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest for unknown profile, got %v", err)
	}

	// 5. EnsureFullstackPackages returns nil when all frontend + fullstack node_modules dirs exist.
	for _, g := range [][]string{toolchain.NodeFrontendPackages, toolchain.NodeFullstackPackages} {
		for _, pkg := range g {
			if err := os.MkdirAll(filepath.Join(ts.stackDir("nodejs"), "node_modules", filepath.FromSlash(pkg)), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := ts.EnsureFullstackPackages(ctx); err != nil {
		t.Fatalf("EnsureFullstackPackages should succeed when dirs exist: %v", err)
	}
}

func TestMA12_CleanInstallsIdenticalLockfileAndMismatchRejection(t *testing.T) {
	tarBytes, sumHex := buildFakeNodeTarGz(t, nodeJSVersion, defaultFakeToolVersions(nodeJSVersion), "")
	ctx := context.Background()

	// Two independent clean installs in empty state dirs must produce identical lockfiles via frozen npm ci.
	dirA := t.TempDir()
	dirB := t.TempDir()
	storeA := newTestNodeToolchainStore(t, dirA, nodeJSVersion, tarBytes, sumHex)
	storeB := newTestNodeToolchainStore(t, dirB, nodeJSVersion, tarBytes, sumHex)

	if _, err := storeA.InstallWithProfiles(ctx, "nodejs", []string{toolchain.ProfileBackend}); err != nil {
		t.Fatalf("storeA install: %v", err)
	}
	if _, err := storeB.InstallWithProfiles(ctx, "nodejs", []string{toolchain.ProfileBackend}); err != nil {
		t.Fatalf("storeB install: %v", err)
	}

	lockA, err := os.ReadFile(filepath.Join(storeA.stackDir("nodejs"), "package-lock.json"))
	if err != nil {
		t.Fatalf("read lockA: %v", err)
	}
	lockB, err := os.ReadFile(filepath.Join(storeB.stackDir("nodejs"), "package-lock.json"))
	if err != nil {
		t.Fatalf("read lockB: %v", err)
	}
	if !bytes.Equal(lockA, lockB) {
		t.Fatal("two clean installs produced different package-lock.json files")
	}

	var parsed struct {
		LockfileVersion int `json:"lockfileVersion"`
		Packages        map[string]struct {
			Version   string `json:"version"`
			Integrity string `json:"integrity"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(lockA, &parsed); err != nil {
		t.Fatalf("unmarshal lockA: %v", err)
	}
	if parsed.LockfileVersion != 3 || parsed.Packages["node_modules/express"].Version != toolchain.PinnedVersions["express"] ||
		parsed.Packages["node_modules/express"].Integrity == "" {
		t.Fatalf("unexpected lockfile resolution for express: %+v", parsed.Packages["node_modules/express"])
	}

	// Missing lockfile must fail closed with ErrToolchainLockfileMismatch and stop activation.
	dirMissing := t.TempDir()
	storeMissing := newTestNodeToolchainStore(t, dirMissing, nodeJSVersion, tarBytes, sumHex)
	storeMissing.lockfileLookupFunc = func([]string) ([]byte, error) {
		return nil, toolchain.ErrLockfileNotFound
	}
	if _, err := storeMissing.Install(ctx, "nodejs"); !errors.Is(err, ErrToolchainLockfileMismatch) {
		t.Fatalf("expected ErrToolchainLockfileMismatch on missing lockfile, got %v", err)
	}
	if storeMissing.IsInstalled("nodejs") {
		t.Fatal("nodejs must not be activated when lockfile is missing")
	}

	// Mismatched lockfile must fail closed with ErrToolchainLockfileMismatch and stop activation.
	dirMismatch := t.TempDir()
	storeMismatch := newTestNodeToolchainStore(t, dirMismatch, nodeJSVersion, tarBytes, sumHex)
	storeMismatch.lockfileLookupFunc = func([]string) ([]byte, error) {
		return []byte(`{"name":"masih-awam-toolchain-nodejs","lockfileVersion":3,"packages":{"":{"dependencies":{"typescript":"0.0.1"}}}}`), nil
	}
	if _, err := storeMismatch.Install(ctx, "nodejs"); !errors.Is(err, ErrToolchainLockfileMismatch) {
		t.Fatalf("expected ErrToolchainLockfileMismatch on mismatched lockfile, got %v", err)
	}
	if storeMismatch.IsInstalled("nodejs") {
		t.Fatal("nodejs must not be activated when lockfile mismatches package.json")
	}
}

func TestMA13_RequiredIsolationPolicyPropagation(t *testing.T) {
	ctx := context.Background()
	markerFile := filepath.Join(t.TempDir(), "npm-should-not-run.marker")
	tarBytes, sumHex := buildFakeNodeTarGz(t, nodeJSVersion, defaultFakeToolVersions(nodeJSVersion),
		fmt.Sprintf("echo ran > %q", markerFile))

	// 1. Strict isolation required + unavailable driver (basic) -> must fail before starting npm, no activation.
	t.Run("strict_unavailable_blocks_npm_ci", func(t *testing.T) {
		t.Setenv("WORKLOAD_REQUIRE_OS_SANDBOX", "true")
		t.Setenv("SANDBOX_DRIVER", "basic")
		stateDir := t.TempDir()
		store := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, tarBytes, sumHex)
		if _, err := store.Install(ctx, "nodejs"); !errors.Is(err, ErrToolchainIsolationRequired) {
			t.Fatalf("expected ErrToolchainIsolationRequired, got %v", err)
		}
		if _, err := os.Stat(markerFile); err == nil {
			t.Fatal("npm process must NOT have started when strict isolation policy failed")
		}
		if store.IsInstalled("nodejs") {
			t.Fatal("toolchain must not activate when isolation policy fails")
		}
	})

	// 2. Strict isolation required + unavailable driver also blocks approved npm rebuild.
	t.Run("strict_unavailable_blocks_npm_rebuild", func(t *testing.T) {
		t.Setenv("WORKLOAD_REQUIRE_OS_SANDBOX", "true")
		t.Setenv("SANDBOX_DRIVER", "basic")
		workDir := t.TempDir()
		cacheDir := t.TempDir()
		runtimeDir := t.TempDir()
		cmd := exec.CommandContext(ctx, "/bin/sh", "-c", "exit 0")
		if _, err := applyNpmInstallIsolation(workDir, cacheDir, runtimeDir, cmd); !errors.Is(err, ErrToolchainIsolationRequired) {
			t.Fatalf("expected ErrToolchainIsolationRequired for rebuild command, got %v", err)
		}
	})

	// 3. Successful isolated install on the host's available OS driver.
	t.Run("successful_isolated_install", func(t *testing.T) {
		t.Setenv("WORKLOAD_REQUIRE_OS_SANDBOX", "false")
		t.Setenv("SANDBOX_DRIVER", "auto")
		stateDir := t.TempDir()
		cleanTar, cleanSum := buildFakeNodeTarGz(t, nodeJSVersion, defaultFakeToolVersions(nodeJSVersion), "")
		store := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, cleanTar, cleanSum)
		item, err := store.Install(ctx, "nodejs")
		if err != nil {
			t.Fatalf("expected isolated install to succeed, got %v", err)
		}
		if item.Installed != nodeJSVersion || !store.IsInstalled("nodejs") {
			t.Fatalf("expected activated nodejs %s, got %+v", nodeJSVersion, item)
		}
	})
}

func TestMA16_ExactVersionChecksForAllFourToolsAndRealToolCheck(t *testing.T) {
	ctx := context.Background()
	stateDir := t.TempDir()
	goodTar, goodSum := buildFakeNodeTarGz(t, nodeJSVersion, defaultFakeToolVersions(nodeJSVersion), "")
	store := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, goodTar, goodSum)

	// Activate a known-good revision first and plant a sentinel file.
	if _, err := store.Install(ctx, "nodejs"); err != nil {
		t.Fatalf("initial good install: %v", err)
	}
	sentinel := filepath.Join(store.stackDir("nodejs"), ".good-rev-sentinel")
	if err := os.WriteFile(sentinel, []byte("active-v1"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Each of the 4 tools returning exit 0 with a wrong version must be rejected with ErrToolchainVerify,
	// preserving the active revision untouched.
	badCases := []struct {
		name string
		vers fakeToolVersions
	}{
		{
			name: "wrong_node_version",
			vers: func() fakeToolVersions { v := defaultFakeToolVersions(nodeJSVersion); v.node = "v26.99.0"; return v }(),
		},
		{
			name: "wrong_tsc_version",
			vers: func() fakeToolVersions {
				v := defaultFakeToolVersions(nodeJSVersion)
				v.tsc = "Version 5.0.0"
				return v
			}(),
		},
		{
			name: "wrong_biome_version",
			vers: func() fakeToolVersions {
				v := defaultFakeToolVersions(nodeJSVersion)
				v.biome = "Version: 1.0.0"
				return v
			}(),
		},
		{
			name: "wrong_vitest_version",
			vers: func() fakeToolVersions {
				v := defaultFakeToolVersions(nodeJSVersion)
				v.vitest = "vitest/2.0.0 linux-x64"
				return v
			}(),
		},
		{
			name: "malformed_tsc_output",
			vers: func() fakeToolVersions {
				v := defaultFakeToolVersions(nodeJSVersion)
				v.tsc = "typescript ok"
				return v
			}(),
		},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			badTar, badSum := buildFakeNodeTarGz(t, nodeJSVersion, tc.vers, "")
			badStore := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, badTar, badSum)
			if _, err := badStore.installNodeJS(ctx, nodeJSVersion, nil); !errors.Is(err, ErrToolchainVerify) {
				t.Fatalf("case %s: expected ErrToolchainVerify, got %v", tc.name, err)
			}
			got, err := os.ReadFile(sentinel)
			if err != nil || string(got) != "active-v1" {
				t.Fatalf("case %s: active revision was not preserved: err=%v got=%q", tc.name, err, string(got))
			}
		})
	}

	// Passing check with the real host `node` binary (if present on PATH).
	if hostNode, err := exec.LookPath("node"); err == nil {
		out, runErr := exec.CommandContext(ctx, hostNode, "--version").Output()
		if runErr == nil {
			realVer := strings.TrimPrefix(strings.TrimSpace(string(out)), "v")
			stage := t.TempDir()
			if err := os.MkdirAll(filepath.Join(stage, "runtime", "bin"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(stage, "node_modules", ".bin"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(hostNode, filepath.Join(stage, "runtime", "bin", "node")); err != nil {
				t.Fatal(err)
			}
			vers := defaultFakeToolVersions(realVer)
			_ = os.WriteFile(filepath.Join(stage, "node_modules", ".bin", "tsc"), []byte("#!/bin/sh\necho "+vers.tsc+"\n"), 0o755)
			_ = os.WriteFile(filepath.Join(stage, "node_modules", ".bin", "biome"), []byte("#!/bin/sh\necho "+vers.biome+"\n"), 0o755)
			_ = os.WriteFile(filepath.Join(stage, "node_modules", ".bin", "vitest"), []byte("#!/bin/sh\necho "+vers.vitest+"\n"), 0o755)
			if err := verifyNodeJSStaging(ctx, stage, realVer); err != nil {
				t.Fatalf("real host node verifyNodeJSStaging failed: %v", err)
			}
		}
	}
}

func TestMA14_AtomicSymlinkActivationAndStartupReconciliation(t *testing.T) {
	ctx := context.Background()
	tarBytes, sumHex := buildFakeNodeTarGz(t, nodeJSVersion, defaultFakeToolVersions(nodeJSVersion), "")

	// (a) Failure injected AFTER symlink switch and BEFORE toolchains.json save.
	t.Run("crash_after_symlink_before_state_save", func(t *testing.T) {
		stateDir := t.TempDir()
		store := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, tarBytes, sumHex)
		if _, err := store.InstallWithProfiles(ctx, "nodejs", []string{toolchain.ProfileBackend}); err != nil {
			t.Fatalf("initial backend install: %v", err)
		}
		linfo, err := os.Lstat(store.stackDir("nodejs"))
		if err != nil || linfo.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("expected active nodejs path to be a symlink, got err=%v mode=%v", err, linfo.Mode())
		}

		store.afterSymlinkSwitchHook = func() error {
			return errors.New("simulated crash after symlink switch")
		}
		if _, err := store.InstallWithProfiles(ctx, "nodejs", []string{toolchain.ProfileFrontend}); err == nil {
			t.Fatal("expected injected crash error")
		}

		// Both revisions exist on disk until reconciliation completes.
		revsBefore, _ := os.ReadDir(store.nodeRevisionsDir())
		if len(revsBefore) != 2 {
			t.Fatalf("expected previous revision kept intact before state save, found %d revisions", len(revsBefore))
		}

		// Restart NewToolchainStore -> startup reconciliation aligns toolchains.json with active symlink.
		restarted, err := NewToolchainStore(stateDir)
		if err != nil {
			t.Fatalf("NewToolchainStore restart: %v", err)
		}
		restarted.currentPlatformFunc = func() (string, string) { return "darwin", "arm64" }
		items, err := restarted.List()
		if err != nil {
			t.Fatalf("restarted.List(): %v", err)
		}
		var nodeItem toolchain.Item
		for _, it := range items {
			if it.Stack == "nodejs" {
				nodeItem = it
			}
		}
		if nodeItem.Installed != nodeJSVersion || strings.Join(nodeItem.Profiles, ",") != "backend" {
			t.Fatalf("failed update must preserve the last committed backend profile: %+v", nodeItem)
		}
		revsAfter, _ := os.ReadDir(restarted.nodeRevisionsDir())
		if len(revsAfter) != 1 {
			t.Fatalf("expected superseded revision cleaned up after reconciliation, found %d", len(revsAfter))
		}
	})

	// (b) Failure injected DURING toolchains.json save leaving an orphaned temp file.
	t.Run("crash_during_state_save", func(t *testing.T) {
		stateDir := t.TempDir()
		store := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, tarBytes, sumHex)
		if _, err := store.InstallWithProfiles(ctx, "nodejs", []string{toolchain.ProfileBackend}); err != nil {
			t.Fatalf("initial backend install: %v", err)
		}

		orphanTmp := filepath.Join(stateDir, "toolchains.json.tmp-crash")
		store.saveStateFunc = func(map[string]toolchainState) error {
			_ = os.WriteFile(orphanTmp, []byte("{partial"), 0o640)
			return errors.New("simulated disk failure during toolchains.json save")
		}
		if _, err := store.InstallWithProfiles(ctx, "nodejs", []string{toolchain.ProfileFullstack}); err == nil {
			t.Fatal("expected save failure")
		}

		restarted, err := NewToolchainStore(stateDir)
		if err != nil {
			t.Fatalf("NewToolchainStore restart: %v", err)
		}
		if _, err := os.Stat(orphanTmp); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected orphaned temp file %s to be cleaned on startup", orphanTmp)
		}
		m, err := restarted.load()
		if err != nil {
			t.Fatal(err)
		}
		if m["nodejs"].Installed != nodeJSVersion || strings.Join(m["nodejs"].Profiles, ",") != "backend" {
			t.Fatalf("failed save must preserve last committed state, got: %+v", m["nodejs"])
		}
	})
}

func TestMA17_TarXzPromptDecompressorCancellation(t *testing.T) {
	if _, err := exec.LookPath("xz"); err != nil {
		t.Skip("xz binary not installed on host")
	}

	// Build a tar stream whose first entry is an unsafe traversal, followed by 4 MiB of data
	// so xz would block writing to stdout if not cancelled promptly.
	var tarBuf bytes.Buffer
	tw := tar.NewWriter(&tarBuf)
	if err := tw.WriteHeader(&tar.Header{
		Name:     "node-v26/../../evil.txt",
		Typeflag: tar.TypeReg,
		Mode:     0o644,
		Size:     4,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("evil")); err != nil {
		t.Fatal(err)
	}
	bigPayload := bytes.Repeat([]byte("A"), 4<<20)
	if err := tw.WriteHeader(&tar.Header{
		Name:     "node-v26/bin/bigfile",
		Typeflag: tar.TypeReg,
		Mode:     0o644,
		Size:     int64(len(bigPayload)),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(bigPayload); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}

	xzCmd := exec.Command("xz", "-1", "-c")
	xzCmd.Stdin = bytes.NewReader(tarBuf.Bytes())
	xzBytes, err := xzCmd.Output()
	if err != nil {
		t.Fatalf("compress tar.xz fixture: %v", err)
	}
	xzSum := sha256.Sum256(xzBytes)
	xzSumHex := hex.EncodeToString(xzSum[:])

	// First install a valid active toolchain, then attempt to install the malicious linux .tar.xz.
	stateDir := t.TempDir()
	goodTar, goodSum := buildFakeNodeTarGz(t, nodeJSVersion, defaultFakeToolVersions(nodeJSVersion), "")
	store := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, goodTar, goodSum)
	if _, err := store.Install(context.Background(), "nodejs"); err != nil {
		t.Fatalf("initial valid install: %v", err)
	}
	sentinel := filepath.Join(store.stackDir("nodejs"), ".active-sentinel-ma17")
	if err := os.WriteFile(sentinel, []byte("untouched"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Switch platform to linux/amd64 to exercise tar.xz extraction.
	tarName := fmt.Sprintf("node-v%s-linux-x64.tar.xz", nodeJSVersion)
	store.currentPlatformFunc = func() (string, string) { return "linux", "amd64" }
	originalLinuxPin := nodeArchivePins["linux/amd64/tar.xz"]
	t.Cleanup(func() { nodeArchivePins["linux/amd64/tar.xz"] = originalLinuxPin })
	nodeArchivePins["linux/amd64/tar.xz"] = pinnedAsset{Platform: "linux/x64", Name: tarName, URL: "https://nodejs.org/dist/v" + nodeJSVersion + "/" + tarName, SHA256: xzSumHex}
	store.httpClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if strings.HasSuffix(req.URL.Path, "/SHASUMS256.txt") {
				body := fmt.Sprintf("%s  %s\n", xzSumHex, tarName)
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
			}
			if strings.HasSuffix(req.URL.Path, tarName) {
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(xzBytes)), Header: make(http.Header)}, nil
			}
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader("not found")), Header: make(http.Header)}, nil
		}),
	}

	start := time.Now()
	_, err = store.installNodeJS(context.Background(), nodeJSVersion, nil)
	elapsed := time.Since(start)
	if !errors.Is(err, ErrToolchainExtractUnsafe) {
		t.Fatalf("expected ErrToolchainExtractUnsafe, got %v", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("tar.xz cancellation took too long: %v (want < 2s)", elapsed)
	}

	// Staging dir must be cleaned up and active state preserved.
	entries, _ := os.ReadDir(filepath.Join(stateDir, "toolchains"))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".staging-") {
			t.Errorf("staging directory %s was not cleaned up", e.Name())
		}
	}
	if b, rErr := os.ReadFile(sentinel); rErr != nil || string(b) != "untouched" {
		t.Fatalf("active toolchain state altered after rejected tar.xz: err=%v got=%q", rErr, string(b))
	}
}

func seedLegacyPlainNodeDir(t *testing.T, stateDir, nodeVer string, profiles []string) string {
	t.Helper()
	activeDir := filepath.Join(stateDir, "toolchains", "nodejs")
	for _, sub := range []string{"runtime/bin", "node_modules/.bin"} {
		if err := os.MkdirAll(filepath.Join(activeDir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	v := defaultFakeToolVersions(nodeVer)
	for rel, body := range map[string]string{
		"runtime/bin/node":         "#!/bin/sh\necho " + v.node + "\n",
		"runtime/bin/npm":          "#!/bin/sh\nexit 0\n",
		"node_modules/.bin/tsc":    "#!/bin/sh\necho " + v.tsc + "\n",
		"node_modules/.bin/biome":  "#!/bin/sh\necho " + v.biome + "\n",
		"node_modules/.bin/vitest": "#!/bin/sh\necho " + v.vitest + "\n",
	} {
		if err := os.WriteFile(filepath.Join(activeDir, rel), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(activeDir, ".legacy-sentinel"), []byte("legacy-v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	b, _ := json.MarshalIndent(map[string]toolchainState{"nodejs": {Installed: nodeVer, Profiles: profiles, Verified: true, ProbeVersion: nodeVer, HealthCheckedAt: "2026-12-28T00:00:00Z"}}, "", "  ")
	if err := os.WriteFile(filepath.Join(stateDir, "toolchains.json"), b, 0o640); err != nil {
		t.Fatal(err)
	}
	return activeDir
}

func assertLegacyPlainDirIntact(t *testing.T, store *ToolchainStore, activeDir, nodeVer string) {
	t.Helper()
	linfo, err := os.Lstat(activeDir)
	if err != nil || linfo.Mode()&os.ModeSymlink != 0 || !linfo.IsDir() {
		t.Fatalf("expected plain legacy dir intact, err=%v mode=%v", err, linfo.Mode())
	}
	if b, err := os.ReadFile(filepath.Join(activeDir, ".legacy-sentinel")); err != nil || string(b) != "legacy-v1" {
		t.Fatalf("legacy sentinel damaged: err=%v got=%q", err, string(b))
	}
	if out, err := exec.Command(filepath.Join(activeDir, "runtime", "bin", "node"), "--version").Output(); err != nil || strings.TrimSpace(string(out)) != "v"+nodeVer {
		t.Fatalf("legacy node not runnable: err=%v out=%q", err, string(out))
	}
	if !store.IsInstalled("nodejs") {
		t.Fatal("expected store.IsInstalled(nodejs) true")
	}
}

func TestMA14_LegacyPlainDirMigrationAndRecovery(t *testing.T) {
	ctx := context.Background()
	tarBytes, sumHex := buildFakeNodeTarGz(t, nodeJSVersion, defaultFakeToolVersions(nodeJSVersion), "")
	assertUpgrade := func(t *testing.T, store *ToolchainStore) {
		t.Helper()
		item, err := store.InstallWithProfiles(ctx, "nodejs", []string{toolchain.ProfileFrontend})
		if err != nil || strings.Join(item.Profiles, ",") != "backend,frontend" {
			t.Fatalf("upgrade/retry failed: err=%v profiles=%v", err, item.Profiles)
		}
	}

	t.Run("symlink_creation_failure", func(t *testing.T) {
		stateDir := t.TempDir()
		activeDir := seedLegacyPlainNodeDir(t, stateDir, nodeJSVersion, []string{toolchain.ProfileBackend})
		store := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, tarBytes, sumHex)
		store.symlinkFunc = func(string, string) error { return errors.New("injected symlink failure") }
		if _, err := store.InstallWithProfiles(ctx, "nodejs", []string{toolchain.ProfileFrontend}); err == nil {
			t.Fatal("expected symlink creation error")
		}
		assertLegacyPlainDirIntact(t, store, activeDir, nodeJSVersion)
		store.symlinkFunc = nil
		assertUpgrade(t, store)
	})

	t.Run("rename_failure_restores_legacy_dir", func(t *testing.T) {
		stateDir := t.TempDir()
		activeDir := seedLegacyPlainNodeDir(t, stateDir, nodeJSVersion, []string{toolchain.ProfileBackend})
		store := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, tarBytes, sumHex)
		store.renameFunc = func(string, string) error { return errors.New("injected rename failure") }
		if _, err := store.InstallWithProfiles(ctx, "nodejs", []string{toolchain.ProfileFrontend}); err == nil {
			t.Fatal("expected rename failure")
		}
		assertLegacyPlainDirIntact(t, store, activeDir, nodeJSVersion)
		store.renameFunc = nil
		assertUpgrade(t, store)
	})

	t.Run("interrupted_after_legacy_relocation_reconciles", func(t *testing.T) {
		stateDir := t.TempDir()
		activeDir := seedLegacyPlainNodeDir(t, stateDir, nodeJSVersion, []string{toolchain.ProfileBackend})
		revRoot := filepath.Join(stateDir, "toolchains", "nodejs-revisions")
		if err := os.MkdirAll(revRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(activeDir, filepath.Join(revRoot, "legacy-crash01")); err != nil {
			t.Fatal(err)
		}
		restarted := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, tarBytes, sumHex)
		assertLegacyPlainDirIntact(t, restarted, activeDir, nodeJSVersion)
		if m, err := restarted.load(); err != nil || m["nodejs"].Installed != nodeJSVersion || strings.Join(m["nodejs"].Profiles, ",") != "backend" {
			t.Fatalf("reconciled state mismatch: err=%v state=%+v", err, m["nodejs"])
		}
		assertUpgrade(t, restarted)
	})

	t.Run("normal_upgrade_from_legacy_plain_dir", func(t *testing.T) {
		stateDir := t.TempDir()
		activeDir := seedLegacyPlainNodeDir(t, stateDir, nodeJSVersion, []string{toolchain.ProfileBackend})
		store := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, tarBytes, sumHex)
		assertUpgrade(t, store)
		if linfo, err := os.Lstat(activeDir); err != nil || linfo.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("expected symlink after upgrade, err=%v mode=%v", err, linfo.Mode())
		}
		if revs, _ := os.ReadDir(store.nodeRevisionsDir()); len(revs) != 1 {
			t.Fatalf("expected 1 revision after legacy cleanup, got %d", len(revs))
		}
	})
}

func TestMA12_EnsureProfilePackagesFrozenStagedRepair(t *testing.T) {
	ctx := context.Background()
	var mkPkgs strings.Builder
	for _, pkg := range toolchain.NodeFrontendPackages {
		fmt.Fprintf(&mkPkgs, "if grep -q '\"%s\"' package.json; then mkdir -p node_modules/%s; fi\n", pkg, pkg)
	}
	tarBytes, sumHex := buildFakeNodeTarGz(t, nodeJSVersion, defaultFakeToolVersions(nodeJSVersion), mkPkgs.String())

	t.Run("frozen_ci_repair_switches_revision_atomically", func(t *testing.T) {
		stateDir := t.TempDir()
		store := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, tarBytes, sumHex)
		if _, err := store.InstallWithProfiles(ctx, "nodejs", []string{toolchain.ProfileBackend}); err != nil {
			t.Fatalf("initial backend install: %v", err)
		}
		oldTarget, _ := os.Readlink(store.stackDir("nodejs"))
		if err := store.EnsureFrontendPackages(ctx); err != nil {
			t.Fatalf("EnsureFrontendPackages repair failed: %v", err)
		}
		if newTarget, err := os.Readlink(store.stackDir("nodejs")); err != nil || newTarget == oldTarget {
			t.Fatalf("expected atomic revision switch, old=%q new=%q err=%v", oldTarget, newTarget, err)
		}
		logBytes, err := os.ReadFile(filepath.Join(store.stackDir("nodejs"), ".npm-invocations.log"))
		if err != nil || !strings.Contains(string(logBytes), "ci --ignore-scripts") || strings.Contains(string(logBytes), "install ") {
			t.Fatalf("expected frozen npm ci invocation, err=%v log:\n%s", err, string(logBytes))
		}
		wantLock, _ := toolchain.LockfileForProfiles([]string{toolchain.ProfileBackend, toolchain.ProfileFrontend})
		if gotLock, err := os.ReadFile(filepath.Join(store.stackDir("nodejs"), "package-lock.json")); err != nil || !bytes.Equal(gotLock, wantLock) {
			t.Fatalf("repaired revision lockfile mismatch (err=%v)", err)
		}
		if m, _ := store.load(); strings.Join(m["nodejs"].Profiles, ",") != "backend,frontend" || m["nodejs"].Revision == "" {
			t.Fatalf("unexpected toolchains.json after repair: %+v", m["nodejs"])
		}
		if revs, _ := os.ReadDir(store.nodeRevisionsDir()); len(revs) != 1 {
			t.Fatalf("expected superseded revision pruned, got %d", len(revs))
		}
	})

	t.Run("failed_repair_preserves_active_revision_and_retry_succeeds", func(t *testing.T) {
		stateDir := t.TempDir()
		store := newTestNodeToolchainStore(t, stateDir, nodeJSVersion, tarBytes, sumHex)
		if _, err := store.InstallWithProfiles(ctx, "nodejs", []string{toolchain.ProfileBackend}); err != nil {
			t.Fatalf("initial backend install: %v", err)
		}
		oldTarget, _ := os.Readlink(store.stackDir("nodejs"))
		sentinel := filepath.Join(store.stackDir("nodejs"), ".active-sentinel-ma12")
		if err := os.WriteFile(sentinel, []byte("intact"), 0o644); err != nil {
			t.Fatal(err)
		}
		store.verifyStagingFunc = func(context.Context, string, string) error {
			return fmt.Errorf("%w: injected repair failure", ErrToolchainVerify)
		}
		if err := store.EnsureFrontendPackages(ctx); !errors.Is(err, ErrToolchainVerify) {
			t.Fatalf("expected ErrToolchainVerify, got %v", err)
		}
		if cur, _ := os.Readlink(store.stackDir("nodejs")); cur != oldTarget {
			t.Fatalf("active revision mutated on failed repair: want %q got %q", oldTarget, cur)
		}
		if b, err := os.ReadFile(sentinel); err != nil || string(b) != "intact" {
			t.Fatalf("active sentinel damaged: err=%v got=%q", err, string(b))
		}
		if entries, _ := os.ReadDir(filepath.Join(stateDir, "toolchains")); len(entries) > 0 {
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), ".staging-") {
					t.Fatalf("staging dir %s not cleaned up", e.Name())
				}
			}
		}
		store.verifyStagingFunc = nil
		if err := store.EnsureFrontendPackages(ctx); err != nil {
			t.Fatalf("retry EnsureFrontendPackages failed: %v", err)
		}
		if cur, _ := os.Readlink(store.stackDir("nodejs")); cur == oldTarget {
			t.Fatalf("expected new revision after retry, still %q", cur)
		}
	})
}
