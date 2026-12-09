//go:build !linux

package sandboxd

import "time"

type workloadCgroup struct{}

func createWorkloadCgroup(_ string, _ WorkloadLimits) (*workloadCgroup, error) {
	return nil, nil
}

func (c *workloadCgroup) attach(_ int) error {
	return nil
}

func (c *workloadCgroup) killAndWait(_ time.Duration) {}
