package httpapi_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	githubsvc "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/github"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestBrowserGitHubFlows(t *testing.T) {
	if os.Getenv("MAWAM_BROWSER_VERIFY") != "1" {
		t.Skip("set MAWAM_BROWSER_VERIFY=1 to run headless Chromium browser verification")
	}
	webDir, err := filepath.Abs("../../../apps/dist")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(webDir, "index.html")); err != nil {
		t.Fatalf("apps/dist/index.html missing: %v", err)
	}

	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "gh-browser.db"))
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
	projDir := filepath.Join(dir, "projects")
	projStore, err := store.NewFileProjectStore(projDir)
	if err != nil {
		t.Fatal(err)
	}
	bus := studio.NewEventBus()
	defer bus.Close()
	srcSvc := sourcefiles.NewService(projDir, bus)

	var committed bool
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ghu_browser_secret_never_leak", "expires_in": 28800, "refresh_token": "ghr_b"})
		case "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 101, "login": "alice", "name": "Alice Browser"})
		case "/user/installations":
			_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "installations": []map[string]any{{"id": 10, "account": map[string]any{"login": "alice", "type": "User"}}}})
		case "/user/installations/10/repositories":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"total_count": 1,
				"repositories": []map[string]any{{
					"id": 777, "name": "demo-app", "full_name": "alice/demo-app", "private": true, "default_branch": "main",
					"owner": map[string]string{"login": "alice", "type": "User"}, "permissions": map[string]bool{"push": true},
				}},
			})
		case "/repos/alice/demo-app":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": 777, "name": "demo-app", "full_name": "alice/demo-app", "private": true, "default_branch": "main",
				"owner": map[string]string{"login": "alice", "type": "User"}, "permissions": map[string]bool{"push": true},
			})
		case "/repos/alice/demo-app/branches":
			_ = json.NewEncoder(w).Encode([]map[string]any{{"name": "main", "protected": false, "commit": map[string]string{"sha": "head111"}}})
		case "/repos/alice/demo-app/git/ref/heads/main":
			if !committed {
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(map[string]string{"message": "Git Repository is empty."})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ref": "refs/heads/main", "object": map[string]string{"sha": "commit_browser_1"}})
		case "/repos/alice/demo-app/git/trees/commit_browser_1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sha":       "commit_browser_1",
				"truncated": false,
				"tree": []any{
					map[string]any{"path": "README.md", "mode": "100644", "type": "blob", "sha": "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391", "size": 43},
				},
			})
		case "/repos/alice/demo-app/contents/README.md":
			committed = true
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"commit": map[string]string{"sha": "commit_browser_1", "html_url": "https://github.com/alice/demo-app/commit/commit_browser_1"}})
		case "/repos/alice/demo-app/commits":
			if !committed {
				_ = json.NewEncoder(w).Encode([]any{})
				return
			}
			_ = json.NewEncoder(w).Encode([]map[string]any{{
				"sha":      "commit_browser_1",
				"html_url": "https://github.com/alice/demo-app/commit/commit_browser_1",
				"commit":   map[string]any{"message": "feat: initial commit", "author": map[string]any{"name": "Alice Browser", "date": "2026-12-26T00:00:00Z"}},
				"author":   map[string]any{"login": "alice"},
				"parents":  []any{},
			}})
		case "/repos/alice/demo-app/commits/commit_browser_1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sha":      "commit_browser_1",
				"html_url": "https://github.com/alice/demo-app/commit/commit_browser_1",
				"commit":   map[string]any{"message": "feat: initial commit", "author": map[string]any{"name": "Alice Browser", "date": "2026-12-26T00:00:00Z"}},
				"author":   map[string]any{"login": "alice"},
				"parents":  []any{},
				"files":    []map[string]any{{"filename": "README.md", "status": "added", "additions": 3, "deletions": 0, "patch": "+# HC Browser"}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()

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

	ghCfg := config.GitHubConfig{ClientID: "Iv1.browser", ClientSecret: "browser-secret", AppSlug: "mawam", CallbackURL: baseURL + "/api/v1/github/callback"}
	ghClient := githubsvc.NewTestClient(ghCfg, ghSrv.URL, ghSrv.URL, nil)
	ghSvc := githubsvc.NewService(ghCfg, ghClient, repo, projStore, srcSvc, projDir, keys.GitHubSealKey())
	if _, err := ghSvc.CompleteOAuth(context.Background(), user.ID, "code", "ver"); err != nil {
		t.Fatal(err)
	}

	hcProj := &domain.Project{
		ID:            "hc-browser-1",
		Name:          "HC Browser",
		Kind:          "general",
		StackID:       "go",
		AuthoringMode: "highcode",
		OwnerID:       user.ID,
		Data:          `{"id":"hc-browser-1","name":"HC Browser","kind":"general","stackId":"go","authoringMode":"highcode","colorId":"blue","version":1,"updatedAt":1700000000000,"elements":[]}`,
	}
	if err := projStore.CreateProject(context.Background(), hcProj); err != nil {
		t.Fatal(err)
	}
	if _, err := srcSvc.InitBlank(context.Background(), "hc-browser-1", "HC Browser", "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := ghSvc.LinkProject(context.Background(), user.ID, "hc-browser-1", githubsvc.LinkProjectRequest{
		InstallationID: 10, Owner: "alice", Repo: "demo-app", Branch: "main",
	}); err != nil {
		t.Fatal(err)
	}

	lcProj := &domain.Project{
		ID:            "lc-browser-1",
		Name:          "LC Browser",
		Kind:          "frontend",
		StackID:       "react",
		AuthoringMode: "lowcode",
		OwnerID:       user.ID,
		Data:          `{"id":"lc-browser-1","name":"LC Browser","kind":"frontend","stackId":"react","authoringMode":"lowcode","colorId":"blue","version":1,"updatedAt":1700000000000,"elements":[{"id":"scr-1","kind":"screen","name":"Home","route":"/","widgets":[]}]}`,
	}
	if err := projStore.CreateProject(context.Background(), lcProj); err != nil {
		t.Fatal(err)
	}

	app := httpapi.New(svc, httpapi.Options{
		WebDir:      webDir,
		Projects:    projStore,
		Events:      bus,
		ProjectsDir: projDir,
		GitHub:      ghSvc,
	})
	go func() { _ = app.Listener(ln) }()
	t.Cleanup(func() { _ = app.Shutdown() })
	time.Sleep(150 * time.Millisecond)

	cmd := exec.Command("node", filepath.Join("testdata", "verify_github_browser.mjs"))
	cmd.Env = append(os.Environ(),
		"MAWAM_BASE_URL="+baseURL,
		"MAWAM_SESSION_COOKIE="+sessionTok,
	)
	out, runErr := cmd.CombinedOutput()
	t.Logf("Browser output:\n%s", string(out))
	if runErr != nil {
		t.Fatalf("GitHub browser verification failed: %v", runErr)
	}
}
