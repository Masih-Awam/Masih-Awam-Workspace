// Package launch holds the shared local runtime lifecycle used by both the
// `mawam` CLI and the Masih Awam Workspace desktop launcher.
package launch

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
)

// ServeFlags are the shared listen/origin flags accepted by `mawam serve`,
// `mawam start`, and desktop launch forwarding.
type ServeFlags struct {
	Port   string
	Bind   string
	Issuer string
	WebDir string
	OpenUI bool
}

// ParseServeFlags parses the common serve/start flags.
func ParseServeFlags(name string, args []string) (ServeFlags, error) {
	var f ServeFlags
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.StringVar(&f.Port, "port", "", "HTTP port")
	fs.StringVar(&f.Bind, "bind", "", "Bind IP or localhost")
	fs.StringVar(&f.Issuer, "issuer", "", "Public OIDC issuer URL")
	fs.StringVar(&f.WebDir, "web-dir", "", "Built SPA directory override")
	fs.BoolVar(&f.OpenUI, "open", false, "Open browser once listening")
	if err := fs.Parse(args); err != nil {
		return f, err
	}
	return f, nil
}

// ApplyConfigDefaults creates the shared XDG/MAWAM_HOME directories and
// materializes the environment the server expects. It is used by the CLI
// serve/start commands and the desktop launcher so both target one profile.
func ApplyConfigDefaults(f ServeFlags) (config.XDGPaths, error) {
	paths := config.ResolveXDGPaths()
	for _, dir := range []string{paths.DataDir, paths.StateDir, paths.ConfigDir, paths.ProjectsDir, paths.ProjectDBDir, paths.SandboxStateDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return paths, err
		}
	}
	setIfUnset := func(k, v string) {
		if os.Getenv(k) == "" && v != "" {
			_ = os.Setenv(k, v)
		}
	}
	if f.Port != "" {
		_ = os.Setenv("PORT", f.Port)
	}
	if f.Bind != "" {
		_ = os.Setenv("BIND_HOST", f.Bind)
	}
	if f.Issuer != "" {
		_ = os.Setenv("ISSUER", f.Issuer)
	}
	if f.WebDir != "" {
		_ = os.Setenv("WEB_DIR", f.WebDir)
	}

	driver := strings.ToLower(os.Getenv("DB_DRIVER"))
	if driver == "" || driver == "sqlite" {
		setIfUnset("DB_DRIVER", "sqlite")
		setIfUnset("DB_DSN", paths.DBPath)
	}
	setIfUnset("PROJECTS_DIR", paths.ProjectsDir)
	setIfUnset("ADMIN_BOOTSTRAP_FILE", paths.BootstrapFile)
	if os.Getenv("ISSUER") == "" {
		port := config.ResolveEffectivePort(f.Port)
		_ = os.Setenv("ISSUER", "http://localhost:"+port)
	}
	return paths, nil
}

// EffectivePort resolves the listen port using the standard precedence.
func EffectivePort(flagPort string) string {
	return config.ResolveEffectivePort(flagPort)
}

// LocalURL returns the configured issuer or the canonical loopback origin.
func LocalURL(port string) string {
	if v := strings.TrimRight(os.Getenv("ISSUER"), "/"); v != "" {
		return v
	}
	return "http://localhost:" + port
}

// IsLoopbackURL reports whether raw is an http(s) URL whose host is loopback.
func IsLoopbackURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

// StripOpenFlag removes --open/-open from forwarded serve arguments.
func StripOpenFlag(args []string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		if a == "--open" || a == "-open" {
			continue
		}
		out = append(out, a)
	}
	return out
}

// ProfileID identifies the shared profile (MAWAM_HOME or XDG paths plus the
// primary database target) so desktop will never attach to a different profile.
func ProfileID(paths config.XDGPaths, cfg *config.Config) string {
	parts := []string{
		filepath.Clean(paths.DataDir),
		filepath.Clean(paths.StateDir),
		filepath.Clean(paths.ConfigDir),
	}
	if cfg != nil {
		parts = append(parts, strings.ToLower(cfg.DBDriver), filepath.Clean(cfg.DBDSN))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:16])
}

// ResolveLoopbackIssuer validates that the effective origin can safely serve
// the desktop WebView and its external-browser handoff.
func ResolveLoopbackIssuer(explicit string) (string, error) {
	if explicit != "" {
		if !IsLoopbackURL(explicit) {
			return "", fmt.Errorf("the desktop app requires a loopback issuer (http://localhost:<port> or http://127.0.0.1:<port>); got %q", explicit)
		}
		return strings.TrimRight(explicit, "/"), nil
	}
	return "", nil
}
