//go:build !linux

package sandboxd

import (
	"os/exec"
	"syscall"
	"time"
)

func configureWorkloadCmd(cmd *exec.Cmd, withCancel bool) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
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

func terminateAndVerifyWorkload(pid int, done <-chan struct{}, _ *workloadCgroup) bool {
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

func wrapCmdWithPreExecLimits(_ *exec.Cmd, _ WorkloadLimits) error {
	return nil
}

func prepareIsolatedWorkload(_ string, _ string, cmd *exec.Cmd, _ WorkloadLimits, withCancel bool) (func(), error) {
	configureWorkloadCmd(cmd, withCancel)
	return func() {}, nil
}

func prepareIsolatedWorkloadWithCgroup(_ string, _ string, cmd *exec.Cmd, _ WorkloadLimits, withCancel bool) (*workloadCgroup, func(), error) {
	configureWorkloadCmd(cmd, withCancel)
	return nil, func() {}, nil
}

func applyWorkloadRlimits(_ int, _ WorkloadLimits) error {
	return nil
}
