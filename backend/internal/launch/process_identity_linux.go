//go:build linux

package launch

import (
	"fmt"
	"os"
	"strings"
)

func processIsZombie(pid int) bool {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	text := string(stat)
	idx := strings.LastIndex(text, ") ")
	return idx >= 0 && idx+2 < len(text) && text[idx+2] == 'Z'
}

func processIdentity(pid int) (string, error) {
	if pid <= 0 {
		return "", fmt.Errorf("invalid pid")
	}
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return "", err
	}
	text := string(stat)
	idx := strings.LastIndex(text, ") ")
	if idx < 0 {
		return "", fmt.Errorf("cannot parse process stat")
	}
	fields := strings.Fields(text[idx+2:])
	if len(fields) <= 19 {
		return "", fmt.Errorf("process stat is incomplete")
	}
	boot, _ := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return "linux:" + strings.TrimSpace(string(boot)) + ":" + fields[19], nil
}
