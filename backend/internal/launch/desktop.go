package launch

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
)

// DesktopBinaryName is the installed native desktop entry point filename.
func DesktopBinaryName(goos string) string {
	if goos == "windows" {
		return "mawam-desktop.exe"
	}
	return "mawam-desktop"
}

func usableExecutable(path, goos string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || !info.Mode().IsRegular() {
		return false
	}
	if goos != "windows" && info.Mode().Perm()&0o111 == 0 {
		return false
	}
	return true
}

// ResolveDesktopBinary locates the installed native desktop entry point. It
// never falls back to a browser window.
func ResolveDesktopBinary(cliExecutable, goos string) (string, error) {
	name := DesktopBinaryName(goos)
	if env := strings.TrimSpace(os.Getenv("MAWAM_DESKTOP_BIN")); env != "" {
		abs, err := filepath.Abs(env)
		if err != nil || !usableExecutable(abs, goos) {
			return "", fmt.Errorf("MAWAM_DESKTOP_BIN=%q is not a usable desktop executable; install the desktop package or unset MAWAM_DESKTOP_BIN", env)
		}
		return abs, nil
	}
	if cliExecutable != "" {
		if resolved, err := filepath.EvalSymlinks(cliExecutable); err == nil {
			cliExecutable = resolved
		}
		sibling := filepath.Join(filepath.Dir(cliExecutable), name)
		if usableExecutable(sibling, goos) {
			return sibling, nil
		}
	}
	if found, err := exec.LookPath(name); err == nil {
		if abs, absErr := filepath.Abs(found); absErr == nil && usableExecutable(abs, goos) {
			return abs, nil
		}
	}
	return "", fmt.Errorf(
		"native desktop components are not installed (could not find %s next to this CLI or on PATH). Install the Masih Awam Workspace desktop package for your OS, or use `mawam start --open` for browser mode; the desktop command never substitutes a browser window.",
		name,
	)
}

// DesktopArgs builds the forwarded CLI arguments for the desktop entry point.
func DesktopArgs(flags ServeFlags) []string {
	args := make([]string, 0, 8)
	if flags.Port != "" {
		args = append(args, "--port", flags.Port)
	}
	if flags.Bind != "" {
		args = append(args, "--bind", flags.Bind)
	}
	if flags.Issuer != "" {
		args = append(args, "--issuer", flags.Issuer)
	}
	if flags.WebDir != "" {
		args = append(args, "--web-dir", flags.WebDir)
	}
	return args
}

// SpawnDesktop starts the native desktop executable detached from the
// terminal and returns immediately. Double launches are focused by the desktop
// app's OS-appropriate single-instance lock.
func SpawnDesktop(desktopPath string, flags ServeFlags) error {
	if !usableExecutable(desktopPath, runtime.GOOS) {
		return errors.New("desktop executable is not usable")
	}
	paths := config.ResolveXDGPaths()
	if err := os.MkdirAll(paths.StateDir, 0o700); err != nil {
		return err
	}
	logFile, err := os.OpenFile(paths.DesktopLogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = logFile.Close() }()

	cmd := exec.Command(desktopPath, DesktopArgs(flags)...)
	cmd.Env = os.Environ()
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Stdin = nil
	ConfigureDetached(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("launch desktop window: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case waitErr := <-done:
		if waitErr != nil {
			return fmt.Errorf("desktop process exited during startup: %w%s; install missing desktop GUI prerequisites or check %s", waitErr, logTail(paths.DesktopLogFile), paths.DesktopLogFile)
		}
		return nil
	case <-time.After(2 * time.Second):
		return nil
	}
}

func logTail(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	text := strings.TrimSpace(string(raw))
	if len(text) > 2000 {
		text = text[len(text)-2000:]
	}
	if text == "" {
		return ""
	}
	return " (" + text + ")"
}

// OriginOf normalizes an http(s) URL to its scheme://host origin.
func OriginOf(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return "", errors.New("invalid origin URL")
	}
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host), nil
}

// ValidateExternalURL accepts only explicit HTTP(S) URLs without credentials
// and with safe characters, for handing to the system browser.
func ValidateExternalURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 2048 {
		return "", errors.New("external URL is empty or too long")
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f || r == ' ' {
			return "", errors.New("external URL contains unsafe characters")
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Host == "" || u.User != nil {
		return "", errors.New("only http(s) URLs without credentials are allowed")
	}
	return u.String(), nil
}

// IsAllowedBridgeOrigin checks the posting frame/top origin reported by Wails
// against the verified first-party loopback origin.
func IsAllowedBridgeOrigin(expectedOrigin string, origin, topOrigin string, isMainFrame, requireMainFrame bool) bool {
	if requireMainFrame && !isMainFrame {
		return false
	}
	expected, err := OriginOf(expectedOrigin)
	if err != nil {
		return false
	}
	if origin == "" {
		return false
	}
	got, err := OriginOf(origin)
	if err != nil || got != expected {
		return false
	}
	if topOrigin != "" {
		top, err := OriginOf(topOrigin)
		if err != nil || top != expected {
			return false
		}
	}
	return true
}

const bridgeMessagePrefix = "mawam-desktop:"

// ParseOpenExternalMessage validates the token-bearing bridge message.
func ParseOpenExternalMessage(message, nonce string) (string, bool) {
	if nonce == "" || !strings.HasPrefix(message, bridgeMessagePrefix) {
		return "", false
	}
	rest := strings.TrimPrefix(message, bridgeMessagePrefix)
	idx := strings.IndexByte(rest, ':')
	if idx <= 0 {
		return "", false
	}
	gotNonce := rest[:idx]
	if subtle.ConstantTimeCompare([]byte(gotNonce), []byte(nonce)) != 1 {
		return "", false
	}
	rest = rest[idx+1:]
	const action = "open-external:"
	if !strings.HasPrefix(rest, action) {
		return "", false
	}
	u, err := ValidateExternalURL(strings.TrimPrefix(rest, action))
	if err != nil {
		return "", false
	}
	return u, true
}
