//go:build windows

package launch

import (
	"errors"
	"os/exec"

	"golang.org/x/sys/windows"
)

// ConfigureDetached starts a child detached from any console group.
func ConfigureDetached(cmd *exec.Cmd) {
	cmd.SysProcAttr = &windows.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS}
}

// TerminatePID only performs forced termination after callers have verified the
// exact process identity and attempted the authenticated graceful shutdown API.
func TerminatePID(pid int, force bool) error {
	if !force {
		return errors.New("graceful Windows shutdown requires the authenticated runtime control endpoint")
	}
	handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)
	return windows.TerminateProcess(handle, 1)
}

// ProcessAlive reports whether pid is still active.
func ProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(handle)
	var code uint32
	if err := windows.GetExitCodeProcess(handle, &code); err != nil {
		return false
	}
	return code == 259 // STILL_ACTIVE
}
