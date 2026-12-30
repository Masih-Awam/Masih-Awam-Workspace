//go:build windows

package sandboxd

// canonicalWorkloadPath expands Windows 8.3 short names (for example RUNNER~1 in
// os.MkdirTemp paths) so language servers, Vite/Vitest module loading, and sandbox
// ACL grants all use the canonical long path.
func canonicalWorkloadPath(path string) (string, error) {
	return canonicalWindowsSandboxPath(path)
}
