//go:build linux

package sandboxd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	rlimitNoFile    = syscall.RLIMIT_NOFILE
	rlimitNProc     = 6 // Linux RLIMIT_NPROC
	workloadUIDBase = 60000
	workloadUIDSpan = 5000
)

// workloadUIDPool tracks active per-workload UIDs so concurrent workloads never collide
// onto the same unprivileged UID.
type workloadUIDPool struct {
	mu    sync.Mutex
	base  uint32
	span  uint32
	next  uint32
	inUse map[uint32]string
}

func newWorkloadUIDPool(base, span uint32) *workloadUIDPool {
	return &workloadUIDPool{
		base:  base,
		span:  span,
		inUse: make(map[uint32]string),
	}
}

var defaultWorkloadUIDPool = newWorkloadUIDPool(workloadUIDBase, workloadUIDSpan)

// allocate reserves an unused UID from the pool and returns an idempotent release function.
// Fails closed if every slot in the pool is currently occupied.
func (p *workloadUIDPool) allocate(workloadKey string) (uint32, func(), error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.span == 0 {
		return 0, nil, errors.New("workload UID pool span must be positive")
	}
	for offset := uint32(0); offset < p.span; offset++ {
		candidate := p.base + ((p.next + offset) % p.span)
		if _, busy := p.inUse[candidate]; busy {
			continue
		}
		p.inUse[candidate] = workloadKey
		p.next = (p.next + offset + 1) % p.span
		var once sync.Once
		release := func() {
			once.Do(func() {
				p.mu.Lock()
				delete(p.inUse, candidate)
				p.mu.Unlock()
			})
		}
		return candidate, release, nil
	}
	return 0, nil, errors.New("workload UID pool exhausted")
}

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

// terminateAndVerifyWorkload sends SIGTERM to the process group, waits briefly for graceful exit,
// then unconditionally sends SIGKILL to the entire process group AND kills the cgroup tree so no
// detached descendants survive leader exit. Returns true only when PGID and cgroup teardown are confirmed.
func terminateAndVerifyWorkload(pid int, done <-chan struct{}, cg *workloadCgroup) bool {
	if pid > 0 {
		_ = terminateProcessGroup(pid, syscall.SIGTERM)
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
	pgidConfirmed := pid <= 0
	if pid > 0 {
		// Always SIGKILL the entire process group even if the leader already exited on SIGTERM.
		_ = terminateProcessGroup(pid, syscall.SIGKILL)
		deadline := time.Now().Add(1500 * time.Millisecond)
		for time.Now().Before(deadline) {
			if err := syscall.Kill(-pid, 0); errors.Is(err, syscall.ESRCH) {
				pgidConfirmed = true
				break
			}
			_ = terminateProcessGroup(pid, syscall.SIGKILL)
			time.Sleep(25 * time.Millisecond)
		}
	}
	cgConfirmed := true
	if cg != nil {
		if err := cg.killAndWait(2 * time.Second); err != nil {
			cgConfirmed = false
		}
	}
	return pgidConfirmed && cgConfirmed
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

// applyWorkloadIdentity allocates a collision-free unprivileged UID/GID when running as root
// (or fails closed when WORKLOAD_REQUIRE_UID_ISOLATION=true without root), chowns workDir
// (skipping symlinks such as shared read-only toolchain node_modules), and sets cmd.SysProcAttr.Credential.
// Ref: OWASP Least Privilege / Docker Engine Security.
func applyWorkloadIdentity(workloadKey, workDir string, cmd *exec.Cmd) (func(), error) {
	requireUID := strings.EqualFold(strings.TrimSpace(os.Getenv("WORKLOAD_REQUIRE_UID_ISOLATION")), "true")
	if os.Geteuid() != 0 {
		if requireUID {
			return nil, errors.New("WORKLOAD_REQUIRE_UID_ISOLATION=true requires runner UID/GID isolation capability")
		}
		return func() {}, nil
	}
	uid, release, err := defaultWorkloadUIDPool.allocate(workloadKey)
	if err != nil {
		return nil, err
	}
	if workDir != "" {
		var paths []string
		if err := filepath.WalkDir(workDir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			// Skip symlinks (e.g. shared read-only toolchain node_modules).
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			paths = append(paths, p)
			return nil
		}); err != nil {
			release()
			return nil, fmt.Errorf("walk workload dir: %w", err)
		}
		// Chown children before parent directories so root without CAP_DAC_OVERRIDE
		// can still traverse 0700 directories before transferring ownership.
		for i := len(paths) - 1; i >= 0; i-- {
			if err := os.Chown(paths[i], int(uid), int(uid)); err != nil {
				release()
				return nil, fmt.Errorf("chown workload dir: %w", err)
			}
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
	return release, nil
}

// reclaimDirToRunner transfers ownership of a workload directory tree back to the runner
// top-down using CAP_CHOWN so root without CAP_DAC_OVERRIDE can traverse 0700 directories.
func reclaimDirToRunner(p string, uid, gid int) {
	info, err := os.Lstat(p)
	if err != nil || info.Mode()&os.ModeSymlink != 0 {
		return
	}
	_ = os.Chown(p, uid, gid)
	if !info.IsDir() {
		return
	}
	entries, err := os.ReadDir(p)
	if err != nil {
		return
	}
	for _, entry := range entries {
		reclaimDirToRunner(filepath.Join(p, entry.Name()), uid, gid)
	}
}

func reclaimWorkloadDir(workDir string) {
	if os.Geteuid() != 0 || workDir == "" {
		return
	}
	reclaimDirToRunner(workDir, os.Getuid(), os.Getgid())
}

var (
	runtimeFirewallMu        sync.Mutex
	runtimeFirewallInstalled bool
)

// ensureRuntimeEgressFirewall installs kernel iptables + ip6tables OUTPUT rules for runtime workload
// UIDs (60000-64999) so preview servers can reply to inbound/established reverse-proxy traffic
// (including over loopback), while blocking ALL NEW outbound connections to sibling runtimes,
// sandbox services, host, or external IPs across both IPv4 and IPv6.
func ensureRuntimeEgressFirewall() error {
	runtimeFirewallMu.Lock()
	defer runtimeFirewallMu.Unlock()
	if runtimeFirewallInstalled {
		return nil
	}
	uidRange := fmt.Sprintf("%d-%d", workloadUIDBase, workloadUIDBase+workloadUIDSpan-1)
	applyTable := func(bin string) error {
		rules := [][]string{
			{"OUTPUT", "-m", "conntrack", "--ctstate", "ESTABLISHED,RELATED", "-j", "ACCEPT"},
			{"OUTPUT", "-m", "owner", "--uid-owner", uidRange, "-j", "REJECT"},
		}
		for i, spec := range rules {
			checkArgs := append([]string{"-C"}, spec...)
			if exec.Command(bin, checkArgs...).Run() == nil {
				continue
			}
			var applyArgs []string
			if i == 0 {
				applyArgs = append([]string{"-I", spec[0], "1"}, spec[1:]...)
			} else {
				applyArgs = append([]string{"-A"}, spec...)
			}
			if out, runErr := exec.Command(bin, applyArgs...).CombinedOutput(); runErr != nil {
				return fmt.Errorf("install runtime egress rule (%s %v): %w: %s", bin, applyArgs, runErr, strings.TrimSpace(string(out)))
			}
		}
		return nil
	}

	iptablesBin, err := exec.LookPath("iptables")
	if err != nil {
		return fmt.Errorf("iptables unavailable for runtime egress firewall: %w", err)
	}
	if err := applyTable(iptablesBin); err != nil {
		return err
	}
	if ip6Bin, err6 := exec.LookPath("ip6tables"); err6 == nil {
		if err := applyTable(ip6Bin); err != nil {
			if raw, rErr := os.ReadFile("/proc/net/if_inet6"); rErr == nil && strings.TrimSpace(string(raw)) != "" {
				return err
			}
		}
	} else if raw, rErr := os.ReadFile("/proc/net/if_inet6"); rErr == nil && strings.TrimSpace(string(raw)) != "" {
		return errors.New("ip6tables unavailable while IPv6 is enabled on runtime container")
	}
	runtimeFirewallInstalled = true
	return nil
}

// applyNetworkNamespaceIsolation places non-networked untrusted workloads (build, lint, test, video)
// into an isolated loopback-only network namespace (CLONE_NEWNET) when running with namespace privileges.
// Runtime app servers (isolateNet=false) remain on the restricted runner container network so published
// preview ports stay reachable, while ensureRuntimeEgressFirewall blocks new outbound connections.
func applyNetworkNamespaceIsolation(cmd *exec.Cmd, isolateNet bool) error {
	requireNet := strings.EqualFold(strings.TrimSpace(os.Getenv("WORKLOAD_REQUIRE_NET_ISOLATION")), "true")
	if !isolateNet {
		if os.Geteuid() != 0 {
			if requireNet {
				return errors.New("WORKLOAD_REQUIRE_NET_ISOLATION=true requires root/NET_ADMIN for runtime egress firewall")
			}
			return nil
		}
		if err := ensureRuntimeEgressFirewall(); err != nil && requireNet {
			return err
		}
		return nil
	}
	if os.Geteuid() != 0 {
		if requireNet {
			return errors.New("WORKLOAD_REQUIRE_NET_ISOLATION=true requires runner network namespace capability")
		}
		return nil
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Cloneflags |= syscall.CLONE_NEWNET
	return nil
}

// prepareIsolatedWorkload is the single mandatory isolation boundary for all untrusted
// execution classes (build/lint, generated tests, video rendering, and app runtime).
// It configures process-group/cancellation isolation, drops privileges to a collision-free
// unprivileged UID/GID, attaches pre-exec cgroup v2 bounds (UseCgroupFD), wraps execve
// with pre-exec prlimit bounds, and returns an idempotent cleanup function that verifies
// complete workload/cgroup teardown before releasing the UID.
func prepareIsolatedWorkload(workloadKey, workDir string, cmd *exec.Cmd, lim WorkloadLimits, withCancel bool) (func(), error) {
	_, cleanup, err := prepareIsolatedWorkloadWithCgroup(workloadKey, workDir, cmd, lim, withCancel)
	return cleanup, err
}

func prepareIsolatedWorkloadWithCgroup(workloadKey, workDir string, cmd *exec.Cmd, lim WorkloadLimits, withCancel bool) (*workloadCgroup, func(), error) {
	configureWorkloadCmd(cmd, withCancel)
	if err := applyNetworkNamespaceIsolation(cmd, withCancel); err != nil {
		return nil, nil, fmt.Errorf("workload network isolation failed: %w", err)
	}
	releaseUID, err := applyWorkloadIdentity(workloadKey, workDir, cmd)
	if err != nil {
		return nil, nil, fmt.Errorf("workload UID isolation failed: %w", err)
	}
	if err := wrapCmdWithPreExecLimits(cmd, lim); err != nil {
		releaseUID()
		return nil, nil, fmt.Errorf("workload pre-exec limits failed: %w", err)
	}
	cg, err := createWorkloadCgroup(workloadKey, lim)
	if err != nil {
		releaseUID()
		return nil, nil, fmt.Errorf("workload cgroup isolation failed: %w", err)
	}
	cg.attachPreExec(cmd)
	var cleanupOnce sync.Once
	cleanup := func() {
		cleanupOnce.Do(func() {
			cg.closeFD()
			pid := 0
			if cmd.Process != nil {
				pid = cmd.Process.Pid
			}
			if terminateAndVerifyWorkload(pid, nil, cg) {
				reclaimWorkloadDir(workDir)
				releaseUID()
			} else {
				fmt.Fprintf(os.Stderr, "sandboxd: quarantine UID for %s; workload teardown unconfirmed\n", workloadKey)
			}
		})
	}
	return cg, cleanup, nil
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
