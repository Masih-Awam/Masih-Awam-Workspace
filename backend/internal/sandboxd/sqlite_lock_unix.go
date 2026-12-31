//go:build unix

package sandboxd

import (
	"os"

	"golang.org/x/sys/unix"
)

func withSQLiteMigrationLock(conns *Connections, fn func() error) error {
	f, err := os.OpenFile(conns.migrationLockPath, os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX); err != nil {
		return err
	}
	defer func() { _ = unix.Flock(int(f.Fd()), unix.LOCK_UN) }()
	return fn()
}
