//go:build windows

package sandboxd

import (
	"os"
	"os/exec"
	"syscall"
	"time"
)

func configureWorkloadCmd(cmd *exec.Cmd, withCancel bool) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	}
	if withCancel && cmd.Cancel != nil {
		cmd.Cancel = func() error {
			if cmd.Process == nil {
				return nil
			}
			return cmd.Process.Kill()
		}
		cmd.WaitDelay = 2 * time.Second
	}
}

func terminateProcessGroup(pid int, _ syscall.Signal) error {
	if pid <= 0 {
		return nil
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return proc.Kill()
}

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
	if pid > 0 {
		_ = terminateProcessGroup(pid, syscall.SIGKILL)
	}
	return true
}
