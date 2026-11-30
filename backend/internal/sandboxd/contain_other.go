//go:build !unix

package sandboxd

import (
	"os/exec"
	"time"
)

// contain on platforms without process groups still stops waiting soon after the timeout.
func contain(cmd *exec.Cmd) { cmd.WaitDelay = 2 * time.Second }
