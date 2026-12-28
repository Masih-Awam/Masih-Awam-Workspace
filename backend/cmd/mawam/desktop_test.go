package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRunDesktopRequiresInstalledDesktopEntryPoint(t *testing.T) {
	t.Setenv("MAWAM_HOME", t.TempDir())
	t.Setenv("MAWAM_DESKTOP_BIN", "")
	t.Setenv("PATH", t.TempDir())
	err := runDesktop([]string{"--port", "8999"})
	if err == nil {
		t.Fatal("expected a clear error when desktop components are not installed")
	}
	if !strings.Contains(err.Error(), "desktop components are not installed") || !strings.Contains(err.Error(), "never substitutes a browser window") {
		t.Fatalf("unexpected missing desktop error: %v", err)
	}
	if err := runDesktop([]string{"--unknown-flag"}); err == nil {
		t.Fatal("expected desktop flag parse error")
	}
	// An explicit override that is not a usable executable must fail closed.
	bad := filepath.Join(t.TempDir(), "not-desktop")
	t.Setenv("MAWAM_DESKTOP_BIN", bad)
	if err := runDesktop(nil); err == nil || !strings.Contains(err.Error(), "not a usable desktop executable") {
		t.Fatalf("expected invalid MAWAM_DESKTOP_BIN error, got %v", err)
	}
	if runtime.GOOS != "windows" {
		failing := filepath.Join(t.TempDir(), "mawam-desktop")
		script := "#!/bin/sh\necho 'missing WebKitGTK runtime' >&2\nexit 1\n"
		if err := os.WriteFile(failing, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("MAWAM_DESKTOP_BIN", failing)
		err := runDesktop(nil)
		if err == nil || !strings.Contains(err.Error(), "desktop process exited during startup") || !strings.Contains(err.Error(), "missing WebKitGTK runtime") {
			t.Fatalf("expected early desktop failure guidance with log, got %v", err)
		}
	}
}
