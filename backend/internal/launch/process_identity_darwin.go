//go:build darwin

package launch

import (
	"fmt"

	"golang.org/x/sys/unix"
)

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
