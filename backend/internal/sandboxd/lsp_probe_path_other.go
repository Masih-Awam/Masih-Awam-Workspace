//go:build !windows

package sandboxd

import "path/filepath"

func canonicalLSPProbeDir(path string) (string, error) {
	return filepath.Clean(path), nil
}
