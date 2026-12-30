//go:build unix

package launch

import (
	"errors"
	"os/exec"
	"syscall"
)

// ConfigureDetached starts a child in its own session so terminal exit does
// not signal it.
func ConfigureDetached(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// TerminatePID sends SIGTERM (or SIGKILL when force is true).
func TerminatePID(pid int, force bool) error {
	if force {
		return syscall.Kill(pid, syscall.SIGKILL)
	}
	return syscall.Kill(pid, syscall.SIGTERM)
}

// ProcessAlive reports whether pid exists (including processes owned by
// another user, where kill(0) returns EPERM).
func ProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	if err != nil && !errors.Is(err, syscall.EPERM) {
		return false
	}
	if processIsZombie(pid) {
		return false
	}
	return true
}
