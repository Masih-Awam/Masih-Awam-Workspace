// Command sandbox runs the standalone OS-sandboxed connector & workload service.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
)

var exitFunc = os.Exit

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		exitFunc(healthcheck())
		return
	}
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		slog.Error("fatal", "err", err)
		exitFunc(1)
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	paths := config.ResolveXDGPaths()
	stateDir := env("SANDBOX_STATE_DIR", paths.SandboxStateDir)
	toolchainsDir := env("SANDBOX_TOOLCHAINS_DIR", stateDir)

	tcStore, err := sandboxd.NewToolchainStore(toolchainsDir)
	if err != nil {
		return err
	}
	token, err := loadOrGenerateToken("SANDBOX_TOKEN", "SANDBOX_TOKEN_FILE", true)
	if err != nil {
		return err
	}
	bundleDir := env("SANDBOX_BUNDLE_DIR", filepath.Join(paths.DataDir, "connectors"))
	bundled, err := sandboxd.Scan(ctx, bundleDir)
	if err != nil {
		return err
	}
	projectDBDir := env("PROJECT_DB_DIR", paths.ProjectDBDir)
	if err := os.MkdirAll(projectDBDir, 0o750); err != nil {
		return fmt.Errorf("create project database root: %w", err)
	}
	connectorEnv := []string{
		"PROJECT_DB_HOSTS=" + os.Getenv("PROJECT_DB_HOSTS"),
		"PROJECT_DB_DIR=" + projectDBDir,
	}
	store, err := sandboxd.NewStore(stateDir, bundled)
	if err != nil {
		return err
	}
	store.ConnectorEnv = connectorEnv
	conns, err := sandboxd.NewConnections(stateDir)
	if err != nil {
		return err
	}
	if err := conns.FreezeLegacyOwnership(); err != nil {
		return fmt.Errorf("freeze legacy SQLite ownership: %w", err)
	}
	daemon := sandboxd.New(sandboxd.Config{
		Token:        token,
		ConnectorEnv: connectorEnv,
	}, store, conns)
	daemon.SetToolchains(tcStore)
	if _, err := daemon.Operations(); err != nil {
		return fmt.Errorf("initialize dependency operations: %w", err)
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := daemon.CloseOperations(closeCtx); err != nil {
			slog.Warn("close dependency operations failed", "err", err)
		}
	}()

	srv := &http.Server{
		Handler:           daemon.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      10 * time.Minute,
		IdleTimeout:       60 * time.Second,
	}
	ln, err := net.Listen("tcp", env("SANDBOX_ADDR", "127.0.0.1:9000"))
	if err != nil {
		return err
	}
	caps := sandboxd.DetectCapabilities()
	slog.Info("sandbox listening", "addr", ln.Addr().String(), "driver", caps.ActiveDriver)

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}

func loadOrGenerateToken(directEnv, fileEnv string, allowGenerate bool) (string, error) {
	if v := os.Getenv(directEnv); v != "" {
		return checkToken(v)
	}
	path := os.Getenv(fileEnv)
	if path == "" {
		path = filepath.Join(config.ResolveXDGPaths().StateDir, "sandbox-token")
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && allowGenerate {
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			return "", err
		}
		generated := hex.EncodeToString(raw)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return "", err
		}
		if err := os.WriteFile(path, []byte(generated), 0o600); err != nil {
			return "", err
		}
		return generated, nil
	}
	if err != nil {
		return "", err
	}
	return checkToken(strings.TrimSpace(string(b)))
}

func checkToken(t string) (string, error) {
	if len(t) < 32 {
		return "", fmt.Errorf("the sandbox token must be at least 32 characters, got %d", len(t))
	}
	return t, nil
}

func healthcheck() int {
	addr := env("SANDBOX_ADDR", "127.0.0.1:9000")
	port := addr[strings.LastIndex(addr, ":")+1:]
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return 1
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
