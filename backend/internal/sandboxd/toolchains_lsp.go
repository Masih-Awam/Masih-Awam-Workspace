package sandboxd

import (
	"bufio"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
)

func isLSPStack(stack string) bool {
	return stack == "ts-lsp" || stack == "rust-lsp" || stack == "go-lsp"
}

func (s *ToolchainStore) stageLSPToolchain(ctx context.Context, stack, targetVer string) (string, string, error) {
	switch stack {
	case "ts-lsp":
		return s.stageTypeScriptLSP(ctx, targetVer)
	case "rust-lsp":
		return s.stageRustAnalyzerLSP(ctx, targetVer)
	case "go-lsp":
		return s.stageGoplsLSP(ctx, targetVer)
	default:
		return "", "", ErrUnknownToolchain
	}
}

func (s *ToolchainStore) installRustAnalyzerLSP(ctx context.Context) error {
	staging, _, err := s.stageRustAnalyzerLSP(ctx, rustAnalyzerVersion)
	if err == nil {
		_ = os.RemoveAll(staging)
	}
	return err
}

func (s *ToolchainStore) installGoplsLSP(ctx context.Context) error {
	staging, _, err := s.stageGoplsLSP(ctx, pinnedGoplsVersion)
	if err == nil {
		_ = os.RemoveAll(staging)
	}
	return err
}

func (s *ToolchainStore) ensureManagedNode(ctx context.Context) error {
	if s.IsInstalled("nodejs") {
		return nil
	}
	_, err := s.InstallWithProfiles(ctx, "nodejs", nil)
	return err
}

func boundedCommand(ctx context.Context, timeout time.Duration, name string, args []string, env []string, dir string) (string, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if env != nil {
		cmd.Env = env
	}
	contain(cmd)
	var out limitedBuffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return strings.TrimSpace(out.String()), err
}

// ---- Rust Analyzer ----

func (s *ToolchainStore) stageRustAnalyzerLSP(ctx context.Context, targetVer string) (string, string, error) {
	goos, goarch := s.currentPlatform()
	if goos == "" {
		goos, goarch = "linux", "amd64"
	}
	asset, err := rustAnalyzerAsset(goos, goarch)
	if err != nil {
		return "", "", err
	}
	dependency.ReportPhase(ctx, dependency.PhasePreflight)
	if _, _, _, _, err := s.resolveRustSDKForLSP(ctx); err != nil {
		return "", "", err
	}
	dependency.ReportPhase(ctx, dependency.PhaseSource)
	dependency.ReportEvent(ctx, "info", fmt.Sprintf("Rust Analyzer %s release %s asset %s", targetVer, rustAnalyzerReleaseTag, asset.Name))
	toolchainsRoot := filepath.Join(s.dir, "toolchains")
	stagingDir := filepath.Join(toolchainsRoot, ".staging-rust-lsp-"+randHex(6))
	binDir := filepath.Join(stagingDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = removeAllForce(stagingDir)
		}
	}()
	tmpF, err := scratchTempFile(s, "rust-analyzer-*")
	if err != nil {
		return "", "", err
	}
	tmpPath := tmpF.Name()
	_ = tmpF.Close()
	defer func() { _ = os.Remove(tmpPath) }()
	dependency.ReportPhase(ctx, dependency.PhaseDownload)
	if err := downloadPinnedAsset(ctx, s.downloadHTTPClient(), asset, tmpPath, maxLSPBinaryBytes); err != nil {
		return "", "", err
	}
	dependency.ReportPhase(ctx, dependency.PhaseChecksum)
	dependency.ReportEvent(ctx, "info", "Verified SHA-256 for "+asset.Name)
	dependency.ReportPhase(ctx, dependency.PhaseExtract)
	binName := rustAnalyzerBinaryName()
	if strings.HasSuffix(strings.ToLower(asset.Name), ".zip") {
		if err := extractZipArchive(tmpPath, binDir, 0, maxLSPBinaryBytes); err != nil {
			return "", "", err
		}
		_ = os.Remove(filepath.Join(binDir, "rust_analyzer.pdb"))
		if _, statErr := os.Stat(filepath.Join(binDir, binName)); statErr != nil {
			entries, _ := os.ReadDir(binDir)
			for _, entry := range entries {
				if entry.IsDir() {
					cand := filepath.Join(binDir, entry.Name(), binName)
					if info, serr := os.Stat(cand); serr == nil && !info.IsDir() {
						if rerr := os.Rename(cand, filepath.Join(binDir, binName)); rerr != nil {
							return "", "", rerr
						}
						_ = removeAllForce(filepath.Join(binDir, entry.Name()))
						break
					}
				}
			}
		}
	} else if err := extractGzipBinaryBounded(tmpPath, filepath.Join(binDir, binName), maxLSPBinaryBytes); err != nil {
		return "", "", err
	}
	dependency.ReportPhase(ctx, dependency.PhaseHealth)
	if err := s.verifyRustAnalyzer(ctx, stagingDir, targetVer); err != nil {
		return "", "", err
	}
	revID := "rev-" + randHex(6)
	if err := s.writeRevisionMeta(stagingDir, targetVer, nil, revID, true, targetVer, nowRFC3339()); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	committed = true
	return stagingDir, revID, nil
}

func extractGzipBinaryBounded(src, dst string, maxBytes int64) error {
	f, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("%w: open gzip: %v", ErrToolchainExtract, err)
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(bufio.NewReader(f))
	if err != nil {
		return fmt.Errorf("%w: invalid gzip archive: %v", ErrToolchainExtract, err)
	}
	defer func() { _ = gz.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	n, copyErr := io.Copy(out, io.LimitReader(gz, maxBytes+1))
	closeErr := out.Close()
	if copyErr != nil {
		return fmt.Errorf("%w: %v", ErrToolchainExtract, copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("%w: %v", ErrToolchainStateWrite, closeErr)
	}
	if n > maxBytes {
		return fmt.Errorf("%w: extracted binary exceeded %d bytes", ErrToolchainExtractUnsafe, maxBytes)
	}
	return nil
}

func checkRustPrerequisites(ctx context.Context) error {
	rustc, err := exec.LookPath("rustc")
	if err != nil {
		return fmt.Errorf("%w: rustc not found; install a Rust toolchain with rust-src before installing Rust Analyzer", ErrMissingPrerequisite)
	}
	cargo, err := exec.LookPath("cargo")
	if err != nil {
		return fmt.Errorf("%w: cargo not found; install a Rust toolchain with rust-src before installing Rust Analyzer", ErrMissingPrerequisite)
	}
	env := rustHostSafeEnv(os.TempDir())
	rustcOut, err := boundedCommand(ctx, 10*time.Second, rustc, []string{"--version"}, env, "")
	if err != nil {
		return fmt.Errorf("%w: rustc --version failed: %v", ErrMissingPrerequisite, err)
	}
	cargoOut, err := boundedCommand(ctx, 10*time.Second, cargo, []string{"--version"}, env, "")
	if err != nil {
		return fmt.Errorf("%w: cargo --version failed: %v", ErrMissingPrerequisite, err)
	}
	rv := parseVersionTriplet(rustcOut)
	cv := parseVersionTriplet(cargoOut)
	if rv == "" || cv == "" {
		return fmt.Errorf("%w: cannot parse rustc/cargo version output", ErrMissingPrerequisite)
	}
	if majorMinor(rv) != majorMinor(cv) {
		return fmt.Errorf("%w: rustc %s and cargo %s do not match", ErrMissingPrerequisite, rv, cv)
	}
	sysrootOut, err := boundedCommand(ctx, 10*time.Second, rustc, []string{"--print", "sysroot"}, env, "")
	if err != nil || strings.TrimSpace(sysrootOut) == "" {
		return fmt.Errorf("%w: rustc --print sysroot failed", ErrMissingPrerequisite)
	}
	rustSrc := filepath.Join(strings.TrimSpace(sysrootOut), "lib", "rustlib", "src", "rust", "library")
	if info, statErr := os.Stat(rustSrc); statErr != nil || !info.IsDir() {
		return fmt.Errorf("%w: Rust rust-src component is missing from %s; install it (for example rustup component add rust-src) and retry", ErrMissingPrerequisite, strings.TrimSpace(sysrootOut))
	}
	return nil
}

func parseVersionTriplet(output string) string {
	re := regexp.MustCompile(`(\d+\.\d+\.\d+)`)
	m := re.FindStringSubmatch(output)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func majorMinor(v string) string {
	parts := strings.Split(v, ".")
	if len(parts) < 2 {
		return v
	}
	return parts[0] + "." + parts[1]
}

func rustHostSafeEnv(tmpDir string) []string {
	var pathParts []string
	for _, tool := range []string{"rustc", "cargo"} {
		if p, err := exec.LookPath(tool); err == nil {
			pathParts = append(pathParts, filepath.Dir(p))
		}
	}
	env := []string{"PATH=" + sandboxPathEnv(pathParts...)}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		env = append(env, "HOME="+home)
		if runtime.GOOS == "windows" {
			env = append(env, "USERPROFILE="+home)
		}
		if _, stErr := os.Stat(filepath.Join(home, ".rustup")); stErr == nil {
			env = append(env, "RUSTUP_HOME="+filepath.Join(home, ".rustup"))
		}
		if _, stErr := os.Stat(filepath.Join(home, ".cargo")); stErr == nil {
			env = append(env, "CARGO_HOME="+filepath.Join(home, ".cargo"))
		}
	}
	for _, key := range []string{"RUSTUP_HOME", "CARGO_HOME"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			env = append(env, key+"="+v)
		}
	}
	if tmpDir == "" {
		tmpDir = os.TempDir()
	}
	if runtime.GOOS == "windows" {
		sysRoot := os.Getenv("SystemRoot")
		if sysRoot != "" {
			env = append(env, "SystemRoot="+sysRoot, "WINDIR="+sysRoot, "COMSPEC="+filepath.Join(sysRoot, "System32", "cmd.exe"))
		}
	}
	env = append(env, "TMPDIR="+tmpDir, "TEMP="+tmpDir, "TMP="+tmpDir, "LANG=C.UTF-8", "NO_COLOR=1")
	return uniqueEnv(env)
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func uniqueEnv(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, entry := range in {
		key := entry
		if idx := strings.Index(entry, "="); idx > 0 {
			key = entry[:idx]
		}
		if seen[key] {
			// Later explicit values win.
			for i := range out {
				if strings.HasPrefix(out[i], key+"=") {
					out[i] = entry
					break
				}
			}
			continue
		}
		seen[key] = true
		out = append(out, entry)
	}
	return out
}

func parseRustAnalyzerVersion(output string) (string, bool) {
	re := regexp.MustCompile(`(?m)\brust-analyzer\s+(\d+\.\d+\.\d+)(?:-standalone)?\b`)
	m := re.FindStringSubmatch(output)
	if len(m) < 2 {
		re2 := regexp.MustCompile(`(?m)\bv?(\d+\.\d+\.\d+)(?:-standalone)?\b`)
		m = re2.FindStringSubmatch(output)
		if len(m) < 2 {
			return "", false
		}
	}
	return m[1], true
}

func resolveRustSysroot(ctx context.Context) (string, error) {
	rustc, err := exec.LookPath("rustc")
	if err != nil {
		return "", fmt.Errorf("%w: rustc not found; install a Rust toolchain with rust-src", ErrMissingPrerequisite)
	}
	out, err := boundedCommand(ctx, 10*time.Second, rustc, []string{"--print", "sysroot"}, rustHostSafeEnv(os.TempDir()), "")
	if err != nil || strings.TrimSpace(out) == "" {
		return "", fmt.Errorf("%w: rustc --print sysroot failed", ErrMissingPrerequisite)
	}
	sysroot := strings.TrimSpace(out)
	if info, err := os.Stat(filepath.Join(sysroot, "lib", "rustlib", "src", "rust", "library")); err != nil || !info.IsDir() {
		return "", fmt.Errorf("%w: Rust rust-src component is missing from %s", ErrMissingPrerequisite, sysroot)
	}
	return sysroot, nil
}

func (s *ToolchainStore) verifyRustAnalyzer(ctx context.Context, dir, expected string) error {
	return s.verifyRustAnalyzerWithSDK(ctx, dir, expected)
}

func (s *ToolchainStore) verifyRustAnalyzerWithSDK(ctx context.Context, dir, expected string) error {
	sysroot, rustc, cargo, target, err := s.resolveRustSDKForLSP(ctx)
	if err != nil {
		return err
	}
	return s.verifyRustAnalyzerWithConfig(ctx, dir, expected, sysroot, rustc, cargo, target)
}

func (s *ToolchainStore) verifyRustAnalyzerWithConfig(ctx context.Context, dir, expected, sysroot, rustc, cargo, target string) error {
	bin := filepath.Join(dir, "bin", rustAnalyzerBinaryName())
	if info, err := os.Stat(bin); err != nil || info.IsDir() {
		return fmt.Errorf("%w: rust-analyzer binary missing", ErrToolchainVerify)
	}
	linker, lErr := findRustLinker(s.currentPlatformOS(), s.currentPlatformArch())
	linkerDir := ""
	if lErr == nil {
		linkerDir = filepath.Dir(linker)
	}
	_, tmp, cleanup, err := prepareProbeDirs()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	defer cleanup()
	probeHome := filepath.Join(tmp, "home")
	if err := os.MkdirAll(probeHome, 0o700); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	ensurePlatformHomeDirs(probeHome)
	cargoHome := filepath.Join(tmp, "cargo")
	if err := os.MkdirAll(cargoHome, 0o700); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	pathDirs := []string{filepath.Join(sysroot, "bin")}
	if linkerDir != "" {
		pathDirs = append(pathDirs, linkerDir)
	}
	if runtime.GOOS != "windows" {
		pathDirs = append(pathDirs, "/usr/bin", "/bin")
	}
	env := []string{"PATH=" + sandboxPathEnv(pathDirs...)}
	env = append(env, platformRuntimeEnv(probeHome, tmp)...)
	env = append(env,
		"LANG=C.UTF-8", "NO_COLOR=1",
		"RUST_SRC_PATH="+filepath.Join(sysroot, "lib", "rustlib", "src", "rust", "library"),
		"CARGO_HOME="+cargoHome,
		"RUSTUP_HOME="+filepath.Join(probeHome, ".rustup-disabled"),
		"CARGO_NET_OFFLINE=true",
		"RUSTC="+rustc,
		"CARGO="+cargo,
	)
	env = uniqueEnv(env)
	out, err := boundedCommand(ctx, 10*time.Second, bin, []string{"--version"}, env, dir)
	if err != nil {
		return fmt.Errorf("%w: rust-analyzer --version failed: %v (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	got, ok := parseRustAnalyzerVersion(out)
	if !ok || got != strings.TrimPrefix(expected, "v") {
		return fmt.Errorf("%w: rust-analyzer version %q does not match reviewed %s", ErrToolchainVerify, got, expected)
	}
	probeDir := filepath.Join(tmp, "rust-lsp-probe")
	if err := os.MkdirAll(probeDir, 0o700); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	modName := "example.com/mawam-probe"
	probeErr := runLSPProbe(ctx, lspProbeSpec{
		Command: bin, Args: nil, Env: env, TmpDir: tmp, WorkDir: probeDir,
		ReadPaths: []string{dir, sysroot},
		Language:  "rust", File: "main.rs",
		Content: "fn main() {\n    let value: i32 = \"not a number\";\n    let _ = value;\n}\n",
		Extra: map[string]string{
			"Cargo.toml": "[package]\nname = \"probe\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
		},
		Timeout: 90 * time.Second,
	})
	_ = modName
	if probeErr != nil {
		return probeErr
	}
	_ = target
	return nil
}

func (s *ToolchainStore) currentPlatformOS() string {
	goos, _ := s.currentPlatform()
	return goos
}

func (s *ToolchainStore) currentPlatformArch() string {
	_, goarch := s.currentPlatform()
	return goarch
}
