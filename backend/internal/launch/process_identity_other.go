//go:build !linux && !darwin && !windows

package launch

import "fmt"

func processIsZombie(int) bool { return false }

func processIdentity(pid int) (string, error) {
	return "", fmt.Errorf("process identity is unavailable on this platform for pid %d", pid)
}
