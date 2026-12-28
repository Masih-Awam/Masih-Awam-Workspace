//go:build !unix && !windows

package launch

import (
	"fmt"
	"os"
)

func secureInstanceFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("instance metadata must be a regular file, not a symlink")
	}
	if info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("instance metadata permissions are too open (%o)", info.Mode().Perm())
	}
	return nil
}

func readSecureInstanceFile(path string) ([]byte, error) {
	if err := secureInstanceFile(path); err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxInstanceMetadataBytes {
		return nil, fmt.Errorf("instance metadata is unexpectedly large")
	}
	return os.ReadFile(path)
}
