//go:build !windows

package sandboxd

import "fmt"

// WindowsSandboxSetupCommand is shown to users in CLI/UI guidance.
const WindowsSandboxSetupCommand = "mawam sandbox-setup"

// RunWindowsSandboxSetupCLI reports that native Windows setup is unavailable on this OS.
func RunWindowsSandboxSetupCLI(_ []string) error {
	return fmt.Errorf("native Windows sandbox setup is only available on Windows")
}

func platformToolchainSandboxGate() (bool, string) { return true, "" }
