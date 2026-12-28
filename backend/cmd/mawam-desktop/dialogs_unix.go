//go:build !windows

package main

import (
	"os/exec"
	"runtime"
)

func showFatalDialog(title, message string) {
	if runtime.GOOS == "darwin" {
		script := `display alert ` + appleScriptString(title) + ` message ` + appleScriptString(message) + ` as critical`
		_ = exec.Command("osascript", "-e", script).Run()
		return
	}
	if zenity, err := exec.LookPath("zenity"); err == nil {
		if exec.Command(zenity, "--error", "--title", title, "--text", message).Run() == nil {
			return
		}
	}
	if kdialog, err := exec.LookPath("kdialog"); err == nil {
		_ = exec.Command(kdialog, "--title", title, "--error", message).Run()
	}
}

func appleScriptString(s string) string {
	out := `"`
	for _, r := range s {
		switch r {
		case '\\', '"':
			out += `\` + string(r)
		case '\n':
			out += `\n`
		default:
			out += string(r)
		}
	}
	return out + `"`
}
