package httpapi_test

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestBrowserIDEFlows(t *testing.T) {
	if os.Getenv("MAWAM_BROWSER_VERIFY") != "1" {
		t.Skip("set MAWAM_BROWSER_VERIFY=1 to run headless Chromium browser verification")
	}
	if pinsJSON, pErr := execbroker.BuildHostTrustedPinsJSON("make", "go", "gopls", "node", "ffmpeg", "ffprobe"); pErr == nil {
		t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	}
	scriptPath := os.Getenv("MAWAM_BROWSER_SCRIPT")
	if scriptPath == "" {
		scriptPath = filepath.Join("testdata", "verify_ide_browser.mjs")
	}
	webDir, err := filepath.Abs("../../../apps/dist")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(webDir, "index.html")); err != nil {
		t.Fatalf("apps/dist/index.html missing: %v", err)
	}

	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "browser.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	repo := store.NewRepo(db)
	keys, err := oidc.LoadKeys(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	projStore, err := store.NewFileProjectStore(filepath.Join(dir, "projects"))
	if err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	baseURL := "http://" + ln.Addr().String()

	svc := oidc.NewService(repo, keys, oidc.DefaultOptions(baseURL))
	if _, _, err := store.SeedAdmin(context.Background(), repo, configEmail, configPassword); err != nil {
		t.Fatal(err)
	}
	user, err := svc.Authenticate(context.Background(), configEmail, configPassword)
	if err != nil {
		t.Fatal(err)
	}
	sessionTok, _, err := svc.CreateSession(context.Background(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	mcpTok, err := svc.EnsureActiveMCPToken(context.Background(), user.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Seed a Low-Code project for read-only IDE + draft snapshot verification
	lcProj := &domain.Project{
		ID:      "lc-browser-1",
		Name:    "LC Browser Demo",
		Kind:    "frontend",
		StackID: "react",
		Data: `{
			"id": "lc-browser-1",
			"name": "LC Browser Demo",
			"kind": "frontend",
			"stackId": "react",
			"colorId": "blue",
			"version": 1,
			"updatedAt": 1700000000000,
			"elements": [
				{"id": "scr-1", "kind": "screen", "name": "Home", "route": "/", "widgets": []}
			]
		}`,
	}
	if err := projStore.CreateProject(context.Background(), lcProj); err != nil {
		t.Fatal(err)
	}

	app := httpapi.New(svc, httpapi.Options{
		WebDir:      webDir,
		Projects:    projStore,
		ProjectsDir: filepath.Join(dir, "projects"),
	})

	go func() {
		_ = app.Listener(ln)
	}()
	t.Cleanup(func() {
		_ = app.Shutdown()
	})
	time.Sleep(150 * time.Millisecond)

	cmd := exec.Command("node", scriptPath)
	cmd.Env = append(os.Environ(),
		"MAWAM_BASE_URL="+baseURL,
		"MAWAM_SESSION_COOKIE="+sessionTok,
		"MAWAM_MCP_TOKEN="+mcpTok.Token,
	)
	out, runErr := cmd.CombinedOutput()
	t.Logf("Browser output:\n%s", string(out))
	if runErr != nil {
		t.Fatalf("Browser verification failed: %v", runErr)
	}
}
