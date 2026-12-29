package sandboxd

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// PrepareWorkloadDirs creates private (0700) .home and .tmp directories scoped to workDir.
func PrepareWorkloadDirs(workDir string) (homeDir, tmpDir string, err error) {
	return prepareWorkloadDirs(workDir)
}

// prepareWorkloadDirs creates private (0700) .home and .tmp directories scoped to workDir.
func prepareWorkloadDirs(workDir string) (homeDir, tmpDir string, err error) {
	if err := os.Chmod(workDir, 0o700); err != nil {
		return "", "", err
	}
	homeDir = filepath.Join(workDir, ".home")
	tmpDir = filepath.Join(workDir, ".tmp")
	if err := os.MkdirAll(homeDir, 0o700); err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return "", "", err
	}
	if runtime.GOOS == "windows" {
		if err := os.MkdirAll(filepath.Join(homeDir, "AppData", "Local"), 0o700); err != nil {
			return "", "", err
		}
		if err := os.MkdirAll(filepath.Join(homeDir, "AppData", "Roaming"), 0o700); err != nil {
			return "", "", err
		}
	}
	return homeDir, tmpDir, nil
}

// isBlockedWorkloadEnvKey returns true if a user-supplied environment variable key must not
// override trusted runtime/sandbox/loader configuration.
func isBlockedWorkloadEnvKey(k string) bool {
	if k == "" {
		return true
	}
	upper := strings.ToUpper(k)
	switch upper {
	case "PATH", "HOME", "HOST", "PORT", "BASE_PATH",
		"TMPDIR", "TEMP", "TMP",
		"NODE_OPTIONS", "NODE_EXTRA_CA_CERTS", "NODE_PATH",
		"LD_PRELOAD", "LD_LIBRARY_PATH", "LD_AUDIT",
		"IFS", "ENV", "BASH_ENV":
		return true
	}
	for _, prefix := range []string{
		"DYLD_",
		"SANDBOX_",
		"RUNNER_",
		"PROJECT_DB_",
		"XDG_",
		"WORKLOAD_",
	} {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}
	return false
}

// BuildWorkloadEnv constructs a sanitized environment for a generated workload process.
func BuildWorkloadEnv(base []string, userEnv map[string]string, memMB int) []string {
	return buildWorkloadEnv(base, userEnv, memMB)
}

// buildWorkloadEnv constructs a sanitized environment for a generated workload process,
// filtering out dangerous user-supplied keys and injecting NODE_OPTIONS heap limits.
func buildWorkloadEnv(base []string, userEnv map[string]string, memMB int) []string {
	env := make([]string, 0, len(base)+len(userEnv)+1)
	hasNodeOpts := false
	for _, entry := range base {
		if strings.HasPrefix(entry, "NODE_OPTIONS=") {
			hasNodeOpts = true
		}
		env = append(env, entry)
	}
	if !hasNodeOpts && memMB > 0 {
		env = append(env, "NODE_OPTIONS=--max-old-space-size="+strconv.Itoa(memMB))
	}
	for k, v := range userEnv {
		if isBlockedWorkloadEnvKey(k) {
			continue
		}
		if strings.ContainsRune(k, '=') || strings.ContainsRune(k, '\x00') || strings.ContainsRune(v, '\x00') {
			continue
		}
		env = append(env, k+"="+v)
	}
	return env
}
