//go:build windows

package store

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

const lockFileName = ".lock"

// withFileLock acquires a Windows byte-range lock on <projDir>/.lock, runs fn,
// and releases the lock and closes the file descriptor. It never creates projDir.
func withFileLock(projDir string, exclusive bool, fn func() error) error {
	lockPath := filepath.Join(projDir, lockFileName)
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		_ = f.Close()
	}()

	flags := uint32(0)
	if exclusive {
		flags = windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	var overlapped windows.Overlapped
	if err := windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &overlapped); err != nil {
		return err
	}
	defer func() {
		_ = windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, &overlapped)
	}()

	return fn()
}
