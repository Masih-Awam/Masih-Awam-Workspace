//go:build linux

package sandboxd

import (
	"errors"
	"os/exec"
	"syscall"
	"time"
	"unsafe"
)

const rlimitNoFile = syscall.RLIMIT_NOFILE

// configureWorkloadCmd isolates the child process into its own process group and ensures
// parent death or (when withCancel is true) context cancellation kills the entire process tree.
func configureWorkloadCmd(cmd *exec.Cmd, withCancel bool) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid:   true,
		Pdeathsig: syscall.SIGKILL,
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

// terminateProcessGroup sends sig to the entire process group of pid.
func terminateProcessGroup(pid int, sig syscall.Signal) error {
	if pid <= 0 {
		return nil
	}
	return syscall.Kill(-pid, sig)
}

// applyWorkloadRlimits enforces CPU, file size, and open-file limits on pid using prlimit64.
// Note: RLIMIT_AS is intentionally not set because Node.js/V8 reserves large virtual address
// space for pointer compression and WASM; Node heap is bounded via NODE_OPTIONS=--max-old-space-size.
func applyWorkloadRlimits(pid int, lim WorkloadLimits) error {
	if pid <= 0 {
		return errors.New("invalid pid for rlimit")
	}
	if lim.CPUSeconds > 0 {
		v := uint64(lim.CPUSeconds)
		if err := setPrlimit(pid, syscall.RLIMIT_CPU, syscall.Rlimit{Cur: v, Max: v}); err != nil {
			return err
		}
	}
	if lim.MaxFSizeMB > 0 {
		v := uint64(lim.MaxFSizeMB) * 1024 * 1024
		if err := setPrlimit(pid, syscall.RLIMIT_FSIZE, syscall.Rlimit{Cur: v, Max: v}); err != nil {
			return err
		}
	}
	if lim.MaxNoFile > 0 {
		v := uint64(lim.MaxNoFile)
		// Soft/hard cap: ignore EPERM if container's hard limit is already lower.
		if err := setPrlimit(pid, rlimitNoFile, syscall.Rlimit{Cur: v, Max: v}); err != nil && !errors.Is(err, syscall.EPERM) {
			return err
		}
	}
	return nil
}

func setPrlimit(pid int, resource int, rl syscall.Rlimit) error {
	_, _, errno := syscall.Syscall6(
		syscall.SYS_PRLIMIT64,
		uintptr(pid),
		uintptr(resource),
		uintptr(unsafe.Pointer(&rl)),
		0,
		0,
		0,
	)
	if errno != 0 {
		return errno
	}
	return nil
}
