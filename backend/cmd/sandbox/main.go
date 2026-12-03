// Command sandbox runs the connector sandbox: the service that installs, updates and runs database connectors.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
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

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
)

func main() {
	// The image has no shell or curl, so its HEALTHCHECK runs the binary itself.
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		os.Exit(healthcheck())
	}
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	token, err := loadToken()
	if err != nil {
		return err
	}
	bundled, err := sandboxd.Scan(ctx, env("SANDBOX_BUNDLE_DIR", "/opt/connectors"))
	if err != nil {
		return err
	}
	store, err := sandboxd.NewStore(env("SANDBOX_STATE_DIR", "/state"), bundled)
	if err != nil {
		return err
	}
	conns, err := sandboxd.NewConnections(env("SANDBOX_STATE_DIR", "/state"))
	if err != nil {
		return err
	}
	// A connector sees only these two limits: which database servers it may dial and where SQLite files live.
	connectorEnv := []string{
		"PROJECT_DB_HOSTS=" + os.Getenv("PROJECT_DB_HOSTS"),
		"PROJECT_DB_DIR=" + env("PROJECT_DB_DIR", "/data/projects"),
	}
	daemon := sandboxd.New(sandboxd.Config{Token: token, ConnectorEnv: connectorEnv}, store, conns)
	tcStore, err := sandboxd.NewToolchainStore(env("SANDBOX_STATE_DIR", "/state"))
	if err != nil {
		return err
	}
	daemon.SetToolchains(tcStore)

	srv := &http.Server{
		Handler:           daemon.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      10 * time.Minute,
		IdleTimeout:       60 * time.Second,
	}
	ln, err := net.Listen("tcp", env("SANDBOX_ADDR", ":9000"))
	if err != nil {
		return err
	}
	names := make([]string, 0, len(bundled))
	for engine, b := range bundled {
		names = append(names, engine+" "+b.Version)
	}
	slog.Info("sandbox listening", "addr", ln.Addr().String(), "bundled", strings.Join(names, ", "))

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

// loadToken reads the shared secret the app presents. SANDBOX_TOKEN_FILE names a file; when it does not exist yet
// the sandbox creates it with a random value, so the app and the sandbox share a secret nobody had to invent.
func loadToken() (string, error) {
	if v := os.Getenv("SANDBOX_TOKEN"); v != "" {
		return checkToken(v)
	}
	path := os.Getenv("SANDBOX_TOKEN_FILE")
	if path == "" {
		return "", errors.New("set SANDBOX_TOKEN_FILE (or SANDBOX_TOKEN): the sandbox refuses to run without a token")
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			return "", err
		}
		generated := hex.EncodeToString(raw)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return "", err
		}
		if err := os.WriteFile(path, []byte(generated), 0o640); err != nil {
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
	addr := env("SANDBOX_ADDR", ":9000")
	port := addr[strings.LastIndex(addr, ":")+1:]
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
