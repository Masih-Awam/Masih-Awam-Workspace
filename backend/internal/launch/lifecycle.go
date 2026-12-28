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

// DaemonLauncherEnv tells a launched daemon that its parent already holds the
// profile lifecycle lock while waiting for startup verification.
const DaemonLauncherEnv = "MAWAM_DAEMON_LAUNCHED_BY_LAUNCHER"

// RequireLoopbackEnv forces the spawned runtime to validate a loopback-only bind/issuer.
const RequireLoopbackEnv = "MAWAM_REQUIRE_LOOPBACK"

// StartOptions controls the shared background runtime start.
type StartOptions struct {
	Executable      string
	Flags           ServeFlags
	ServeArgs       []string // forwarded to `serve` (without --open)
	Owner           string
	RequireVerified bool
	RequireLoopback bool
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

func verifyRuntimeRetry(inst Instance, opts VerifyOptions, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		lastErr = VerifyRuntimeWithOptions(inst, opts)
		if lastErr == nil {
			return nil
		}
		var idErr *IdentityError
		if !errors.As(lastErr, &idErr) || idErr.Kind != "unavailable" || time.Now().After(deadline) {
			return lastErr
		}
		time.Sleep(100 * time.Millisecond)
	}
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
	if opts.RequireLoopback {
		if err := ValidateDesktopConfig(cfg); err != nil {
			return StartResult{}, err
		}
	}
	profileID := ProfileID(paths, cfg)
	port := EffectivePort(opts.Flags.Port)
	url := LocalURL(port)
	result := StartResult{Port: port, URL: url, LogFile: paths.LogFile, BootstrapFile: paths.BootstrapFile}

	var startedPID int
	err = WithStartLock(paths.LockFile, func() error {
		// 1. A verified runtime for this profile is authoritative.
		if existing, readErr := ReadInstance(paths.InstanceFile); readErr == nil {
			alive := ProcessAlive(existing.PID)
			sameProcess := false
			if alive && existing.ProcessID != "" {
				if currentID, idErr := ProcessIdentity(existing.PID); idErr == nil && currentID == existing.ProcessID {
					sameProcess = true
				}
			}
			if existing.ProfileID == profileID && sameProcess {
				verifyOpts := VerifyOptions{RequireCompatible: opts.RequireVerified, RequireLoopback: opts.RequireLoopback}
				if verifyErr := verifyRuntimeRetry(existing, verifyOpts, 2*time.Second); verifyErr == nil {
					result.AlreadyRunning = true
					result.Instance = existing
					result.Port = existing.Port
					result.URL = existing.Issuer
					return nil
				} else {
					return fmt.Errorf("refusing to start: workspace pid %d is alive but could not be verified (%v); run `mawam status`, or `mawam stop` if it is stale", existing.PID, verifyErr)
				}
			}
			if existing.ProfileID != profileID && alive && sameProcess {
				return fmt.Errorf("refusing to start: workspace pid %d belongs to a different profile and could not be attached", existing.PID)
			}
			// Dead process, reused PID, or metadata for an exited runtime is stale.
			RemoveInstanceIfOwned(paths.InstanceFile, existing.InstanceID)
			RemovePIDIfOwned(paths.PIDFile, existing.PID)
		} else if !errors.Is(readErr, os.ErrNotExist) {
			return fmt.Errorf("refusing to start: existing runtime metadata is invalid or insecure: %w", readErr)
		}

		// 2. Legacy PID file without metadata is never trusted or signalled.
		if pid, alive := ReadPID(paths.PIDFile); alive {
			return fmt.Errorf("refusing to attach: pid %d has no verifiable Workspace runtime metadata for this profile; stop that process manually before starting Workspace", pid)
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
		env = setEnv(env, DaemonLauncherEnv, "1")
		if opts.RequireLoopback {
			env = setEnv(env, RequireLoopbackEnv, "1")
		} else {
			env = setEnv(env, RequireLoopbackEnv, "0")
		}
		cmd.Env = env
		ConfigureDetached(cmd)
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("start background daemon: %w", err)
		}
		startedPID = cmd.Process.Pid
		startedIdentity, identityErr := ProcessIdentity(startedPID)
		_ = cmd.Process.Release()

		inst, waitErr := WaitForVerifiedRuntime(ctx, paths, profileID, opts.Owner, startedPID, opts.WaitTimeout, opts.RequireLoopback)
		if waitErr != nil {
			terminateVerifiedProcess(startedPID, startedIdentity, identityErr == nil)
			if stale, readErr := ReadInstance(paths.InstanceFile); readErr == nil && stale.PID == startedPID {
				RemoveInstanceIfOwned(paths.InstanceFile, stale.InstanceID)
				RemovePIDIfOwned(paths.PIDFile, startedPID)
			}
			return fmt.Errorf("daemon started (pid %d) but runtime verification failed: %v; inspect %s", startedPID, waitErr, paths.LogFile)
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

func terminateVerifiedProcess(pid int, identity string, haveIdentity bool) {
	if pid <= 0 || !haveIdentity || identity == "" {
		return
	}
	current, err := ProcessIdentity(pid)
	if err != nil || current != identity {
		return
	}
	_ = TerminatePID(pid, false)
	time.Sleep(250 * time.Millisecond)
	if current, err := ProcessIdentity(pid); err == nil && current == identity {
		_ = TerminatePID(pid, true)
	}
}

// StopResult describes a stop attempt.
type StopResult struct {
	Stopped bool
	Forced  bool
	PID     int
}

func runtimeProcessExited(inst Instance) bool {
	if !ProcessAlive(inst.PID) {
		return true
	}
	current, err := ProcessIdentity(inst.PID)
	return err != nil || current != inst.ProcessID
}

func stopInstanceLocked(paths config.XDGPaths, inst Instance, requireLoopback bool) (StopResult, error) {
	if runtimeProcessExited(inst) {
		RemoveInstanceIfOwned(paths.InstanceFile, inst.InstanceID)
		RemovePIDIfOwned(paths.PIDFile, inst.PID)
		return StopResult{}, nil
	}
	if err := VerifyRuntimeWithOptions(inst, VerifyOptions{RequireLoopback: requireLoopback}); err != nil {
		return StopResult{}, fmt.Errorf("refusing to stop unverified Workspace runtime pid %d: %w", inst.PID, err)
	}
	result := StopResult{PID: inst.PID}
	shutdownErr := RequestAuthenticatedShutdown(inst, requireLoopback)
	if shutdownErr != nil {
		// A verified graceful OS signal is only a secondary attempt; Windows
		// refuses this non-forced path and relies on the authenticated endpoint.
		_ = TerminatePID(inst.PID, false)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if runtimeProcessExited(inst) {
			RemoveInstanceIfOwned(paths.InstanceFile, inst.InstanceID)
			RemovePIDIfOwned(paths.PIDFile, inst.PID)
			result.Stopped = true
			return result, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	// Forced fallback is allowed only after re-authenticating the exact process
	// and runtime instance immediately before the signal.
	if runtimeProcessExited(inst) {
		RemoveInstanceIfOwned(paths.InstanceFile, inst.InstanceID)
		RemovePIDIfOwned(paths.PIDFile, inst.PID)
		result.Stopped = true
		return result, nil
	}
	if err := VerifyRuntimeWithOptions(inst, VerifyOptions{RequireLoopback: requireLoopback}); err != nil {
		return StopResult{}, fmt.Errorf("refusing forced stop of pid %d because the runtime could not be re-verified: %w", inst.PID, err)
	}
	if err := TerminatePID(inst.PID, true); err != nil {
		return StopResult{}, fmt.Errorf("graceful shutdown timed out and verified forced stop failed: %w", err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !runtimeProcessExited(inst) {
		time.Sleep(100 * time.Millisecond)
	}
	if !runtimeProcessExited(inst) {
		return StopResult{}, fmt.Errorf("verified forced stop of pid %d did not exit", inst.PID)
	}
	RemoveInstanceIfOwned(paths.InstanceFile, inst.InstanceID)
	RemovePIDIfOwned(paths.PIDFile, inst.PID)
	result.Stopped = true
	result.Forced = true
	return result, nil
}

// Stop gracefully stops the shared runtime only after authenticating its
// recorded process identity and challenge-response endpoint.
func Stop(paths config.XDGPaths) (StopResult, error) {
	var result StopResult
	err := WithStartLock(paths.LockFile, func() error {
		inst, instErr := ReadInstance(paths.InstanceFile)
		if instErr == nil {
			var stopErr error
			result, stopErr = stopInstanceLocked(paths, inst, false)
			return stopErr
		}
		if !errors.Is(instErr, os.ErrNotExist) {
			return fmt.Errorf("refusing to stop: runtime metadata cannot be verified: %w", instErr)
		}
		if pid, alive := ReadPID(paths.PIDFile); alive {
			return fmt.Errorf("refusing to stop unverified Workspace pid %d: verified runtime metadata is missing; stop that process manually", pid)
		}
		if _, statErr := os.Stat(paths.PIDFile); statErr == nil {
			_ = os.Remove(paths.PIDFile)
		}
		return nil
	})
	if err != nil {
		return StopResult{}, err
	}
	return result, nil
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
func StopOwned(paths config.XDGPaths, owner, instanceID string, requireLoopback bool) (bool, error) {
	stopped := false
	err := WithStartLock(paths.LockFile, func() error {
		inst, err := ReadInstance(paths.InstanceFile)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if inst.Owner != owner || inst.InstanceID != instanceID {
			return nil
		}
		if runtimeProcessExited(inst) {
			RemoveInstanceIfOwned(paths.InstanceFile, inst.InstanceID)
			RemovePIDIfOwned(paths.PIDFile, inst.PID)
			return nil
		}
		res, err := stopInstanceLocked(paths, inst, requireLoopback)
		if err != nil {
			return err
		}
		stopped = res.Stopped
		return nil
	})
	if err != nil {
		return false, err
	}
	return stopped, nil
}
