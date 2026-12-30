package sandboxd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
)

// runSDKProbeIsolated executes one compile/link/test/run health probe inside the
// strict OS isolation boundary (network denied, writable probe directory only,
// explicit read-only SDK/linker roots, resource limits). It fails closed when the
// strict sandbox is unavailable unless an explicit test seam is installed.
func (s *ToolchainStore) runSDKProbeIsolated(ctx context.Context, key, workDir string, extraRead []string, timeout time.Duration, bin string, args, env []string) (string, error) {
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(probeCtx, bin, args...)
	cmd.Dir = workDir
	cmd.Env = env
	var out limitedBuffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	tmpDir := filepath.Join(workDir, ".tmp")
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return "", fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	contain(cmd)
	caps := DetectCapabilities()
	strictRequired := requireOSSandbox()
	if strictRequired && !caps.StrictReady() {
		return "", fmt.Errorf("%w: strict OS sandbox policy is active by default and requires bwrap, Linux Landlock, or macOS sandbox-exec (active driver: %s)", ErrToolchainIsolationRequired, caps.ActiveDriver)
	}
	opts := SandboxOptions{
		ExtraReadPaths:  append([]string(nil), extraRead...),
		TmpDir:          tmpDir,
		ReadOnlyWorkDir: false,
		IsolateNet:      true,
		Limits:          toolchainInstallLimits(),
		Driver:          caps.ActiveDriver,
	}
	if s.sdkProbeIsolationFunc != nil {
		cleanup, err := s.sdkProbeIsolationFunc(probeCtx, key, workDir, cmd, opts)
		if err != nil {
			return "", fmt.Errorf("%w: %v", ErrToolchainIsolationRequired, err)
		}
		if cleanup != nil {
			defer cleanup()
		}
	} else {
		cleanup, err := prepareIsolatedWorkloadWithOptions(key, workDir, cmd, opts)
		if err != nil {
			if strictRequired || !caps.StrictReady() {
				return "", fmt.Errorf("%w: %v", ErrToolchainIsolationRequired, err)
			}
			// Explicit operator-relaxed policy only: retain process containment.
		} else if cleanup != nil {
			defer cleanup()
		}
	}
	runErr := cmd.Run()
	return strings.TrimSpace(out.String()), runErr
}

func (s *ToolchainStore) verifyGoSDK(ctx context.Context, dir, expected, goos, goarch string) error {
	dir = filepath.Clean(dir)
	if !hasGoSDKLayout(dir, goos, goarch) {
		return fmt.Errorf("%w: Go SDK layout is incomplete", ErrToolchainVerify)
	}
	goBin := filepath.Join(dir, "bin", stackExe(goos, "go"))
	gofmtBin := filepath.Join(dir, "bin", stackExe(goos, "gofmt"))
	_, tmp, cleanup, err := prepareProbeDirs()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	defer cleanup()
	probeDir := filepath.Join(tmp, "go-probe")
	home := filepath.Join(probeDir, ".home")
	cacheRoot := filepath.Join(probeDir, ".cache")
	for _, d := range []string{"", home, filepath.Join(cacheRoot, "gocache"), filepath.Join(cacheRoot, "gopath"), filepath.Join(cacheRoot, "gomodcache"), filepath.Join(probeDir, ".tmp")} {
		if d == "" {
			continue
		}
		if err := os.MkdirAll(d, 0o700); err != nil {
			return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
		}
	}
	env := goSDKProbeEnv(dir, home, filepath.Join(probeDir, ".tmp"), filepath.Join(cacheRoot, "gocache"), filepath.Join(cacheRoot, "gopath"), filepath.Join(cacheRoot, "gomodcache"))
	// Host-side trusted distribution inspection (version/sysroot identity).
	out, err := boundedCommand(ctx, 20*time.Second, goBin, []string{"version"}, env, dir)
	if err != nil {
		return fmt.Errorf("%w: go version failed: %v (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	re := regexp.MustCompile(`go version go(\d+\.\d+(?:\.\d+)?)`)
	m := re.FindStringSubmatch(out)
	if len(m) < 2 || m[1] != expected {
		return fmt.Errorf("%w: Go SDK version %q does not match reviewed %s", ErrToolchainVerify, out, expected)
	}
	gorootOut, err := boundedCommand(ctx, 20*time.Second, goBin, []string{"env", "GOROOT"}, env, dir)
	if err != nil || strings.TrimSpace(gorootOut) == "" {
		return fmt.Errorf("%w: go env GOROOT failed: %v", ErrToolchainVerify, err)
	}
	wantGOROOT, _ := filepath.EvalSymlinks(dir)
	gotGOROOT, _ := filepath.EvalSymlinks(strings.TrimSpace(gorootOut))
	if !platformPathsEqual(wantGOROOT, gotGOROOT) {
		return fmt.Errorf("%w: Go SDK reports GOROOT %q, expected %q", ErrToolchainVerify, strings.TrimSpace(gorootOut), dir)
	}
	// Runtime readiness probe: compile, link, execute, and test under strict isolation.
	if err := os.WriteFile(filepath.Join(probeDir, "go.mod"), []byte("module example.com/sdkprobe\n\ngo 1.22\n"), 0o600); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	mainSrc := "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"sdk-ok\") }\n"
	if err := os.WriteFile(filepath.Join(probeDir, "main.go"), []byte(mainSrc), 0o600); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	if err := os.WriteFile(filepath.Join(probeDir, "main_test.go"), []byte("package main\n\nimport \"testing\"\n\nfunc TestProbe(t *testing.T) { if 1+1 != 2 { t.Fatal(\"bad\") } }\n"), 0o600); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	readRoots := []string{dir}
	if out, err := s.runSDKProbeIsolated(ctx, "go-sdk-gofmt", probeDir, readRoots, 30*time.Second, gofmtBin, []string{"-l", "main.go"}, env); err != nil || strings.TrimSpace(out) != "" {
		return fmt.Errorf("%w: gofmt health check failed in strict isolation: %w (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	binOut := filepath.Join(probeDir, "probe-bin")
	if goos == "windows" {
		binOut += ".exe"
	}
	if out, err := s.runSDKProbeIsolated(ctx, "go-sdk-build", probeDir, readRoots, 90*time.Second, goBin, []string{"build", "-o", binOut, "."}, env); err != nil {
		return fmt.Errorf("%w: managed Go build failed in strict isolation: %w (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	runEnv := []string{"LANG=C.UTF-8"}
	if goos == "windows" {
		runEnv = append(runEnv, platformRuntimeEnv(filepath.Join(probeDir, ".home"), filepath.Join(probeDir, ".tmp"))...)
	}
	if out, err := s.runSDKProbeIsolated(ctx, "go-sdk-run", probeDir, readRoots, 30*time.Second, binOut, nil, runEnv); err != nil || strings.TrimSpace(out) != "sdk-ok" {
		return fmt.Errorf("%w: built Go probe binary failed in strict isolation: %w (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	if out, err := s.runSDKProbeIsolated(ctx, "go-sdk-test", probeDir, readRoots, 90*time.Second, goBin, []string{"test", "./..."}, env); err != nil {
		return fmt.Errorf("%w: managed Go test failed in strict isolation: %w (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	return nil
}

func (s *ToolchainStore) verifyRustSDK(ctx context.Context, dir, expected, target, goos, goarch string) error {
	dir = filepath.Clean(dir)
	if !hasRustSDKLayout(dir, goos, goarch) {
		return fmt.Errorf("%w: Rust SDK layout is incomplete", ErrToolchainVerify)
	}
	suffix := ""
	if goos == "windows" {
		suffix = ".exe"
	}
	rustc := filepath.Join(dir, "bin", "rustc"+suffix)
	cargo := filepath.Join(dir, "bin", "cargo"+suffix)
	rustfmt := filepath.Join(dir, "bin", "rustfmt"+suffix)
	clippy := filepath.Join(dir, "bin", "clippy-driver"+suffix)
	linker, err := s.rustLinker(goos, goarch)
	if err != nil {
		return err
	}
	_, tmp, cleanup, err := prepareProbeDirs()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	defer cleanup()
	probeDir := filepath.Join(tmp, "rust-probe")
	home := filepath.Join(probeDir, ".home")
	cargoHome := filepath.Join(probeDir, ".cargo")
	for _, d := range []string{probeDir, home, cargoHome, filepath.Join(probeDir, ".tmp")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
		}
	}
	env := rustSDKEnvWithLinker(dir, home, filepath.Join(probeDir, ".tmp"), cargoHome, linker)
	// Host-side trusted distribution inspection (version/sysroot identity).
	out, err := boundedCommand(ctx, 20*time.Second, rustc, []string{"--version"}, env, dir)
	if err != nil {
		return fmt.Errorf("%w: rustc --version failed: %v (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	if parseRustcVersion(out) != expected {
		return fmt.Errorf("%w: rustc version %q does not match reviewed %s", ErrToolchainVerify, out, expected)
	}
	out, err = boundedCommand(ctx, 20*time.Second, cargo, []string{"--version"}, env, dir)
	if err != nil {
		return fmt.Errorf("%w: cargo --version failed: %v (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	if parseRustcVersion(out) != expected {
		return fmt.Errorf("%w: cargo version output %q does not match reviewed %s", ErrToolchainVerify, out, expected)
	}
	out, err = boundedCommand(ctx, 20*time.Second, rustc, []string{"--print", "sysroot"}, env, dir)
	if err != nil || strings.TrimSpace(out) == "" {
		return fmt.Errorf("%w: rustc --print sysroot failed: %v", ErrToolchainVerify, err)
	}
	wantSysroot, _ := filepath.EvalSymlinks(dir)
	gotSysroot, _ := filepath.EvalSymlinks(strings.TrimSpace(out))
	if !platformPathsEqual(wantSysroot, gotSysroot) {
		return fmt.Errorf("%w: Rust SDK reports sysroot %q, expected %q", ErrToolchainVerify, strings.TrimSpace(out), dir)
	}
	if out, err := boundedCommand(ctx, 20*time.Second, rustfmt, []string{"--version"}, env, dir); err != nil || !strings.Contains(strings.ToLower(out), "rustfmt") {
		return fmt.Errorf("%w: rustfmt version check failed: %v (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	if out, err := boundedCommand(ctx, 20*time.Second, clippy, []string{"--version"}, env, dir); err != nil || !strings.Contains(strings.ToLower(out), "clippy") {
		return fmt.Errorf("%w: clippy version check failed: %v (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	mainSrc := "fn main() { println!(\"sdk-ok\"); }\n\n#[test]\nfn probe_works() { assert_eq!(2 + 2, 4); }\n"
	if err := os.WriteFile(filepath.Join(probeDir, "main.rs"), []byte(mainSrc), 0o600); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	readRoots := append([]string{dir}, linker.ReadOnlyDirs...)
	// Runtime readiness probe: compile, link, execute, and test under strict isolation.
	binOut := filepath.Join(probeDir, "probe-bin"+suffix)
	if out, err := s.runSDKProbeIsolated(ctx, "rust-sdk-build", probeDir, readRoots, 90*time.Second, rustc, []string{"--edition", "2021", "main.rs", "-o", binOut}, env); err != nil {
		return fmt.Errorf("%w: managed rustc compile/link failed in strict isolation (target %s): %w (%s)", ErrToolchainVerify, target, err, dependency.SanitizeText(out))
	}
	runEnv := []string{"LANG=C.UTF-8"}
	if goos == "windows" {
		runEnv = append(runEnv, platformRuntimeEnv(home, filepath.Join(probeDir, ".tmp"))...)
	}
	if out, err := s.runSDKProbeIsolated(ctx, "rust-sdk-run", probeDir, readRoots, 30*time.Second, binOut, nil, runEnv); err != nil || strings.TrimSpace(out) != "sdk-ok" {
		return fmt.Errorf("%w: built Rust probe binary failed in strict isolation: %w (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	testOut := filepath.Join(probeDir, "probe-tests"+suffix)
	if out, err := s.runSDKProbeIsolated(ctx, "rust-sdk-test-link", probeDir, readRoots, 90*time.Second, rustc, []string{"--edition", "2021", "--test", "main.rs", "-o", testOut}, env); err != nil {
		return fmt.Errorf("%w: managed rustc test link failed in strict isolation: %w (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	if out, err := s.runSDKProbeIsolated(ctx, "rust-sdk-test-run", probeDir, readRoots, 30*time.Second, testOut, nil, runEnv); err != nil {
		return fmt.Errorf("%w: managed Rust probe tests failed in strict isolation: %w (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	return nil
}

func parseRustcVersion(out string) string {
	re := regexp.MustCompile(`(?:rustc|cargo)\s+(\d+\.\d+\.\d+)`)
	m := re.FindStringSubmatch(out)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
