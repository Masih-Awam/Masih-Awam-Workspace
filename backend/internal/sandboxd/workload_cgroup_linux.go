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

func resolveWritableCgroupParent() (string, error) {
	if _, err := os.Stat("/sys/fs/cgroup/cgroup.controllers"); err != nil {
		return "", fmt.Errorf("cgroup v2 unavailable: %w", err)
	}
	candidates := []string{"/sys/fs/cgroup/mawam-workloads"}
	if raw, err := os.ReadFile("/proc/self/cgroup"); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			parts := strings.SplitN(line, ":", 3)
			if len(parts) == 3 && parts[0] == "0" {
				rel := strings.TrimPrefix(strings.TrimSpace(parts[2]), "/")
				if rel != "" {
					candidates = append([]string{filepath.Join("/sys/fs/cgroup", rel, "mawam-workloads")}, candidates...)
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
			_ = os.Remove(probe)
			return parent, nil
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

// createWorkloadCgroup creates a per-workload cgroup v2 directory with hard memory.max and pids.max limits.
// Fails closed when WORKLOAD_REQUIRE_CGROUP_LIMITS=true; otherwise returns (nil, nil) if cgroupfs is not writable.
func createWorkloadCgroup(workloadKey string, lim WorkloadLimits) (*workloadCgroup, error) {
	requireCgroup := strings.EqualFold(strings.TrimSpace(os.Getenv("WORKLOAD_REQUIRE_CGROUP_LIMITS")), "true")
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

func (c *workloadCgroup) killAndWait(timeout time.Duration) {
	if c == nil || c.path == "" {
		return
	}
	killPath := filepath.Join(c.path, "cgroup.kill")
	_ = os.WriteFile(killPath, []byte("1"), 0o644)

	deadline := time.Now().Add(timeout)
	procsPath := filepath.Join(c.path, "cgroup.procs")
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(procsPath)
		if err != nil || strings.TrimSpace(string(raw)) == "" {
			break
		}
		_ = os.WriteFile(killPath, []byte("1"), 0o644)
		time.Sleep(25 * time.Millisecond)
	}
	_ = os.Remove(c.path)
}
