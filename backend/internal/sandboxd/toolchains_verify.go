package sandboxd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// ErrToolchainVerify indicates that one or more core toolchain binaries are missing or failed health checks.
var ErrToolchainVerify = errors.New("toolchain health verification failed")

type coreToolCheck struct {
	name string
}

var nodeCoreTools = []coreToolCheck{
	{name: "node"},
	{name: "tsc"},
	{name: "biome"},
	{name: "vitest"},
}

var (
	tscVersionRe    = regexp.MustCompile(`(?i)\bVersion\s+(\d+\.\d+\.\d+)\b`)
	biomeVersionRe  = regexp.MustCompile(`(?i)\bVersion:\s*(\d+\.\d+\.\d+)\b`)
	vitestVersionRe = regexp.MustCompile(`(?i)\bvitest/(\d+\.\d+\.\d+)\b`)
)

// hasAllNodeCoreBinaries reports whether all 4 core Node.js toolchain executables
// (node, tsc, biome, vitest) exist on disk under stackRoot as non-directory files.
func hasAllNodeCoreBinaries(stackRoot string) bool {
	if info, err := os.Stat(nodeStackBinary(stackRoot)); err != nil || info.IsDir() {
		return false
	}
	for _, tool := range []string{"tsc", "biome", "vitest"} {
		if !nodeToolOnDisk(stackRoot, tool) {
			return false
		}
	}
	return true
}

func parseAndVerifyToolVersion(toolName, output, expectedNodeVersion string) error {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return fmt.Errorf("%w: %s --version returned empty output", ErrToolchainVerify, toolName)
	}
	switch toolName {
	case "node":
		want := "v" + strings.TrimPrefix(strings.TrimSpace(expectedNodeVersion), "v")
		if expectedNodeVersion == "" {
			want = "v" + nodeJSVersion
		}
		if trimmed != want {
			return fmt.Errorf("%w: node --version got %q, want %q", ErrToolchainVerify, trimmed, want)
		}
		return nil
	case "tsc":
		want := toolchain.PinnedVersions["typescript"]
		m := tscVersionRe.FindStringSubmatch(trimmed)
		if len(m) < 2 {
			return fmt.Errorf("%w: malformed tsc --version output %q (want Version %s)", ErrToolchainVerify, trimmed, want)
		}
		if m[1] != want {
			return fmt.Errorf("%w: tsc --version got %q, want %q", ErrToolchainVerify, m[1], want)
		}
		return nil
	case "biome":
		want := toolchain.PinnedVersions["@biomejs/biome"]
		m := biomeVersionRe.FindStringSubmatch(trimmed)
		if len(m) < 2 {
			return fmt.Errorf("%w: malformed biome --version output %q (want Version: %s)", ErrToolchainVerify, trimmed, want)
		}
		if m[1] != want {
			return fmt.Errorf("%w: biome --version got %q, want %q", ErrToolchainVerify, m[1], want)
		}
		return nil
	case "vitest":
		want := toolchain.PinnedVersions["vitest"]
		m := vitestVersionRe.FindStringSubmatch(trimmed)
		if len(m) < 2 {
			return fmt.Errorf("%w: malformed vitest --version output %q (want vitest/%s)", ErrToolchainVerify, trimmed, want)
		}
		if m[1] != want {
			return fmt.Errorf("%w: vitest --version got %q, want %q", ErrToolchainVerify, m[1], want)
		}
		return nil
	default:
		return fmt.Errorf("%w: unknown core tool %q", ErrToolchainVerify, toolName)
	}
}

// verifyNodeJSStaging executes `--version` against all 4 core tools (node, tsc, biome, vitest)
// inside stagingDir with a bounded timeout and minimal sanitized environment, verifying exact
// expected versions before activation (MA-16).
func verifyNodeJSStaging(ctx context.Context, stagingDir, expectedNodeVersion string) error {
	if !hasAllNodeCoreBinaries(stagingDir) {
		return fmt.Errorf("%w: one or more core binaries (node, tsc, biome, vitest) missing in %s", ErrToolchainVerify, stagingDir)
	}

	tmpHome, err := os.MkdirTemp("", "mawam-tc-verify-*")
	if err != nil {
		return fmt.Errorf("%w: create verify home: %w", ErrToolchainVerify, err)
	}
	defer func() { _ = os.RemoveAll(tmpHome) }()
	_ = os.MkdirAll(filepath.Join(tmpHome, "AppData", "Local"), 0o700)
	_ = os.MkdirAll(filepath.Join(tmpHome, "AppData", "Roaming"), 0o700)

	runtimeBinDir := stackRuntimeBinDir(stagingDir)
	env := append(platformRuntimeEnv(tmpHome, tmpHome),
		"PATH="+sandboxPathEnv(runtimeBinDir),
		"NPM_CONFIG_IGNORE_SCRIPTS=true",
		"NODE_OPTIONS=--max-old-space-size=512",
		"NO_COLOR=1",
	)
	for _, tool := range nodeCoreTools {
		var exe string
		var args []string
		if tool.name == "node" {
			exe = nodeStackBinary(stagingDir)
			args = []string{"--version"}
		} else {
			resolvedExe, resolvedArgs, invErr := nodeToolInvocation(stagingDir, stagingDir, tool.name, "--version")
			if invErr != nil {
				return fmt.Errorf("%w: resolve %s: %v", ErrToolchainVerify, tool.name, invErr)
			}
			exe, args = resolvedExe, resolvedArgs
		}
		toolCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		cmd := exec.CommandContext(toolCtx, exe, args...)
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
		if err := parseAndVerifyToolVersion(tool.name, output, expectedNodeVersion); err != nil {
			return err
		}
	}
	return nil
}
