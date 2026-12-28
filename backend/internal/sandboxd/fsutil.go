package sandboxd

import (
	"os"
	"path/filepath"
)

// removeAllForce removes a staging tree even when dependency managers created read-only cache directories.
func removeAllForce(path string) error {
	if path == "" {
		return nil
	}
	_ = filepath.WalkDir(path, func(current string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			_ = os.Chmod(current, 0o700)
		}
		return nil
	})
	return os.RemoveAll(path)
}
