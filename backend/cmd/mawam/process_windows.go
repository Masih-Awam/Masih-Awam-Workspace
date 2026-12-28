//go:build windows

package main

import (
	"os/exec"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
)

func configureDetached(cmd *exec.Cmd) { launch.ConfigureDetached(cmd) }

func terminatePID(pid int, force bool) error { return launch.TerminatePID(pid, force) }

func processAlive(pid int) bool { return launch.ProcessAlive(pid) }
