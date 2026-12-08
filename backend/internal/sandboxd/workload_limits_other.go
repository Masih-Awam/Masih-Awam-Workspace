//go:build !linux

package sandboxd

import (
	"os/exec"
	"syscall"
	"time"
)

func configureWorkloadCmd(cmd *exec.Cmd, withCancel bool) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
	if withCancel {
		cmd.Cancel = func() error {
			if cmd.Process == nil {
				return nil
			}
			return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		cmd.WaitDelay = 2 * time.Second
	}
}

func terminateProcessGroup(pid int, sig syscall.Signal) error {
	if pid <= 0 {
		return nil
	}
	return syscall.Kill(-pid, sig)
}

func applyWorkloadRlimits(_ int, _ WorkloadLimits) error {
	return nil
}
