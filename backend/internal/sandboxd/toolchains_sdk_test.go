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
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
)

type sdkRoundTripFunc func(*http.Request) (*http.Response, error)

func (f sdkRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func staticHTTPResponse(body []byte) *http.Client {
	return &http.Client{Transport: sdkRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    http.StatusOK,
			Status:        "200 OK",
			Body:          io.NopCloser(bytes.NewReader(body)),
			ContentLength: int64(len(body)),
			Header:        make(http.Header),
			Request:       req,
		}, nil
	})}
}

func makeTarGz(t *testing.T, entries map[string]struct {
	data []byte
	mode int64
}) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, e := range entries {
		mode := e.mode
		if mode == 0 {
			mode = 0o644
		}
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(e.data)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func fakeGoSDKArchive(t *testing.T, versionLine string, failBuild bool) []byte {
	t.Helper()
	goScript := `#!/bin/sh
case "$1" in
  version) echo "` + versionLine + `";;
  env) if [ "$2" = "GOROOT" ]; then cd "$(dirname "$0")/.." && pwd; fi;;
  build)
    prev=""
    out=""
    for a in "$@"; do
      if [ "$prev" = "-o" ]; then out="$a"; fi
      prev="$a"
    done
    if [ "` + fmt.Sprintf("%v", failBuild) + `" = "true" ]; then echo "simulated build failure" >&2; exit 1; fi
    printf '#!/bin/sh\necho sdk-ok\n' > "$out"
    chmod +x "$out"
    ;;
  test) exit 0;;
esac
exit 0
`
	entries := map[string]struct {
		data []byte
		mode int64
	}{
		"go/bin/go":                       {data: []byte(goScript), mode: 0o755},
		"go/bin/gofmt":                    {data: []byte("#!/bin/sh\nexit 0\n"), mode: 0o755},
		"go/src/runtime/placeholder":      {data: []byte("x"), mode: 0o644},
		"go/pkg/tool/linux_amd64/compile": {data: []byte("x"), mode: 0o755},
		"go/pkg/tool/linux_amd64/link":    {data: []byte("x"), mode: 0o755},
	}
	return makeTarGz(t, entries)
}

func createFakeGoSDKLayout(t *testing.T, dir string, marker bool) {
	t.Helper()
	for _, d := range []string{"bin", "src/runtime", "pkg/tool/" + runtime.GOOS + "_" + runtime.GOARCH} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"bin/go", "bin/gofmt", "pkg/tool/" + runtime.GOOS + "_" + runtime.GOARCH + "/compile", "pkg/tool/" + runtime.GOOS + "_" + runtime.GOARCH + "/link"} {
		p := filepath.Join(dir, filepath.FromSlash(f))
		if err := os.WriteFile(p, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if marker {
		if err := os.WriteFile(filepath.Join(dir, "old-marker"), []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func createFakeGoplsLayout(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bin", "gopls"), []byte("gopls placeholder"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func writeToolchainStateFile(t *testing.T, store *ToolchainStore, states map[string]toolchainState) {
	t.Helper()
	raw, err := json.MarshalIndent(states, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.statePath(), raw, 0o640); err != nil {
		t.Fatal(err)
	}
}

func setTestGoSDKPin(t *testing.T, pin pinnedAsset) {
	t.Helper()
	orig, had := goSDKArchivePins["linux/amd64/tar.gz"]
	goSDKArchivePins["linux/amd64/tar.gz"] = pin
	t.Cleanup(func() {
		if had {
			goSDKArchivePins["linux/amd64/tar.gz"] = orig
		} else {
			delete(goSDKArchivePins, "linux/amd64/tar.gz")
		}
	})
}

func TestSDKCatalogPinsAndPlatformSupport(t *testing.T) {
	if pinnedGoSDKVersion != "1.27.5" || pinnedRustSDKVersion != "1.101.0" || rustSDKDistDate != "2026-12-24" {
		t.Fatalf("unexpected SDK pins: go=%s rust=%s date=%s", pinnedGoSDKVersion, pinnedRustSDKVersion, rustSDKDistDate)
	}
	for _, platform := range [][2]string{{"linux", "amd64"}, {"darwin", "amd64"}, {"windows", "amd64"}} {
		pin, err := goSDKArchivePin(platform[0], platform[1])
		if err != nil || !validSHA256Hex(pin.SHA256) || len(pin.SHA256) != 64 || !strings.HasPrefix(pin.URL, "https://go.dev/dl/go1.27.5") {
			t.Fatalf("invalid Go SDK pin %v: %+v err=%v", platform, pin, err)
		}
		target, assets, err := rustSDKAssetsFor(platform[0], platform[1])
		if err != nil || target == "" || len(assets) != 6 {
			t.Fatalf("invalid Rust SDK assets %v: target=%s assets=%+v err=%v", platform, target, assets, err)
		}
		for _, a := range assets {
			if !validSHA256Hex(a.Asset.SHA256) || len(a.Asset.SHA256) != 64 || !strings.HasPrefix(a.Asset.URL, "https://static.rust-lang.org/dist/2026-12-24/") {
				t.Fatalf("invalid Rust SDK component pin: %+v", a)
			}
		}
	}
	if _, err := goSDKArchivePin("linux", "arm64"); !errors.Is(err, ErrTrustPinMissing) {
		t.Fatalf("expected missing arm64 Go SDK pin, got %v", err)
	}
	if _, _, err := rustSDKAssetsFor("linux", "arm64"); err == nil {
		t.Fatalf("expected arm64 Rust SDK rejection")
	}
	if ok, _ := platformSupportFor("go-sdk", "windows", "amd64"); !ok {
		t.Fatal("go-sdk must support windows/amd64")
	}
	if ok, _ := platformSupportFor("rust-sdk", "windows", "arm64"); ok {
		t.Fatal("rust-sdk must reject windows/arm64")
	}
}

func TestSDKPrerequisitePlanAndNoHiddenInstall(t *testing.T) {
	ctx := context.Background()
	store := mustTestToolchains(t, t.TempDir())
	store.currentPlatformFunc = func() (string, string) { return "linux", "amd64" }
	store.rustLinkerFunc = func(goos, goarch string) (string, error) { return "/usr/bin/cc", nil }
	t.Setenv("MAWAM_GO_BIN", "")
	t.Setenv("MAWAM_GO_HOST_OVERRIDE", "")
	t.Setenv("MAWAM_RUST_HOST_OVERRIDE", "")

	items, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	byStack := map[string]int{}
	var goLSP, rustLSP, rustSDK, goSDK int = -1, -1, -1, -1
	for i, it := range items {
		byStack[it.Stack] = i
		switch it.Stack {
		case "go-lsp":
			goLSP = i
		case "rust-lsp":
			rustLSP = i
		case "rust-sdk":
			rustSDK = i
		case "go-sdk":
			goSDK = i
		}
	}
	if goSDK < 0 || rustSDK < 0 || goLSP < 0 || rustLSP < 0 {
		t.Fatalf("missing SDK/LSP catalog rows: %v", byStack)
	}
	for _, tc := range []struct {
		idx  int
		preq string
	}{{goLSP, "go-sdk"}, {rustLSP, "rust-sdk"}} {
		it := items[tc.idx]
		if len(it.Prerequisites) != 1 || it.Prerequisites[0].Stack != tc.preq || it.Prerequisites[0].Ready || it.Prerequisites[0].State != "not_installed" {
			t.Fatalf("expected explicit prerequisite plan %s for %s: %+v", tc.preq, it.Stack, it.Prerequisites)
		}
		if it.State == "ready" || it.Healthy {
			t.Fatalf("%s must not report ready without prerequisite: %+v", it.Stack, it)
		}
	}
	// Listing must not secretly install anything.
	if entries, err := os.ReadDir(filepath.Join(store.dir, "toolchains")); err == nil && len(entries) > 0 {
		t.Fatalf("List created toolchain directories (hidden install): %v", entries)
	}
	if _, err := store.InstallAction(ctx, "go-lsp", nil, dependency.ActionInstall); !errors.Is(err, ErrMissingPrerequisite) {
		t.Fatalf("expected go-lsp install without SDK to fail prerequisite, got %v", err)
	}
	if _, err := store.InstallAction(ctx, "rust-lsp", nil, dependency.ActionInstall); !errors.Is(err, ErrMissingPrerequisite) {
		t.Fatalf("expected rust-lsp install without SDK to fail prerequisite, got %v", err)
	}
	if _, err := os.Stat(store.stackDir("go-lsp")); !os.IsNotExist(err) {
		t.Fatalf("go-lsp partially installed without prerequisite: %v", err)
	}
}

func TestSDKMissingLinkerBlocksWithActionableReason(t *testing.T) {
	store := mustTestToolchains(t, t.TempDir())
	store.currentPlatformFunc = func() (string, string) { return "linux", "amd64" }
	store.rustLinkerFunc = func(goos, goarch string) (string, error) {
		return "", fmt.Errorf("%w: native C linker not found (install gcc or clang)", ErrMissingPrerequisite)
	}
	items, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Stack == "rust-sdk" {
			if it.State != "blocked" || it.Supported || it.Installable || it.ErrorCode != dependency.CodeMissingPrerequisite || !strings.Contains(strings.ToLower(it.BlockedReason), "linker") {
				t.Fatalf("missing linker must block rust-sdk truthfully: %+v", it)
			}
		}
	}
	if _, err := store.InstallAction(context.Background(), "rust-sdk", nil, dependency.ActionInstall); !errors.Is(err, ErrMissingPrerequisite) {
		t.Fatalf("expected missing prerequisite on rust-sdk install, got %v", err)
	}
}

func TestSDKStagingVerifiedInstallAndCorruptRollback(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("fake shell SDK probe is Linux-specific")
	}
	ctx := context.Background()
	store := mustTestToolchains(t, t.TempDir())
	store.currentPlatformFunc = func() (string, string) { return "linux", "amd64" }
	archive := fakeGoSDKArchive(t, "go version go1.27.5 linux/amd64", false)
	sum := sha256.Sum256(archive)
	setTestGoSDKPin(t, pinnedAsset{
		Platform: "linux/amd64", Name: "go1.27.5.linux-amd64.tar.gz",
		URL: "https://go.dev/dl/test-verified-go-sdk.tar.gz", SHA256: hex.EncodeToString(sum[:]), Size: int64(len(archive)),
	})
	store.httpClient = staticHTTPResponse(archive)
	item, err := store.InstallAction(ctx, "go-sdk", nil, dependency.ActionInstall)
	if err != nil {
		t.Fatalf("fake verified Go SDK install failed: %v", err)
	}
	if item.Stack != "go-sdk" || item.State != "ready" || !item.Healthy || item.Installed != "1.27.5" || item.Group != "go" {
		t.Fatalf("unexpected installed SDK item: %+v", item)
	}
	if !hasGoSDKLayout(store.stackDir("go-sdk"), "linux", "amd64") {
		t.Fatal("activated Go SDK layout missing")
	}
	// Corrupt archive / digest mismatch on Repair must fail and preserve the healthy installation.
	store.httpClient = staticHTTPResponse([]byte("corrupt-archive"))
	if _, err := store.InstallAction(ctx, "go-sdk", nil, dependency.ActionRepair); !errors.Is(err, ErrToolchainChecksum) && !errors.Is(err, ErrToolchainDownload) {
		t.Fatalf("expected checksum/download rejection on corrupt archive, got %v", err)
	}
	if !hasGoSDKLayout(store.stackDir("go-sdk"), "linux", "amd64") {
		t.Fatal("healthy installation was damaged by corrupt download")
	}
	items, _ := store.List()
	for _, it := range items {
		if it.Stack == "go-sdk" && (it.State != "ready" || !it.Healthy || it.Installed != "1.27.5") {
			t.Fatalf("healthy state not preserved after corrupt archive: %+v", it)
		}
	}
}

func TestSDKWrongVersionFailsHealthCheckWithoutActivation(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("fake shell SDK probe is Linux-specific")
	}
	ctx := context.Background()
	store := mustTestToolchains(t, t.TempDir())
	store.currentPlatformFunc = func() (string, string) { return "linux", "amd64" }
	archive := fakeGoSDKArchive(t, "go version go1.27.4 linux/amd64", false)
	sum := sha256.Sum256(archive)
	setTestGoSDKPin(t, pinnedAsset{
		Platform: "linux/amd64", Name: "go1.27.5.linux-amd64.tar.gz",
		URL: "https://go.dev/dl/test-wrong-version-go-sdk.tar.gz", SHA256: hex.EncodeToString(sum[:]), Size: int64(len(archive)),
	})
	store.httpClient = staticHTTPResponse(archive)
	if _, err := store.InstallAction(ctx, "go-sdk", nil, dependency.ActionInstall); !errors.Is(err, ErrToolchainVerify) {
		t.Fatalf("expected ErrToolchainVerify for wrong SDK version, got %v", err)
	}
	if _, err := os.Stat(store.stackDir("go-sdk")); !os.IsNotExist(err) {
		t.Fatalf("wrong-version SDK was activated: %v", err)
	}
	// Build failure likewise fails health verification before activation.
	archiveFail := fakeGoSDKArchive(t, "go version go1.27.5 linux/amd64", true)
	sum2 := sha256.Sum256(archiveFail)
	setTestGoSDKPin(t, pinnedAsset{
		Platform: "linux/amd64", Name: "go1.27.5.linux-amd64.tar.gz",
		URL: "https://go.dev/dl/test-build-fail-go-sdk.tar.gz", SHA256: hex.EncodeToString(sum2[:]), Size: int64(len(archiveFail)),
	})
	store.httpClient = staticHTTPResponse(archiveFail)
	if _, err := store.InstallAction(ctx, "go-sdk", nil, dependency.ActionInstall); !errors.Is(err, ErrToolchainVerify) {
		t.Fatalf("expected ErrToolchainVerify for failed SDK compile probe, got %v", err)
	}
}

func TestSDKRevalidationFailureRestoresCompatiblePair(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("fake shell SDK probe is Linux-specific")
	}
	ctx := context.Background()
	store := mustTestToolchains(t, t.TempDir())
	store.currentPlatformFunc = func() (string, string) { return "linux", "amd64" }
	store.rustLinkerFunc = func(goos, goarch string) (string, error) { return "/usr/bin/cc", nil }
	// Seed an existing healthy go-sdk and go-lsp pair (legacy host-verified LSP without recorded SDK).
	createFakeGoSDKLayout(t, store.stackDir("go-sdk"), true)
	createFakeGoplsLayout(t, store.stackDir("go-lsp"))
	writeToolchainStateFile(t, store, map[string]toolchainState{
		"go-sdk": {Installed: "1.27.5", Revision: "rev-old", Verified: true, ProbeVersion: "1.27.5", PlatformOS: "linux", PlatformArch: "amd64", HealthCheckedAt: time.Now().UTC().Format(time.RFC3339)},
		"go-lsp": {Installed: "v0.25.0", Revision: "rev-lsp", Verified: true, ProbeVersion: "v0.25.0", PlatformOS: "linux", PlatformArch: "amd64", HealthCheckedAt: time.Now().UTC().Format(time.RFC3339)},
	})
	archive := fakeGoSDKArchive(t, "go version go1.27.5 linux/amd64", false)
	sum := sha256.Sum256(archive)
	setTestGoSDKPin(t, pinnedAsset{
		Platform: "linux/amd64", Name: "go1.27.5.linux-amd64.tar.gz",
		URL: "https://go.dev/dl/test-revalidate-go-sdk.tar.gz", SHA256: hex.EncodeToString(sum[:]), Size: int64(len(archive)),
	})
	store.httpClient = staticHTTPResponse(archive)

	store.sdkRevalidateFunc = func(ctx context.Context, sdkStack, sdkDir, depStack, depVersion string) error {
		if sdkStack != "go-sdk" || depStack != "go-lsp" || depVersion != "v0.25.0" {
			t.Fatalf("unexpected revalidation args: %s %s %s %s", sdkStack, sdkDir, depStack, depVersion)
		}
		return errors.New("simulated incompatible LSP probe")
	}
	if _, err := store.InstallAction(ctx, "go-sdk", nil, dependency.ActionRepair); !errors.Is(err, ErrToolchainVerify) {
		t.Fatalf("expected revalidation failure, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(store.stackDir("go-sdk"), "old-marker")); err != nil {
		t.Fatalf("previous healthy SDK pair was not restored after LSP revalidation failure: %v", err)
	}
	raw, _ := os.ReadFile(store.statePath())
	if strings.Contains(string(raw), "sdkVersion") {
		t.Fatalf("dependent state changed on rolled-back SDK activation: %s", raw)
	}

	// Successful revalidation records the compatible pair and updates the dependent LSP state.
	store.sdkRevalidateFunc = func(ctx context.Context, sdkStack, sdkDir, depStack, depVersion string) error { return nil }
	if _, err := store.InstallAction(ctx, "go-sdk", nil, dependency.ActionRepair); err != nil {
		t.Fatalf("SDK repair with compatible LSP failed: %v", err)
	}
	items, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Stack == "go-lsp" {
			if it.SDKVersion != "1.27.5" || it.SDKStack != "go-sdk" || it.State != "ready" || !it.Healthy {
				t.Fatalf("expected updated compatible LSP pair, got %+v", it)
			}
		}
	}
}

func TestSDKCompatibilityMigrationAndDegradation(t *testing.T) {
	store := mustTestToolchains(t, t.TempDir())
	store.currentPlatformFunc = func() (string, string) { return "linux", "amd64" }
	store.rustLinkerFunc = func(goos, goarch string) (string, error) { return "/usr/bin/cc", nil }
	t.Setenv("MAWAM_GO_BIN", "")
	t.Setenv("MAWAM_GO_HOST_OVERRIDE", "")
	createFakeGoSDKLayout(t, store.stackDir("go-sdk"), false)
	createFakeGoplsLayout(t, store.stackDir("go-lsp"))
	base := toolchainState{Installed: "v0.25.0", Revision: "rev-lsp", Verified: true, ProbeVersion: "v0.25.0", PlatformOS: "linux", PlatformArch: "amd64"}
	states := map[string]toolchainState{
		"go-sdk": {Installed: "1.27.5", Revision: "rev-sdk", Verified: true, ProbeVersion: "1.27.5", PlatformOS: "linux", PlatformArch: "amd64"},
		"go-lsp": base,
	}
	// Legacy installation without recorded SDK version migrates non-destructively as ready.
	writeToolchainStateFile(t, store, states)
	items, _ := store.List()
	for _, it := range items {
		if it.Stack == "go-lsp" && (it.State != "ready" || !it.Healthy) {
			t.Fatalf("legacy LSP should stay ready for non-destructive migration: %+v", it)
		}
	}
	// Stale recorded SDK version surfaces truthful degraded state requiring Repair.
	stale := base
	stale.SDKStack = "go-sdk"
	stale.SDKVersion = "1.27.4"
	states["go-lsp"] = stale
	writeToolchainStateFile(t, store, states)
	items, _ = store.List()
	for _, it := range items {
		if it.Stack == "go-lsp" {
			if it.State != "unhealthy" || it.Healthy || it.SDKCompatible == nil || *it.SDKCompatible || !strings.Contains(it.BlockedReason, "changed") {
				t.Fatalf("stale SDK pair must surface truthful degraded state: %+v", it)
			}
		}
	}
	// Recording the matching SDK version restores ready state.
	match := base
	match.SDKStack = "go-sdk"
	match.SDKVersion = "1.27.5"
	states["go-lsp"] = match
	writeToolchainStateFile(t, store, states)
	items, _ = store.List()
	for _, it := range items {
		if it.Stack == "go-lsp" && (it.State != "ready" || !it.Healthy) {
			t.Fatalf("matching SDK pair should be ready: %+v", it)
		}
	}
}

// TestManagedSDKRealInstallSmoke performs real network download, digest verification,
// extraction, and native compile/link/test health checks using official SDK archives.
// Opt in explicitly with MAWAM_SDK_SMOKE=go|rust|all (never runs in routine unit suites).
func TestManagedSDKRealInstallSmoke(t *testing.T) {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("MAWAM_SDK_SMOKE")))
	if mode == "" {
		t.Skip("set MAWAM_SDK_SMOKE=go|rust|all to run real managed SDK install smoke")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	store, err := NewToolchainStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	runGo := mode == "go" || mode == "all"
	runRust := mode == "rust" || mode == "all"
	if runGo {
		item, err := store.InstallAction(ctx, "go-sdk", nil, dependency.ActionInstall)
		if err != nil {
			t.Fatalf("real go-sdk install failed: %v", err)
		}
		if item.State != "ready" || !item.Healthy || item.Installed != pinnedGoSDKVersion {
			t.Fatalf("unexpected real go-sdk item: %+v", item)
		}
		t.Logf("REAL GO SDK READY: %s (toolchain dir %s)", item.Installed, store.stackDir("go-sdk"))
	}
	if runRust {
		item, err := store.InstallAction(ctx, "rust-sdk", nil, dependency.ActionInstall)
		if err != nil {
			t.Fatalf("real rust-sdk install failed: %v", err)
		}
		if item.State != "ready" || !item.Healthy || item.Installed != pinnedRustSDKVersion {
			t.Fatalf("unexpected real rust-sdk item: %+v", item)
		}
		t.Logf("REAL RUST SDK READY: %s (toolchain dir %s)", item.Installed, store.stackDir("rust-sdk"))
	}
}

func TestSDKReconcileRestoresVerifiedBackupAndCleansStaging(t *testing.T) {
	stateDir := t.TempDir()
	root := filepath.Join(stateDir, "toolchains")
	target := filepath.Join(root, "go-sdk")
	backup := filepath.Join(root, ".backup-go-sdk-old")
	createFakeGoSDKLayout(t, backup, true)
	if err := writeRevisionMetaAtomic(backup, pinnedGoSDKVersion, nil, "rev-old", true, pinnedGoSDKVersion, "2026-12-28T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	// Simulate an interrupted activation: target missing, backup healthy, uncommitted staging left behind.
	staging := filepath.Join(root, ".staging-go-sdk-crashed")
	if err := os.MkdirAll(filepath.Join(staging, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeToolchainStateFile(t, &ToolchainStore{dir: stateDir}, map[string]toolchainState{
		"go-sdk": {Installed: pinnedGoSDKVersion, Verified: true, ProbeVersion: pinnedGoSDKVersion, Revision: "rev-new"},
	})
	restarted, err := NewToolchainStore(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(staging); !os.IsNotExist(err) {
		t.Fatalf("interrupted staging directory was not cleaned: %v", err)
	}
	if info, err := os.Stat(filepath.Join(target, "bin", "go")); err != nil || info.IsDir() {
		t.Fatalf("verified SDK backup was not restored to active path: %v", err)
	}
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Fatalf("restored backup was not consumed: %v", err)
	}
	m, err := restarted.load()
	if err != nil || m["go-sdk"].Revision != "rev-old" || !m["go-sdk"].Verified {
		t.Fatalf("state not reconciled to restored backup: %+v err=%v", m["go-sdk"], err)
	}
	items, err := restarted.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Stack == "go-sdk" && (it.State != "ready" || !it.Healthy || it.Installed != pinnedGoSDKVersion) {
			t.Fatalf("restored Go SDK not reported ready: %+v", it)
		}
	}
}
