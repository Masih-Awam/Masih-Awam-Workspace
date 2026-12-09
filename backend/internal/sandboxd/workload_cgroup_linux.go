//go:build linux

package sandboxd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

var cgroupSeq atomic.Uint64

type workloadCgroup struct {
	path string
	fd   int
}

func ensurePrivateCgroupDelegation() {
	if os.Geteuid() != 0 {
		return
	}
	// Docker mounts /sys/fs/cgroup read-only even with cgroupns=private; remount rw inside our private namespace.
	_ = syscall.Mount("", "/sys/fs/cgroup", "", syscall.MS_REMOUNT|syscall.MS_NOSUID|syscall.MS_NODEV|syscall.MS_NOEXEC, "")
	_ = os.MkdirAll("/sys/fs/cgroup/runner-self", 0o755)
	_ = os.MkdirAll("/sys/fs/cgroup/mawam-workloads", 0o755)
	if raw, err := os.ReadFile("/sys/fs/cgroup/cgroup.procs"); err == nil {
		for _, pid := range strings.Fields(string(raw)) {
			_ = os.WriteFile("/sys/fs/cgroup/runner-self/cgroup.procs", []byte(pid), 0o644)
		}
	}
	_ = os.WriteFile("/sys/fs/cgroup/cgroup.subtree_control", []byte("+memory +pids"), 0o644)
	_ = os.WriteFile("/sys/fs/cgroup/mawam-workloads/cgroup.subtree_control", []byte("+memory +pids"), 0o644)
}

func resolveWritableCgroupParent() (string, error) {
	if _, err := os.Stat("/sys/fs/cgroup/cgroup.controllers"); err != nil {
		return "", fmt.Errorf("cgroup v2 unavailable: %w", err)
	}
	ensurePrivateCgroupDelegation()
	candidates := []string{"/sys/fs/cgroup/mawam-workloads"}
	if raw, err := os.ReadFile("/proc/self/cgroup"); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			parts := strings.SplitN(line, ":", 3)
			if len(parts) == 3 && parts[0] == "0" {
				rel := strings.TrimPrefix(strings.TrimSpace(parts[2]), "/")
				if rel != "" && rel != "runner-self" {
					candidates = append(candidates, filepath.Join("/sys/fs/cgroup", rel, "mawam-workloads"))
				}
			}
		}
	}
	for _, parent := range candidates {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			continue
		}
		_ = os.WriteFile(filepath.Join(filepath.Dir(parent), "cgroup.subtree_control"), []byte("+memory +pids"), 0o644)
		_ = os.WriteFile(filepath.Join(parent, "cgroup.subtree_control"), []byte("+memory +pids"), 0o644)
		probe := filepath.Join(parent, fmt.Sprintf(".probe-%d", cgroupSeq.Add(1)))
		if err := os.Mkdir(probe, 0o755); err == nil {
			_, memErr := os.Stat(filepath.Join(probe, "memory.max"))
			_, pidsErr := os.Stat(filepath.Join(probe, "pids.max"))
			_ = os.Remove(probe)
			if memErr == nil && pidsErr == nil {
				return parent, nil
			}
		}
	}
	return "", errors.New("no writable cgroup v2 parent directory")
}

func sanitizeCgroupName(key string) string {
	var b strings.Builder
	for _, r := range key {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "workload"
	}
	return b.String()
}

func isCgroupRequired() bool {
	val := strings.TrimSpace(os.Getenv("WORKLOAD_REQUIRE_CGROUP_LIMITS"))
	if strings.EqualFold(val, "true") {
		return true
	}
	if strings.EqualFold(val, "false") {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(os.Getenv("SANDBOX_ROLE")), "runner")
}

// createWorkloadCgroup creates a per-workload cgroup v2 directory with hard memory.max and pids.max limits.
// Fails closed when WORKLOAD_REQUIRE_CGROUP_LIMITS=true or SANDBOX_ROLE=runner (unless explicitly false).
func createWorkloadCgroup(workloadKey string, lim WorkloadLimits) (*workloadCgroup, error) {
	requireCgroup := isCgroupRequired()
	parent, err := resolveWritableCgroupParent()
	if err != nil {
		if requireCgroup {
			return nil, fmt.Errorf("WORKLOAD_REQUIRE_CGROUP_LIMITS=true: %w", err)
		}
		return nil, nil
	}

	cgDir := filepath.Join(parent, fmt.Sprintf("%s-%d", sanitizeCgroupName(workloadKey), cgroupSeq.Add(1)))
	if err := os.Mkdir(cgDir, 0o755); err != nil {
		if requireCgroup {
			return nil, fmt.Errorf("mkdir workload cgroup: %w", err)
		}
		return nil, nil
	}

	if lim.MemoryMB > 0 {
		memBytes := strconv.FormatInt(int64(lim.MemoryMB)*1024*1024, 10)
		if err := os.WriteFile(filepath.Join(cgDir, "memory.max"), []byte(memBytes), 0o644); err != nil && requireCgroup {
			_ = os.Remove(cgDir)
			return nil, fmt.Errorf("set cgroup memory.max: %w", err)
		}
	}
	if lim.MaxProcs > 0 {
		if err := os.WriteFile(filepath.Join(cgDir, "pids.max"), []byte(strconv.Itoa(lim.MaxProcs)), 0o644); err != nil && requireCgroup {
			_ = os.Remove(cgDir)
			return nil, fmt.Errorf("set cgroup pids.max: %w", err)
		}
	}
	fd, err := syscall.Open(cgDir, syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		_ = os.Remove(cgDir)
		if requireCgroup {
			return nil, fmt.Errorf("open workload cgroup fd: %w", err)
		}
		return nil, nil
	}
	return &workloadCgroup{path: cgDir, fd: fd}, nil
}

// attachPreExec configures cmd.SysProcAttr.UseCgroupFD/CgroupFD so Linux clone3(CLONE_INTO_CGROUP)
// places the child into this cgroup atomically at process creation before any untrusted code runs.
func (c *workloadCgroup) attachPreExec(cmd *exec.Cmd) {
	if c == nil || c.fd < 0 || cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.UseCgroupFD = true
	cmd.SysProcAttr.CgroupFD = c.fd
}

func (c *workloadCgroup) closeFD() {
	if c == nil || c.fd < 0 {
		return
	}
	_ = syscall.Close(c.fd)
	c.fd = -1
}

func (c *workloadCgroup) killAndWait(timeout time.Duration) error {
	if c == nil || c.path == "" {
		return nil
	}
	killPath := filepath.Join(c.path, "cgroup.kill")
	if err := os.WriteFile(killPath, []byte("1"), 0o644); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("write cgroup.kill: %w", err)
	}

	deadline := time.Now().Add(timeout)
	procsPath := filepath.Join(c.path, "cgroup.procs")
	for {
		raw, err := os.ReadFile(procsPath)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err == nil && strings.TrimSpace(string(raw)) == "" {
			break
		}
		if !time.Now().Before(deadline) {
			if err != nil {
				return fmt.Errorf("read cgroup.procs: %w", err)
			}
			return fmt.Errorf("cgroup %s still has active processes: %s", c.path, strings.TrimSpace(string(raw)))
		}
		_ = os.WriteFile(killPath, []byte("1"), 0o644)
		time.Sleep(25 * time.Millisecond)
	}
	if err := os.Remove(c.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove workload cgroup: %w", err)
	}
	return nil
}
