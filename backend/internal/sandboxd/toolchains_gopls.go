package sandboxd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
)

func trustedGoCandidates() ([]string, bool) {
	if explicit := strings.TrimSpace(os.Getenv("MAWAM_GO_BIN")); explicit != "" {
		return []string{explicit}, true
	}
	var candidates []string
	if root := strings.TrimSpace(os.Getenv("GOROOT")); root != "" {
		candidates = append(candidates, filepath.Join(root, "bin", goBinaryFileName()))
	}
	roots := []string{
		"/usr/local/go",
		"/usr/lib/go",
		"/usr/lib64/go",
		"/opt/homebrew/opt/go/libexec",
		"/usr/local/opt/go/libexec",
	}
	if runtime.GOOS == "windows" {
		roots = []string{
			`C:\Program Files\Go`,
			`C:\Program Files (x86)\Go`,
		}
		if local := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); local != "" {
			roots = append(roots, filepath.Join(local, "Programs", "Go"))
		}
	}
	for _, root := range roots {
		candidates = append(candidates, filepath.Join(root, "bin", goBinaryFileName()))
	}
	return uniqueStrings(candidates), false
}

// validateTrustedGoLocationMetadata validates Go compiler path/GOROOT identity
// without executing the compiler. The executable is hashed only when the operator
// explicitly configured MAWAM_GO_BIN_SHA256 to enforce a pin.
func validateTrustedGoLocationMetadata(candidate string) (resolved, goroot string, err error) {
	if !filepath.IsAbs(candidate) {
		return "", "", fmt.Errorf("%w: Go compiler prerequisite path must be absolute (MAWAM_GO_BIN)", ErrMissingPrerequisite)
	}
	resolved, err = filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", "", fmt.Errorf("%w: resolve Go compiler: %v", ErrMissingPrerequisite, err)
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return "", "", fmt.Errorf("%w: resolve Go compiler path: %v", ErrMissingPrerequisite, err)
	}
	info, err := os.Stat(resolved)
	if err != nil || info.IsDir() {
		return "", "", fmt.Errorf("%w: Go compiler is not an executable regular file: %s", ErrMissingPrerequisite, resolved)
	}
	if err := trustedGoExecutablePermissions(resolved, info); err != nil {
		return "", "", err
	}
	base := filepath.Base(resolved)
	if !strings.EqualFold(base, goBinaryFileName()) {
		return "", "", fmt.Errorf("%w: unexpected Go compiler executable name %q", ErrMissingPrerequisite, base)
	}
	if !strings.EqualFold(filepath.Base(filepath.Dir(resolved)), "bin") {
		return "", "", fmt.Errorf("%w: Go compiler must reside in a GOROOT bin directory", ErrMissingPrerequisite)
	}
	goroot = filepath.Dir(filepath.Dir(resolved))
	if info, statErr := os.Stat(filepath.Join(goroot, "src", "runtime")); statErr != nil || !info.IsDir() {
		return "", "", fmt.Errorf("%w: Go compiler GOROOT is incomplete: %s", ErrMissingPrerequisite, goroot)
	}
	gInfo, statErr := os.Stat(goroot)
	if statErr != nil {
		return "", "", fmt.Errorf("%w: cannot inspect verified Go compiler GOROOT: %v", ErrMissingPrerequisite, statErr)
	}
	if err := trustedGoRootPermissions(goroot, gInfo); err != nil {
		return "", "", err
	}
	canonicalBin := filepath.Join(goroot, "bin", base)
	canonicalResolved, err := filepath.EvalSymlinks(canonicalBin)
	if err != nil || !platformPathsEqual(canonicalResolved, resolved) {
		return "", "", fmt.Errorf("%w: Go compiler path does not match its GOROOT/bin identity", ErrMissingPrerequisite)
	}
	return resolved, goroot, nil
}

func validateTrustedGoLocation(candidate string) (resolved, goroot, sum string, err error) {
	resolved, goroot, err = validateTrustedGoLocationMetadata(candidate)
	if err != nil {
		return "", "", "", err
	}
	sum, err = fileSHA256(resolved)
	if err != nil || len(sum) != 64 {
		return "", "", "", fmt.Errorf("%w: compute Go compiler identity: %v", ErrMissingPrerequisite, err)
	}
	if expected := strings.TrimSpace(os.Getenv("MAWAM_GO_BIN_SHA256")); expected != "" {
		if !validSHA256Hex(expected) {
			return "", "", "", fmt.Errorf("%w: MAWAM_GO_BIN_SHA256 must be a 64-char SHA-256 hex digest", ErrInvalidChecksumManifest)
		}
		if !strings.EqualFold(expected, sum) {
			return "", "", "", fmt.Errorf("%w: Go compiler SHA-256 does not match MAWAM_GO_BIN_SHA256", ErrMissingPrerequisite)
		}
	}
	return resolved, goroot, sum, nil
}

func findTrustedGoCandidate() string {
	candidates, _ := trustedGoCandidates()
	for _, candidate := range candidates {
		if resolved, _, _, err := validateTrustedGoLocation(candidate); err == nil {
			return resolved
		}
	}
	return ""
}

func validateTrustedGo(ctx context.Context, candidate string) (string, string, string, string, error) {
	resolved, goroot, sumBefore, err := validateTrustedGoLocation(candidate)
	if err != nil {
		return "", "", "", "", err
	}
	env := append([]string{"PATH=" + sandboxPathEnv(filepath.Dir(resolved))},
		platformRuntimeEnv(os.TempDir(), os.TempDir())...)
	env = append(env,
		"GOROOT="+goroot,
		"GOTOOLCHAIN=local",
		"GOWORK=off",
		"GOPROXY=off",
		"GOSUMDB=off",
		"LANG=C.UTF-8",
		"NO_COLOR=1",
	)
	out, err := boundedCommand(ctx, 10*time.Second, resolved, []string{"version"}, env, "")
	if err != nil {
		return "", "", "", "", fmt.Errorf("%w: go version failed: %v", ErrMissingPrerequisite, err)
	}
	fields := strings.Fields(strings.TrimSpace(out))
	if len(fields) < 4 || fields[0] != "go" || fields[1] != "version" {
		return "", "", "", "", fmt.Errorf("%w: unexpected Go compiler version output", ErrMissingPrerequisite)
	}
	re := regexp.MustCompile(`^go(\d+\.\d+(?:\.\d+)?)(?:[-+][^\s]+)?$`)
	m := re.FindStringSubmatch(fields[2])
	if len(m) < 2 {
		return "", "", "", "", fmt.Errorf("%w: unexpected Go compiler version output", ErrMissingPrerequisite)
	}
	gotVersion := m[1]
	parts := strings.Split(gotVersion, ".")
	if len(parts) == 2 {
		gotVersion += ".0"
	}
	cmp, ok := compareNumericSemver(gotVersion, minGoplsGoVersion)
	if !ok || cmp < 0 {
		return "", "", "", "", fmt.Errorf("%w: Go %s is older than required Go %s for gopls %s", ErrMissingPrerequisite, gotVersion, minGoplsGoVersion, pinnedGoplsVersion)
	}
	gorootOut, err := boundedCommand(ctx, 10*time.Second, resolved, []string{"env", "GOROOT"}, env, "")
	if err != nil || strings.TrimSpace(gorootOut) == "" {
		return "", "", "", "", fmt.Errorf("%w: go env GOROOT failed", ErrMissingPrerequisite)
	}
	envGoroot, err := filepath.EvalSymlinks(strings.TrimSpace(gorootOut))
	if err != nil {
		envGoroot = filepath.Clean(strings.TrimSpace(gorootOut))
	}
	if !platformPathsEqual(envGoroot, goroot) {
		return "", "", "", "", fmt.Errorf("%w: Go compiler reports GOROOT %q, expected %q", ErrMissingPrerequisite, envGoroot, goroot)
	}
	sumAfter, err := fileSHA256(resolved)
	if err != nil || sumAfter != sumBefore {
		return "", "", "", "", fmt.Errorf("%w: Go compiler executable identity changed during verification", ErrMissingPrerequisite)
	}
	return resolved, goroot, out, sumBefore, nil
}

func resolveTrustedGo(ctx context.Context) (string, string, string, string, error) {
	candidates, explicit := trustedGoCandidates()
	if len(candidates) == 0 {
		return "", "", "", "", fmt.Errorf("%w: verified Go compiler prerequisite not found (requires Go %s+); install Go or set MAWAM_GO_BIN", ErrMissingPrerequisite, minGoplsGoVersion)
	}
	var lastErr error
	for _, candidate := range candidates {
		bin, goroot, out, sum, err := validateTrustedGo(ctx, candidate)
		if err == nil {
			return bin, goroot, out, sum, nil
		}
		lastErr = err
		if explicit {
			break
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no verified Go compiler candidate found")
	}
	return "", "", "", "", lastErr
}

func goProvisionEnv(goBin, goroot, homeDir, tmpDir, gopath, gomodcache, gocache string, proxyOff bool) []string {
	ensurePlatformHomeDirs(homeDir)
	goproxy := "https://proxy.golang.org"
	gosumdb := "sum.golang.org"
	if proxyOff {
		goproxy = "off"
		gosumdb = "off"
	}
	env := []string{"PATH=" + sandboxPathEnv(filepath.Dir(goBin))}
	env = append(env, platformRuntimeEnv(homeDir, tmpDir)...)
	env = append(env,
		"LANG=C.UTF-8",
		"NO_COLOR=1",
		"GOROOT="+goroot,
		"GOTOOLCHAIN=local",
		"GOWORK=off",
		"GOFLAGS=-mod=readonly",
		"CGO_ENABLED=0",
		"GOPROXY="+goproxy,
		"GOSUMDB="+gosumdb,
		"GONOPROXY=",
		"GONOSUMDB=",
		"GOPRIVATE=",
		"GOINSECURE=",
		"GOPATH="+gopath,
		"GOMODCACHE="+gomodcache,
		"GOCACHE="+gocache,
	)
	if !proxyOff {
		if p, err := toolchainProxyForURL(mustToolchainURL("https://proxy.golang.org/")); err == nil && p != nil {
			env = append(env, "HTTPS_PROXY="+p.String(), "HTTP_PROXY="+p.String())
		}
		for _, key := range []string{"NO_PROXY", "no_proxy"} {
			if v := strings.TrimSpace(os.Getenv(key)); v != "" {
				env = append(env, key+"="+v)
			}
		}
	}
	for _, key := range []string{"SSL_CERT_FILE", "NODE_EXTRA_CA_CERTS"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" && filepath.IsAbs(v) {
			if st, err := os.Stat(v); err == nil && st.Mode().IsRegular() {
				env = append(env, key+"="+v)
			}
		}
	}
	return env
}

func (s *ToolchainStore) runIsolatedGo(ctx context.Context, goBin, goroot, stagingDir, tmpRoot string, proxyOff bool, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, goBin, args...)
	cmd.Dir = stagingDir
	cmd.Env = goProvisionEnv(goBin, goroot, filepath.Join(tmpRoot, "home"), filepath.Join(tmpRoot, "tmp"), filepath.Join(tmpRoot, "gopath"), filepath.Join(tmpRoot, "gomodcache"), filepath.Join(tmpRoot, "gocache"), proxyOff)
	var out limitedBuffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	cleanup, err := applyProvisioningIsolation(stagingDir, filepath.Join(tmpRoot, "tmp"), "", []string{filepath.Dir(goBin), goroot}, !proxyOff, cmd)
	if err != nil {
		return "", err
	}
	runErr := cmd.Run()
	cleanup()
	return strings.TrimSpace(out.String()), runErr
}

func (s *ToolchainStore) stageGoplsLSP(ctx context.Context, targetVer string) (string, string, error) {
	dependency.ReportPhase(ctx, dependency.PhasePreflight)
	if targetVer != pinnedGoplsVersion {
		return "", "", fmt.Errorf("%w: gopls target %s is not the reviewed %s", ErrTrustPinMissing, targetVer, pinnedGoplsVersion)
	}
	if len(goplsManifestGoMod) == 0 || len(goplsManifestGoSum) == 0 {
		return "", "", fmt.Errorf("%w: reviewed gopls provisioning module is missing", ErrTrustPinMissing)
	}
	goBin, goroot, goVersionOut, goHash, err := s.resolveGoSDKForLSP(ctx)
	if err != nil {
		return "", "", err
	}
	dependency.ReportEvent(ctx, "info", fmt.Sprintf("Using verified Go compiler prerequisite %s (sha256 %s): %s", goBin, goHash, dependency.SanitizeText(goVersionOut)))
	dependency.ReportPhase(ctx, dependency.PhaseSource)
	dependency.ReportEvent(ctx, "info", fmt.Sprintf("Fetching verified gopls %s Go module graph through proxy.golang.org with sum.golang.org", pinnedGoplsVersion))
	toolchainsRoot := filepath.Join(s.dir, "toolchains")
	stagingDir := filepath.Join(toolchainsRoot, ".staging-go-lsp-"+randHex(6))
	if err := os.MkdirAll(filepath.Join(stagingDir, "bin"), 0o755); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = removeAllForce(stagingDir)
		}
	}()
	if err := os.WriteFile(filepath.Join(stagingDir, "go.mod"), []byte(goplsManifestGoMod), 0o644); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	if err := os.WriteFile(filepath.Join(stagingDir, "go.sum"), []byte(goplsManifestGoSum), 0o644); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	if err := os.WriteFile(filepath.Join(stagingDir, "tools.go"), []byte("//go:build tools\n\npackage tools\n\nimport _ \"golang.org/x/tools/gopls\"\n"), 0o644); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	tmpRoot := filepath.Join(stagingDir, ".provision")
	defer func() { _ = removeAllForce(tmpRoot) }()
	for _, d := range []string{"home", "tmp", "gopath", "gomodcache", "gocache"} {
		if err := os.MkdirAll(filepath.Join(tmpRoot, d), 0o700); err != nil {
			return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
		}
	}

	dependency.ReportPhase(ctx, dependency.PhaseDependencies)
	out, runErr := s.runIsolatedGo(ctx, goBin, goroot, stagingDir, tmpRoot, false, "mod", "download", "all")
	if runErr != nil {
		dependency.ReportEvent(ctx, "error", "go mod download failed: "+boundOutput(out))
		return "", "", depErr(dependency.CodeDependencyInstallFailed, dependency.PhaseDependencies,
			"Verified gopls module download failed through proxy.golang.org.",
			"Check sandbox HTTPS egress to proxy.golang.org and sum.golang.org, then retry.", true, fmt.Errorf("%w: %s", runErr, boundOutput(out)))
	}
	dependency.ReportPhase(ctx, dependency.PhaseChecksum)
	out, runErr = s.runIsolatedGo(ctx, goBin, goroot, stagingDir, tmpRoot, true, "mod", "verify")
	if runErr != nil {
		dependency.ReportEvent(ctx, "error", "go mod verify failed: "+boundOutput(out))
		return "", "", depErr(dependency.CodeChecksumMismatch, dependency.PhaseChecksum,
			"Go module checksum verification failed for the reviewed gopls module graph.",
			"Retry the operation; if it persists, inspect the provisioning logs.", true, fmt.Errorf("%w: %s", runErr, boundOutput(out)))
	}
	dependency.ReportEvent(ctx, "info", "Verified gopls module graph with go.sum and sum.golang.org.")
	// Offline build from the verified module cache.
	goplsOut := filepath.Join(stagingDir, "bin", goplsBinaryFileName())
	out, runErr = s.runIsolatedGo(ctx, goBin, goroot, stagingDir, tmpRoot, true, "build", "-mod=readonly", "-trimpath", "-o", goplsOut, "golang.org/x/tools/gopls")
	if runErr != nil {
		dependency.ReportEvent(ctx, "error", "go build failed: "+boundOutput(out))
		return "", "", depErr(dependency.CodeDependencyInstallFailed, dependency.PhaseDependencies,
			"Building gopls from the verified Go module cache failed.",
			"Review the operation log and retry.", true, fmt.Errorf("%w: %s", runErr, boundOutput(out)))
	}
	dependency.ReportPhase(ctx, dependency.PhaseHealth)
	if err := verifyGoBinaryMetadata(ctx, goBin, goplsOut, targetVer); err != nil {
		return "", "", err
	}
	if err := verifyGoplsWithGo(ctx, stagingDir, targetVer, goBin, goroot); err != nil {
		return "", "", err
	}
	_ = removeAllForce(tmpRoot)
	revID := "rev-" + randHex(6)
	if err := s.writeRevisionMeta(stagingDir, targetVer, nil, revID, true, targetVer, nowRFC3339()); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	committed = true
	return stagingDir, revID, nil
}

func verifyGoBinaryMetadata(ctx context.Context, goBin, binPath, expected string) error {
	env := append([]string{"PATH=" + sandboxPathEnv(filepath.Dir(goBin))}, platformRuntimeEnv(os.TempDir(), os.TempDir())...)
	env = append(env, "GOTOOLCHAIN=local", "GOWORK=off")
	out, err := boundedCommand(ctx, 15*time.Second, goBin, []string{"version", "-m", binPath}, env, filepath.Dir(binPath))
	if err != nil {
		return fmt.Errorf("%w: go version -m failed: %v (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	if !strings.Contains(out, "path\tgolang.org/x/tools/gopls") && !strings.Contains(out, "path golang.org/x/tools/gopls") {
		return fmt.Errorf("%w: built binary is not golang.org/x/tools/gopls", ErrToolchainVerify)
	}
	want := strings.TrimPrefix(expected, "v")
	if !strings.Contains(out, "mod\tgolang.org/x/tools/gopls\tv"+want) && !strings.Contains(out, "mod golang.org/x/tools/gopls v"+want) {
		return fmt.Errorf("%w: built gopls module version does not match %s", ErrToolchainVerify, expected)
	}
	return nil
}

func (s *ToolchainStore) verifyGopls(ctx context.Context, dir, expected string) error {
	goBin, goroot, _, _, err := s.resolveGoSDKForLSP(ctx)
	if err != nil {
		return err
	}
	return verifyGoplsWithGo(ctx, dir, expected, goBin, goroot)
}

func verifyGoplsWithGo(ctx context.Context, dir, expected, goBin, goroot string) error {
	bin := filepath.Join(dir, "bin", goplsBinaryFileName())
	if info, err := os.Stat(bin); err != nil || info.IsDir() {
		return fmt.Errorf("%w: gopls binary missing", ErrToolchainVerify)
	}
	binEnv := append([]string{"PATH=" + sandboxPathEnv(filepath.Dir(bin))}, platformRuntimeEnv(os.TempDir(), os.TempDir())...)
	binEnv = append(binEnv, "LANG=C.UTF-8", "NO_COLOR=1")
	out, err := boundedCommand(ctx, 10*time.Second, bin, []string{"version"}, binEnv, dir)
	if err != nil {
		return fmt.Errorf("%w: gopls version failed: %v (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	re := regexp.MustCompile(`gopls\s+(v\d+\.\d+\.\d+)`)
	m := re.FindStringSubmatch(out)
	if len(m) < 2 || m[1] != expected {
		return fmt.Errorf("%w: gopls version %q does not match reviewed %s", ErrToolchainVerify, out, expected)
	}
	_, tmp, cleanup, err := prepareProbeDirs()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	defer cleanup()
	probeTemp, err := os.MkdirTemp(tmp, "gopls-work-*")
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	for _, sub := range []string{"home", "gopath", "gomodcache", "gocache"} {
		if err := os.MkdirAll(filepath.Join(probeTemp, sub), 0o700); err != nil {
			return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
		}
	}
	env := goProvisionEnv(goBin, goroot, filepath.Join(probeTemp, "home"), probeTemp, filepath.Join(probeTemp, "gopath"), filepath.Join(probeTemp, "gomodcache"), filepath.Join(probeTemp, "gocache"), true)
	probeErr := runLSPProbe(ctx, lspProbeSpec{
		Command:   bin,
		Args:      []string{"serve"},
		Env:       env,
		TmpDir:    probeTemp,
		ReadPaths: []string{dir, goroot, filepath.Dir(goBin)},
		Language:  "go",
		File:      "main.go",
		Content:   "package main\n\nfunc main() {\n\tvar value int = \"not a number\"\n\t_ = value\n}\n",
		Extra: map[string]string{
			"go.mod": "module example.com/mawam-probe\n\ngo 1.27.0\n",
		},
		RequireDiagnostic: true,
		Timeout:           90 * time.Second,
	})
	if probeErr != nil {
		return probeErr
	}
	return nil
}

var _ = errors.Is
