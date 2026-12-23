//go:build unix

package store

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

const lockFileName = ".lock"

// withFileLock acquires an advisory flock on <projDir>/.lock (exclusive or shared),
// runs fn, and releases the lock and closes the file descriptor.
// It never creates projDir; if projDir does not exist, os.ErrNotExist is returned.
func withFileLock(projDir string, exclusive bool, fn func() error) error {
	lockPath := filepath.Join(projDir, lockFileName)
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		_ = f.Close()
	}()

	how := unix.LOCK_SH
	if exclusive {
		how = unix.LOCK_EX
	}
	if err := unix.Flock(int(f.Fd()), how); err != nil {
		return err
	}
	defer func() {
		_ = unix.Flock(int(f.Fd()), unix.LOCK_UN)
	}()

	return fn()
}
