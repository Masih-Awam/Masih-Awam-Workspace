package sandboxd

import (
	"os"
	"strconv"
)

// WorkloadLimits defines OS-level resource bounds applied to generated build, test, video, and runtime processes.
type WorkloadLimits struct {
	CPUSeconds int
	MemoryMB   int
	MaxFSizeMB int
	MaxNoFile  int
	MaxProcs   int
}

// DefaultBuildLimits returns resource limits for finite build/lint/test/video workloads.
func DefaultBuildLimits() WorkloadLimits {
	return loadWorkloadLimitsFromEnv(WorkloadLimits{
		CPUSeconds: 120,
		MemoryMB:   512,
		MaxFSizeMB: 64,
		MaxNoFile:  512,
		MaxProcs:   64,
	})
}

// DefaultRuntimeLimits returns resource limits for long-lived generated runtime servers.
func DefaultRuntimeLimits() WorkloadLimits {
	return loadWorkloadLimitsFromEnv(WorkloadLimits{
		CPUSeconds: 0, // Long-lived servers are bounded by container CPU/cgroup, not cumulative CPU seconds.
		MemoryMB:   512,
		MaxFSizeMB: 64,
		MaxNoFile:  512,
		MaxProcs:   64,
	})
}

func loadWorkloadLimitsFromEnv(def WorkloadLimits) WorkloadLimits {
	if v, ok := readPositiveIntEnv("WORKLOAD_CPU_SECONDS"); ok {
		def.CPUSeconds = v
	}
	if v, ok := readPositiveIntEnv("WORKLOAD_MEMORY_MB"); ok {
		def.MemoryMB = v
	}
	if v, ok := readPositiveIntEnv("WORKLOAD_MAX_FSIZE_MB"); ok {
		def.MaxFSizeMB = v
	}
	if v, ok := readPositiveIntEnv("WORKLOAD_MAX_NOFILE"); ok {
		def.MaxNoFile = v
	}
	if v, ok := readPositiveIntEnv("WORKLOAD_MAX_PROCS"); ok {
		def.MaxProcs = v
	}
	return def
}

func readPositiveIntEnv(key string) (int, bool) {
	raw := os.Getenv(key)
	if raw == "" {
		return 0, false
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}
