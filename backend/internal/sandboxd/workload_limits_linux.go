//go:build linux

package sandboxd

import (
	"errors"
	"fmt"
	"hash/fnv"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	rlimitNoFile = syscall.RLIMIT_NOFILE
	rlimitNProc  = 6 // Linux RLIMIT_NPROC
	workloadUIDBase = 60000
	workloadUIDSpan = 1000
)

// configureWorkloadCmd isolates the child process into its own process group and ensures
// parent death or (when withCancel is true) context cancellation kills the entire process tree.
func configureWorkloadCmd(cmd *exec.Cmd, withCancel bool) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	cmd.SysProcAttr.Pdeathsig = syscall.SIGKILL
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

// wrapCmdWithPreExecLimits wraps cmd with `prlimit(1)` so CPU, file size, open-file,
// and process-count limits (including RLIMIT_NPROC) are enforced BEFORE execve().
// Fails closed if prlimit is unavailable or limits cannot be configured.
// Ref: https://man7.org/linux/man-pages/man2/setrlimit.2.html
func wrapCmdWithPreExecLimits(cmd *exec.Cmd, lim WorkloadLimits) error {
	prlimitBin, err := exec.LookPath("prlimit")
	if err != nil {
		return fmt.Errorf("pre-exec resource limiter prlimit unavailable: %w", err)
	}
	if cmd.Path == "" {
		return errors.New("workload command path is empty")
	}
	args := []string{prlimitBin}
	if lim.CPUSeconds > 0 {
		args = append(args, "--cpu="+strconv.Itoa(lim.CPUSeconds))
	}
	if lim.MaxFSizeMB > 0 {
		bytes := uint64(lim.MaxFSizeMB) * 1024 * 1024
		args = append(args, "--fsize="+strconv.FormatUint(bytes, 10))
	}
	if lim.MaxNoFile > 0 {
		args = append(args, "--nofile="+strconv.Itoa(lim.MaxNoFile))
	}
	if lim.MaxProcs > 0 {
		args = append(args, "--nproc="+strconv.Itoa(lim.MaxProcs))
	}
	origArgs := cmd.Args
	if len(origArgs) == 0 {
		origArgs = []string{cmd.Path}
	}
	args = append(args, "--", cmd.Path)
	if len(origArgs) > 1 {
		args = append(args, origArgs[1:]...)
	}
	cmd.Path = prlimitBin
	cmd.Args = args
	return nil
}

// applyProjectIsolation assigns a deterministic unprivileged per-project UID/GID (60000-60999)
// when running as root (or fails closed when WORKLOAD_REQUIRE_UID_ISOLATION=true without root),
// isolating each project's processes and 0700 workdir from the runner daemon and other projects.
// Ref: OWASP Least Privilege / Docker Engine Security.
func applyProjectIsolation(projectID, workDir string, cmd *exec.Cmd) error {
	requireUID := strings.EqualFold(strings.TrimSpace(os.Getenv("WORKLOAD_REQUIRE_UID_ISOLATION")), "true")
	if os.Geteuid() != 0 {
		if requireUID {
			return errors.New("WORKLOAD_REQUIRE_UID_ISOLATION=true requires runner UID/GID isolation capability")
		}
		return nil
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(projectID))
	uid := uint32(workloadUIDBase) + (h.Sum32() % workloadUIDSpan)
	if workDir != "" {
		if err := filepath.WalkDir(workDir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			// Skip symlinks (e.g. shared read-only toolchain node_modules).
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			return os.Chown(p, int(uid), int(uid))
		}); err != nil {
			return fmt.Errorf("chown workload dir: %w", err)
		}
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Credential = &syscall.Credential{
		Uid:         uid,
		Gid:         uid,
		NoSetGroups: true,
	}
	return nil
}

// applyWorkloadRlimits enforces CPU, file size, open-file, and process limits on pid using prlimit64.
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
	if lim.MaxProcs > 0 {
		v := uint64(lim.MaxProcs)
		if err := setPrlimit(pid, rlimitNProc, syscall.Rlimit{Cur: v, Max: v}); err != nil && !errors.Is(err, syscall.EPERM) {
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
