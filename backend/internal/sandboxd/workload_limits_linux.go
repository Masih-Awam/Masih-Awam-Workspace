//go:build linux

package sandboxd

import (
	"errors"
	"os/exec"
	"syscall"
	"time"
)

// configureWorkloadCmd isolates the child process into its own process group and ensures
// parent death or (when withCancel is true) context cancellation kills the entire process tree.
func configureWorkloadCmd(cmd *exec.Cmd, withCancel bool) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	cmd.SysProcAttr.Pdeathsig = syscall.SIGKILL
	if withCancel && cmd.Cancel != nil {
		cmd.Cancel = func() error {
			if cmd.Process == nil {
				return nil
			}
			return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		cmd.WaitDelay = 2 * time.Second
	}
}

// terminateProcessGroup sends sig to the entire process group of pid.
func terminateProcessGroup(pid int, sig syscall.Signal) error {
	if pid <= 0 {
		return nil
	}
	return syscall.Kill(-pid, sig)
}

// terminateAndVerifyWorkload sends SIGTERM to the process group, waits briefly for graceful exit,
// then unconditionally sends SIGKILL to the entire process group so no detached descendants survive leader exit.
func terminateAndVerifyWorkload(pid int, done <-chan struct{}) bool {
	if pid > 0 {
		_ = terminateProcessGroup(pid, syscall.SIGTERM)
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
	if pid <= 0 {
		return true
	}
	_ = terminateProcessGroup(pid, syscall.SIGKILL)
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(-pid, 0); errors.Is(err, syscall.ESRCH) {
			return true
		}
		_ = terminateProcessGroup(pid, syscall.SIGKILL)
		time.Sleep(25 * time.Millisecond)
	}
	return false
}
