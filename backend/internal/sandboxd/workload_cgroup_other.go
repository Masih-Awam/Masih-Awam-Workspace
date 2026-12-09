//go:build !linux

package sandboxd

import (
	"os/exec"
	"time"
)

type workloadCgroup struct{}

func createWorkloadCgroup(_ string, _ WorkloadLimits) (*workloadCgroup, error) {
	return nil, nil
}

func (c *workloadCgroup) attachPreExec(_ *exec.Cmd) {}

func (c *workloadCgroup) closeFD() {}

func (c *workloadCgroup) killAndWait(_ time.Duration) error { return nil }
