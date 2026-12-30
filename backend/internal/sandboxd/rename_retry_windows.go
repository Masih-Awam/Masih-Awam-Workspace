//go:build windows

package sandboxd

import (
	"errors"
	"os"
	"syscall"
	"time"
)

const (
	windowsRenameAttempts = 16
	windowsRenameDelay    = 150 * time.Millisecond
)

func isTransientWindowsRenameError(err error) bool {
	return errors.Is(err, syscall.Errno(5)) || // ERROR_ACCESS_DENIED
		errors.Is(err, syscall.Errno(32)) // ERROR_SHARING_VIOLATION
}

func renamePathWithRetry(oldpath, newpath string) error {
	return renameWithRetry(oldpath, newpath, os.Rename, isTransientWindowsRenameError, windowsRenameAttempts, windowsRenameDelay)
}
