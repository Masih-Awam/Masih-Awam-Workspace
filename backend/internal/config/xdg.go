package config

import (
	"os"
	"path/filepath"
)

// XDGPaths holds standard user-writable directories following the XDG Base Directory Specification
// (or MAWAM_HOME when explicitly configured).
type XDGPaths struct {
	DataDir         string
	StateDir        string
	ConfigDir       string
	DBPath          string
	ProjectsDir     string
	ProjectDBDir    string
	SandboxStateDir string
	BootstrapFile   string
	PIDFile         string
	LogFile         string
	InstanceFile    string
	LockFile        string
	DesktopLogFile  string
}

// ResolveXDGPaths computes XDG-compliant directories for running Masih Awam Workspace natively
// via CLI without Docker. If MAWAM_HOME is set, all directories live under MAWAM_HOME.
func ResolveXDGPaths() XDGPaths {
	var dataDir, stateDir, configDir string
	if home := os.Getenv("MAWAM_HOME"); home != "" {
		abs, err := filepath.Abs(home)
		if err == nil {
			home = abs
		}
		dataDir = filepath.Join(home, "data")
		stateDir = filepath.Join(home, "state")
		configDir = filepath.Join(home, "config")
	} else {
		dataHome, stateHome, configHome := defaultXDGHomes()
		dataDir = filepath.Join(dataHome, "mawam")
		stateDir = filepath.Join(stateHome, "mawam")
		configDir = filepath.Join(configHome, "mawam")
	}
	return XDGPaths{
		DataDir:         dataDir,
		StateDir:        stateDir,
		ConfigDir:       configDir,
		DBPath:          filepath.Join(dataDir, "masihawam.db"),
		ProjectsDir:     filepath.Join(dataDir, "workspace-projects"),
		ProjectDBDir:    filepath.Join(dataDir, "project-dbs"),
		SandboxStateDir: filepath.Join(stateDir, "sandbox"),
		BootstrapFile:   filepath.Join(stateDir, ".admin-bootstrap-password"),
		PIDFile:         filepath.Join(stateDir, "mawam.pid"),
		LogFile:         filepath.Join(stateDir, "mawam.log"),
		InstanceFile:    filepath.Join(stateDir, "mawam.instance.json"),
		LockFile:        filepath.Join(stateDir, "mawam.lock"),
		DesktopLogFile:  filepath.Join(stateDir, "mawam-desktop.log"),
	}
}
