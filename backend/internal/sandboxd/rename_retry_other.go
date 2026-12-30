//go:build !windows

package sandboxd

import "os"

func renamePathWithRetry(oldpath, newpath string) error {
	return os.Rename(oldpath, newpath)
}
