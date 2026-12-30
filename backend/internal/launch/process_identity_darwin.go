//go:build darwin

package launch

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// processIsZombie reports whether the PID is an exited process still awaiting
// reaping; kill(pid, 0) succeeds for zombies, but they are no longer running.
func processIsZombie(pid int) bool {
	if pid <= 0 {
		return false
	}
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || info == nil {
		return false
	}
	const darwinProcStateZombie = 5 // SZOMB from sys/proc.h
	return info.Proc.P_stat == darwinProcStateZombie
}

func processIdentity(pid int) (string, error) {
	if pid <= 0 {
		return "", fmt.Errorf("invalid pid")
	}
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return "", err
	}
	if info == nil {
		return "", fmt.Errorf("process %d not found", pid)
	}
	start := info.Proc.P_starttime
	return fmt.Sprintf("darwin:%d.%06d", start.Sec, start.Usec), nil
}
