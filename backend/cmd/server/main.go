// Command server runs the Masih Awam Workspace identity provider (OIDC, authorization code + PKCE).
package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/nexus"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func main() {
	// The container image has no shell or curl, so its HEALTHCHECK runs the binary itself.
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		os.Exit(healthcheck())
	}
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := store.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return err
	}
	if err := store.Migrate(db); err != nil {
		return err
	}
	repo := store.NewRepo(db)

	created, generatedPassword, err := store.SeedAdmin(ctx, repo, cfg.AdminEmail, cfg.AdminPassword)
	if err != nil {
		return err
	}
	if created && generatedPassword != "" {
		slog.Warn("generated one-time bootstrap administrator password; save it now or configure ADMIN_PASSWORD_FILE before first boot", "email", cfg.AdminEmail, "password", generatedPassword)
	} else if created {
		slog.Info("created administrator account", "email", cfg.AdminEmail)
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
	var assistant *nexus.Client
	if cfg.NexusURL != "" {
		assistant = nexus.New(nexus.Config{
			PublicURL: cfg.NexusURL, InternalURL: cfg.NexusInternalURL,
			ClientID: cfg.NexusClientID, ClientSecret: cfg.NexusClientSecret,
			RedirectURI: cfg.Issuer + "/api/ai/callback",
		})
		slog.Info("the Masih Awam assistant is on", "nexus", cfg.NexusURL)
	}
	app := httpapi.New(svc, httpapi.Options{
		SecureCookies: cfg.SecureCookies(),
		WebDir:        cfg.WebDir,
		Sandbox:       sandbox.New(cfg.SandboxURL, cfg.SandboxTokenFile, cfg.SandboxToken),
		Projects:      fileProjects,
		Migrations:    repo,
		QueryHistory:  repo,
		ProjectsDir:   cfg.ProjectsDir,
		Nexus:         assistant,
		NexusLinks:    repo,
		NexusSecret:   cfg.NexusClientSecret,
	})

	go purgeLoop(ctx, repo)

	ln, err := net.Listen("tcp", net.JoinHostPort(cfg.BindHost, cfg.Port))
	if err != nil {
		return err
	}
	errc := make(chan error, 1)
	go func() { errc <- app.Listener(ln) }()
	slog.Info("identity provider listening", "addr", ln.Addr().String(), "issuer", cfg.Issuer, "db", cfg.DBDriver, "projectsDir", cfg.ProjectsDir)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		slog.Info("shutting down")
		return app.ShutdownWithTimeout(10 * time.Second)
	}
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
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
