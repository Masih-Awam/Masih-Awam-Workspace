//go:build unix

package launch

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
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
	if runtime.GOOS == "linux" {
		if raw, readErr := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid)); readErr == nil {
			text := string(raw)
			if idx := strings.LastIndex(text, ") "); idx >= 0 && idx+2 < len(text) && text[idx+2] == 'Z' {
				return false
			}
		}
	}
	return true
}
