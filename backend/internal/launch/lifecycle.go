package launch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
)

// DaemonOwnerEnv lets the desktop launcher tag the shared backend it starts so
// only that owner may stop it later.
const DaemonOwnerEnv = "MAWAM_DAEMON_OWNER"

// StartOptions controls the shared background runtime start.
type StartOptions struct {
	Executable      string
	Flags           ServeFlags
	ServeArgs       []string // forwarded to `serve` (without --open)
	Owner           string
	RequireVerified bool
	WaitTimeout     time.Duration
	Out             io.Writer
}

// StartResult describes the runtime after Ensure.
type StartResult struct {
	AlreadyRunning bool
	StartedByUs    bool
	Instance       Instance
	Port           string
	URL            string
	LogFile        string
	BootstrapFile  string
}

// ReadPID reads a pid file safely.
func ReadPID(path string) (int, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		return 0, false
	}
	return pid, ProcessAlive(pid)
}

// WritePID writes the process pid atomically with 0600 permissions.
func WritePID(path string, pid int) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strconv.Itoa(pid)+"\n"), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// Start ensures the shared Workspace runtime is running for the profile.
func Start(ctx context.Context, opts StartOptions) (StartResult, error) {
	if strings.TrimSpace(opts.Executable) == "" {
		return StartResult{}, errors.New("runtime executable is required")
	}
	if opts.Owner == "" {
		opts.Owner = "cli"
	}
	if opts.WaitTimeout <= 0 {
		opts.WaitTimeout = 12 * time.Second
	}
	paths, err := ApplyConfigDefaults(opts.Flags)
	if err != nil {
		return StartResult{}, err
	}
	cfg, err := config.Load()
	if err != nil {
		return StartResult{}, err
	}
	profileID := ProfileID(paths, cfg)
	port := EffectivePort(opts.Flags.Port)
	url := LocalURL(port)
	result := StartResult{Port: port, URL: url, LogFile: paths.LogFile, BootstrapFile: paths.BootstrapFile}

	var startedPID int
	var inst Instance
	err = WithStartLock(paths.LockFile, func() error {
		// 1. A verified runtime for this profile is authoritative.
		if existing, readErr := ReadInstance(paths.InstanceFile); readErr == nil {
			if existing.ProfileID == profileID && VerifyRuntime(existing, opts.RequireVerified) == nil {
				result.AlreadyRunning = true
				result.Instance = existing
				result.Port = existing.Port
				result.URL = existing.Issuer
				return nil
			}
			if ProcessAlive(existing.PID) {
				verifyErr := VerifyRuntime(existing, opts.RequireVerified)
				if verifyErr == nil {
					verifyErr = &IdentityError{Kind: "unverified", Detail: "runtime metadata belongs to a different profile"}
				}
				return fmt.Errorf("refusing to start: workspace pid %d is alive but could not be verified (%v); run `mawam status`, or `mawam stop` if it is stale", existing.PID, verifyErr)
			}
			// Dead process: stale metadata can be cleaned up safely.
			_ = os.Remove(paths.InstanceFile)
			_ = os.Remove(paths.PIDFile)
		}

		// 2. Legacy PID file without metadata.
		if pid, alive := ReadPID(paths.PIDFile); alive {
			if !opts.RequireVerified {
				result.AlreadyRunning = true
				result.Instance = Instance{PID: pid, Owner: "cli", Port: port, Issuer: url}
				return nil
			}
			return fmt.Errorf("refusing to attach: pid %d has no verifiable Workspace runtime metadata for this profile", pid)
		} else if _, statErr := os.Stat(paths.PIDFile); statErr == nil {
			_ = os.Remove(paths.PIDFile)
		}

		// 3. A foreign process on the configured port must never be killed.
		if ProbeListener(cfg.BindHost, port) {
			return fmt.Errorf("port %s is already in use by a process that Workspace did not start; stop that process or choose another --port", port)
		}

		if err := os.MkdirAll(filepath.Dir(paths.LogFile), 0o700); err != nil {
			return err
		}
		logFile, err := os.OpenFile(paths.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return err
		}
		defer func() { _ = logFile.Close() }()

		childArgs := append([]string{"serve"}, StripOpenFlag(opts.ServeArgs)...)
		cmd := exec.Command(opts.Executable, childArgs...)
		cmd.Stdout = logFile
		cmd.Stderr = logFile
		cmd.Stdin = nil
		env := os.Environ()
		env = setEnv(env, DaemonOwnerEnv, opts.Owner)
		cmd.Env = env
		ConfigureDetached(cmd)
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("start background daemon: %w", err)
		}
		startedPID = cmd.Process.Pid
		_ = cmd.Process.Release()

		inst, err = WaitForVerifiedRuntime(ctx, paths, profileID, opts.Owner, startedPID, opts.WaitTimeout)
		if err != nil {
			_ = TerminatePID(startedPID, false)
			time.Sleep(250 * time.Millisecond)
			_ = TerminatePID(startedPID, true)
			return fmt.Errorf("daemon started (pid %d) but runtime verification failed: %v; inspect %s", startedPID, err, paths.LogFile)
		}
		result.Instance = inst
		result.StartedByUs = true
		result.Port = inst.Port
		result.URL = inst.Issuer
		return nil
	})
	if err != nil {
		return StartResult{}, err
	}
	if !result.AlreadyRunning && startedPID == 0 {
		return StartResult{}, errors.New("runtime did not start")
	}
	return result, nil
}

func setEnv(env []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	replaced := false
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			out = append(out, prefix+value)
			replaced = true
			continue
		}
		out = append(out, entry)
	}
	if !replaced {
		out = append(out, prefix+value)
	}
	return out
}

// StopResult describes a stop attempt.
type StopResult struct {
	Stopped bool
	Forced  bool
	PID     int
}

// Stop gracefully stops the shared runtime if its PID is alive. It never
// signals a process unless the PID came from the profile's runtime state.
func Stop(paths config.XDGPaths) (StopResult, error) {
	inst, instErr := ReadInstance(paths.InstanceFile)
	pid, alive := 0, false
	if instErr == nil && ProcessAlive(inst.PID) {
		pid, alive = inst.PID, true
	} else {
		pid, alive = ReadPID(paths.PIDFile)
	}
	if !alive {
		_ = os.Remove(paths.PIDFile)
		if instErr == nil {
			RemoveInstanceIfOwned(paths.InstanceFile, inst.InstanceID)
		}
		return StopResult{}, nil
	}
	if err := TerminatePID(pid, false); err != nil {
		return StopResult{}, err
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if !ProcessAlive(pid) {
			_ = os.Remove(paths.PIDFile)
			if instErr == nil {
				RemoveInstanceIfOwned(paths.InstanceFile, inst.InstanceID)
			}
			return StopResult{Stopped: true, PID: pid}, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = TerminatePID(pid, true)
	_ = os.Remove(paths.PIDFile)
	if instErr == nil {
		RemoveInstanceIfOwned(paths.InstanceFile, inst.InstanceID)
	}
	return StopResult{Stopped: true, Forced: true, PID: pid}, nil
}

// RemovePIDIfOwned deletes the pid file only if it still records pid.
func RemovePIDIfOwned(path string, pid int) {
	if path == "" || pid <= 0 {
		return
	}
	if current, ok := ReadPID(path); ok && current != pid {
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	if strings.TrimSpace(string(raw)) == strconv.Itoa(pid) {
		_ = os.Remove(path)
	}
}

// StopOwned stops the runtime only when it is still the exact instance and
// owner a launcher started. A daemon started by the CLI is left untouched.
func StopOwned(paths config.XDGPaths, owner, instanceID string) (bool, error) {
	inst, err := ReadInstance(paths.InstanceFile)
	if err != nil {
		return false, nil
	}
	if inst.Owner != owner || inst.InstanceID != instanceID {
		return false, nil
	}
	if !ProcessAlive(inst.PID) {
		RemoveInstanceIfOwned(paths.InstanceFile, inst.InstanceID)
		return false, nil
	}
	if err := TerminatePID(inst.PID, false); err != nil {
		return false, err
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if !ProcessAlive(inst.PID) {
			_ = os.Remove(paths.PIDFile)
			RemoveInstanceIfOwned(paths.InstanceFile, inst.InstanceID)
			return true, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = TerminatePID(inst.PID, true)
	_ = os.Remove(paths.PIDFile)
	RemoveInstanceIfOwned(paths.InstanceFile, inst.InstanceID)
	return true, nil
}
