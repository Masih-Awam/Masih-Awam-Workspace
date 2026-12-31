package workspace_e2e_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func buildSQLiteConnectorBinary(t *testing.T, stateDir string) string {
	t.Helper()
	bundleDir := filepath.Join(stateDir, "bundle")
	connBin := filepath.Join(bundleDir, "sqlite", "connector")
	if err := os.MkdirAll(filepath.Dir(connBin), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "build", "-o", connBin, "../cmd/connector-sqlite")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build sqlite connector: %v\n%s", err, out)
	}
	return bundleDir
}

func pkcePair(t *testing.T) (string, string) {
	t.Helper()
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	verifier := base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

func doJSON(t *testing.T, client *http.Client, method, target, origin string, payload any) (int, http.Header, []byte) {
	t.Helper()
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, target, body)
	if err != nil {
		t.Fatal(err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header, data
}

func TestWorkspaceEndToEndLifecycle(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	projectDBDir := filepath.Join(tmp, "project-dbs")
	if err := os.MkdirAll(projectDBDir, 0o755); err != nil {
		t.Fatal(err)
	}

	db, err := store.Open("sqlite", filepath.Join(tmp, "workspace.db"))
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

	const adminPass = "E2EAdminPassw0rd!"
	if _, _, err := store.SeedAdmin(ctx, repo, config.DefaultAdminEmail, adminPass); err != nil {
		t.Fatal(err)
	}
	const oidcClientID = "e2e-spa"
	const oidcRedirect = "https://rp.example/callback"
	if err := store.SeedClient(ctx, repo, oidcClientID, "E2E SPA", "", []string{oidcRedirect}, []string{"https://rp.example/"}); err != nil {
		t.Fatal(err)
	}
	keys, err := oidc.LoadKeys(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	fileProjects, err := store.NewFileProjectStore(filepath.Join(tmp, "projects"))
	if err != nil {
		t.Fatal(err)
	}

	bundleDir := buildSQLiteConnectorBinary(t, tmp)
	bundled, err := sandboxd.Scan(ctx, bundleDir)
	if err != nil {
		t.Fatal(err)
	}
	connStore, err := sandboxd.NewStore(tmp, bundled)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connStore.Install("sqlite"); err != nil {
		t.Fatal(err)
	}
	conns, err := sandboxd.NewConnections(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if err := conns.FreezeLegacyOwnership(); err != nil {
		t.Fatalf("freeze legacy SQLite ownership: %v", err)
	}
	if err := conns.FreezeLegacyOwnership(); err != nil {
		t.Fatalf("freeze legacy SQLite ownership: %v", err)
	}
	tcStore, err := sandboxd.NewToolchainStore(tmp)
	if err != nil {
		t.Fatal(err)
	}
	daemon := sandboxd.New(sandboxd.Config{
		Token:        strings.Repeat("k", 64),
		ConnectorEnv: []string{"PROJECT_DB_DIR=" + projectDBDir},
	}, connStore, conns)
	daemon.SetToolchains(tcStore)

	webDir := filepath.Join(tmp, "dist")
	if err := os.MkdirAll(filepath.Join(webDir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webDir, "index.html"), []byte("<!doctype html><html><body>SPA</body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webDir, "assets", "app.js"), []byte("console.log('ok');"), 0o644); err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	baseURL := "http://" + ln.Addr().String()

	svc := oidc.NewService(repo, keys, oidc.DefaultOptions(baseURL))
	app := httpapi.New(svc, httpapi.Options{
		WebDir:       webDir,
		Sandbox:      sandboxd.NewLocalSandbox(daemon),
		Projects:     fileProjects,
		Migrations:   repo,
		QueryHistory: repo,
		ProjectsDir:  filepath.Join(tmp, "project-files"),
		LoginLimit:   100,
		TokenLimit:   100,
		DBTestLimit:  100,
		DataLimit:    200,
		ProjectLimit: 200,
	})

	serveErr := make(chan error, 1)
	go func() { serveErr <- app.Listener(ln) }()
	t.Cleanup(func() {
		_ = app.ShutdownWithTimeout(3 * time.Second)
	})

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{
		Jar:     jar,
		Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	// 1. Healthz, OpenAPI, Docs & SPA routes
	code, hdr, raw := doJSON(t, client, "GET", baseURL+"/healthz", "", nil)
	if code != 200 || string(raw) != "ok" || hdr.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("healthz failed: code=%d body=%q", code, raw)
	}
	code, _, raw = doJSON(t, client, "GET", baseURL+"/openapi.json", "", nil)
	if code != 200 || !strings.Contains(string(raw), `"openapi":"3.1.0"`) {
		t.Fatalf("openapi failed: code=%d", code)
	}
	code, _, raw = doJSON(t, client, "GET", baseURL+"/projects/some-spa-route", "", nil)
	if code != 200 || !strings.Contains(string(raw), "SPA") {
		t.Fatalf("SPA fallback failed: code=%d body=%q", code, raw)
	}
	code, hdr, _ = doJSON(t, client, "GET", baseURL+"/assets/app.js", "", nil)
	if code != 200 || !strings.Contains(hdr.Get("Cache-Control"), "immutable") {
		t.Fatalf("SPA asset failed: code=%d cache=%q", code, hdr.Get("Cache-Control"))
	}

	// 2. Auth session, /me, OIDC PKCE end-to-end over real TCP
	code, _, _ = doJSON(t, client, "GET", baseURL+"/api/v1/me", "", nil)
	if code != 401 {
		t.Fatalf("unauthenticated /me: got %d, want 401", code)
	}
	u, err := svc.Authenticate(ctx, config.DefaultAdminEmail, adminPass)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	sessRaw, _, err := svc.CreateSession(ctx, u.ID)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	baseParsed, _ := url.Parse(baseURL)
	jar.SetCookies(baseParsed, []*http.Cookie{{Name: "mawam_session", Value: sessRaw, Path: "/"}})
	code, _, raw = doJSON(t, client, "GET", baseURL+"/api/v1/me", "", nil)
	if code != 200 || !strings.Contains(string(raw), config.DefaultAdminEmail) {
		t.Fatalf("/me failed: %d %s", code, raw)
	}

	verifier, challenge := pkcePair(t)
	authQuery := url.Values{
		"client_id":             {oidcClientID},
		"redirect_uri":          {oidcRedirect},
		"response_type":         {"code"},
		"scope":                 {"openid profile email"},
		"state":                 {"e2e-state"},
		"nonce":                 {"e2e-nonce"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}
	code, hdr, _ = doJSON(t, client, "GET", baseURL+"/oidc/authorize?"+authQuery.Encode(), "", nil)
	if code != 302 {
		t.Fatalf("oidc authorize failed: %d", code)
	}
	loc, err := url.Parse(hdr.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	authCode := loc.Query().Get("code")
	if authCode == "" {
		t.Fatalf("missing authorization code in %s", loc)
	}

	tokenForm := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {oidcClientID},
		"code":          {authCode},
		"redirect_uri":  {oidcRedirect},
		"code_verifier": {verifier},
	}
	tokenResp, err := client.PostForm(baseURL+"/oidc/token", tokenForm)
	if err != nil {
		t.Fatal(err)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
	}
	if err := json.NewDecoder(tokenResp.Body).Decode(&tok); err != nil {
		t.Fatal(err)
	}
	_ = tokenResp.Body.Close()
	if tokenResp.StatusCode != 200 || tok.AccessToken == "" || tok.IDToken == "" {
		t.Fatalf("token exchange failed: %d %+v", tokenResp.StatusCode, tok)
	}

	// Verify ID token signature via JWKS
	_, _, jwksRaw := doJSON(t, client, "GET", baseURL+"/oidc/jwks", "", nil)
	var jwks jose.JSONWebKeySet
	if err := json.Unmarshal(jwksRaw, &jwks); err != nil || len(jwks.Keys) == 0 {
		t.Fatalf("jwks decode: %v", err)
	}
	parsedJWT, err := jwt.ParseSigned(tok.IDToken, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		t.Fatal(err)
	}
	var stdClaims jwt.Claims
	if err := parsedJWT.Claims(jwks.Keys[0], &stdClaims); err != nil {
		t.Fatalf("id_token signature check: %v", err)
	}
	if err := stdClaims.Validate(jwt.Expected{Issuer: baseURL, AnyAudience: jwt.Audience{oidcClientID}}); err != nil {
		t.Fatalf("id_token claims check: %v", err)
	}

	// 3. Project CRUD + Real SQLite Sandbox Connection, Publish, Data CRUD, Query & Rollback
	const sqliteFile = "orders.db"
	proj := map[string]any{
		"id":          "orders-db",
		"name":        "Orders SQLite",
		"description": "E2E SQLite project",
		"kind":        "database",
		"stackId":     "sqlite",
		"colorId":     "blue",
		"updatedAt":   1000,
		"database": map[string]any{
			"engine":   "sqlite",
			"database": sqliteFile,
		},
		"elements": []any{
			map[string]any{
				"id":         "ent-order",
				"kind":       "entity",
				"name":       "Order",
				"schema":     "main",
				"isStatic":   false,
				"deleteMode": "hard",
				"trackTimes": false,
				"attributes": []any{
					map[string]any{"id": "attr-title", "name": "Title", "dataType": "text", "required": true},
				},
				"records": []any{},
			},
		},
	}
	code, _, raw = doJSON(t, client, "POST", baseURL+"/api/v1/projects", baseURL, proj)
	if code != 201 {
		t.Fatalf("create project failed: %d %s", code, raw)
	}

	// Test DB connection via sandbox connector-sqlite subprocess
	code, _, raw = doJSON(t, client, "POST", baseURL+"/api/v1/db/test", baseURL, map[string]any{
		"engine":   "sqlite",
		"database": sqliteFile,
	})
	if code != 200 || !strings.Contains(string(raw), `"ok":true`) {
		t.Fatalf("db/test sqlite failed: %d %s", code, raw)
	}

	// Save encrypted connection in sandbox before publish/data/query
	code, _, raw = doJSON(t, client, "PUT", baseURL+"/api/v1/projects/orders-db/connection", baseURL, map[string]any{
		"engine":   "sqlite",
		"database": sqliteFile,
	})
	if code != 200 {
		t.Fatalf("save connection failed: %d %s", code, raw)
	}

	// Dry-run publish to get planFingerprint, then apply real CREATE TABLE
	code, _, raw = doJSON(t, client, "POST", baseURL+"/api/v1/projects/orders-db/publish", baseURL, map[string]any{"dryRun": true})
	var dry map[string]any
	if err := json.Unmarshal(raw, &dry); err != nil || code != 200 || dry["hasChanges"] != true {
		t.Fatalf("publish dryRun failed: %d %s", code, raw)
	}
	fp, _ := dry["planFingerprint"].(string)
	code, _, raw = doJSON(t, client, "POST", baseURL+"/api/v1/projects/orders-db/publish", baseURL, map[string]any{
		"dryRun":          false,
		"planFingerprint": fp,
	})
	if code != 200 || !strings.Contains(string(raw), `"applied":true`) {
		t.Fatalf("publish apply failed: %d %s", code, raw)
	}

	// Insert & list row via Data API
	code, _, raw = doJSON(t, client, "POST", baseURL+"/api/v1/projects/orders-db/data", baseURL, map[string]any{
		"action": "insert",
		"schema": "main",
		"table":  "Order",
		"values": map[string]any{"Title": "First Widget"},
	})
	if code != 200 || !strings.Contains(string(raw), `"ok":true`) {
		t.Fatalf("data insert failed: %d %s", code, raw)
	}
	code, _, raw = doJSON(t, client, "POST", baseURL+"/api/v1/projects/orders-db/data", baseURL, map[string]any{
		"action": "list",
		"schema": "main",
		"table":  "Order",
	})
	if code != 200 || !strings.Contains(string(raw), "First Widget") {
		t.Fatalf("data list failed: %d %s", code, raw)
	}

	// Execute SQL query & check query history
	code, _, raw = doJSON(t, client, "POST", baseURL+"/api/v1/projects/orders-db/query", baseURL, map[string]any{
		"sql":      "SELECT Title FROM \"Order\"",
		"readOnly": true,
	})
	if code != 200 || !strings.Contains(string(raw), "First Widget") {
		t.Fatalf("query failed: %d %s", code, raw)
	}
	code, _, raw = doJSON(t, client, "GET", baseURL+"/api/v1/projects/orders-db/query/history", "", nil)
	if code != 200 || !strings.Contains(string(raw), "SELECT Title") {
		t.Fatalf("query history failed: %d %s", code, raw)
	}

	// Check migrations & rollback
	code, _, raw = doJSON(t, client, "GET", baseURL+"/api/v1/projects/orders-db/migrations", "", nil)
	var migs []map[string]any
	if err := json.Unmarshal(raw, &migs); err != nil || code != 200 || len(migs) != 1 {
		t.Fatalf("migrations list failed: %d %s", code, raw)
	}
	mid, _ := migs[0]["id"].(string)
	code, _, raw = doJSON(t, client, "POST", baseURL+"/api/v1/projects/orders-db/migrations/"+mid+"/rollback", baseURL, map[string]any{
		"dryRun":       false,
		"restoreModel": false,
	})
	if code != 200 || !strings.Contains(string(raw), `"rolledBack":true`) {
		t.Fatalf("migration rollback failed: %d %s", code, raw)
	}

	// Logout kills session
	code, _, _ = doJSON(t, client, "POST", baseURL+"/api/v1/logout", baseURL, map[string]any{})
	if code != 200 {
		t.Fatalf("logout failed: %d", code)
	}
	code, _, _ = doJSON(t, client, "GET", baseURL+"/api/v1/me", "", nil)
	if code != 401 {
		t.Fatalf("/me after logout: %d, want 401", code)
	}

	select {
	case err := <-serveErr:
		if err != nil {
			t.Fatalf("server exited unexpectedly: %v", err)
		}
	default:
	}
}
