// Command sandbox runs the connector sandbox: the service that installs, updates and runs database connectors.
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

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
)

func main() {
	// The image has no shell or curl, so its HEALTHCHECK runs the binary itself.
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		os.Exit(healthcheck())
	}
	roleFlag := flag.String("role", "", "sandbox role: sandbox, runner, or all (both in one container)")
	flag.Parse()
	role := strings.TrimSpace(*roleFlag)
	if role == "" {
		role = env("SANDBOX_ROLE", "sandbox")
	}
	var err error
	if role == "all" {
		err = superviseAll()
	} else {
		err = run(role)
	}
	if err != nil {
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

func run(role string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	toolchainsDir := env("SANDBOX_TOOLCHAINS_DIR", env("SANDBOX_STATE_DIR", "/state"))
	tcStore, err := sandboxd.NewToolchainStore(toolchainsDir)
	if err != nil {
		return err
	}

	var handler http.Handler
	var defaultAddr string
	switch role {
	case "runner":
		token, err := loadOrGenerateToken("SANDBOX_TOKEN", "SANDBOX_TOKEN_FILE", false)
		if err != nil {
			return err
		}
		rd := sandboxd.NewRunnerDaemon(token, tcStore, 4)
		handler = rd.Handler()
		defaultAddr = ":9001"
		slog.Info("runner configured", "toolchains_dir", toolchainsDir)
	case "sandbox":
		token, err := loadOrGenerateToken("SANDBOX_TOKEN", "SANDBOX_TOKEN_FILE", true)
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
		daemon := sandboxd.New(sandboxd.Config{
			Token:               token,
			ConnectorEnv:        connectorEnv,
			AllowLocalWorkloads: strings.EqualFold(os.Getenv("SANDBOX_ALLOW_LOCAL_WORKLOADS"), "true"),
		}, store, conns)
		daemon.SetToolchains(tcStore)
		if runnerURL := strings.TrimSpace(os.Getenv("RUNNER_URL")); runnerURL != "" {
			runnerToken, err := loadOrGenerateToken("RUNNER_TOKEN", "RUNNER_TOKEN_FILE", true)
			if err != nil {
				return err
			}
			rc, err := sandboxd.NewRunnerClient(runnerURL, runnerToken)
			if err != nil {
				return err
			}
			daemon.SetRunner(rc)
			slog.Info("runner delegation enabled", "runner_url", runnerURL)
		}
		handler = daemon.Handler()
		defaultAddr = ":9000"
		names := make([]string, 0, len(bundled))
		for engine, b := range bundled {
			names = append(names, engine+" "+b.Version)
		}
		slog.Info("sandbox configured", "bundled", strings.Join(names, ", "))
	default:
		return fmt.Errorf("unknown SANDBOX_ROLE %q (expected sandbox, runner or all)", role)
	}

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      10 * time.Minute,
		IdleTimeout:       60 * time.Second,
	}
	ln, err := net.Listen("tcp", env("SANDBOX_ADDR", defaultAddr))
	if err != nil {
		return err
	}
	slog.Info("listening", "role", role, "addr", ln.Addr().String())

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

// loadOrGenerateToken reads a shared secret from directEnv or fileEnv; when allowGenerate is true and the file
// does not exist yet, it creates a random 32-byte hex secret.
func loadOrGenerateToken(directEnv, fileEnv string, allowGenerate bool) (string, error) {
	if v := os.Getenv(directEnv); v != "" {
		return checkToken(v)
	}
	path := os.Getenv(fileEnv)
	if path == "" {
		return "", fmt.Errorf("set %s (or %s): refusing to run without a token", fileEnv, directEnv)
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
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
