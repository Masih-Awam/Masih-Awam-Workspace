//go:build darwin

package sandboxd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const seatbeltBin = "/usr/bin/sandbox-exec"

func detectOSCapabilities(requested SandboxDriver) SandboxCapabilities {
	_, err := os.Stat(seatbeltBin)
	hasSeatbelt := err == nil
	caps := SandboxCapabilities{
		Seatbelt: hasSeatbelt,
	}
	if requested == DriverBasic || !hasSeatbelt {
		caps.ActiveDriver = DriverBasic
		caps.ResourceLimits = true
		caps.DegradedMode = true
		caps.BlockedReason = "macOS sandbox-exec unavailable or basic driver forced; running in degraded mode."
		return caps
	}
	caps.ActiveDriver = DriverSeatbelt
	caps.FilesystemIsolation = true
	caps.NetworkIsolation = true
	caps.RuntimeEgressIsolation = true
	caps.ResourceLimits = true
	caps.Resources = ResourceCapabilities{CPUTime: true, MaxFileSize: true, MaxOpenFiles: true}
	return caps
}

func applyOSSandbox(workDir string, cmd *exec.Cmd, opts SandboxOptions, driver SandboxDriver) (func(), error) {
	spec, err := buildShimSpec(workDir, cmd, opts, false)
	if err != nil {
		return nil, err
	}
	if err := wrapCmdWithShim(cmd, spec); err != nil {
		return nil, err
	}
	if driver != DriverSeatbelt {
		return nil, nil
	}
	profilePath, err := writeSeatbeltProfile(spec)
	if err != nil {
		return nil, err
	}
	shimArgs := cmd.Args
	args := []string{seatbeltBin, "-f", profilePath}
	args = append(args, shimArgs...)
	cmd.Path = seatbeltBin
	cmd.Args = args
	return func() {
		_ = os.Remove(profilePath)
	}, nil
}

func writeSeatbeltProfile(spec shimSpec) (string, error) {
	var b strings.Builder
	allowSubpath := func(ops, p string) {
		p = filepath.Clean(p)
		if p == "" || p == "." || p == "/" {
			return
		}
		fmt.Fprintf(&b, "(allow %s (subpath %q))\n", ops, p)
		if resolved, rerr := filepath.EvalSymlinks(p); rerr == nil && resolved != p && resolved != "/" {
			fmt.Fprintf(&b, "(allow %s (subpath %q))\n", ops, resolved)
		}
	}
	b.WriteString("(version 1)\n")
	b.WriteString("(deny default)\n")
	b.WriteString("(allow process* signal sysctl-read mach-lookup ipc-posix-shm* ipc-posix-sem user-preference-read)\n")
	b.WriteString("(allow mach-register (global-name-prefix \"org.chromium.Chromium.MachPortRendezvousServer.\"))\n")
	b.WriteString("(allow iokit-open (iokit-user-client-class \"IOSurfaceRootUserClient\"))\n")
	b.WriteString("(allow file-read-metadata)\n")
	b.WriteString("(allow file-read* (literal \"/\"))\n")
	for _, ro := range []string{"/usr", "/bin", "/sbin", "/System", "/Library", "/private/etc", "/private/var/db", "/private/var/run", "/dev"} {
		fmt.Fprintf(&b, "(allow file-read* (subpath %q))\n", ro)
	}
	for _, exeDir := range []string{"/usr", "/bin", "/sbin", "/System", "/Library"} {
		fmt.Fprintf(&b, "(allow file-map-executable (subpath %q))\n", exeDir)
	}
	allowSubpath("file-read* file-map-executable", spec.ToolchainDir)
	for _, extra := range spec.ExtraReadPaths {
		allowSubpath("file-read* file-map-executable", extra)
	}
	if spec.Target != "" {
		allowSubpath("file-read* file-map-executable", filepath.Dir(spec.Target))
	}
	if selfExe, selfErr := os.Executable(); selfErr == nil {
		allowSubpath("file-read* file-map-executable", filepath.Dir(selfExe))
	}
	b.WriteString("(allow file-read* file-write* (literal \"/dev/null\") (literal \"/dev/zero\") (literal \"/dev/dtracehelper\"))\n")
	b.WriteString("(allow file-ioctl (literal \"/dev/null\") (literal \"/dev/zero\") (literal \"/dev/dtracehelper\"))\n")
	allowSubpath("file-read* file-write*", spec.WorkDir)
	allowSubpath("file-read* file-write*", spec.TmpDir)
	if spec.IsolateNet {
		b.WriteString("(deny network*)\n")
	} else if spec.AllowProvisioningEgress {
		b.WriteString("(allow network-bind (local ip \"localhost:*\"))\n")
		b.WriteString("(allow network-inbound (local ip \"localhost:*\"))\n")
		b.WriteString("(allow network-outbound)\n")
	} else {
		b.WriteString("(allow network-bind (local ip \"localhost:*\"))\n")
		b.WriteString("(allow network-inbound (local ip \"localhost:*\"))\n")
		b.WriteString("(allow network-outbound (remote ip \"localhost:*\"))\n")
	}

	tmpParent := spec.TmpDir
	if tmpParent == "" {
		tmpParent = os.TempDir()
	}
	f, err := os.CreateTemp(tmpParent, "mawam-seatbelt-*.sb")
	if err != nil {
		return "", err
	}
	path := f.Name()
	if _, err := f.WriteString(b.String()); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

func applyLandlockSelf(_ shimSpec) error { return nil }
func applyEgressSocketPolicy() error     { return nil }

func execTarget(target string, args []string, env []string) error {
	return syscall.Exec(target, args, env)
}

func applyRlimitsSelf(lim WorkloadLimits) error {
	return applyWorkloadRlimits(0, lim)
}

func applyWorkloadRlimits(_ int, lim WorkloadLimits) error {
	if lim.CPUSeconds > 0 {
		_ = syscall.Setrlimit(syscall.RLIMIT_CPU, &syscall.Rlimit{Cur: uint64(lim.CPUSeconds), Max: uint64(lim.CPUSeconds)})
	}
	if lim.MaxFSizeMB > 0 {
		v := uint64(lim.MaxFSizeMB) * 1024 * 1024
		_ = syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: v, Max: v})
	}
	if lim.MaxNoFile > 0 {
		_ = syscall.Setrlimit(syscall.RLIMIT_NOFILE, &syscall.Rlimit{Cur: uint64(lim.MaxNoFile), Max: uint64(lim.MaxNoFile)})
	}
	return nil
}
