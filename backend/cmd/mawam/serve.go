package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/appserver"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/webui"
)

type serveFlags struct {
	port   string
	bind   string
	issuer string
	webDir string
	openUI bool
}

func parseServeFlags(args []string) (serveFlags, error) {
	var f serveFlags
	fsFlags := flag.NewFlagSet("serve", flag.ContinueOnError)
	fsFlags.StringVar(&f.port, "port", "", "HTTP port")
	fsFlags.StringVar(&f.bind, "bind", "", "Bind IP or localhost")
	fsFlags.StringVar(&f.issuer, "issuer", "", "Public OIDC issuer URL")
	fsFlags.StringVar(&f.webDir, "web-dir", "", "Built SPA directory override")
	fsFlags.BoolVar(&f.openUI, "open", false, "Open browser once listening")
	if err := fsFlags.Parse(args); err != nil {
		return f, err
	}
	return f, nil
}

func applyCLIConfigDefaults(f serveFlags) (config.XDGPaths, error) {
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
	if f.port != "" {
		_ = os.Setenv("PORT", f.port)
	}
	if f.bind != "" {
		_ = os.Setenv("BIND_HOST", f.bind)
	}
	if f.issuer != "" {
		_ = os.Setenv("ISSUER", f.issuer)
	}
	if f.webDir != "" {
		_ = os.Setenv("WEB_DIR", f.webDir)
	}

	driver := strings.ToLower(os.Getenv("DB_DRIVER"))
	if driver == "" || driver == "sqlite" {
		setIfUnset("DB_DRIVER", "sqlite")
		setIfUnset("DB_DSN", paths.DBPath)
	}
	setIfUnset("PROJECTS_DIR", paths.ProjectsDir)
	setIfUnset("ADMIN_BOOTSTRAP_FILE", paths.BootstrapFile)
	if os.Getenv("ISSUER") == "" {
		port := config.ResolveEffectivePort(f.port)
		_ = os.Setenv("ISSUER", "http://localhost:"+port)
	}
	return paths, nil
}

func resolveWebSource(explicitWebDir string) (webDir string, webFS fs.FS) {
	if envDir := strings.TrimSpace(explicitWebDir); envDir != "" {
		return envDir, nil
	}
	if distFS, ok := webui.DistFS(); ok {
		return "", distFS
	}
	for _, candidate := range []string{"apps/dist", "../apps/dist"} {
		if st, err := os.Stat(filepath.Join(candidate, "index.html")); err == nil && !st.IsDir() {
			return candidate, nil
		}
	}
	return "", nil
}

func runServe(args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runServeWithContext(ctx, args)
}

func runServeWithContext(ctx context.Context, args []string) error {
	f, err := parseServeFlags(args)
	if err != nil {
		return err
	}

	appserver.SetupLogger()

	explicitWebDir := os.Getenv("WEB_DIR")
	if f.webDir != "" {
		explicitWebDir = f.webDir
	}

	paths, err := applyCLIConfigDefaults(f)
	if err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	webDir, webFS := resolveWebSource(explicitWebDir)
	caps := sandboxd.DetectCapabilities()
	var onStart func(string)
	if f.openUI {
		onStart = func(string) { go openBrowser(cfg.Issuer) }
	}

	return appserver.Run(ctx, appserver.ServeOptions{
		Config: cfg,
		WebDir: webDir,
		WebFS:  webFS,
		BuildSandbox: func(ctx context.Context, cfg *config.Config) (httpapi.Sandbox, error) {
			return buildSandbox(ctx, cfg, paths)
		},
		Events: studio.NewEventBus(),
		ExtraLogAttrs: []any{
			"sandbox_driver", caps.ActiveDriver,
			"embedded_web", webFS != nil,
			"web_dir", webDir,
		},
		OnStart: onStart,
	})
}

func buildSandbox(ctx context.Context, cfg *config.Config, paths config.XDGPaths) (httpapi.Sandbox, error) {
	if cfg.SandboxURL != "" {
		return sandbox.New(cfg.SandboxURL, cfg.SandboxTokenFile, cfg.SandboxToken), nil
	}
	stateDir := envOr("SANDBOX_STATE_DIR", paths.SandboxStateDir)
	toolchainsDir := envOr("SANDBOX_TOOLCHAINS_DIR", stateDir)
	projectDBDir := envOr("PROJECT_DB_DIR", paths.ProjectDBDir)

	var bundled map[string]sandboxd.Bundled
	var err error
	if bundleDir := os.Getenv("SANDBOX_BUNDLE_DIR"); bundleDir != "" {
		bundled, err = sandboxd.Scan(ctx, bundleDir)
		if err != nil {
			return nil, fmt.Errorf("scan sandbox connectors: %w", err)
		}
	} else {
		selfExe, exeErr := os.Executable()
		if exeErr != nil {
			return nil, fmt.Errorf("resolve executable for builtin connectors: %w", exeErr)
		}
		bundled, err = sandboxd.ScanBuiltin(ctx, selfExe, builtinConnectorEngines)
		if err != nil {
			return nil, fmt.Errorf("register builtin connectors: %w", err)
		}
	}

	storeConn, err := sandboxd.NewStore(stateDir, bundled)
	if err != nil {
		return nil, err
	}
	if err := storeConn.InstallAllBuiltin(); err != nil {
		return nil, fmt.Errorf("enable builtin connectors: %w", err)
	}
	conns, err := sandboxd.NewConnections(stateDir)
	if err != nil {
		return nil, err
	}
	tcStore, err := sandboxd.NewToolchainStore(toolchainsDir)
	if err != nil {
		return nil, err
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, err
	}
	daemon := sandboxd.New(sandboxd.Config{
		Token: hex.EncodeToString(tokenBytes),
		ConnectorEnv: []string{
			"PROJECT_DB_HOSTS=" + os.Getenv("PROJECT_DB_HOSTS"),
			"PROJECT_DB_DIR=" + projectDBDir,
		},
	}, storeConn, conns)
	daemon.SetToolchains(tcStore)
	return sandboxd.NewLocalSandbox(daemon), nil
}

func runResetAdminPassword(args []string) error {
	var passwordFile string
	var passwordStdin bool
	var legacyPassword string
	fsFlags := flag.NewFlagSet("reset-admin-password", flag.ContinueOnError)
	fsFlags.StringVar(&passwordFile, "password-file", "", "Path to file containing the new administrator password (mode 0600 on Unix)")
	fsFlags.BoolVar(&passwordStdin, "password-stdin", false, "Read the new administrator password from stdin")
	fsFlags.StringVar(&legacyPassword, "password", "", "Retired plaintext password flag (rejected for security)")
	if err := fsFlags.Parse(args); err != nil {
		return err
	}
	legacySet := false
	fsFlags.Visit(func(f *flag.Flag) {
		if f.Name == "password" {
			legacySet = true
		}
	})
	if _, err := applyCLIConfigDefaults(serveFlags{}); err != nil {
		return err
	}
	email, err := appserver.ResetAdminPassword(context.Background(), appserver.ResetOptions{
		PasswordFile:      passwordFile,
		PasswordStdin:     passwordStdin,
		LegacyPasswordSet: legacySet,
	})
	if err != nil {
		return err
	}
	fmt.Printf("Administrator password updated for %s\n", email)
	return nil
}

func healthcheckCmd(args []string) int {
	var port string
	var bind string
	fsFlags := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
	fsFlags.StringVar(&port, "port", "", "Port to check")
	fsFlags.StringVar(&bind, "bind", "", "Bind host to check")
	if err := fsFlags.Parse(args); err != nil {
		return 1
	}
	return appserver.Healthcheck(port, bind)
}

func openBrowser(u string) {
	time.Sleep(600 * time.Millisecond)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u)
	case "linux":
		cmd = exec.Command("xdg-open", u)
	default:
		return
	}
	_ = cmd.Start()
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
