//go:build linux

package sandboxd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/landlock-lsm/go-landlock/landlock"
	"golang.org/x/sys/unix"
)

const (
	rlimitNoFile        = syscall.RLIMIT_NOFILE
	rlimitNProc         = 6   // Linux RLIMIT_NPROC
	prSetNoNewPrivs     = 38  // PR_SET_NO_NEW_PRIVS
	prSetSeccomp        = 22  // PR_SET_SECCOMP
	sysLandlockVersion  = 444 // __NR_landlock_create_ruleset on x86_64/arm64
	landlockFlagVersion = 1   // LANDLOCK_CREATE_RULESET_VERSION
)

var (
	probeLinuxOnce sync.Once
	cachedBwrapOK  bool
	cachedLLABI    int
)

func probeLinuxFeatures() {
	probeLinuxOnce.Do(func() {
		cachedLLABI = probeLandlockABI()
		cachedBwrapOK = probeBwrap()
	})
}

func probeLandlockABI() int {
	r0, _, errno := syscall.Syscall(sysLandlockVersion, 0, 0, landlockFlagVersion)
	if errno != 0 {
		return 0
	}
	if int(r0) < 0 {
		return 0
	}
	return int(r0)
}

func probeBwrap() bool {
	if _, err := exec.LookPath("bwrap"); err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bwrap", "--unshare-pid", "--size", "1048576", "--tmpfs", "/tmp", "--ro-bind", "/", "/", "--", "true")
	return cmd.Run() == nil
}

func detectOSCapabilities(requested SandboxDriver) SandboxCapabilities {
	probeLinuxFeatures()
	caps := SandboxCapabilities{
		BwrapAvailable: cachedBwrapOK,
		LandlockABI:    cachedLLABI,
	}
	switch requested {
	case DriverBwrap:
		if caps.BwrapAvailable {
			caps.ActiveDriver = DriverBwrap
		} else {
			caps.ActiveDriver = DriverBasic
		}
	case DriverLandlock:
		if caps.LandlockABI > 0 {
			caps.ActiveDriver = DriverLandlock
		} else {
			caps.ActiveDriver = DriverBasic
		}
	case DriverBasic:
		caps.ActiveDriver = DriverBasic
	default:
		if caps.BwrapAvailable {
			caps.ActiveDriver = DriverBwrap
		} else if caps.LandlockABI > 0 {
			caps.ActiveDriver = DriverLandlock
		} else {
			caps.ActiveDriver = DriverBasic
		}
	}
	switch caps.ActiveDriver {
	case DriverBwrap:
		caps.FilesystemIsolation = true
		caps.ProcessIsolation = true
		caps.NetworkIsolation = true
		// Shared-network runtime workloads keep the listener reachable from the
		// host proxy and enforce bind-port-only egress in the shim via Landlock
		// net rules (ABI v4+) plus a deny-UDP/raw seccomp filter. Older kernels
		// cannot combine host-reachable loopback with outbound denial, so the
		// runtime fails closed through admission.
		caps.RuntimeEgressIsolation = cachedLLABI >= 4
		caps.ResourceLimits = true
		caps.StorageQuotaIsolation = true
		caps.Resources = ResourceCapabilities{
			CPUTime: true, MaxProcesses: true, MaxFileSize: true, MaxOpenFiles: true,
			StorageQuota: true, StorageQuotaEnforcement: "kernel",
		}
	case DriverLandlock:
		caps.FilesystemIsolation = true
		caps.ResourceLimits = true
		caps.Resources = ResourceCapabilities{CPUTime: true, MaxProcesses: true, MaxFileSize: true, MaxOpenFiles: true}
		if cachedLLABI >= 4 {
			caps.NetworkIsolation = true
			caps.RuntimeEgressIsolation = true
		} else {
			caps.BlockedReason = "Landlock filesystem isolation is active; network isolation requires Landlock ABI v4+ or bwrap."
		}
	default:
		caps.ResourceLimits = true
		caps.Resources = ResourceCapabilities{CPUTime: true, MaxProcesses: true, MaxFileSize: true, MaxOpenFiles: true}
		caps.DegradedMode = true
		caps.BlockedReason = "OS sandbox unavailable (bwrap and Landlock disabled); running in degraded basic mode."
	}
	return caps
}

func applyOSSandbox(workDir string, cmd *exec.Cmd, opts SandboxOptions, driver SandboxDriver) (func(), error) {
	useLandlock := driver == DriverLandlock
	spec, err := buildShimSpec(workDir, cmd, opts, useLandlock)
	if err != nil {
		return nil, err
	}
	if err := wrapCmdWithShim(cmd, spec); err != nil {
		return nil, err
	}
	if driver == DriverBwrap {
		if err := wrapCmdWithBwrap(cmd, spec); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func wrapCmdWithBwrap(cmd *exec.Cmd, spec shimSpec) error {
	bwrapBin, err := exec.LookPath("bwrap")
	if err != nil {
		return fmt.Errorf("bwrap not found: %w", err)
	}
	args := []string{
		bwrapBin,
		"--die-with-parent",
		"--new-session",
		"--unshare-pid",
		"--unshare-ipc",
		"--unshare-uts",
	}
	if spec.IsolateNet {
		args = append(args, "--unshare-net")
	}
	args = append(args, "--dev", "/dev", "--proc", "/proc")
	if spec.TmpfsSizeBytes > 0 {
		sizeArg := strconv.FormatInt(spec.TmpfsSizeBytes, 10)
		args = append(args, "--size", sizeArg, "--tmpfs", "/tmp")
		if len(spec.QuotaScratchDirs) > 0 {
			args = append(args, "--size", sizeArg, "--tmpfs", "/sandbox-rw")
			for _, dir := range spec.QuotaScratchDirs {
				args = append(args, "--dir", dir)
			}
		}
	} else {
		args = append(args, "--tmpfs", "/tmp")
	}

	bound := map[string]bool{}
	roBindIfExists := func(p string) {
		p = filepath.Clean(p)
		if p == "" || p == "/" || bound[p] {
			return
		}
		info, lerr := os.Lstat(p)
		if lerr != nil {
			return
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if target, rerr := os.Readlink(p); rerr == nil {
				args = append(args, "--symlink", target, p)
				bound[p] = true
				return
			}
		}
		args = append(args, "--ro-bind", p, p)
		bound[p] = true
	}
	for _, sysDir := range []string{"/usr", "/bin", "/sbin", "/lib", "/lib64", "/lib32", "/etc", "/opt", "/var/cache"} {
		roBindIfExists(sysDir)
	}
	if !spec.IsolateNet {
		if resolved, rerr := filepath.EvalSymlinks("/etc/resolv.conf"); rerr == nil && resolved != "/etc/resolv.conf" {
			roBindIfExists(resolved)
		}
	}
	if spec.ToolchainDir != "" {
		if source, sourceErr := toolchainBindSource(spec.ToolchainDir); sourceErr != nil {
			return fmt.Errorf("resolve toolchain directory for sandbox: %w", sourceErr)
		} else if source != "" {
			toolchainPath := filepath.Clean(spec.ToolchainDir)
			if !bound[toolchainPath] {
				args = append(args, "--ro-bind", source, toolchainPath)
				bound[toolchainPath] = true
			}
		}
	}
	for _, extra := range spec.ExtraReadPaths {
		roBindIfExists(extra)
	}
	if selfExe, selfErr := os.Executable(); selfErr == nil {
		roBindIfExists(filepath.Dir(selfExe))
	}
	if spec.Target != "" {
		roBindIfExists(filepath.Dir(spec.Target))
		if resolved, rerr := filepath.EvalSymlinks(spec.Target); rerr == nil && resolved != spec.Target {
			roBindIfExists(filepath.Dir(resolved))
		}
	}
	if spec.WorkDir != "" {
		if spec.ReadOnlyWorkDir {
			args = append(args, "--ro-bind", spec.WorkDir, spec.WorkDir, "--chdir", spec.WorkDir)
		} else {
			args = append(args, "--bind", spec.WorkDir, spec.WorkDir, "--chdir", spec.WorkDir)
		}
	}
	if spec.TmpDir != "" && (!spec.ReadOnlyWorkDir || spec.TmpfsSizeBytes <= 0) && !strings.HasPrefix(spec.TmpDir, spec.WorkDir+string(os.PathSeparator)) && spec.TmpDir != spec.WorkDir {
		args = append(args, "--bind", spec.TmpDir, spec.TmpDir)
	}
	if spec.SocketBindDir != "" {
		args = append(args, "--bind", spec.SocketBindDir, "/sandbox-sock")
	}
	if spec.OutputBindDir != "" {
		args = append(args, "--bind", spec.OutputBindDir, "/sandbox-out")
	}

	shimArgs := cmd.Args
	args = append(args, "--")
	args = append(args, shimArgs...)
	cmd.Path = bwrapBin
	cmd.Args = args
	return nil
}

// toolchainBindSource returns the host-side directory to bind at the stable
// ToolchainDir path inside bwrap. Node toolchains use an atomic symlink from
// toolchains/nodejs to toolchains/nodejs-revisions/<revision>; binding the
// symlink itself leaves its target unavailable in bwrap.
func toolchainBindSource(toolchainDir string) (string, error) {
	toolchainDir = filepath.Clean(toolchainDir)
	info, err := os.Lstat(toolchainDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		if !info.IsDir() {
			return "", fmt.Errorf("toolchain path is not a directory")
		}
		return toolchainDir, nil
	}

	root, err := filepath.EvalSymlinks(filepath.Dir(toolchainDir))
	if err != nil {
		return "", fmt.Errorf("resolve toolchain root: %w", err)
	}
	source, err := filepath.EvalSymlinks(toolchainDir)
	if err != nil {
		return "", fmt.Errorf("resolve toolchain link: %w", err)
	}
	info, err = os.Stat(source)
	if err != nil {
		return "", fmt.Errorf("stat toolchain target: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("toolchain target is not a directory")
	}
	rel, err := filepath.Rel(root, source)
	if err != nil {
		return "", fmt.Errorf("check toolchain target: %w", err)
	}
	if rel == "." || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("toolchain target escapes managed toolchain root")
	}
	if filepath.Base(toolchainDir) == "nodejs" && filepath.Dir(rel) != "nodejs-revisions" {
		return "", fmt.Errorf("node.js toolchain target is outside nodejs-revisions")
	}
	return source, nil
}

func execTarget(target string, args []string, env []string) error {
	return syscall.Exec(target, args, env)
}

func applyLandlockSelf(spec shimSpec) error {
	_, _, errno := syscall.Syscall(syscall.SYS_PRCTL, prSetNoNewPrivs, 1, 0)
	if errno != 0 && !errors.Is(errno, syscall.ENOSYS) {
		return fmt.Errorf("prctl(PR_SET_NO_NEW_PRIVS): %w", errno)
	}
	if spec.ApplyLandlock {
		var roDirs []string
		var rwDirs []string
		var rwFiles []string

		addRO := func(p string) {
			p = filepath.Clean(p)
			if p == "" || p == "/" {
				return
			}
			if resolved, rerr := filepath.EvalSymlinks(p); rerr == nil && resolved != "" && resolved != "/" {
				p = resolved
			}
			if info, err := os.Stat(p); err == nil && info.IsDir() {
				roDirs = append(roDirs, p)
			}
		}
		addRWDir := func(p string) {
			p = filepath.Clean(p)
			if p == "" || p == "/" {
				return
			}
			if resolved, rerr := filepath.EvalSymlinks(p); rerr == nil && resolved != "" && resolved != "/" {
				p = resolved
			}
			if info, err := os.Stat(p); err == nil && info.IsDir() {
				rwDirs = append(rwDirs, p)
			}
		}
		addRWFile := func(p string) {
			if _, err := os.Stat(p); err == nil {
				rwFiles = append(rwFiles, p)
			}
		}

		for _, sysDir := range []string{"/usr", "/bin", "/sbin", "/lib", "/lib64", "/lib32", "/etc", "/opt", "/proc", "/dev", "/var/cache"} {
			addRO(sysDir)
		}
		for _, dev := range []string{"/dev/null", "/dev/zero", "/dev/urandom", "/dev/random", "/dev/tty"} {
			addRWFile(dev)
		}
		if spec.ToolchainDir != "" {
			addRO(spec.ToolchainDir)
		}
		for _, extra := range spec.ExtraReadPaths {
			addRO(extra)
		}
		if spec.Target != "" {
			addRO(filepath.Dir(spec.Target))
		}
		if spec.WorkDir != "" {
			addRWDir(spec.WorkDir)
		}
		if spec.TmpDir != "" {
			addRWDir(spec.TmpDir)
		}
		if spec.SocketBindDir != "" {
			addRWDir(spec.SocketBindDir)
			addRWDir("/sandbox-sock")
		}
		if spec.OutputBindDir != "" {
			addRWDir(spec.OutputBindDir)
			addRWDir("/sandbox-out")
		}
		if len(rwDirs) == 0 {
			// Fallback for tests without explicit WorkDir: still protect sensitive home/system roots while allowing OS temp.
			addRWDir(os.TempDir())
		}

		rules := make([]landlock.Rule, 0, 4)
		if len(roDirs) > 0 {
			rules = append(rules, landlock.RODirs(roDirs...).IgnoreIfMissing())
		}
		if len(rwDirs) > 0 {
			rules = append(rules, landlock.RWDirs(rwDirs...).IgnoreIfMissing())
		}
		if len(rwFiles) > 0 {
			rules = append(rules, landlock.RWFiles(rwFiles...).IgnoreIfMissing())
		}
		if err := landlock.V5.BestEffort().RestrictPaths(rules...); err != nil {
			return err
		}
	}
	if spec.IsolateNet || spec.RestrictEgress {
		if probeLandlockABI() < 4 {
			return errors.New("network isolation requires Landlock ABI v4 or later")
		}
		var rules []landlock.Rule
		if spec.BindPort > 0 && spec.BindPort <= 65535 {
			rules = append(rules, landlock.BindTCP(uint16(spec.BindPort)))
		}
		// Non-best-effort net restriction: fail closed if the kernel cannot
		// enforce the network ruleset rather than silently allowing egress.
		if err := landlock.V4.RestrictNet(rules...); err != nil {
			return fmt.Errorf("restrict network: %w", err)
		}
	}
	return nil
}

// applyEgressSocketPolicy installs a seccomp filter that rejects newly created
// non-stream IPv4/IPv6 sockets while a runtime egress boundary is active.
// Landlock ABI v4-9 only governs TCP; this closes UDP/raw datagram egress.
func applyEgressSocketPolicy() error {
	const (
		seccompModeFilter = 2
	)
	filter := []unix.SockFilter{
		{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS, K: 0},                                            // 0: load syscall nr
		{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, Jt: 0, Jf: 7, K: unix.SYS_SOCKET},               // 1: if != socket allow (9)
		{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS, K: 16},                                           // 2: load domain arg0
		{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, Jt: 1, Jf: 0, K: unix.AF_INET},                  // 3: AF_INET -> 5
		{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, Jt: 0, Jf: 4, K: unix.AF_INET6},                 // 4: AF_INET6 -> 5, else allow (9)
		{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS, K: 24},                                           // 5: load type arg1
		{Code: unix.BPF_ALU | unix.BPF_AND | unix.BPF_K, K: 0xf},                                         // 6: mask socket type flags
		{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, Jt: 1, Jf: 0, K: unix.SOCK_STREAM},              // 7: stream -> allow (9), else deny
		{Code: unix.BPF_RET | unix.BPF_K, K: uint32(unix.SECCOMP_RET_ERRNO) | uint32(unix.EPERM&0xffff)}, // 8: deny with EPERM
		{Code: unix.BPF_RET | unix.BPF_K, K: uint32(unix.SECCOMP_RET_ALLOW)},                             // 9: allow
	}
	prog := unix.SockFprog{Len: uint16(len(filter)), Filter: &filter[0]}
	_, _, errno := syscall.Syscall(syscall.SYS_PRCTL, prSetNoNewPrivs, 1, 0)
	if errno != 0 && !errors.Is(errno, syscall.ENOSYS) {
		return fmt.Errorf("prctl(PR_SET_NO_NEW_PRIVS): %w", errno)
	}
	_, _, errno = syscall.Syscall6(syscall.SYS_PRCTL, prSetSeccomp, seccompModeFilter, uintptr(unsafe.Pointer(&prog)), 0, 0, 0)
	if errno != 0 {
		return fmt.Errorf("seccomp filter: %w", errno)
	}
	return nil
}

func applyRlimitsSelf(lim WorkloadLimits) error {
	return applyWorkloadRlimits(0, lim)
}

// applyWorkloadRlimits enforces CPU, file size, open-file, and optional process limits on pid
// (0 means current process) using prlimit64, clamping to existing hard limits so unprivileged
// processes can tighten limits without EPERM.
func applyWorkloadRlimits(pid int, lim WorkloadLimits) error {
	if pid < 0 {
		return errors.New("invalid pid for rlimit")
	}
	if lim.CPUSeconds > 0 {
		if err := clampAndSetPrlimit(pid, syscall.RLIMIT_CPU, uint64(lim.CPUSeconds)); err != nil {
			return err
		}
	}
	if lim.MaxFSizeMB > 0 {
		if err := clampAndSetPrlimit(pid, syscall.RLIMIT_FSIZE, uint64(lim.MaxFSizeMB)*1024*1024); err != nil {
			return err
		}
	}
	if lim.MaxNoFile > 0 {
		if err := clampAndSetPrlimit(pid, rlimitNoFile, uint64(lim.MaxNoFile)); err != nil && !errors.Is(err, syscall.EPERM) {
			return err
		}
	}
	if lim.MaxProcs > 0 {
		if err := clampAndSetPrlimit(pid, rlimitNProc, uint64(lim.MaxProcs)); err != nil && !errors.Is(err, syscall.EPERM) {
			return err
		}
	}
	return nil
}

func clampAndSetPrlimit(pid int, resource int, want uint64) error {
	var cur syscall.Rlimit
	if err := getPrlimit(pid, resource, &cur); err == nil {
		if cur.Max != ^uint64(0) && want > cur.Max {
			want = cur.Max
		}
	}
	return setPrlimit(pid, resource, syscall.Rlimit{Cur: want, Max: want})
}

func getPrlimit(pid int, resource int, old *syscall.Rlimit) error {
	_, _, errno := syscall.Syscall6(
		syscall.SYS_PRLIMIT64,
		uintptr(pid),
		uintptr(resource),
		0,
		uintptr(unsafe.Pointer(old)),
		0,
		0,
	)
	if errno != 0 {
		return errno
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
