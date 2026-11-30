//go:build unix

package sandboxd

import (
	"os/exec"
	"syscall"
	"time"
)

// contain makes a timeout kill the connector and everything it started, not only the connector itself: a hung child
// would otherwise keep the output pipe open and the request waiting.
func contain(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
}
