//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

// The unprivileged identity the connector sandbox drops to; the runner keeps root so it can give each workload
// its own UID, cgroup and network rules.
const sandboxUID, sandboxGID = 65532, 65532

const runnerLoopbackAddr = "127.0.0.1:9001"

// superviseAll runs the sandbox and the runner as two child processes of one container (SANDBOX_ROLE=all).
// The runner listens on loopback only, the sandbox drops to 65532, and if either exits the other is stopped so the
// container restarts as a whole.
func superviseAll() error {
	if os.Geteuid() != 0 {
		return errors.New("SANDBOX_ROLE=all must start as root (user 0:65532) so the runner can isolate workloads")
	}
	runnerTokenFile := env("RUNNER_TOKEN_FILE", "/run/runner/token")
	if err := os.Setenv("RUNNER_TOKEN_FILE", runnerTokenFile); err != nil {
		return err
	}
	// Created before either child starts: the runner only reads it, the sandbox only reads it back.
	if _, err := loadOrGenerateToken("RUNNER_TOKEN", "RUNNER_TOKEN_FILE", true); err != nil {
		return fmt.Errorf("runner token: %w", err)
	}
	for _, p := range []string{filepath.Dir(runnerTokenFile), runnerTokenFile} {
		if err := os.Chown(p, sandboxUID, sandboxGID); err != nil {
			return fmt.Errorf("runner token owner: %w", err)
		}
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}

	runner := exec.Command(self, "-role", "runner")
	runner.Env = append(os.Environ(),
		"SANDBOX_ROLE=runner",
		"SANDBOX_ADDR="+runnerLoopbackAddr,
		"SANDBOX_TOKEN_FILE="+runnerTokenFile,
	)
	sandbox := exec.Command(self, "-role", "sandbox")
	sandbox.Env = append(os.Environ(),
		"SANDBOX_ROLE=sandbox",
		"RUNNER_URL=http://"+runnerLoopbackAddr,
	)
	sandbox.SysProcAttr = &syscall.SysProcAttr{
		Credential: &syscall.Credential{Uid: sandboxUID, Gid: sandboxGID, Groups: []uint32{}},
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	children := []*exec.Cmd{runner, sandbox}
	exited := make(chan error, len(children))
	for _, c := range children {
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		if err := c.Start(); err != nil {
			stopAll(children)
			return fmt.Errorf("start %s: %w", c.Args[2], err)
		}
		go func(c *exec.Cmd) { exited <- fmt.Errorf("%s exited: %w", c.Args[2], c.Wait()) }(c)
	}
	slog.Info("supervising", "runner", runnerLoopbackAddr, "sandbox", env("SANDBOX_ADDR", ":9000"))

	select {
	case err := <-exited:
		stopAll(children)
		return err
	case <-ctx.Done():
		stopAll(children)
		for range children {
			select {
			case <-exited:
			case <-time.After(12 * time.Second):
			}
		}
		return nil
	}
}

func stopAll(children []*exec.Cmd) {
	for _, c := range children {
		if c.Process != nil {
			_ = c.Process.Signal(syscall.SIGTERM)
		}
	}
}
