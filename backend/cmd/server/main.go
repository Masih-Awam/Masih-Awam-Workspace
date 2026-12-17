// Command server runs the Masih Awam Workspace identity provider (OIDC, authorization code + PKCE).
package main

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/nexus"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/webui"
)

var exitFunc = os.Exit

func main() {
	// The container image has no shell or curl, so its HEALTHCHECK runs the binary itself.
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		exitFunc(healthcheck())
		return
	}
	// Every log line carries the service identity and the exact source revision, so a trace can be tied to the deployed build.
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.String("timestamp", a.Value.Time().UTC().Format("2006-01-02T15:04:05.000Z"))
			}
			return a
		},
	})).With("service.name", buildinfo.Service, "service.version", buildinfo.Revision))
	resetAdmin := flag.Bool("reset-admin-password", false, "reset the administrator password from ADMIN_PASSWORD_FILE or ADMIN_PASSWORD and exit")
	flag.Parse()
	if err := run(*resetAdmin); err != nil {
		slog.Error("fatal", "err", err)
		exitFunc(1)
	}
}

func run(resetAdmin bool) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runWithContext(ctx, resetAdmin)
}

func runWithContext(ctx context.Context, resetAdmin bool) error {
	cfg, err := config.Load()
	if err != nil {
		return err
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

	if resetAdmin {
		if cfg.AdminPassword == "" {
			return fmt.Errorf("-reset-admin-password requires ADMIN_PASSWORD_FILE or ADMIN_PASSWORD")
		}
		if err := config.ValidateAdminPassword(cfg.AdminPassword); err != nil {
			return err
		}
		if err := store.ResetAdminPassword(ctx, repo, cfg.AdminEmail, cfg.AdminPassword); err != nil {
			return fmt.Errorf("reset admin password: %w", err)
		}
		if cfg.AdminBootstrapFile != "" {
			_ = os.Remove(cfg.AdminBootstrapFile)
		}
		slog.Info("administrator password updated", "email", cfg.AdminEmail)
		return nil
	}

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
	webDir := cfg.WebDir
	var webFS fs.FS
	if os.Getenv("WEB_DIR") == "" {
		if _, err := os.Stat(filepath.Join(webDir, "index.html")); err != nil {
			if dist, ok := webui.DistFS(); ok {
				webDir = ""
				webFS = dist
			}
		}
	}
	app := httpapi.New(svc, httpapi.Options{
		SecureCookies:      cfg.SecureCookies(),
		WebDir:             webDir,
		WebFS:              webFS,
		FrameAncestors:     cfg.FrameAncestors,
		Sandbox:            sandbox.New(cfg.SandboxURL, cfg.SandboxTokenFile, cfg.SandboxToken),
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
	slog.Info("service.start", "event", "service.start", "revision_known", buildinfo.Known(), "addr", ln.Addr().String(), "issuer", cfg.Issuer, "db", cfg.DBDriver, "projectsDir", cfg.ProjectsDir)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		slog.Info("shutting down")
		return app.ShutdownWithTimeout(10 * time.Second)
	}
}

// bootstrapAdmin creates the initial administrator account only when ADMIN_PASSWORD / ADMIN_PASSWORD_FILE
// is explicitly configured. Otherwise, the first user configures their email and password in the UI.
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

// healthcheck asks the local server for /healthz and returns the process exit code.
func healthcheck() int {
	port := os.Getenv("PORT")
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
