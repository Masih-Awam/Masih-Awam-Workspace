package sandboxd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func r74WriteFakeGoToolchain(t *testing.T, script string) (bin, goroot string) {
	t.Helper()
	goroot = t.TempDir()
	if err := os.MkdirAll(filepath.Join(goroot, "src", "runtime"), 0o755); err != nil {
		t.Fatal(err)
	}
	binDir := filepath.Join(goroot, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	bin = filepath.Join(binDir, "go")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, goroot
}

func TestProvisioningAndLSPProbeFailClosedByDefault(t *testing.T) {
	t.Setenv("SANDBOX_DRIVER", "basic")
	t.Setenv("WORKLOAD_REQUIRE_OS_SANDBOX", "")
	t.Setenv("WORKLOAD_ALLOW_UNSAFE_BASIC", "")

	workDir := t.TempDir()
	cacheDir := t.TempDir()
	for _, online := range []bool{true, false} {
		cmd := exec.Command("true")
		if _, err := applyProvisioningIsolation(workDir, cacheDir, "", nil, online, cmd); !errors.Is(err, ErrToolchainIsolationRequired) {
			t.Fatalf("default strict provisioning isolation (online=%v) must fail closed, got %v", online, err)
		}
	}
	if err := runLSPProbe(context.Background(), lspProbeSpec{
		Command: "true",
		WorkDir: workDir,
		TmpDir:  cacheDir,
		Timeout: 5 * time.Second,
	}); !errors.Is(err, ErrToolchainIsolationRequired) {
		t.Fatalf("LSP health probe must fail closed under default strict isolation, got %v", err)
	}
}

func TestTrustedGoCompilerIdentityAndPermissions(t *testing.T) {
	const goodScript = `#!/bin/sh
case "$1" in
  version) echo "go version go1.27.4 linux/amd64" ;;
  env) echo "$GOROOT" ;;
  *) exit 2 ;;
esac
`
	bin, goroot := r74WriteFakeGoToolchain(t, goodScript)
	sum, err := fileSHA256(bin)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MAWAM_GO_BIN", bin)
	t.Setenv("GOROOT", "")
	t.Setenv("MAWAM_GO_BIN_SHA256", sum)

	resolved, gotRoot, out, gotSum, err := resolveTrustedGo(context.Background())
	if err != nil {
		t.Fatalf("valid trusted Go rejected: %v", err)
	}
	if resolved != bin || gotRoot != goroot || gotSum != sum || !strings.Contains(out, "go1.27.4") {
		t.Fatalf("unexpected resolved Go identity: bin=%q root=%q sum=%q out=%q", resolved, gotRoot, gotSum, out)
	}

	// PATH is never consulted when an explicit path is configured, and explicit failures do not fall back.
	t.Setenv("PATH", filepath.Join(t.TempDir(), "bin"))
	t.Setenv("MAWAM_GO_BIN_SHA256", "")
	t.Setenv("MAWAM_GO_BIN", filepath.Join(t.TempDir(), "missing", "bin", "go"))
	if _, _, _, _, err := resolveTrustedGo(context.Background()); !errors.Is(err, ErrMissingPrerequisite) {
		t.Fatalf("missing explicit Go path must fail with prerequisite error, got %v", err)
	}

	// A pinned SHA mismatch and malformed pin fail closed.
	t.Setenv("MAWAM_GO_BIN", bin)
	t.Setenv("MAWAM_GO_BIN_SHA256", strings.Repeat("0", 64))
	if _, _, _, _, err := resolveTrustedGo(context.Background()); !errors.Is(err, ErrMissingPrerequisite) {
		t.Fatalf("SHA pin mismatch must fail, got %v", err)
	}
	t.Setenv("MAWAM_GO_BIN_SHA256", "not-a-sha")
	if _, _, _, _, err := resolveTrustedGo(context.Background()); !errors.Is(err, ErrInvalidChecksumManifest) {
		t.Fatalf("malformed SHA pin must fail validation, got %v", err)
	}
	t.Setenv("MAWAM_GO_BIN_SHA256", "")

	// Group/world-writable compiler or GOROOT is rejected.
	for _, mode := range []os.FileMode{0o775, 0o757} {
		if err := os.Chmod(bin, mode); err != nil {
			t.Fatal(err)
		}
		if _, _, _, _, err := resolveTrustedGo(context.Background()); !errors.Is(err, ErrMissingPrerequisite) {
			t.Fatalf("mode %o compiler must be rejected, got %v", mode, err)
		}
	}
	if err := os.Chmod(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(goroot, 0o775); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := resolveTrustedGo(context.Background()); !errors.Is(err, ErrMissingPrerequisite) {
		t.Fatalf("group-writable GOROOT must be rejected, got %v", err)
	}
	if err := os.Chmod(goroot, 0o755); err != nil {
		t.Fatal(err)
	}
	if findTrustedGoCandidate() == "" {
		t.Fatal("structurally valid explicit Go candidate should be discoverable")
	}

	// An older compiler is rejected even with a valid layout and digest.
	oldScript := strings.Replace(goodScript, "go1.27.4", "go1.20.0", 1)
	if err := os.WriteFile(bin, []byte(oldScript), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := resolveTrustedGo(context.Background()); !errors.Is(err, ErrMissingPrerequisite) {
		t.Fatalf("old Go compiler must be rejected, got %v", err)
	}
}

func TestOfflineGoBuildAndLSPProbeNetworkIsolation(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("OS network isolation test requires Linux bwrap or macOS sandbox-exec")
	}
	t.Setenv("SANDBOX_DRIVER", "")
	t.Setenv("WORKLOAD_REQUIRE_OS_SANDBOX", "true")
	t.Setenv("WORKLOAD_ALLOW_UNSAFE_BASIC", "")
	caps := detectOSCapabilities(DriverAuto)
	if !caps.NetworkIsolation {
		t.Skip("active OS sandbox does not provide network isolation in this environment")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	hostPort := strings.TrimPrefix(srv.URL, "http://")

	script := fmt.Sprintf(`#!/bin/bash
if bash -c 'exec 3<>/dev/tcp/%s' 2>/dev/null; then
  echo net=open > net.txt
else
  echo net=closed > net.txt
fi
printf '%%s\n' "$*" > args.txt
exit 0
`, hostPort)

	// runIsolatedGo must use the network namespace for offline stages (proxyOff=true).
	stateDir := t.TempDir()
	stagingDir := filepath.Join(stateDir, "staging")
	tmpRoot := filepath.Join(stagingDir, ".provision")
	for _, d := range []string{"home", "tmp", "gopath", "gomodcache", "gocache"} {
		if err := os.MkdirAll(filepath.Join(tmpRoot, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	store, err := NewToolchainStore(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	goBin, goroot := r74WriteFakeGoToolchain(t, script)
	if _, err := store.runIsolatedGo(context.Background(), goBin, goroot, stagingDir, tmpRoot, true, "build", "-mod=readonly", "-o", "gopls", "golang.org/x/tools/gopls"); err != nil {
		t.Fatalf("offline isolated fake Go build failed: %v", err)
	}
	netBytes, err := os.ReadFile(filepath.Join(stagingDir, "net.txt"))
	if err != nil || strings.TrimSpace(string(netBytes)) != "net=closed" {
		t.Fatalf("offline gopls build was not network-isolated: %q err=%v", string(netBytes), err)
	}
	argsBytes, _ := os.ReadFile(filepath.Join(stagingDir, "args.txt"))
	if !strings.Contains(string(argsBytes), "build -mod=readonly") {
		t.Fatalf("unexpected fake Go invocation: %q", string(argsBytes))
	}

	// The LSP health probe must also run with network isolation and bounded cleanup.
	probeWork := t.TempDir()
	probeTmp := filepath.Join(probeWork, "tmp")
	if err := os.MkdirAll(probeTmp, 0o700); err != nil {
		t.Fatal(err)
	}
	probeScript := filepath.Join(goroot, "bin", "fake-lsp")
	if err := os.WriteFile(probeScript, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	err = runLSPProbe(context.Background(), lspProbeSpec{
		Command:   probeScript,
		WorkDir:   probeWork,
		TmpDir:    probeTmp,
		ReadPaths: []string{goroot},
		Env:       []string{"PATH=/usr/bin:/bin"},
		Timeout:   5 * time.Second,
	})
	if err == nil {
		t.Fatal("fake LSP script does not speak LSP and must fail the probe")
	}
	probeNet, readErr := os.ReadFile(filepath.Join(probeWork, "net.txt"))
	if readErr != nil || strings.TrimSpace(string(probeNet)) != "net=closed" {
		t.Fatalf("LSP health probe was not network-isolated: %q err=%v", string(probeNet), readErr)
	}
}
