// Command server runs the Masih Awam Workspace identity provider (OIDC, authorization code + PKCE).
package main

import (
	"context"
	"flag"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/appserver"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/webui"
)

var exitFunc = os.Exit

type serverRunOptions struct {
	resetAdmin        bool
	passwordFile      string
	passwordStdin     bool
	legacyPasswordSet bool
}

func main() {
	// The container image has no shell or curl, so its HEALTHCHECK runs the binary itself.
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		exitFunc(healthcheck())
		return
	}
	// Every log line carries the service identity and the exact source revision, so a trace can be tied to the deployed build.
	appserver.SetupLogger()
	resetAdmin := flag.Bool("reset-admin-password", false, "reset the administrator password (interactive prompt, -password-file, -password-stdin, or ADMIN_PASSWORD_FILE) and exit")
	passwordFile := flag.String("password-file", "", "path to file containing the new administrator password (mode 0600 on Unix)")
	passwordStdin := flag.Bool("password-stdin", false, "read the new administrator password from stdin")
	_ = flag.String("password", "", "retired plaintext password flag (rejected for security)")
	flag.Parse()

	legacySet := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "password" {
			legacySet = true
		}
	})

	if err := runWithOptions(context.Background(), serverRunOptions{
		resetAdmin:        *resetAdmin,
		passwordFile:      *passwordFile,
		passwordStdin:     *passwordStdin,
		legacyPasswordSet: legacySet,
	}); err != nil {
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
	return runWithOptions(ctx, serverRunOptions{resetAdmin: resetAdmin})
}

func runWithOptions(ctx context.Context, opts serverRunOptions) error {
	if opts.resetAdmin {
		email, err := appserver.ResetAdminPassword(ctx, appserver.ResetOptions{
			PasswordFile:      opts.passwordFile,
			PasswordStdin:     opts.passwordStdin,
			LegacyPasswordSet: opts.legacyPasswordSet,
		})
		if err != nil {
			return err
		}
		slog.Info("administrator password updated", "email", email)
		return nil
	}

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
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
	return appserver.Run(ctx, appserver.ServeOptions{
		Config:  cfg,
		WebDir:  webDir,
		WebFS:   webFS,
		Sandbox: sandbox.New(cfg.SandboxURL, cfg.SandboxTokenFile, cfg.SandboxToken),
	})
}

// bootstrapAdmin delegates to the shared appserver admin bootstrap helper.
func bootstrapAdmin(ctx context.Context, repo *store.Repo, cfg *config.Config) error {
	return appserver.BootstrapAdmin(ctx, repo, cfg)
}

// healthcheck asks the local server for /healthz and returns the process exit code.
func healthcheck() int {
	return appserver.Healthcheck("", "")
}
