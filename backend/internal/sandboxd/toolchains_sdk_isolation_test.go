package sandboxd

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeIsolationGoFakeSDK(t *testing.T, dir, marker string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "src", "runtime"), 0o755); err != nil {
		t.Fatal(err)
	}
	toolDir := filepath.Join(dir, "pkg", "tool", "linux_amd64")
	if err := os.MkdirAll(toolDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"compile", "link", "asm"} {
		if err := os.WriteFile(filepath.Join(toolDir, tool), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	goScript := `#!/bin/sh
case "$1" in
  version) echo "go version go1.27.5 linux/amd64" ;;
  env) echo "$GOROOT" ;;
  build)
    prev=""; out=""
    for a in "$@"; do
      if [ "$prev" = "-o" ]; then out="$a"; fi
      prev="$a"
    done
    printf '#!/bin/sh\necho sdk-ok\n' > "$out"
    chmod +x "$out"
    ;;
  test) exit 0 ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(dir, "bin", "go"), []byte(goScript), 0o755); err != nil {
		t.Fatal(err)
	}
	gofmtScript := "#!/bin/sh\ntouch " + marker + "\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "bin", "gofmt"), []byte(gofmtScript), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestSDKProbeFailsClosedWhenStrictIsolationUnavailable(t *testing.T) {
	if runtimeIsWindowsForTest() {
		t.Skip("fake POSIX shell toolchain")
	}
	t.Setenv("SANDBOX_DRIVER", "basic")
	t.Setenv("WORKLOAD_REQUIRE_OS_SANDBOX", "true")
	t.Setenv("WORKLOAD_ALLOW_UNSAFE_BASIC", "")
	dir := t.TempDir()
	marker := filepath.Join(t.TempDir(), "gofmt-ran")
	writeIsolationGoFakeSDK(t, dir, marker)
	store := mustTestToolchains(t, t.TempDir())
	err := store.verifyGoSDK(context.Background(), dir, "1.27.5", "linux", "amd64")
	if !errors.Is(err, ErrToolchainIsolationRequired) {
		t.Fatalf("expected fail-closed ErrToolchainIsolationRequired, got %v", err)
	}
	if _, statErr := os.Stat(marker); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("gofmt executed despite strict isolation denial: %v", statErr)
	}
}

func TestSDKProbeIsolationOptionsAndCommandConstruction(t *testing.T) {
	if runtimeIsWindowsForTest() {
		t.Skip("fake POSIX shell toolchain")
	}
	dir := t.TempDir()
	marker := filepath.Join(t.TempDir(), "gofmt-ran")
	writeIsolationGoFakeSDK(t, dir, marker)
	store := mustTestToolchains(t, t.TempDir())
	type captured struct {
		key     string
		workDir string
		args    []string
		env     []string
		opts    SandboxOptions
		cmdDir  string
	}
	var calls []captured
	store.sdkProbeIsolationFunc = func(ctx context.Context, key, workDir string, cmd *exec.Cmd, opts SandboxOptions) (func(), error) {
		calls = append(calls, captured{
			key: key, workDir: workDir, args: append([]string(nil), cmd.Args...),
			env: append([]string(nil), cmd.Env...), opts: opts, cmdDir: cmd.Dir,
		})
		return func() {}, nil
	}
	if err := store.verifyGoSDK(context.Background(), dir, "1.27.5", "linux", "amd64"); err != nil {
		t.Fatalf("verifyGoSDK with test isolation seam failed: %v", err)
	}
	if len(calls) < 4 {
		t.Fatalf("expected isolated gofmt/build/run/test probes, got %d calls", len(calls))
	}
	seen := map[string]bool{}
	for _, call := range calls {
		if !call.opts.IsolateNet {
			t.Fatalf("%s probe did not deny network: %+v", call.key, call.opts)
		}
		if call.opts.ReadOnlyWorkDir {
			t.Fatalf("%s probe workdir must be writable for build artifacts: %+v", call.key, call.opts)
		}
		if call.opts.Limits.MemoryMB <= 0 || call.opts.Limits.CPUSeconds <= 0 {
			t.Fatalf("%s probe missing resource bounds: %+v", call.key, call.opts.Limits)
		}
		if !strings.Contains(strings.Join(call.opts.ExtraReadPaths, "\n"), dir) {
			t.Fatalf("%s probe missing explicit SDK read root: %v", call.key, call.opts.ExtraReadPaths)
		}
		if call.cmdDir != call.workDir || !strings.HasPrefix(call.workDir, os.TempDir()) {
			t.Fatalf("%s probe workdir mismatch: cmdDir=%q workDir=%q", call.key, call.cmdDir, call.workDir)
		}
		if call.key != "go-sdk-run" {
			env := strings.Join(call.env, "\n")
			for _, required := range []string{"GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local", "GOWORK=off", "CGO_ENABLED=0", "GOROOT=" + dir} {
				if !strings.Contains(env, required) {
					t.Fatalf("%s probe env missing %s: %v", call.key, required, call.env)
				}
			}
		}
		seen[call.key] = true
		if call.key == "go-sdk-gofmt" && !(len(call.args) >= 3 && call.args[1] == "-l" && call.args[2] == "main.go") {
			t.Fatalf("unexpected gofmt probe args: %v", call.args)
		}
		if call.key == "go-sdk-build" {
			joined := strings.Join(call.args, " ")
			if !strings.Contains(joined, "build -o ") || !strings.Contains(joined, "probe-bin") {
				t.Fatalf("unexpected build probe args: %v", call.args)
			}
		}
		if call.key == "go-sdk-test" && !(len(call.args) >= 3 && call.args[len(call.args)-2] == "test" && call.args[len(call.args)-1] == "./...") {
			t.Fatalf("unexpected test probe args: %v", call.args)
		}
	}
	for _, want := range []string{"go-sdk-gofmt", "go-sdk-build", "go-sdk-run", "go-sdk-test"} {
		if !seen[want] {
			t.Fatalf("missing isolated probe %s (seen=%v)", want, seen)
		}
	}
}

func TestManagedComponentIdentityDetectsTamperSymlinkAndMissingMetadata(t *testing.T) {
	dir := t.TempDir()
	createFakeGoSDKLayout(t, dir, false)
	components, err := computeComponentDigests("go-sdk", dir, "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyStackComponentsForPlatform("go-sdk", dir, components, "linux", "amd64"); err != nil {
		t.Fatalf("valid component identity rejected: %v", err)
	}
	if err := verifyStackComponentsForPlatform("go-sdk", dir, nil, "linux", "amd64"); err == nil {
		t.Fatal("missing legacy component metadata must fail closed")
	}
	// Tampered binary fails digest verification.
	goPath := filepath.Join(dir, "bin", "go")
	if err := os.WriteFile(goPath, []byte("#!/bin/sh\necho tampered\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := verifyStackComponentsForPlatform("go-sdk", dir, components, "linux", "amd64"); err == nil {
		t.Fatal("tampered binary must fail persisted identity verification")
	}
	// Restore original content, then replace with symlink to another file.
	if err := os.WriteFile(goPath, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Components were computed from original layout with exit 0 script; recreate valid state.
	components, err = computeComponentDigests("go-sdk", dir, "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "real-go")
	if err := os.WriteFile(target, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(goPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, goPath); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if err := verifyStackComponentsForPlatform("go-sdk", dir, components, "linux", "amd64"); err == nil {
		t.Fatal("symlinked component binary must be rejected")
	}
}

func TestWindowsManagedComponentPathsUseExeNames(t *testing.T) {
	goPaths := requiredComponentPaths("go-sdk", "windows", "amd64")
	wantGo := []string{"bin/go.exe", "bin/gofmt.exe", "pkg/tool/windows_amd64/compile.exe", "pkg/tool/windows_amd64/link.exe", "pkg/tool/windows_amd64/asm.exe"}
	if strings.Join(goPaths, ",") != strings.Join(wantGo, ",") {
		t.Fatalf("unexpected Windows Go SDK required paths: %v", goPaths)
	}
	rustPaths := requiredComponentPaths("rust-sdk", "windows", "amd64")
	for _, p := range rustPaths {
		if !strings.HasSuffix(p, ".exe") {
			t.Fatalf("Windows Rust component path missing .exe: %v", rustPaths)
		}
	}
	if !strings.HasSuffix(requiredComponentPaths("go-lsp", "windows", "amd64")[0], "gopls.exe") || !strings.HasSuffix(requiredComponentPaths("rust-lsp", "windows", "amd64")[0], "rust-analyzer.exe") {
		t.Fatal("Windows LSP component paths must use .exe")
	}
}

func runtimeIsWindowsForTest() bool {
	return os.PathSeparator == '\\'
}
