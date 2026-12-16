package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/nexus"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/webui"
)

type serveFlags struct {
	port     string
	bind     string
	issuer   string
	webDir   string
	nexusURL string
	openUI   bool
}

func parseServeFlags(args []string) (serveFlags, error) {
	var f serveFlags
	fsFlags := flag.NewFlagSet("serve", flag.ContinueOnError)
	fsFlags.StringVar(&f.port, "port", "", "HTTP port")
	fsFlags.StringVar(&f.bind, "bind", "", "Bind IP or localhost")
	fsFlags.StringVar(&f.issuer, "issuer", "", "Public OIDC issuer URL")
	fsFlags.StringVar(&f.webDir, "web-dir", "", "Built SPA directory override")
	fsFlags.StringVar(&f.nexusURL, "nexus-url", "", "Masih Awam Nexus URL")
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
	if f.nexusURL != "" {
		_ = os.Setenv("NEXUS_URL", f.nexusURL)
	}

	driver := strings.ToLower(os.Getenv("DB_DRIVER"))
	if driver == "" || driver == "sqlite" {
		setIfUnset("DB_DRIVER", "sqlite")
		setIfUnset("DB_DSN", paths.DBPath)
	}
	setIfUnset("PROJECTS_DIR", paths.ProjectsDir)
	setIfUnset("ADMIN_BOOTSTRAP_FILE", paths.BootstrapFile)
	setIfUnset("NEXUS_CONFIG_FILE", paths.NexusConfigFile)
	if os.Getenv("ISSUER") == "" {
		port := os.Getenv("PORT")
		if port == "" {
			port = os.Getenv("DEFAULT_APP_PORT")
		}
		if port == "" {
			port = "8787"
		}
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

	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.String("timestamp", a.Value.Time().UTC().Format("2006-01-02T15:04:05.000Z"))
			}
			return a
		},
	})).With("service.name", buildinfo.Service, "service.version", buildinfo.Revision))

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
	if os.Getenv("NEXUS_TOKEN_KEY_FILE") == "" {
		cfg.NexusTokenKeyFile = paths.SealingKeyFile
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	db, err := store.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return err
	}
	if err := store.Migrate(db); err != nil {
		return err
	}
	repo := store.NewRepo(db)

	if err := bootstrapAdmin(ctx, repo, cfg); err != nil {
		return err
	}
	for _, c := range cfg.ExtraClients {
		if err := store.SeedClient(ctx, repo, c.ID, c.Name, c.Secret, c.RedirectURIs, c.PostLogoutURIs); err != nil {
			return err
		}
	}

	keys, err := oidc.LoadKeys(ctx, repo)
	if err != nil {
		return err
	}
	fileProjects, err := store.NewFileProjectStore(cfg.ProjectsDir)
	if err != nil {
		return err
	}
	migrated, err := store.MigrateProjectsToFiles(ctx, repo, fileProjects)
	if err != nil {
		return err
	}
	if migrated > 0 {
		slog.Info("migrated projects from database to files", "count", migrated, "dir", cfg.ProjectsDir)
	}

	sbx, err := buildSandbox(ctx, cfg, paths)
	if err != nil {
		return err
	}

	svc := oidc.NewService(repo, keys, oidc.DefaultOptions(cfg.Issuer))
	nexusURL := cfg.NexusURL
	nexusClientID := cfg.NexusClientID
	if nexusURL == "" {
		if saved, err := nexus.LoadSavedConfig(cfg.NexusConfigFile); err != nil {
			slog.Warn("ignoring invalid saved nexus config", "err", err)
		} else if saved.URL != "" {
			nexusURL = saved.URL
			if saved.ClientID != "" {
				nexusClientID = saved.ClientID
			}
		}
	}
	nexusSealingKey := cfg.NexusTokenKey
	if nexusSealingKey == "" {
		nexusSealingKey = cfg.NexusClientSecret
	}
	if nexusSealingKey == "" {
		nexusSealingKey, err = nexus.LoadOrCreateSealingKey(cfg.NexusTokenKeyFile)
		if err != nil {
			return fmt.Errorf("nexus sealing key: %w", err)
		}
	}
	nexusRedirectURI := cfg.Issuer + "/api/v1/ai/callback"
	var assistant *nexus.Client
	if nexusURL != "" {
		assistant = nexus.New(nexus.Config{
			PublicURL: nexusURL, InternalURL: cfg.NexusInternalURL,
			ClientID: nexusClientID, ClientSecret: cfg.NexusClientSecret,
			RedirectURI: nexusRedirectURI,
		})
		slog.Info("the Masih Awam assistant is on", "nexus", nexusURL)
	}

	webDir, webFS := resolveWebSource(explicitWebDir)
	app := httpapi.New(svc, httpapi.Options{
		SecureCookies:      cfg.SecureCookies(),
		WebDir:             webDir,
		WebFS:              webFS,
		FrameAncestors:     cfg.FrameAncestors,
		Sandbox:            sbx,
		Projects:           fileProjects,
		Migrations:         repo,
		QueryHistory:       repo,
		Documents:          repo,
		Candidates:         repo,
		TraceEvents:        repo,
		ProjectsDir:        cfg.ProjectsDir,
		Nexus:              assistant,
		NexusLinks:         repo,
		NexusSecret:        nexusSealingKey,
		NexusConfigFile:    cfg.NexusConfigFile,
		NexusClientID:      nexusClientID,
		NexusClientSecret:  cfg.NexusClientSecret,
		NexusRedirectURI:   nexusRedirectURI,
		AdminBootstrapFile: cfg.AdminBootstrapFile,
	})

	go purgeLoop(ctx, repo)

	ln, err := net.Listen("tcp", net.JoinHostPort(cfg.BindHost, cfg.Port))
	if err != nil {
		return err
	}
	errc := make(chan error, 1)
	go func() { errc <- app.Listener(ln) }()

	caps := sandboxd.DetectCapabilities()
	slog.Info("service.start",
		"event", "service.start",
		"revision_known", buildinfo.Known(),
		"addr", ln.Addr().String(),
		"issuer", cfg.Issuer,
		"db", cfg.DBDriver,
		"sandbox_driver", caps.ActiveDriver,
		"embedded_web", webFS != nil,
		"web_dir", webDir,
		"projectsDir", cfg.ProjectsDir,
	)

	if f.openUI {
		go openBrowser(cfg.Issuer)
	}

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		slog.Info("shutting down")
		return app.ShutdownWithTimeout(10 * time.Second)
	}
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
	var password string
	fsFlags := flag.NewFlagSet("reset-admin-password", flag.ContinueOnError)
	fsFlags.StringVar(&password, "password", "", "New administrator password")
	if err := fsFlags.Parse(args); err != nil {
		return err
	}
	if _, err := applyCLIConfigDefaults(serveFlags{}); err != nil {
		return err
	}
	if password != "" {
		_ = os.Setenv("ADMIN_PASSWORD", password)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.AdminPassword == "" {
		return fmt.Errorf("provide --password, ADMIN_PASSWORD, or ADMIN_PASSWORD_FILE")
	}
	if err := config.ValidateAdminPassword(cfg.AdminPassword); err != nil {
		return err
	}
	db, err := store.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return err
	}
	if err := store.Migrate(db); err != nil {
		return err
	}
	repo := store.NewRepo(db)
	if err := store.ResetAdminPassword(context.Background(), repo, cfg.AdminEmail, cfg.AdminPassword); err != nil {
		return err
	}
	if cfg.AdminBootstrapFile != "" {
		_ = os.Remove(cfg.AdminBootstrapFile)
	}
	fmt.Printf("Administrator password updated for %s\n", cfg.AdminEmail)
	return nil
}

func healthcheckCmd(args []string) int {
	var port string
	fsFlags := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
	fsFlags.StringVar(&port, "port", "", "Port to check")
	_ = fsFlags.Parse(args)
	if port == "" {
		port = os.Getenv("PORT")
	}
	if port == "" {
		port = "8787"
	}
	host := "127.0.0.1"
	if bh := os.Getenv("BIND_HOST"); bh == "::1" || bh == "localhost" {
		host = bh
	}
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + net.JoinHostPort(host, port) + "/healthz")
	if err != nil {
		return 1
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func bootstrapAdmin(ctx context.Context, repo *store.Repo, cfg *config.Config) error {
	if cfg.AdminPassword == "" {
		n, err := repo.CountUsers(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			slog.Info("initial administrator setup pending; open the web UI to enter email and create a password")
		}
		return nil
	}
	created, _, err := store.SeedAdmin(ctx, repo, cfg.AdminEmail, cfg.AdminPassword)
	if err != nil {
		return err
	}
	if created {
		slog.Info("created administrator account", "email", cfg.AdminEmail)
	}
	return nil
}

func purgeLoop(ctx context.Context, repo *store.Repo) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if err := repo.PurgeExpired(ctx, time.Now().UTC()); err != nil && ctx.Err() == nil {
			slog.Warn("purge failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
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
