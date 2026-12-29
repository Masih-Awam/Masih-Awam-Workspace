package sandboxd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
)

// runReviewedNpmCI runs `npm ci --ignore-scripts` with the managed Node.js runtime, a reviewed
// package.json + lockfile, controlled HOME/TMP/cache and the existing OS isolation boundary.
func (s *ToolchainStore) runReviewedNpmCI(ctx context.Context, stagingDir, nodeStackDir string, packageJSON, packageLock []byte, label string) error {
	dependency.ReportPhase(ctx, dependency.PhaseDependencies)
	if err := os.WriteFile(filepath.Join(stagingDir, "package.json"), packageJSON, 0o644); err != nil {
		return fmt.Errorf("%w: write %s package.json: %v", ErrToolchainStateWrite, label, err)
	}
	if err := os.WriteFile(filepath.Join(stagingDir, "package-lock.json"), packageLock, 0o644); err != nil {
		return fmt.Errorf("%w: write %s lockfile: %v", ErrToolchainStateWrite, label, err)
	}
	scratchRoot := filepath.Join(s.dir, "tmp")
	if err := os.MkdirAll(scratchRoot, 0o755); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	cacheDir, err := os.MkdirTemp(scratchRoot, label+"-npm-*")
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	defer func() { _ = os.RemoveAll(cacheDir) }()
	homeDir := filepath.Join(cacheDir, "home")
	npmCacheDir := filepath.Join(cacheDir, "cache")
	if err := os.MkdirAll(homeDir, 0o700); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	if err := os.MkdirAll(npmCacheDir, 0o700); err != nil {
		return fmt.Errorf("%w: %v", ErrToolchainStateWrite, err)
	}
	nodeRuntimeDir := filepath.Join(nodeStackDir, "runtime")
	nodeBinDir := runtimeBinDir(nodeRuntimeDir)
	if !nodeRuntimeHasNpm(nodeRuntimeDir) {
		return fmt.Errorf("%w: managed Node.js npm executable is missing", ErrMissingPrerequisite)
	}
	installCtx, cancel := context.WithTimeout(ctx, 12*time.Minute)
	defer cancel()
	npmExe, npmPrefix := npmCommandSpec(nodeRuntimeDir)
	npmArgs := append(append([]string(nil), npmPrefix...), "ci", "--ignore-scripts", "--no-audit", "--no-fund")
	cmd := exec.CommandContext(installCtx, npmExe, npmArgs...)
	cmd.Dir = stagingDir
	env := buildNpmInstallEnv(nodeBinDir, homeDir, npmCacheDir, true)
	env = append(env,
		"NPM_CONFIG_REGISTRY=https://registry.npmjs.org/",
		"NPM_CONFIG_AUDIT=false",
		"NPM_CONFIG_FUND=false",
		"NPM_CONFIG_UPDATE_NOTIFIER=false",
		"NPM_CONFIG_IGNORE_SCRIPTS=true",
	)
	cmd.Env = env
	var out limitedBuffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	cleanup, isoErr := applyNpmInstallIsolation(stagingDir, cacheDir, nodeStackDir, cmd)
	if isoErr != nil {
		return isoErr
	}
	runErr := cmd.Run()
	cleanup()
	if runErr != nil {
		dependency.ReportEvent(ctx, "error", fmt.Sprintf("npm ci failed for %s: %v %s", label, runErr, boundOutput(out.String())))
		return depErr(dependency.CodeDependencyInstallFailed, dependency.PhaseDependencies,
			fmt.Sprintf("npm ci failed while installing the reviewed %s dependency lock.", label),
			"Inspect the operation log, verify registry egress, then retry.", true, fmt.Errorf("%w: %s", runErr, boundOutput(out.String())))
	}
	dependency.ReportEvent(ctx, "info", fmt.Sprintf("Installed reviewed %s dependencies with npm ci --ignore-scripts.", label))
	return nil
}

func (s *ToolchainStore) verifyNodePackageVersion(dir, pkg, want string) error {
	got := readPackageVersion(filepath.Join(dir, "node_modules", filepath.FromSlash(pkg), "package.json"))
	if got != want {
		return fmt.Errorf("%w: %s version %q does not match reviewed %s", ErrToolchainVerify, pkg, got, want)
	}
	return nil
}
