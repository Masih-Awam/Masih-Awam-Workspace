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

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
)

//go:embed assets/appicon.png
var appIconPNG []byte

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
}

func (s *desktopState) cleanup() {
	if s.startedByUs && s.owner != "" && s.instanceID != "" {
		_, _ = launch.StopOwned(s.paths, s.owner, s.instanceID)
	}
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
	if !launch.IsLoopbackURL(cfg.Issuer) {
		return fmt.Errorf("the desktop app requires a loopback Workspace origin (http://localhost:<port>); configured issuer is %q", cfg.Issuer)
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

	app := newDesktopApplication(state, paths, profileID)

	res, err := launch.Start(context.Background(), launch.StartOptions{
		Executable:      cliPath,
		Flags:           o.serveFlags(),
		ServeArgs:       serveArgs(o),
		Owner:           state.owner,
		RequireVerified: true,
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
	if res.URL != "" {
		if attachedOrigin, originErr := launch.OriginOf(res.URL); originErr == nil {
			state.origin = attachedOrigin
		}
	}
	windowURL, err := buildWindowURL(res.URL)
	if err != nil {
		state.cleanup()
		return err
	}
	window := createMainWindow(app, state, windowURL, res.Instance)
	if window == nil {
		state.cleanup()
		return errors.New("failed to create desktop window")
	}
	slog.Info("desktop runtime ready", "version", res.Instance.Version, "revision", res.Instance.Revision, "owner", res.Instance.Owner, "port", res.Instance.Port)
	if err := app.Run(); err != nil {
		state.cleanup()
		return err
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "mawam-desktop: %v\n", err)
		showFatalDialog("Masih Awam Workspace", err.Error())
		os.Exit(1)
	}
}
