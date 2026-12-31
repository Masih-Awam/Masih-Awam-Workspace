//go:build !linux && !darwin && !windows

package sandboxd

import "os/exec"

func detectOSCapabilities(_ SandboxDriver) SandboxCapabilities {
	return SandboxCapabilities{
		ActiveDriver:  DriverBasic,
		DegradedMode:  true,
		BlockedReason: "OS-level workload sandboxing is not supported on this platform.",
	}
}

func applyOSSandbox(_ string, _ *exec.Cmd, _ SandboxOptions, _ SandboxDriver) (func(), error) {
	return nil, nil
}

func applyLandlockSelf(_ shimSpec) error { return nil }
func applyEgressSocketPolicy() error     { return nil }
func applyRlimitsSelf(_ WorkloadLimits) error {
	return nil
}
func execTarget(target string, args []string, env []string) error {
	cmd := exec.Command(target, args[1:]...)
	cmd.Env = env
	return cmd.Run()
}
func applyWorkloadRlimits(_ int, _ WorkloadLimits) error { return nil }
