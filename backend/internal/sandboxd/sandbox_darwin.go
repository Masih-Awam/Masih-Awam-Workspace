//go:build darwin

package sandboxd

import (
	"os"
	"os/exec"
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
	// Advertise runtime bind-port-only egress only after native sandbox-exec
	// enforcement of the generated profile passes the on-host behavior probe.
	caps.RuntimeEgressIsolation = probeSeatbeltRuntimeEgress()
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
