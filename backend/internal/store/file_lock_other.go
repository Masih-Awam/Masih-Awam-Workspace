//go:build !unix && !windows

package store

import "os"

const lockFileName = ".lock"

// withFileLock is a no-op fallback on non-Unix platforms that still checks projDir existence.
func withFileLock(projDir string, _ bool, fn func() error) error {
	if _, err := os.Stat(projDir); err != nil {
		return err
	}
	return fn()
}
