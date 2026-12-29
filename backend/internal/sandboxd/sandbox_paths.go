package sandboxd

import (
	"path/filepath"
	"runtime"
)

// SandboxScratchRoot returns the host-visible equivalent of /sandbox-rw for a workload.
// On Unix the sandbox mount lives at /sandbox-rw; on Windows it is a sibling directory
// next to the workload directory so read-only project trees stay immutable.
func SandboxScratchRoot(workDir string) string {
	if runtime.GOOS == "windows" && workDir != "" {
		return filepath.Clean(workDir) + ".mawam-rw"
	}
	return "/sandbox-rw"
}

// SandboxScratchDir returns a named scratch path under SandboxScratchRoot.
func SandboxScratchDir(workDir, name string) string {
	return filepath.Join(SandboxScratchRoot(workDir), name)
}

// SandboxTmpDir returns the standard scratch temp path for a workload.
func SandboxTmpDir(workDir string) string { return SandboxScratchDir(workDir, "tmp") }

// SandboxHomeDir returns the standard scratch home path for a workload.
func SandboxHomeDir(workDir string) string { return SandboxScratchDir(workDir, "home") }

// SandboxSocketPath returns the preview unix-socket path visible to both host and workload.
func SandboxSocketPath(sockDir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(sockDir, "preview.sock")
	}
	return "/sandbox-sock/preview.sock"
}

// SandboxOutputPath returns the sandbox-visible path for a file in OutputBindDir.
func SandboxOutputPath(outDir, rel string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(outDir, rel)
	}
	return filepath.Join("/sandbox-out", rel)
}
