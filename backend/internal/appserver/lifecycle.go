package appserver

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

// ServeOptions configures the shared Workspace HTTP/OIDC server lifecycle.
type ServeOptions struct {
	Config          *config.Config
	WebDir          string
	WebFS           fs.FS
	Sandbox         httpapi.Sandbox
	BuildSandbox    func(ctx context.Context, cfg *config.Config) (httpapi.Sandbox, error)
	Events          *studio.EventBus
	ExtraLogAttrs   []any
	OnStart         func(addr string)
	ShutdownTimeout time.Duration
	PurgeInterval   time.Duration
	// Runtime, when set, writes verified ownership metadata and a PID file for
	// the shared CLI/desktop lifecycle and exposes the identity probe.
	Runtime *RuntimeOptions
}

// RuntimeOptions configures shared runtime ownership metadata for a serve process.
type RuntimeOptions struct {
	InstanceFile      string
	PIDFile           string
	LockFile          string
	ProfileID         string
	Owner             string
	RequireLoopback   bool
	LauncherHoldsLock bool
}

// SetupLogger configures the default structured JSON logger with ISO 8601 UTC timestamps
// and build identity attributes.
func SetupLogger() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.String("timestamp", a.Value.Time().UTC().Format("2006-01-02T15:04:05.000Z"))
			}
			return a
		},
	})).With("service.name", buildinfo.Service, "service.version", buildinfo.DisplayVersion(), "service.revision", buildinfo.Revision))
}

// Run opens and migrates the database, bootstraps admin/clients/projects, starts the HTTP server
// and background purge loop, and performs ordered shutdown:
// 1. Stop HTTP server
// 2. Cancel purge loop and wait for it to finish
// 3. Close the database connection pool (also on early startup errors)
func Run(ctx context.Context, opts ServeOptions) error {
	cfg := opts.Config
	if cfg == nil {
		var err error
		cfg, err = config.Load()
		if err != nil {
			return err
		}
	}

	if opts.Runtime != nil && opts.Runtime.RequireLoopback {
		if err := launch.ValidateDesktopConfig(cfg); err != nil {
			return err
		}
	}
	var releaseLifecycleLock func()
	if opts.Runtime != nil && opts.Runtime.InstanceFile != "" && !opts.Runtime.LauncherHoldsLock {
		lockFile := opts.Runtime.LockFile
		if lockFile == "" {
			lockFile = filepath.Join(filepath.Dir(opts.Runtime.InstanceFile), "mawam.lock")
		}
		release, err := launch.AcquireStartLock(lockFile)
		if err != nil {
			return fmt.Errorf("acquire runtime lifecycle lock: %w", err)
		}
		releaseLifecycleLock = release
	}
	defer func() {
		if releaseLifecycleLock != nil {
			releaseLifecycleLock()
		}
	}()

	if opts.Runtime != nil && opts.Runtime.InstanceFile != "" {
		if existing, readErr := launch.ReadInstance(opts.Runtime.InstanceFile); readErr == nil {
			alive := launch.ProcessAlive(existing.PID)
			sameProcess := false
			if alive && existing.ProcessID != "" {
				if currentID, idErr := launch.ProcessIdentity(existing.PID); idErr == nil && currentID == existing.ProcessID {
					sameProcess = true
				}
			}
			if alive && sameProcess {
				if verifyErr := launch.VerifyRuntimeWithOptions(existing, launch.VerifyOptions{RequireLoopback: opts.Runtime.RequireLoopback}); verifyErr == nil {
					return fmt.Errorf("workspace is already running (pid %d) at %s", existing.PID, existing.Issuer)
				}
				return fmt.Errorf("a Workspace runtime (pid %d) already owns this profile state but could not be verified; run `mawam status` or `mawam stop` before starting another server", existing.PID)
			}
			launch.RemoveInstanceIfOwned(opts.Runtime.InstanceFile, existing.InstanceID)
			launch.RemovePIDIfOwned(opts.Runtime.PIDFile, existing.PID)
		} else if !errors.Is(readErr, os.ErrNotExist) {
			return fmt.Errorf("existing runtime metadata is invalid or insecure: %w", readErr)
		}
		if pid, alive := launch.ReadPID(opts.Runtime.PIDFile); alive {
			return fmt.Errorf("refusing to start: pid %d has no verifiable Workspace runtime metadata", pid)
		}
	}

	db, err := store.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := store.Close(db); closeErr != nil {
			slog.Warn("close database failed", "err", closeErr)
		}
	}()

	if err := store.Migrate(db); err != nil {
		return err
	}
	repo := store.NewRepo(db)

	if err := BootstrapAdmin(ctx, repo, cfg); err != nil {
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

	sbx := opts.Sandbox
	if opts.BuildSandbox != nil {
		sbx, err = opts.BuildSandbox(ctx, cfg)
		if err != nil {
			return err
		}
	}

	events := opts.Events
	if events == nil {
		events = studio.NewEventBus()
	}

	svc := oidc.NewService(repo, keys, oidc.DefaultOptions(cfg.Issuer))
	srcSvc := sourcefiles.NewService(cfg.ProjectsDir, events)
	ghSvc := githubsvc.NewService(cfg.GitHub, nil, repo, fileProjects, srcSvc, cfg.ProjectsDir, keys.GitHubSealKey())
	var runtimeInst launch.Instance
	var runtimeIdentity *launch.IdentityPayload
	var runtimeToken string
	if opts.Runtime != nil {
		owner := opts.Runtime.Owner
		if owner == "" {
			owner = "cli"
		}
		runtimeInst, err = launch.NewInstance(opts.Runtime.ProfileID, owner, cfg.Issuer, cfg.BindHost, cfg.Port)
		if err != nil {
			return err
		}
		identity := runtimeInst.Identity()
		runtimeIdentity = &identity
		runtimeToken = runtimeInst.Token
	}
	shutdownCh := make(chan struct{})
	var shutdownOnce sync.Once
	requestShutdown := func() { shutdownOnce.Do(func() { close(shutdownCh) }) }
	app := httpapi.New(svc, httpapi.Options{
		SecureCookies:      cfg.SecureCookies(),
		WebDir:             opts.WebDir,
		WebFS:              opts.WebFS,
		FrameAncestors:     cfg.FrameAncestors,
		TrustedProxies:     cfg.TrustedProxies,
		InstanceAdmins:     cfg.InstanceAdmins,
		Sandbox:            sbx,
		Projects:           fileProjects,
		Events:             events,
		Migrations:         repo,
		QueryHistory:       repo,
		ProjectsDir:        cfg.ProjectsDir,
		AdminBootstrapFile: cfg.AdminBootstrapFile,
		GitHub:             ghSvc,
		RuntimeIdentity:    runtimeIdentity,
		RuntimeToken:       runtimeToken,
		RuntimeShutdown:    requestShutdown,
	})

	purgeInterval := opts.PurgeInterval
	if purgeInterval <= 0 {
		purgeInterval = time.Hour
	}
	bgCtx, bgCancel := context.WithCancel(context.Background())
	var bgWG sync.WaitGroup
	bgWG.Add(2)
	go func() {
		defer bgWG.Done()
		purgeLoop(bgCtx, repo, purgeInterval)
	}()
	go func() {
		defer bgWG.Done()
		watcher := store.NewProjectWatcher(cfg.ProjectsDir, events, 0)
		watcher.SetSourceHeadReader(func(ctx context.Context, projectID string) (int64, string, bool, error) {
			head, err := srcSvc.Head(ctx, projectID)
			if err != nil {
				return 0, "", false, err
			}
			return head.Revision, head.TreeDigest, head.Exists, nil
		})
		watcher.Start(bgCtx)
	}()
	// Deferred AFTER store.Close so LIFO order guarantees background loops exit before DB closes.
	defer func() {
		bgCancel()
		bgWG.Wait()
	}()

	ln, err := net.Listen("tcp", net.JoinHostPort(cfg.BindHost, cfg.Port))
	if err != nil {
		return err
	}
	if opts.Runtime != nil {
		if host, port, splitErr := net.SplitHostPort(ln.Addr().String()); splitErr == nil {
			runtimeInst.Port = port
			if host != "" {
				runtimeInst.BindHost = host
			}
			*runtimeIdentity = runtimeInst.Identity()
		}
		if opts.Runtime.RequireLoopback {
			if err := launch.ValidateLoopbackInstance(runtimeInst); err != nil {
				_ = ln.Close()
				return err
			}
		}
		if err := launch.WriteInstance(opts.Runtime.InstanceFile, runtimeInst); err != nil {
			_ = ln.Close()
			return err
		}
		if err := launch.WritePID(opts.Runtime.PIDFile, os.Getpid()); err != nil {
			launch.RemoveInstanceIfOwned(opts.Runtime.InstanceFile, runtimeInst.InstanceID)
			_ = ln.Close()
			return err
		}
		defer func() {
			launch.RemovePIDIfOwned(opts.Runtime.PIDFile, os.Getpid())
			launch.RemoveInstanceIfOwned(opts.Runtime.InstanceFile, runtimeInst.InstanceID)
		}()
	}
	errc := make(chan error, 1)
	go func() { errc <- app.Listener(ln) }()
	if releaseLifecycleLock != nil {
		releaseLifecycleLock()
		releaseLifecycleLock = nil
	}

	logAttrs := []any{
		"event", "service.start",
		"revision_known", buildinfo.Known(),
		"addr", ln.Addr().String(),
		"issuer", cfg.Issuer,
		"db", cfg.DBDriver,
		"projectsDir", cfg.ProjectsDir,
	}
	logAttrs = append(logAttrs, opts.ExtraLogAttrs...)
	slog.Info("service.start", logAttrs...)

	if opts.OnStart != nil {
		opts.OnStart(ln.Addr().String())
	}

	shutdownTimeout := opts.ShutdownTimeout
	if shutdownTimeout <= 0 {
		shutdownTimeout = 10 * time.Second
	}

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		slog.Info("shutting down")
		return app.ShutdownWithTimeout(shutdownTimeout)
	case <-shutdownCh:
		slog.Info("shutting down", "trigger", "authenticated-runtime-request")
		return app.ShutdownWithTimeout(shutdownTimeout)
	}
}

// BootstrapAdmin creates the initial administrator account only when ADMIN_PASSWORD /
// ADMIN_PASSWORD_FILE is explicitly configured. Otherwise, the first user configures
// their email and password interactively in the Web UI.
func BootstrapAdmin(ctx context.Context, repo *store.Repo, cfg *config.Config) error {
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

func purgeLoop(ctx context.Context, repo *store.Repo, interval time.Duration) {
	t := time.NewTicker(interval)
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
