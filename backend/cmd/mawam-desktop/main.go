package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
)

//go:embed assets/appicon.png
var appIconPNG []byte

var errDesktopAlreadyRunning = errors.New("Masih Awam Workspace desktop is already running for this profile; focus the existing window (native single-instance focus is unavailable in this session)")

type desktopOptions struct {
	port   string
	bind   string
	issuer string
	webDir string
}

func parseFlags(args []string) (desktopOptions, error) {
	for _, a := range args {
		if a == "--version" || a == "-version" || a == "version" {
			fmt.Printf("mawam-desktop %s\n", buildinfo.Identity())
			os.Exit(0)
		}
		if a == "--help" || a == "-help" || a == "-h" || a == "help" {
			fmt.Println("Masih Awam Workspace desktop launcher")
			fmt.Println("Usage: mawam-desktop [--port N] [--bind HOST] [--issuer URL] [--web-dir DIR]")
			os.Exit(0)
		}
	}
	var o desktopOptions
	fs := flag.NewFlagSet("mawam-desktop", flag.ContinueOnError)
	fs.StringVar(&o.port, "port", "", "HTTP port")
	fs.StringVar(&o.bind, "bind", "", "Bind IP or localhost")
	fs.StringVar(&o.issuer, "issuer", "", "Loopback issuer URL")
	fs.StringVar(&o.webDir, "web-dir", "", "Built SPA directory override")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return o, nil
}

func (o desktopOptions) serveFlags() launch.ServeFlags {
	return launch.ServeFlags{Port: o.port, Bind: o.bind, Issuer: o.issuer, WebDir: o.webDir}
}

type desktopState struct {
	paths       config.XDGPaths
	owner       string
	profileID   string
	instanceID  string
	startedByUs bool
	origin      string
	bridgeNonce string
	studioURL   string

	securityMu       sync.Mutex
	bootstrapClaimed bool
	nativeInstalled  bool
	securityErr      error
	cleanupOnce      sync.Once
}

func (s *desktopState) cleanup() {
	s.cleanupOnce.Do(func() {
		if s.startedByUs && s.owner != "" && s.instanceID != "" {
			if _, err := launch.StopOwned(s.paths, s.owner, s.instanceID, true); err != nil {
				slog.Warn("desktop runtime cleanup refused or failed", "err", err)
			}
		}
	})
}

// claimBootstrapInstallation ensures exactly one inert bootstrap load may
// trigger native policy installation and the transition to the Studio URL.
func (s *desktopState) claimBootstrapInstallation() bool {
	s.securityMu.Lock()
	defer s.securityMu.Unlock()
	if s.bootstrapClaimed {
		return false
	}
	s.bootstrapClaimed = true
	return true
}

func (s *desktopState) markNativeSecurityReady() {
	s.securityMu.Lock()
	s.nativeInstalled = true
	s.securityMu.Unlock()
}

func (s *desktopState) nativeSecurityReady() bool {
	s.securityMu.Lock()
	defer s.securityMu.Unlock()
	return s.nativeInstalled
}

func (s *desktopState) fail(err error) {
	if err == nil {
		return
	}
	s.securityMu.Lock()
	if s.securityErr == nil {
		s.securityErr = err
	}
	s.securityMu.Unlock()
}

func (s *desktopState) failure() error {
	s.securityMu.Lock()
	defer s.securityMu.Unlock()
	return s.securityErr
}

func resolveCLIExecutable() (string, error) {
	name := "mawam"
	if runtime.GOOS == "windows" {
		name = "mawam.exe"
	}
	if env := strings.TrimSpace(os.Getenv("MAWAM_CLI_BIN")); env != "" {
		if abs, err := filepath.Abs(env); err == nil {
			if _, err := os.Stat(abs); err == nil {
				return abs, nil
			}
		}
		return "", errors.New("MAWAM_CLI_BIN does not point to a usable CLI runtime")
	}
	exe, err := os.Executable()
	if err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		sibling := filepath.Join(filepath.Dir(exe), name)
		if _, statErr := os.Stat(sibling); statErr == nil {
			return sibling, nil
		}
	}
	if found, err := exec.LookPath(name); err == nil {
		return found, nil
	}
	return "", errors.New("the bundled Masih Awam Workspace CLI runtime was not found next to the desktop app; reinstall the desktop package or set MAWAM_CLI_BIN")
}

func buildWindowURL(base string) (string, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("invalid runtime origin %q", base)
	}
	if u.Path == "" {
		u.Path = "/"
	}
	q := u.Query()
	q.Set("mawam_desktop", "1")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func buildBootstrapURL(base string) (string, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("invalid runtime origin %q", base)
	}
	u.Path = launch.DesktopBootstrapPath
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func serveArgs(o desktopOptions) []string {
	flags := o.serveFlags()
	return launch.DesktopArgs(flags)
}

func run() error {
	o, err := parseFlags(os.Args[1:])
	if err != nil {
		return err
	}
	paths, err := launch.ApplyConfigDefaults(o.serveFlags())
	if err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := launch.ValidateDesktopConfig(cfg); err != nil {
		return err
	}
	origin, err := launch.OriginOf(cfg.Issuer)
	if err != nil {
		return err
	}
	profileID := launch.ProfileID(paths, cfg)
	cliPath, err := resolveCLIExecutable()
	if err != nil {
		return err
	}
	ownerToken, err := launch.RandomHex(16)
	if err != nil {
		return err
	}
	nonce, err := launch.RandomHex(24)
	if err != nil {
		return err
	}
	state := &desktopState{
		paths:       paths,
		owner:       fmt.Sprintf("desktop:%s:%d", ownerToken, os.Getpid()),
		profileID:   profileID,
		origin:      origin,
		bridgeNonce: nonce,
	}

	// The per-profile desktop lock guarantees at most one native window even
	// when Wails' native single-instance facility is unavailable (for example a
	// bare Linux session without a D-Bus session bus). If another desktop owns
	// it, application.New still attempts native single-instance focus where
	// supported and exits; otherwise we return an explicit error without creating
	// a second window.
	releaseDesktopLock, acquired, err := launch.TryAcquireDesktopLock(filepath.Join(paths.StateDir, "mawam.desktop.lock"))
	if err != nil {
		return fmt.Errorf("acquire desktop single-window lock: %w", err)
	}
	if !acquired {
		_ = newDesktopApplication(state, paths, profileID)
		return errDesktopAlreadyRunning
	}
	defer releaseDesktopLock()

	app := newDesktopApplication(state, paths, profileID)

	res, err := launch.Start(context.Background(), launch.StartOptions{
		Executable:      cliPath,
		Flags:           o.serveFlags(),
		ServeArgs:       serveArgs(o),
		Owner:           state.owner,
		RequireVerified: true,
		RequireLoopback: true,
		Out:             os.Stderr,
	})
	if err != nil {
		return err
	}
	state.instanceID = res.Instance.InstanceID
	state.startedByUs = res.StartedByUs
	if res.AlreadyRunning && strings.HasPrefix(res.Instance.Owner, "desktop:") {
		// A desktop process that crashed leaves its owned daemon running; adopt
		// that orphaned ownership on relaunch so closing the window cleans it up.
		parts := strings.Split(res.Instance.Owner, ":")
		if len(parts) == 3 {
			if ownerPID, parseErr := strconv.Atoi(parts[2]); parseErr == nil && !launch.ProcessAlive(ownerPID) {
				state.owner = res.Instance.Owner
				state.startedByUs = true
			}
		}
	}
	if err := launch.ValidateLoopbackInstance(res.Instance); err != nil {
		state.cleanup()
		return fmt.Errorf("verified runtime endpoint is not a safe loopback origin: %w", err)
	}
	attachedOrigin, err := launch.OriginOf(res.Instance.Issuer)
	if err != nil || attachedOrigin != state.origin {
		state.cleanup()
		return fmt.Errorf("verified runtime origin %q does not match configured desktop origin %q", res.Instance.Issuer, origin)
	}
	state.origin = attachedOrigin
	studioURL, err := buildWindowURL(res.Instance.Issuer)
	if err != nil {
		state.cleanup()
		return err
	}
	bootstrapURL, err := buildBootstrapURL(res.Instance.Issuer)
	if err != nil {
		state.cleanup()
		return err
	}
	state.studioURL = studioURL
	window := createMainWindow(app, state, bootstrapURL, res.Instance)
	if window == nil {
		state.cleanup()
		return errors.New("failed to create desktop window")
	}
	slog.Info("desktop runtime ready", "version", res.Instance.Version, "revision", res.Instance.Revision, "owner", res.Instance.Owner, "port", res.Instance.Port)
	if err := app.Run(); err != nil {
		state.cleanup()
		return err
	}
	if err := state.failure(); err != nil {
		state.cleanup()
		return err
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "mawam-desktop: %v\n", err)
		if !errors.Is(err, errDesktopAlreadyRunning) {
			showFatalDialog("Masih Awam Workspace", err.Error())
		}
		os.Exit(1)
	}
}
