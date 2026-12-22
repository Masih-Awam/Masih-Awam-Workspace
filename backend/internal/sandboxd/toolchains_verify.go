package sandboxd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ErrToolchainVerify indicates that one or more core toolchain binaries are missing or failed health checks.
var ErrToolchainVerify = errors.New("toolchain health verification failed")

type coreToolCheck struct {
	name string
	rel  string
}

var nodeCoreTools = []coreToolCheck{
	{name: "node", rel: filepath.Join("runtime", "bin", "node")},
	{name: "tsc", rel: filepath.Join("node_modules", ".bin", "tsc")},
	{name: "biome", rel: filepath.Join("node_modules", ".bin", "biome")},
	{name: "vitest", rel: filepath.Join("node_modules", ".bin", "vitest")},
}

// hasAllNodeCoreBinaries reports whether all 4 core Node.js toolchain executables
// (node, tsc, biome, vitest) exist on disk under stackRoot as non-directory files.
func hasAllNodeCoreBinaries(stackRoot string) bool {
	for _, tool := range nodeCoreTools {
		info, err := os.Stat(filepath.Join(stackRoot, tool.rel))
		if err != nil || info.IsDir() {
			return false
		}
	}
	return true
}

// verifyNodeJSStaging executes `--version` against all 4 core tools (node, tsc, biome, vitest)
// inside stagingDir with a bounded timeout and minimal sanitized environment before activation (MA-16).
func verifyNodeJSStaging(ctx context.Context, stagingDir string) error {
	if !hasAllNodeCoreBinaries(stagingDir) {
		return fmt.Errorf("%w: one or more core binaries (node, tsc, biome, vitest) missing in %s", ErrToolchainVerify, stagingDir)
	}

	tmpHome, err := os.MkdirTemp("", "mawam-tc-verify-*")
	if err != nil {
		return fmt.Errorf("%w: create verify home: %w", ErrToolchainVerify, err)
	}
	defer func() { _ = os.RemoveAll(tmpHome) }()

	runtimeBinDir := filepath.Join(stagingDir, "runtime", "bin")
	env := []string{
		"PATH=" + runtimeBinDir + ":/usr/local/bin:/usr/bin:/bin",
		"HOME=" + tmpHome,
		"NPM_CONFIG_IGNORE_SCRIPTS=true",
		"NODE_OPTIONS=--max-old-space-size=512",
		"NO_COLOR=1",
	}

	for _, tool := range nodeCoreTools {
		toolPath := filepath.Join(stagingDir, tool.rel)
		toolCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		cmd := exec.CommandContext(toolCtx, toolPath, "--version")
		cmd.Dir = stagingDir
		cmd.Env = env
		contain(cmd)

		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out

		runErr := cmd.Run()
		cancel()
		output := strings.TrimSpace(out.String())
		if runErr != nil {
			return fmt.Errorf("%w: %s --version failed: %w (%s)", ErrToolchainVerify, tool.name, runErr, output)
		}
		if output == "" {
			return fmt.Errorf("%w: %s --version returned empty output", ErrToolchainVerify, tool.name)
		}
		if tool.name == "node" && !strings.HasPrefix(output, "v") {
			return fmt.Errorf("%w: unexpected node --version output %q", ErrToolchainVerify, output)
		}
	}
	return nil
}
