package nexus

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// SavedConfig stores the Workspace's runtime-configured Masih Awam Nexus server settings on disk.
type SavedConfig struct {
	URL      string `json:"nexusUrl"`
	ClientID string `json:"clientId,omitempty"`
}

// ValidateURL normalizes and validates a Masih Awam Nexus server URL.
// It rejects non-HTTP(S) URLs, query strings/fragments, cloud metadata hosts, and source repository URLs (such as GitHub).
func ValidateURL(raw string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return "", errors.New("enter the running Masih Awam Nexus server URL")
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", errors.New("the Nexus URL must be an absolute http(s) URL without query or fragment")
	}
	host := strings.ToLower(u.Hostname())
	if host == "github.com" || strings.HasSuffix(host, ".github.com") || host == "gitlab.com" || strings.HasSuffix(host, ".gitlab.com") {
		return "", errors.New("enter the running Masih Awam Nexus server URL (e.g. https://nexus.example.com), not a repository link")
	}
	if host == "metadata.google.internal" || strings.HasSuffix(host, ".internal") {
		if host == "metadata.google.internal" {
			return "", errors.New("the Nexus URL cannot target a metadata endpoint")
		}
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLinkLocalUnicast() {
		return "", errors.New("the Nexus URL cannot target a link-local address")
	}
	return u.Scheme + "://" + u.Host + strings.TrimRight(u.Path, "/"), nil
}

// LoadSavedConfig reads a saved Nexus configuration file if present. Returns an empty SavedConfig when absent.
func LoadSavedConfig(path string) (SavedConfig, error) {
	if path == "" {
		return SavedConfig{}, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return SavedConfig{}, nil
	}
	if err != nil {
		return SavedConfig{}, err
	}
	var cfg SavedConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return SavedConfig{}, fmt.Errorf("invalid nexus config file %s: %w", path, err)
	}
	if cfg.URL != "" {
		u, err := ValidateURL(cfg.URL)
		if err != nil {
			return SavedConfig{}, err
		}
		cfg.URL = u
	}
	return cfg, nil
}

// SaveConfig atomically writes the Nexus configuration to disk with mode 0600.
func SaveConfig(path string, cfg SavedConfig) error {
	if path == "" {
		return nil
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
