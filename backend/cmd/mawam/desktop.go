package main

import (
	"os"
	"runtime"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
)

func runDesktop(args []string) error {
	f, err := parseServeFlags(args)
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	desktopPath, err := launch.ResolveDesktopBinary(exe, runtime.GOOS)
	if err != nil {
		return err
	}
	return launch.SpawnDesktop(desktopPath, launch.ServeFlags{
		Port: f.port, Bind: f.bind, Issuer: f.issuer, WebDir: f.webDir,
	})
}
