//go:build windows

package sandboxd

import (
	"os"

	"golang.org/x/sys/windows"
)

func withSQLiteMigrationLock(conns *Connections, fn func() error) error {
	f, err := os.OpenFile(conns.migrationLockPath, os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	var overlapped windows.Overlapped
	if err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &overlapped); err != nil {
		return err
	}
	defer func() { _ = windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, &overlapped) }()
	return fn()
}
