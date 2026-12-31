package sandboxd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	sandboxShimArg   = "__mawam_sandbox_shim__"
	sandboxShimEnv   = "MAWAM_SANDBOX_SPEC"
	windowsRunnerArg = "__mawam_windows_runner__"
)

type sandboxExitError struct{ code int }

func (e *sandboxExitError) Error() string {
	return fmt.Sprintf("sandboxed workload exited with code %d", e.code)
}

type shimSpec struct {
	Target                  string         `json:"target"`
	Args                    []string       `json:"args"`
	WorkDir                 string         `json:"workDir,omitempty"`
	TmpDir                  string         `json:"tmpDir,omitempty"`
	SocketBindDir           string         `json:"socketBindDir,omitempty"`
	OutputBindDir           string         `json:"outputBindDir,omitempty"`
	ReadOnlyWorkDir         bool           `json:"readOnlyWorkDir,omitempty"`
	TmpfsSizeBytes          int64          `json:"tmpfsSizeBytes,omitempty"`
	QuotaScratchDirs        []string       `json:"quotaScratchDirs,omitempty"`
	ToolchainDir            string         `json:"toolchainDir,omitempty"`
	ExtraReadPaths          []string       `json:"extraReadPaths,omitempty"`
	IsolateNet              bool           `json:"isolateNet,omitempty"`
	RestrictEgress          bool           `json:"restrictEgress,omitempty"`
	AllowProvisioningEgress bool           `json:"allowProvisioningEgress,omitempty"`
	BindPort                int            `json:"bindPort,omitempty"`
	Limits                  WorkloadLimits `json:"limits"`
	ApplyLandlock           bool           `json:"applyLandlock,omitempty"`

	// Windows native sandbox fields (populated only on Windows).
	WindowsAccountRole     string   `json:"windowsAccountRole,omitempty"`
	WindowsStateDir        string   `json:"windowsStateDir,omitempty"`
	WindowsReadCapability  string   `json:"windowsReadCapability,omitempty"`
	WindowsWriteCapability string   `json:"windowsWriteCapability,omitempty"`
	WindowsScratchRoot     string   `json:"windowsScratchRoot,omitempty"`
	WindowsQuotaBytes      int64    `json:"windowsQuotaBytes,omitempty"`
	WindowsQuotaDirs       []string `json:"windowsQuotaDirs,omitempty"`
}

func init() {
	if len(os.Args) >= 2 && os.Args[1] == windowsRunnerArg {
		os.Exit(runWindowsSandboxRunnerMain())
	}
	if len(os.Args) >= 2 && os.Args[1] == sandboxShimArg {
		if err := executeSandboxShim(); err != nil {
			var exitErr *sandboxExitError
			if errors.As(err, &exitErr) {
				os.Exit(exitErr.code)
			}
			_, _ = fmt.Fprintf(os.Stderr, "mawam sandbox shim: %v\n", err)
			os.Exit(126)
		}
		os.Exit(0)
	}
}

func executeSandboxShim() error {
	raw := os.Getenv(sandboxShimEnv)
	_ = os.Unsetenv(sandboxShimEnv)
	if raw == "" {
		return errors.New("missing sandbox specification")
	}
	var spec shimSpec
	if err := json.Unmarshal([]byte(raw), &spec); err != nil {
		return fmt.Errorf("invalid sandbox specification: %w", err)
	}
	if spec.Target == "" {
		return errors.New("empty sandbox target executable")
	}
	if err := applyRlimitsSelf(spec.Limits); err != nil {
		return fmt.Errorf("apply resource limits: %w", err)
	}
	if spec.ApplyLandlock || spec.RestrictEgress {
		if err := applyLandlockSelf(spec); err != nil {
			return fmt.Errorf("apply landlock rules: %w", err)
		}
	}
	if spec.RestrictEgress {
		if err := applyEgressSocketPolicy(); err != nil {
			return fmt.Errorf("apply egress socket policy: %w", err)
		}
	}
	return execSandboxTarget(spec)
}

func buildShimSpec(workDir string, cmd *exec.Cmd, opts SandboxOptions, applyLandlock bool) (shimSpec, error) {
	if cmd.Path == "" {
		return shimSpec{}, errors.New("workload command path is empty")
	}
	target := cmd.Path
	if !filepath.IsAbs(target) && !strings.ContainsRune(target, os.PathSeparator) {
		resolved, err := exec.LookPath(target)
		if err != nil {
			return shimSpec{}, fmt.Errorf("resolve executable %q: %w", target, err)
		}
		target = resolved
	}
	absTarget, err := filepath.Abs(target)
	if err == nil {
		target = absTarget
	}
	args := make([]string, 0, len(cmd.Args)+1)
	if len(cmd.Args) == 0 {
		args = append(args, target)
	} else {
		args = append(args, cmd.Args...)
		args[0] = target
	}
	extraRead := make([]string, 0, len(opts.ExtraReadPaths))
	for _, p := range opts.ExtraReadPaths {
		if abs := absOrEmpty(p); abs != "" {
			extraRead = append(extraRead, abs)
		}
	}
	spec := shimSpec{
		Target:                  target,
		Args:                    args,
		WorkDir:                 absOrEmpty(workDir),
		TmpDir:                  absOrEmpty(opts.TmpDir),
		SocketBindDir:           absOrEmpty(opts.SocketBindDir),
		OutputBindDir:           absOrEmpty(opts.OutputBindDir),
		ReadOnlyWorkDir:         opts.ReadOnlyWorkDir,
		TmpfsSizeBytes:          opts.TmpfsSizeBytes,
		QuotaScratchDirs:        append([]string(nil), opts.QuotaScratchDirs...),
		ToolchainDir:            absOrEmpty(opts.ToolchainDir),
		ExtraReadPaths:          extraRead,
		IsolateNet:              opts.IsolateNet,
		RestrictEgress:          opts.RestrictEgress,
		AllowProvisioningEgress: opts.AllowProvisioningEgress,
		BindPort:                opts.BindPort,
		Limits:                  opts.Limits,
		ApplyLandlock:           applyLandlock,
	}
	if err := augmentShimSpecForPlatform(&spec, opts, workDir); err != nil {
		return shimSpec{}, err
	}
	return spec, nil
}

func absOrEmpty(p string) string {
	if strings.TrimSpace(p) == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return abs
}

func wrapCmdWithShim(cmd *exec.Cmd, spec shimSpec) error {
	selfExe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve self executable for sandbox shim: %w", err)
	}
	specBytes, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	env := cmd.Env
	if env == nil {
		env = os.Environ()
	} else {
		env = append([]string(nil), env...)
	}
	// Strip any prior MAWAM_SANDBOX_SPEC entry before injecting the authoritative spec.
	filtered := make([]string, 0, len(env)+1)
	prefix := sandboxShimEnv + "="
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			continue
		}
		filtered = append(filtered, entry)
	}
	filtered = append(filtered, prefix+string(specBytes))
	cmd.Env = filtered
	cmd.Path = selfExe
	cmd.Args = []string{selfExe, sandboxShimArg}
	return nil
}
