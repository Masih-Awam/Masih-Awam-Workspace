package sandboxd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
)

func resolveTrustedGo(ctx context.Context) (string, string, string, error) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		return "", "", "", fmt.Errorf("%w: Go compiler prerequisite not found (requires Go %s+); install Go and retry", ErrMissingPrerequisite, minGoplsGoVersion)
	}
	if resolved, evalErr := filepath.EvalSymlinks(goBin); evalErr == nil {
		goBin = resolved
	}
	out, err := boundedCommand(ctx, 10*time.Second, goBin, []string{"version"}, []string{"PATH=" + filepath.Dir(goBin) + ":/usr/bin:/bin", "GOTOOLCHAIN=local", "LANG=C.UTF-8"}, "")
	if err != nil {
		return "", "", "", fmt.Errorf("%w: go version failed: %v", ErrMissingPrerequisite, err)
	}
	re := regexp.MustCompile(`go(\d+)\.(\d+)(?:\.(\d+))?`)
	m := re.FindStringSubmatch(out)
	if len(m) < 3 {
		return "", "", "", fmt.Errorf("%w: cannot parse Go compiler version output", ErrMissingPrerequisite)
	}
	cmp, ok := compareNumericSemver(m[1]+"."+m[2], strings.Join(strings.SplitN(minGoplsGoVersion, ".", 3)[:2], "."))
	if !ok || cmp < 0 {
		return "", "", "", fmt.Errorf("%w: Go %s.%s is older than required Go %s for gopls %s", ErrMissingPrerequisite, m[1], m[2], minGoplsGoVersion, pinnedGoplsVersion)
	}
	goroot, err := boundedCommand(ctx, 10*time.Second, goBin, []string{"env", "GOROOT"}, []string{"PATH=" + filepath.Dir(goBin) + ":/usr/bin:/bin", "GOTOOLCHAIN=local", "LANG=C.UTF-8"}, "")
	if err != nil || strings.TrimSpace(goroot) == "" {
		return "", "", "", fmt.Errorf("%w: go env GOROOT failed", ErrMissingPrerequisite)
	}
	return goBin, strings.TrimSpace(goroot), out, nil
}

func goProvisionEnv(goBin, goroot, homeDir, tmpDir, gopath, gomodcache, gocache string, proxyOff bool) []string {
	path := filepath.Dir(goBin) + ":/usr/bin:/bin"
	goproxy := "https://proxy.golang.org"
	gosumdb := "sum.golang.org"
	if proxyOff {
		goproxy = "off"
		gosumdb = "off"
	}
	env := []string{
		"PATH=" + path,
		"HOME=" + homeDir,
		"TMPDIR=" + tmpDir,
		"TEMP=" + tmpDir,
		"TMP=" + tmpDir,
		"LANG=C.UTF-8",
		"NO_COLOR=1",
		"GOROOT=" + goroot,
		"GOTOOLCHAIN=local",
		"GOWORK=off",
		"GOFLAGS=-mod=readonly",
		"CGO_ENABLED=0",
		"GOPROXY=" + goproxy,
		"GOSUMDB=" + gosumdb,
		"GONOPROXY=",
		"GONOSUMDB=",
		"GOPRIVATE=",
		"GOINSECURE=",
		"GOPATH=" + gopath,
		"GOMODCACHE=" + gomodcache,
		"GOCACHE=" + gocache,
	}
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
	cleanup, err := applyProvisioningIsolation(stagingDir, filepath.Join(tmpRoot, "tmp"), "", []string{filepath.Dir(goBin), goroot}, cmd)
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
	goBin, goroot, goVersionOut, err := resolveTrustedGo(ctx)
	if err != nil {
		return "", "", err
	}
	dependency.ReportEvent(ctx, "info", "Using verified Go compiler prerequisite: "+dependency.SanitizeText(goVersionOut))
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
	out, runErr = s.runIsolatedGo(ctx, goBin, goroot, stagingDir, tmpRoot, false, "mod", "verify")
	if runErr != nil {
		dependency.ReportEvent(ctx, "error", "go mod verify failed: "+boundOutput(out))
		return "", "", depErr(dependency.CodeChecksumMismatch, dependency.PhaseChecksum,
			"Go module checksum verification failed for the reviewed gopls module graph.",
			"Retry the operation; if it persists, inspect the provisioning logs.", true, fmt.Errorf("%w: %s", runErr, boundOutput(out)))
	}
	dependency.ReportEvent(ctx, "info", "Verified gopls module graph with go.sum and sum.golang.org.")
	// Offline build from the verified module cache.
	out, runErr = s.runIsolatedGo(ctx, goBin, goroot, stagingDir, tmpRoot, true, "build", "-mod=readonly", "-trimpath", "-o", filepath.Join(stagingDir, "bin", "gopls"), "golang.org/x/tools/gopls")
	if runErr != nil {
		dependency.ReportEvent(ctx, "error", "go build failed: "+boundOutput(out))
		return "", "", depErr(dependency.CodeDependencyInstallFailed, dependency.PhaseDependencies,
			"Building gopls from the verified Go module cache failed.",
			"Review the operation log and retry.", true, fmt.Errorf("%w: %s", runErr, boundOutput(out)))
	}
	dependency.ReportPhase(ctx, dependency.PhaseHealth)
	if err := verifyGoBinaryMetadata(ctx, goBin, filepath.Join(stagingDir, "bin", "gopls"), targetVer); err != nil {
		return "", "", err
	}
	if err := verifyGopls(ctx, stagingDir, targetVer); err != nil {
		return "", "", err
	}
	_ = removeAllForce(tmpRoot)
	revID := "rev-" + randHex(6)
	if err := writeRevisionMeta(stagingDir, targetVer, nil, revID, true, targetVer, nowRFC3339()); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	committed = true
	return stagingDir, revID, nil
}

func verifyGoBinaryMetadata(ctx context.Context, goBin, binPath, expected string) error {
	out, err := boundedCommand(ctx, 15*time.Second, goBin, []string{"version", "-m", binPath}, []string{"PATH=" + filepath.Dir(goBin) + ":/usr/bin:/bin", "GOTOOLCHAIN=local", "GOWORK=off"}, filepath.Dir(binPath))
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

func verifyGopls(ctx context.Context, dir, expected string) error {
	bin := filepath.Join(dir, "bin", "gopls")
	if info, err := os.Stat(bin); err != nil || info.IsDir() {
		return fmt.Errorf("%w: gopls binary missing", ErrToolchainVerify)
	}
	out, err := boundedCommand(ctx, 10*time.Second, bin, []string{"version"}, []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8", "NO_COLOR=1"}, dir)
	if err != nil {
		return fmt.Errorf("%w: gopls version failed: %v (%s)", ErrToolchainVerify, err, dependency.SanitizeText(out))
	}
	re := regexp.MustCompile(`gopls\s+(v\d+\.\d+\.\d+)`)
	m := re.FindStringSubmatch(out)
	if len(m) < 2 || m[1] != expected {
		return fmt.Errorf("%w: gopls version %q does not match reviewed %s", ErrToolchainVerify, out, expected)
	}
	goBin, goroot, _, err := resolveTrustedGo(ctx)
	if err != nil {
		return err
	}
	home, tmp, cleanup, err := prepareProbeDirs()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	defer cleanup()
	probeTemp, err := os.MkdirTemp(tmp, "gopls-work-*")
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainVerify, err)
	}
	env := goProvisionEnv(goBin, goroot, home, probeTemp, filepath.Join(probeTemp, "gopath"), filepath.Join(probeTemp, "gomodcache"), filepath.Join(probeTemp, "gocache"), true)
	probeErr := runLSPProbe(ctx, lspProbeSpec{
		Command:  bin,
		Args:     []string{"serve"},
		Env:      env,
		Language: "go",
		File:     "main.go",
		Content:  "package main\n\nfunc main() {\n\tvar value int = \"not a number\"\n\t_ = value\n}\n",
		Extra: map[string]string{
			"go.mod": "module example.com/mawam-probe\n\ngo 1.27.0\n",
		},
		RequireDiagnostic: true,
		Timeout:           45 * time.Second,
	})
	if probeErr != nil {
		return probeErr
	}
	return nil
}

var _ = errors.Is
