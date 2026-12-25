//go:build !unix

package sourcefiles

import "os"

func withFileLock(dir string, _ bool, fn func() error) error {
	if _, err := os.Stat(dir); err != nil {
		return err
	}
	return fn()
}
