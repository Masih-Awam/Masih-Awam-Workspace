//go:build !windows

package sandboxd

import (
	"os"
)

// augmentShimSpecForPlatform is a no-op on Unix where the OS sandbox uses bwrap/Landlock/Seatbelt.
func augmentShimSpecForPlatform(_ *shimSpec, _ SandboxOptions, _ string) error { return nil }

// execSandboxTarget replaces the current process with the workload target on Unix.
func execSandboxTarget(spec shimSpec) error {
	return execTarget(spec.Target, spec.Args, os.Environ())
}

// runWindowsSandboxRunnerMain is only implemented on Windows.
func runWindowsSandboxRunnerMain() int { return 126 }
