//go:build !windows

package sandboxd

import "path/filepath"

func canonicalWorkloadPath(path string) (string, error) {
	return filepath.Clean(path), nil
}
