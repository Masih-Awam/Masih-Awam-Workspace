package sandboxd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
)

func (s *ToolchainStore) stageTypeScriptLSP(ctx context.Context, targetVer string) (string, string, error) {
	dependency.ReportPhase(ctx, dependency.PhasePreflight)
	if targetVer != pinnedTSLSPVersion {
		return "", "", fmt.Errorf("%w: TypeScript LSP target %s is not the reviewed %s", ErrTrustPinMissing, targetVer, pinnedTSLSPVersion)
	}
	if len(tsLSPPackageJSON) == 0 || len(tsLSPPackageLock) == 0 {
		return "", "", fmt.Errorf("%w: reviewed TypeScript LSP manifest is missing", ErrTrustPinMissing)
	}
	if err := s.ensureManagedNode(ctx); err != nil {
		return "", "", err
	}
	dependency.ReportPhase(ctx, dependency.PhaseSource)
	dependency.ReportEvent(ctx, "info", fmt.Sprintf("Installing TypeScript Language Server %s with pinned TypeScript %s", pinnedTSLSPVersion, pinnedTSVersion))
	toolchainsRoot := filepath.Join(s.dir, "toolchains")
	stagingDir := filepath.Join(toolchainsRoot, ".staging-ts-lsp-"+randHex(6))
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = removeAllForce(stagingDir)
		}
	}()
	if err := s.runReviewedNpmCI(ctx, stagingDir, s.stackDir("nodejs"), tsLSPPackageJSON, tsLSPPackageLock, "ts-lsp"); err != nil {
		return "", "", err
	}
	if err := s.verifyNodePackageVersion(stagingDir, "typescript-language-server", pinnedTSLSPVersion); err != nil {
		return "", "", err
	}
	if err := s.verifyNodePackageVersion(stagingDir, "typescript", pinnedTSVersion); err != nil {
		return "", "", err
	}
	dependency.ReportPhase(ctx, dependency.PhaseHealth)
	if err := verifyTypeScriptLSP(ctx, stagingDir, s.stackDir("nodejs"), targetVer); err != nil {
		return "", "", err
	}
	revID := "rev-" + randHex(6)
	if err := s.writeRevisionMeta(stagingDir, targetVer, nil, revID, true, targetVer, nowRFC3339()); err != nil {
		return "", "", fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	committed = true
	return stagingDir, revID, nil
}

func verifyTypeScriptLSP(ctx context.Context, dir, nodeStackDir, expected string) error {
	if err := packageVersionCheck(dir, "typescript-language-server", pinnedTSLSPVersion); err != nil {
		return err
	}
	if err := packageVersionCheck(dir, "typescript", pinnedTSVersion); err != nil {
		return err
	}
	// Resolve the atomic Node.js revision symlink so the sandbox read path uses the real
	// revision directory and never tries to create bind mounts through a sandbox-only symlink.
	if resolvedNodeStack, resolveErr := filepath.EvalSymlinks(nodeStackDir); resolveErr == nil {
		nodeStackDir = resolvedNodeStack
	}
	nodeBin := nodeStackBinary(nodeStackDir)
	cli := filepath.Join(dir, "node_modules", "typescript-language-server", "lib", "cli.mjs")
	if info, err := os.Stat(cli); err != nil || info.IsDir() {
		return fmt.Errorf("%w: typescript-language-server entrypoint missing", ErrToolchainVerify)
	}
	if info, err := os.Stat(nodeBin); err != nil || info.IsDir() {
		return fmt.Errorf("%w: managed Node.js binary missing", ErrToolchainVerify)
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
	nodeBinDir := filepath.Dir(nodeBin)
	env := newProbeEnv(probeHome, tmp, nodeBinDir, "NO_COLOR=1", "NODE_OPTIONS=--max-old-space-size=512")
	out, runErr := boundedCommand(ctx, 15*time.Second, nodeBin, []string{cli, "--version"}, env, dir)
	if runErr != nil {
		return fmt.Errorf("%w: typescript-language-server --version failed: %v (%s)", ErrToolchainVerify, runErr, dependency.SanitizeText(out))
	}
	got := parseVersionFromText(out)
	if got != expected {
		return fmt.Errorf("%w: typescript-language-server version %q does not match reviewed %s", ErrToolchainVerify, got, expected)
	}
	// Actual LSP initialize + TypeScript diagnostic + shutdown using the managed tsserver.
	probeErr := runLSPProbe(ctx, lspProbeSpec{
		Command:   nodeBin,
		Args:      []string{cli, "--stdio"},
		Env:       env,
		TmpDir:    tmp,
		ReadPaths: []string{dir, nodeStackDir},
		Language:  "typescript",
		File:      "index.ts",
		Content:   "const probeValue: number = \"not a number\";\nconst ok: string = probeValue;\n",
		Extra: map[string]string{
			"tsconfig.json": `{"compilerOptions":{"target":"ES2022","module":"ESNext","strict":true,"noEmit":true},"include":["index.ts"]}`,
		},
		RequireDiagnostic: true,
		Timeout:           90 * time.Second,
	})
	if probeErr != nil {
		return probeErr
	}
	return nil
}

func packageVersionCheck(dir, pkg, want string) error {
	got := readPackageVersion(filepath.Join(dir, "node_modules", filepath.FromSlash(pkg), "package.json"))
	if got != want {
		return fmt.Errorf("%w: %s package version %q does not match reviewed %s", ErrToolchainVerify, pkg, got, want)
	}
	return nil
}

func parseVersionFromText(text string) string {
	re := regexp.MustCompile(`(\d+\.\d+\.\d+)`)
	if m := re.FindStringSubmatch(text); len(m) >= 2 {
		return m[1]
	}
	return ""
}
