package sandboxd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// SandboxDriver selects the unprivileged OS-level workload isolation backend.
type SandboxDriver string

const (
	DriverAuto     SandboxDriver = "auto"
	DriverBwrap    SandboxDriver = "bwrap"
	DriverLandlock SandboxDriver = "landlock"
	DriverSeatbelt SandboxDriver = "seatbelt"
	DriverWindows  SandboxDriver = "windows-restricted"
	DriverBasic    SandboxDriver = "basic"
)

// ResourceCapabilities records which resource bounds the active driver enforces.
// A false field means the control is not advertised on this platform; it must never
// be inferred from ResourceLimits alone.
type ResourceCapabilities struct {
	CPUTime                 bool   `json:"cpuTime"`
	Memory                  bool   `json:"memory"`
	MaxProcesses            bool   `json:"maxProcesses"`
	MaxFileSize             bool   `json:"maxFileSize"`
	MaxOpenFiles            bool   `json:"maxOpenFiles"`
	StorageQuota            bool   `json:"storageQuota"`
	StorageQuotaEnforcement string `json:"storageQuotaEnforcement,omitempty"`
}

// SandboxCapabilities describes the unprivileged OS isolation mechanisms available on this host.
type SandboxCapabilities struct {
	ActiveDriver        SandboxDriver `json:"activeDriver"`
	BwrapAvailable      bool          `json:"bwrapAvailable"`
	LandlockABI         int           `json:"landlockAbi"`
	Seatbelt            bool          `json:"seatbelt"`
	FilesystemIsolation bool          `json:"filesystemIsolation"`
	ProcessIsolation    bool          `json:"processIsolation"`
	NetworkIsolation    bool          `json:"networkIsolation"`
	// RuntimeEgressIsolation reports whether the active driver can enforce the
	// workload runtime egress policy: no outbound TCP/UDP (and no non-loopback
	// inbound) while keeping the allocated loopback listener reachable from the
	// host proxy. Linux Landlock and macOS Seatbelt additionally restrict binds
	// to the allocated port; Windows roleLocal enforces loopback-only egress via
	// verified firewall/WFP policy with the host reaching the allocated server.
	RuntimeEgressIsolation bool                 `json:"runtimeEgressIsolation"`
	ResourceLimits         bool                 `json:"resourceLimits"`
	StorageQuotaIsolation  bool                 `json:"storageQuotaIsolation"`
	DegradedMode           bool                 `json:"degradedMode"`
	SetupRequired          bool                 `json:"setupRequired,omitempty"`
	SetupCommand           string               `json:"setupCommand,omitempty"`
	BlockedReason          string               `json:"blockedReason,omitempty"`
	Resources              ResourceCapabilities `json:"resources"`
}

func requireOSSandbox() bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("WORKLOAD_ALLOW_UNSAFE_BASIC")), "true") {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("WORKLOAD_REQUIRE_OS_SANDBOX")), "false") {
		return false
	}
	return true
}

// validateWorkloadAdmission enforces the effective OS sandbox policy across readiness and execution.
func validateWorkloadAdmission(caps SandboxCapabilities, opts SandboxOptions) error {
	if requireOSSandbox() && (caps.ActiveDriver == DriverBasic || caps.DegradedMode) {
		msg := "OS sandbox required (WORKLOAD_REQUIRE_OS_SANDBOX=true by default; requires bwrap, Linux Landlock, macOS sandbox-exec, or the native Windows restricted driver)"
		if caps.BlockedReason != "" {
			msg += ": " + caps.BlockedReason
		}
		return errors.New(msg)
	}
	if opts.IsolateNet && requireOSSandbox() && !caps.NetworkIsolation {
		return fmt.Errorf("workload requires network isolation under strict OS sandbox policy, but active driver %q does not enforce network isolation", caps.ActiveDriver)
	}
	if opts.RestrictEgress {
		if opts.BindPort < 0 || opts.BindPort > 65535 {
			return errors.New("runtime egress isolation requires a valid allocated bind port")
		}
		if requireOSSandbox() && !caps.RuntimeEgressIsolation {
			return fmt.Errorf("runtime requires bind-port-only egress isolation, but active driver %q does not enforce it", caps.ActiveDriver)
		}
	}
	return nil
}

// StrictReady reports whether a kernel-enforced or namespace OS sandbox is active when required.
func (c SandboxCapabilities) StrictReady() bool {
	return validateWorkloadAdmission(c, SandboxOptions{}) == nil
}

// SandboxOptions configures OS-level isolation for a single workload command.
type SandboxOptions struct {
	ToolchainDir     string
	ExtraReadPaths   []string
	TmpDir           string
	SocketBindDir    string
	OutputBindDir    string
	ReadOnlyWorkDir  bool
	TmpfsSizeBytes   int64
	QuotaScratchDirs []string
	IsolateNet       bool
	// RestrictEgress denies outbound TCP/UDP and non-allocated binds while
	// allowing the runtime to listen on BindPort for the host-side proxy.
	RestrictEgress          bool
	AllowProvisioningEgress bool
	BindPort                int
	Limits                  WorkloadLimits
	Driver                  SandboxDriver
}

// DetectCapabilities probes the host OS for supported unprivileged sandboxing features
// (Bubblewrap user namespaces, Linux Landlock LSM, or macOS Seatbelt).
func DetectCapabilities() SandboxCapabilities {
	return detectOSCapabilities(requestedDriverFromEnv())
}

func requestedDriverFromEnv() SandboxDriver {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv("SANDBOX_DRIVER")))
	switch SandboxDriver(raw) {
	case DriverBwrap, DriverLandlock, DriverSeatbelt, DriverWindows, DriverBasic:
		return SandboxDriver(raw)
	case "windows":
		return DriverWindows
	default:
		return DriverAuto
	}
}

// PrepareIsolatedWorkload applies the strict OS-level isolation boundary for an untrusted workload command.
func PrepareIsolatedWorkload(workloadKey, workDir string, cmd *exec.Cmd, opts SandboxOptions) (func(), error) {
	return prepareIsolatedWorkloadWithOptions(workloadKey, workDir, cmd, opts)
}

// prepareIsolatedWorkload is the unified OS isolation boundary for all untrusted workloads
// (build/lint, unit tests, browser checks, video renders, and preview runtimes).
func prepareIsolatedWorkload(workloadKey, workDir string, cmd *exec.Cmd, lim WorkloadLimits, isolateNet bool) (func(), error) {
	return prepareIsolatedWorkloadWithOptions(workloadKey, workDir, cmd, SandboxOptions{
		IsolateNet: isolateNet,
		Limits:     lim,
	})
}

func prepareIsolatedWorkloadWithOptions(workloadKey, workDir string, cmd *exec.Cmd, opts SandboxOptions) (func(), error) {
	_ = workloadKey
	if opts.Driver == "" {
		opts.Driver = requestedDriverFromEnv()
	}
	if opts.TmpDir == "" && workDir != "" {
		opts.TmpDir = workDir + string(os.PathSeparator) + ".tmp"
	}
	caps := detectOSCapabilities(opts.Driver)
	if err := validateWorkloadAdmission(caps, opts); err != nil {
		return nil, err
	}

	configureWorkloadCmd(cmd, opts.IsolateNet)
	if cmd.Path == "" {
		return nil, errors.New("workload command path is empty")
	}
	cleanupDriver, err := applyOSSandbox(workDir, cmd, opts, caps.ActiveDriver)
	if err != nil {
		return nil, fmt.Errorf("workload OS sandbox (%s) failed: %w", caps.ActiveDriver, err)
	}

	return func() {
		if cleanupDriver != nil {
			cleanupDriver()
		}
		pid := 0
		if cmd.Process != nil {
			pid = cmd.Process.Pid
		}
		terminateAndVerifyWorkload(pid, nil)
	}, nil
}
