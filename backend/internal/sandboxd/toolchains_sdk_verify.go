package sandboxd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
)

func verifyGoSDK(ctx context.Context, dir, expected, goos, goarch string) error {
	dir = filepath.Clean(dir)
	if !hasGoSDKLayout(dir, goos, goarch) {
		return fmt.Errorf("%w: Go SDK layout is incomplete", ErrToolchainVerify)
	}
	goBin := filepath.Join(dir, "bin", "go"+map[bool]string{true: ".exe"}[goos == "windows"])
	gofmtBin := filepath.Join(dir, "bin", "gofmt"+map[bool]string{true: ".exe"}[goos == "windows"])
	_, tmp, cleanup, err := prepareProbeDirs()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	defer cleanup()
	home := filepath.Join(tmp, "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	cacheRoot := filepath.Join(tmp, "gocache")
	for _, sub := range []string{"gocache", "gopath", "gomodcache"} {
		if err := os.MkdirAll(filepath.Join(cacheRoot, sub), 0o700); err != nil {
			return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
		}
	}
	env := goSDKProbeEnv(dir, home, tmp, filepath.Join(cacheRoot, "gocache"), filepath.Join(cacheRoot, "gopath"), filepath.Join(cacheRoot, "gomodcache"))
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
	// Minimal offline compile + link + test with the managed SDK (no network, CGO disabled).
	probeDir := filepath.Join(tmp, "go-probe")
	if err := os.MkdirAll(probeDir, 0o700); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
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
	if out, err := boundedCommand(ctx, 30*time.Second, gofmtBin, []string{"-l", "main.go"}, env, probeDir); err != nil || strings.TrimSpace(out) != "" {
		return fmt.Errorf("%w: gofmt health check failed: %v (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	binOut := filepath.Join(tmp, "probe-bin")
	if out, err := boundedCommand(ctx, 90*time.Second, goBin, []string{"build", "-o", binOut, "."}, env, probeDir); err != nil {
		return fmt.Errorf("%w: managed Go build failed: %v (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	if out, err := boundedCommand(ctx, 30*time.Second, binOut, nil, []string{"LANG=C.UTF-8"}, probeDir); err != nil || strings.TrimSpace(out) != "sdk-ok" {
		return fmt.Errorf("%w: built Go probe binary failed: %v (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	if out, err := boundedCommand(ctx, 90*time.Second, goBin, []string{"test", "./..."}, env, probeDir); err != nil {
		return fmt.Errorf("%w: managed Go test failed: %v (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	return nil
}

func verifyRustSDK(ctx context.Context, dir, expected, target, goos, goarch string) error {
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
	linker, err := findRustLinker(goos, goarch)
	if err != nil {
		return err
	}
	_, tmp, cleanup, err := prepareProbeDirs()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	defer cleanup()
	home := filepath.Join(tmp, "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	cargoHome := filepath.Join(tmp, "cargo")
	if err := os.MkdirAll(cargoHome, 0o700); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	env := rustSDKEnv(dir, home, tmp, cargoHome, filepath.Dir(linker))
	out, err := boundedCommand(ctx, 20*time.Second, rustc, []string{"--version"}, env, dir)
	if err != nil {
		return fmt.Errorf("%w: rustc --version failed: %v (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	rv := parseRustcVersion(out)
	if rv != expected {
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
	probeDir := filepath.Join(tmp, "rust-probe")
	if err := os.MkdirAll(probeDir, 0o700); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	mainSrc := "fn main() { println!(\"sdk-ok\"); }\n\n#[test]\nfn probe_works() { assert_eq!(2 + 2, 4); }\n"
	if err := os.WriteFile(filepath.Join(probeDir, "main.rs"), []byte(mainSrc), 0o600); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	binOut := filepath.Join(probeDir, "probe-bin"+suffix)
	if out, err := boundedCommand(ctx, 90*time.Second, rustc, []string{"--edition", "2021", "main.rs", "-o", binOut}, env, probeDir); err != nil {
		return fmt.Errorf("%w: managed rustc compile/link failed (target %s): %v (%s)", ErrToolchainVerify, target, err, dependency.SanitizeText(out))
	}
	if out, err := boundedCommand(ctx, 30*time.Second, binOut, nil, []string{"LANG=C.UTF-8"}, probeDir); err != nil || strings.TrimSpace(out) != "sdk-ok" {
		return fmt.Errorf("%w: built Rust probe binary failed: %v (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	testOut := filepath.Join(probeDir, "probe-tests"+suffix)
	if out, err := boundedCommand(ctx, 90*time.Second, rustc, []string{"--edition", "2021", "--test", "main.rs", "-o", testOut}, env, probeDir); err != nil {
		return fmt.Errorf("%w: managed rustc test link failed: %v (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	if out, err := boundedCommand(ctx, 30*time.Second, testOut, nil, []string{"LANG=C.UTF-8"}, probeDir); err != nil {
		return fmt.Errorf("%w: managed Rust probe tests failed: %v (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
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
