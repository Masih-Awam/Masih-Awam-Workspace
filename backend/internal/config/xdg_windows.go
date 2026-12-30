//go:build windows

package config

import (
	"os"
	"path/filepath"
	"strings"
)

// defaultXDGHomes mirrors the XDG base directory defaults used on Windows
// (%LOCALAPPDATA%) without importing shell32-backed KnownFolder APIs, so
// sandbox runner child processes can initialize without a loaded user profile.
func defaultXDGHomes() (data, state, config string) {
	base := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if base == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			base = filepath.Join(home, "AppData", "Local")
		} else {
			base = "."
		}
	}
	pick := func(key string) string {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
		return base
	}
	return pick("XDG_DATA_HOME"), pick("XDG_STATE_HOME"), pick("XDG_CONFIG_HOME")
}
