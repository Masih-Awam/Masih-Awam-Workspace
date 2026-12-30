//go:build windows

package sandboxd

// canonicalLSPProbeDir expands Windows 8.3 short names (for example RUNNER~1 in
// os.MkdirTemp paths) so rootUri and file URIs match the long workspace path
// that language servers resolve when loading a project.
func canonicalLSPProbeDir(path string) (string, error) {
	return canonicalWindowsSandboxPath(path)
}
