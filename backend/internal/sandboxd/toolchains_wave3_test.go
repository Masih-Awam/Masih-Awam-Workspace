package sandboxd

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func TestToolchainStoreConcurrencyPerStackLock_MA15(t *testing.T) {
	stateDir := t.TempDir()
	store, err := NewToolchainStore(stateDir)
	if err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	release := make(chan struct{})
	var installCalls atomic.Int32

	store.installFunc = func(_ context.Context, stack string) error {
		if installCalls.Add(1) == 1 {
			close(started)
			<-release
		}
		createFakeNodeBinaries(t, stateDir)
		return nil
	}

	var wg sync.WaitGroup
	wg.Add(2)
	errCh := make(chan error, 2)

	go func() {
		defer wg.Done()
		_, err := store.Install(context.Background(), "nodejs")
		errCh <- err
	}()

	<-started

	// Second concurrent Install("nodejs") should wait on the per-stack lock and then see it already installed.
	go func() {
		defer wg.Done()
		_, err := store.Install(context.Background(), "nodejs")
		errCh <- err
	}()

	// While Install("nodejs") is blocked, List() and IsInstalled() must remain responsive without blocking.
	doneRead := make(chan struct{})
	go func() {
		defer close(doneRead)
		_ = store.IsInstalled("nodejs")
		if _, lErr := store.List(); lErr != nil {
			t.Errorf("List() while Install in progress failed: %v", lErr)
		}
	}()

	select {
	case <-doneRead:
	case <-time.After(2 * time.Second):
		t.Fatal("List() or IsInstalled() blocked while Install('nodejs') was in progress")
	}

	close(release)
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatalf("concurrent Install returned error: %v", err)
		}
	}
	if got := installCalls.Load(); got != 1 {
		t.Fatalf("expected concurrent Install('nodejs') to serialize cleanly with 1 install call, got %d", got)
	}
}

func TestToolchainStoreListDoesNotCallFloatingLookup_MA20(t *testing.T) {
	stateDir := t.TempDir()
	store, err := NewToolchainStore(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	var lookupCalls atomic.Int32
	store.lookupFunc = func(context.Context, string) (string, error) {
		lookupCalls.Add(1)
		return "99.0.0", nil
	}
	items, err := store.List()
	if err != nil {
		t.Fatalf("List(): %v", err)
	}
	if lookupCalls.Load() != 0 {
		t.Fatalf("List() must not call floating upstream lookup, got %d calls", lookupCalls.Load())
	}
	for _, it := range items {
		if it.Stack == "nodejs" {
			if it.Bundled != nodeJSVersion || it.TargetVersion != nodeJSVersion || it.State != "not_installed" {
				t.Fatalf("List() must use reviewed catalog target: %+v", it)
			}
			return
		}
	}
	t.Fatal("nodejs item missing from List()")
}

func TestToolchainStorePlatformSupport_MA22(t *testing.T) {
	cases := []struct {
		goos      string
		goarch    string
		supported bool
		noteSub   string
	}{
		{"linux", "amd64", true, ""},
		{"linux", "arm64", true, ""},
		{"darwin", "amd64", true, ""},
		{"darwin", "arm64", true, ""},
		{"windows", "amd64", true, ""},
		{"windows", "arm64", false, "amd64"},
		{"freebsd", "amd64", false, "freebsd/amd64"},
		{"linux", "386", false, "linux/386"},
	}

	for _, tc := range cases {
		t.Run(tc.goos+"_"+tc.goarch, func(t *testing.T) {
			store, err := NewToolchainStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			store.currentPlatformFunc = func() (string, string) { return tc.goos, tc.goarch }
			store.lookupFunc = func(_ context.Context, stack string) (string, error) {
				if stack == "nodejs" {
					return nodeJSVersion, nil
				}
				return "4.0.0", nil
			}
			store.rustLinkerFunc = func(goos, goarch string) (string, error) {
				return "/usr/bin/cc", nil
			}
			items, err := store.List()
			if err != nil {
				t.Fatalf("List(): %v", err)
			}
			for _, it := range items {
				wantSupported := tc.supported
				if tc.supported && it.Stack == "video" && tc.goarch != "amd64" {
					wantSupported = false
				}
				if tc.supported && it.Stack == "go-sdk" && tc.goarch != "amd64" {
					wantSupported = false
				}
				if tc.supported && it.Stack == "rust-sdk" && tc.goarch != "amd64" {
					wantSupported = false
				}
				if !tc.supported && (it.Stack == "go-sdk" || it.Stack == "rust-sdk") {
					if it.Supported {
						t.Errorf("stack %s must be unsupported on %s/%s", it.Stack, tc.goos, tc.goarch)
					}
					continue
				}
				if tc.supported && (it.Stack == "rust-lsp" || it.Stack == "go-lsp" || it.Stack == "ts-lsp") && strings.HasPrefix(it.CompatibilityNote, "BLOCKED:") {
					if it.Supported {
						t.Errorf("stack %s Supported=true, want false when %s", it.Stack, it.CompatibilityNote)
					}
					continue
				}
				if it.Supported != wantSupported {
					t.Errorf("stack %s Supported=%v, want %v", it.Stack, it.Supported, wantSupported)
				}
				if tc.noteSub != "" && !strings.Contains(it.CompatibilityNote, tc.noteSub) {
					t.Errorf("stack %s CompatibilityNote=%q, want substring %q", it.Stack, it.CompatibilityNote, tc.noteSub)
				}
				if wantSupported && it.CompatibilityNote != "" {
					t.Errorf("stack %s unexpected CompatibilityNote=%q on supported platform", it.Stack, it.CompatibilityNote)
				}
			}
			if !tc.supported {
				if _, err := store.Install(context.Background(), "nodejs"); !errors.Is(err, ErrToolchainUnsupportedPlatform) {
					t.Fatalf("expected ErrToolchainUnsupportedPlatform on %s/%s, got %v", tc.goos, tc.goarch, err)
				}
			}
		})
	}
}

func TestVerifyNodeJSStagingAndAllFourBinaries_MA16(t *testing.T) {
	dir := t.TempDir()
	nodeBinDir := filepath.Join(dir, "runtime", "bin")
	modBinDir := filepath.Join(dir, "node_modules", ".bin")
	if err := os.MkdirAll(nodeBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(modBinDir, 0o755); err != nil {
		t.Fatal(err)
	}

	writeScript := func(p, body string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	writeScript(filepath.Join(nodeBinDir, "node"), "#!/bin/sh\necho v26.14.0\n")
	writeScript(filepath.Join(modBinDir, "tsc"), "#!/bin/sh\necho Version 5.8.3\n")
	writeScript(filepath.Join(modBinDir, "biome"), "#!/bin/sh\necho Version: 1.9.4\n")
	// vitest missing -> must fail both hasAllNodeCoreBinaries and verifyNodeJSStaging
	if hasAllNodeCoreBinaries(dir) {
		t.Fatal("expected hasAllNodeCoreBinaries false when vitest is missing")
	}
	if err := verifyNodeJSStaging(context.Background(), dir, "26.14.0"); !errors.Is(err, ErrToolchainVerify) {
		t.Fatalf("expected ErrToolchainVerify with missing vitest, got %v", err)
	}

	// Add failing vitest -> must fail verifyNodeJSStaging
	writeScript(filepath.Join(modBinDir, "vitest"), "#!/bin/sh\necho broken >&2\nexit 1\n")
	if !hasAllNodeCoreBinaries(dir) {
		t.Fatal("expected hasAllNodeCoreBinaries true when all 4 files exist")
	}
	if err := verifyNodeJSStaging(context.Background(), dir, "26.14.0"); !errors.Is(err, ErrToolchainVerify) {
		t.Fatalf("expected ErrToolchainVerify on failing vitest, got %v", err)
	}

	// Fix vitest -> must succeed
	writeScript(filepath.Join(modBinDir, "vitest"), "#!/bin/sh\necho vitest/3.1.4 linux-x64 node-v26.14.0\n")
	if err := verifyNodeJSStaging(context.Background(), dir, "26.14.0"); err != nil {
		t.Fatalf("expected verifyNodeJSStaging to pass, got %v", err)
	}

	// Bad node --version output (missing 'v' prefix) -> must fail
	writeScript(filepath.Join(nodeBinDir, "node"), "#!/bin/sh\necho 26.14.0\n")
	if err := verifyNodeJSStaging(context.Background(), dir, "26.14.0"); !errors.Is(err, ErrToolchainVerify) {
		t.Fatalf("expected ErrToolchainVerify on invalid node --version output, got %v", err)
	}
}

func TestStorageAndArchiveBounds_MA17(t *testing.T) {
	// 1. Real availableDiskBytes on temp dir
	avail, err := availableDiskBytes(t.TempDir())
	if err != nil || avail == 0 {
		t.Fatalf("availableDiskBytes: avail=%d err=%v", avail, err)
	}

	// 2. checkFreeDiskSpace rejects insufficient space
	store, err := NewToolchainStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store.minRequiredFreeBytes = 100 << 20
	store.freeDiskSpaceFunc = func(string) (uint64, error) { return 10 << 20, nil }
	if err := store.checkFreeDiskSpace(store.dir); !errors.Is(err, ErrInsufficientDiskSpace) {
		t.Fatalf("expected ErrInsufficientDiskSpace, got %v", err)
	}

	// 3. downloadBoundedFile rejects oversized payload
	oversizedClient := &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader(bytes.Repeat([]byte("a"), 2048))),
				Header:     make(http.Header),
			}, nil
		}),
	}
	tmpF, err := os.CreateTemp(t.TempDir(), "dl-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tmpF.Close() }()
	if err := downloadBoundedFile(context.Background(), oversizedClient, "https://nodejs.org/dist/v26.14.0/node.tar.gz", tmpF, 1024); !errors.Is(err, ErrToolchainDownloadTooLarge) {
		t.Fatalf("expected ErrToolchainDownloadTooLarge, got %v", err)
	}

	// 4. extractTarSafely rejects path traversal, escaping symlinks, and oversized extraction
	makeTar := func(entries []struct {
		hdr  tar.Header
		body string
	}) []byte {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		for _, e := range entries {
			hdr := e.hdr
			if hdr.Typeflag == tar.TypeReg {
				hdr.Size = int64(len(e.body))
			}
			if err := tw.WriteHeader(&hdr); err != nil {
				t.Fatal(err)
			}
			if hdr.Typeflag == tar.TypeReg {
				if _, err := tw.Write([]byte(e.body)); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}

	traversalTar := makeTar([]struct {
		hdr  tar.Header
		body string
	}{
		{hdr: tar.Header{Name: "node-v26/../../evil.txt", Typeflag: tar.TypeReg, Mode: 0o644}, body: "bad"},
	})
	if err := extractTarSafely(bytes.NewReader(traversalTar), t.TempDir(), 1, 1<<20); !errors.Is(err, ErrToolchainExtractUnsafe) {
		t.Fatalf("expected ErrToolchainExtractUnsafe on traversal, got %v", err)
	}

	symlinkEscapeTar := makeTar([]struct {
		hdr  tar.Header
		body string
	}{
		{hdr: tar.Header{Name: "node-v26/bin/escape", Typeflag: tar.TypeSymlink, Linkname: "../../../etc/passwd"}},
	})
	if err := extractTarSafely(bytes.NewReader(symlinkEscapeTar), t.TempDir(), 1, 1<<20); !errors.Is(err, ErrToolchainExtractUnsafe) {
		t.Fatalf("expected ErrToolchainExtractUnsafe on escaping symlink, got %v", err)
	}

	oversizedTar := makeTar([]struct {
		hdr  tar.Header
		body string
	}{
		{hdr: tar.Header{Name: "node-v26/bin/big", Typeflag: tar.TypeReg, Mode: 0o755}, body: strings.Repeat("x", 4096)},
	})
	if err := extractTarSafely(bytes.NewReader(oversizedTar), t.TempDir(), 1, 1024); !errors.Is(err, ErrToolchainExtractUnsafe) {
		t.Fatalf("expected ErrToolchainExtractUnsafe on oversized extraction, got %v", err)
	}

	validTar := makeTar([]struct {
		hdr  tar.Header
		body string
	}{
		{hdr: tar.Header{Name: "node-v26/bin/node", Typeflag: tar.TypeReg, Mode: 0o755}, body: "#!/bin/sh\necho v26.14.0\n"},
		{hdr: tar.Header{Name: "node-v26/bin/node-link", Typeflag: tar.TypeSymlink, Linkname: "node"}},
	})
	outDir := t.TempDir()
	if err := extractTarSafely(bytes.NewReader(validTar), outDir, 1, 1<<20); err != nil {
		t.Fatalf("expected valid tar to extract cleanly, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "bin", "node")); err != nil {
		t.Fatalf("expected extracted bin/node: %v", err)
	}
}

func TestStagedInstallLockfileScriptsAtomicSwitchAndProfiles_MA12_MA13_MA14_MA18(t *testing.T) {
	// Build a real .tar.gz containing fake node + npm binaries that record invocations and create core tool stubs.
	// Log files are written inside the working directory (stagingDir) because OS sandbox isolation (MA-13)
	// confines npm writes strictly to stagingDir and npmCacheDir.
	fakeNpmScript := fmt.Sprintf(`#!/bin/sh
set -eu
printf '%%s\n' "$*" >> .npm-invocations.log
env >> .npm-env.log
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
printf '#!/bin/sh\necho Version %s\n' > node_modules/.bin/tsc
printf '#!/bin/sh\necho Version: %s\n' > node_modules/.bin/biome
printf '#!/bin/sh\necho vitest/%s linux-x64 node-v" + nodeJSVersion + "\n' > node_modules/.bin/vitest
chmod +x node_modules/.bin/tsc node_modules/.bin/biome node_modules/.bin/vitest
`, toolchain.PinnedVersions["typescript"], toolchain.PinnedVersions["@biomejs/biome"], toolchain.PinnedVersions["vitest"])

	var gzBuf bytes.Buffer
	gzw := gzip.NewWriter(&gzBuf)
	tw := tar.NewWriter(gzw)
	addTarFile := func(name, content string, mode int64) {
		t.Helper()
		if err := tw.WriteHeader(&tar.Header{
			Name:     name,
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
	addTarFile("node-v"+nodeJSVersion+"-darwin-arm64/bin/node", "#!/bin/sh\necho v"+nodeJSVersion+"\n", 0o755)
	addTarFile("node-v"+nodeJSVersion+"-darwin-arm64/bin/npm", fakeNpmScript, 0o755)
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatal(err)
	}
	tarBytes := gzBuf.Bytes()
	sum := sha256.Sum256(tarBytes)
	sumHex := hex.EncodeToString(sum[:])

	t.Setenv("HOST_SECRET_SHOULD_NOT_LEAK", "super-secret-value")

	stateDir := t.TempDir()
	store, err := NewToolchainStore(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	// Use darwin/arm64 so installNodeJS selects .tar.gz (pure-Go gzip extraction, no xz dependency in test).
	store.currentPlatformFunc = func() (string, string) { return "darwin", "arm64" }
	store.freeDiskSpaceFunc = func(string) (uint64, error) { return 2 << 30, nil }
	store.lookupFunc = func(_ context.Context, _ string) (string, error) { return nodeJSVersion, nil }
	originalPin := nodeArchivePins["darwin/arm64/tar.gz"]
	nodeArchivePins["darwin/arm64/tar.gz"] = pinnedAsset{Platform: "darwin/arm64", Name: "node-v" + nodeJSVersion + "-darwin-arm64.tar.gz", URL: "https://nodejs.org/dist/v" + nodeJSVersion + "/node-v" + nodeJSVersion + "-darwin-arm64.tar.gz", SHA256: sumHex}
	t.Cleanup(func() { nodeArchivePins["darwin/arm64/tar.gz"] = originalPin })
	store.httpClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if strings.HasSuffix(req.URL.Path, "/SHASUMS256.txt") {
				body := fmt.Sprintf("%s  node-v%s-darwin-arm64.tar.gz\n", sumHex, nodeJSVersion)
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
			}
			if strings.HasSuffix(req.URL.Path, "node-v"+nodeJSVersion+"-darwin-arm64.tar.gz") {
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(tarBytes)), Header: make(http.Header)}, nil
			}
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader("not found")), Header: make(http.Header)}, nil
		}),
	}

	// 1. Default Install("nodejs"): bootstraps lockfile, installs core tools ONLY (MA-18), passes --ignore-scripts (MA-13), verifies all 4 tools (MA-16), activates atomically (MA-14).
	item, err := store.Install(context.Background(), "nodejs")
	if err != nil {
		t.Fatalf("initial Install: %v", err)
	}
	if item.Installed != nodeJSVersion || !item.Supported {
		t.Fatalf("unexpected item: %+v", item)
	}

	pkgBytes, err := os.ReadFile(filepath.Join(store.stackDir("nodejs"), "package.json"))
	if err != nil {
		t.Fatalf("read active package.json: %v", err)
	}
	pkgStr := string(pkgBytes)
	if strings.Contains(pkgStr, `"latest"`) {
		t.Fatalf("active package.json must not contain latest:\n%s", pkgStr)
	}
	if strings.Contains(pkgStr, `"express"`) || strings.Contains(pkgStr, `"react"`) || strings.Contains(pkgStr, `"@playwright/test"`) {
		t.Fatalf("default core install must not include optional profile packages:\n%s", pkgStr)
	}
	if _, err := os.Stat(filepath.Join(store.stackDir("nodejs"), "package-lock.json")); err != nil {
		t.Fatalf("expected package-lock.json to be preserved in active dir: %v", err)
	}

	invocations, err := os.ReadFile(filepath.Join(store.stackDir("nodejs"), ".npm-invocations.log"))
	if err != nil {
		t.Fatal(err)
	}
	invStr := string(invocations)
	if strings.Contains(invStr, "--no-package-lock") {
		t.Fatalf("must never pass --no-package-lock, got: %s", invStr)
	}
	if !strings.Contains(invStr, "ci --ignore-scripts --no-audit --no-fund") {
		t.Fatalf("expected first clean install to run frozen npm ci with shipped lockfile, got: %s", invStr)
	}

	envDump, err := os.ReadFile(filepath.Join(store.stackDir("nodejs"), ".npm-env.log"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(envDump), "HOST_SECRET_SHOULD_NOT_LEAK") {
		t.Fatal("host environment secret leaked into npm install subprocess")
	}
	if !strings.Contains(string(envDump), "NPM_CONFIG_IGNORE_SCRIPTS=true") {
		t.Fatal("expected NPM_CONFIG_IGNORE_SCRIPTS=true in npm install env")
	}

	// 2. Repeat install with matching lockfile must run frozen `npm ci` (MA-12) and allowlisted rebuild (MA-13).
	store.approvedInstallScripts = map[string]bool{"vitest": true}
	if _, err := store.installNodeJS(context.Background(), nodeJSVersion, nil); err != nil {
		t.Fatalf("repeat installNodeJS: %v", err)
	}
	invocations, _ = os.ReadFile(filepath.Join(store.stackDir("nodejs"), ".npm-invocations.log"))
	invStr = string(invocations)
	if !strings.Contains(invStr, "ci --ignore-scripts --no-audit --no-fund") {
		t.Fatalf("expected repeat install to run frozen npm ci, got:\n%s", invStr)
	}
	if !strings.Contains(invStr, "rebuild vitest --no-audit --no-fund") {
		t.Fatalf("expected approved package vitest to run npm rebuild, got:\n%s", invStr)
	}

	// 3. Failed staged upgrade must leave previous active dir untouched and clean up staging dir (MA-14, MA-17).
	sentinelPath := filepath.Join(store.stackDir("nodejs"), ".active-sentinel")
	if err := os.WriteFile(sentinelPath, []byte("keep-me"), 0o644); err != nil {
		t.Fatal(err)
	}
	store.verifyStagingFunc = func(_ context.Context, _, _ string) error {
		return fmt.Errorf("%w: injected verify failure", ErrToolchainVerify)
	}
	if _, err := store.installNodeJS(context.Background(), nodeJSVersion, nil); !errors.Is(err, ErrToolchainVerify) {
		t.Fatalf("expected ErrToolchainVerify on failed staging, got %v", err)
	}
	store.verifyStagingFunc = nil
	if b, err := os.ReadFile(sentinelPath); err != nil || string(b) != "keep-me" {
		t.Fatalf("previous active dir was altered after failed staging: err=%v content=%q", err, string(b))
	}

	// Ensure no leftover .staging-* or .backup-* directories remain under toolchains/.
	entries, err := os.ReadDir(filepath.Join(stateDir, "toolchains"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".staging-") || strings.HasPrefix(e.Name(), ".backup-") {
			t.Errorf("leftover temp directory %s was not cleaned up", e.Name())
		}
	}

	// 4. Optional profile installation (MA-18).
	if _, err := store.InstallWithProfiles(context.Background(), "nodejs", []string{"backend"}); err != nil {
		t.Fatalf("InstallWithProfiles(backend): %v", err)
	}
	pkgBytes, _ = os.ReadFile(filepath.Join(store.stackDir("nodejs"), "package.json"))
	if !strings.Contains(string(pkgBytes), `"express": "`+toolchain.PinnedVersions["express"]+`"`) {
		t.Fatalf("expected backend profile package express in package.json:\n%s", string(pkgBytes))
	}
	if _, err := store.InstallWithProfiles(context.Background(), "nodejs", []string{"bogus"}); err == nil {
		t.Fatal("expected error for unknown profile")
	}
}
