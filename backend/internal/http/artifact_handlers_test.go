package httpapi_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

func TestArtifactHTTPRangeStreamingAndSecurityHeaders(t *testing.T) {
	dir := t.TempDir()
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, httpapi.Options{Projects: projStore, ProjectsDir: dir})
	sameOrigin := map[string]string{"Origin": issuer}

	// Sign in and create a High-Code project.
	e.signedIn()
	projPayload := `{"id":"art-http","name":"Artifact HTTP","kind":"general","stackId":"media","authoringMode":"highcode","colorId":"blue","elements":[]}`
	if r := e.apiCall(http.MethodPost, "/api/v1/projects", projPayload, sameOrigin); r.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d body=%s", r.StatusCode, readBody(r))
	}

	ctx := context.Background()
	src := sourcefiles.NewService(dir, nil)
	rev, err := src.ApplyChangeset(ctx, "art-http", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "init",
		Author:           "owner",
		Source:           "test",
		Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "README.md", Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("ApplyChangeset: %v", err)
	}

	reg := execbroker.NewArtifactRegistry(src, filepath.Join(dir, ".execbroker"), execbroker.DefaultArtifactPolicy())
	workDir := t.TempDir()
	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10"/></svg>`)
	binBytes := []byte("0123456789abcdefghijklmnopqrstuvwxyz")
	_ = os.WriteFile(filepath.Join(workDir, "icon.svg"), svgBytes, 0o600)
	_ = os.WriteFile(filepath.Join(workDir, "payload.bin"), binBytes, 0o600)

	collected, err := reg.CollectFromJob(ctx, execbroker.JobRecord{
		ID:         "job-http-1",
		ProjectID:  "art-http",
		Revision:   rev.Revision,
		TreeDigest: rev.TreeDigest,
		TaskID:     "make:build",
		Actor:      "admin",
	}, workDir, execbroker.DeclaredArtifactTarget{
		Name: "build",
		Outputs: []execbroker.DeclaredArtifactOutput{
			{Path: "icon.svg", Label: "Icon"},
			{Path: "payload.bin", Label: "Binary"},
		},
	})
	if err != nil || len(collected) != 2 {
		t.Fatalf("CollectFromJob failed: err=%v collected=%v", err, collected)
	}
	svgArt := collected[0]
	binArt := collected[1]

	// 1. List artifacts succeeds for authenticated owner.
	listResp := e.apiCall(http.MethodGet, "/api/v1/projects/art-http/ide/artifacts", "", nil)
	if listResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 list, got %d body=%s", listResp.StatusCode, readBody(listResp))
	}
	var listBody struct {
		Artifacts []execbroker.ArtifactRecord `json:"artifacts"`
	}
	if err := json.NewDecoder(listResp.Body).Decode(&listBody); err != nil || len(listBody.Artifacts) != 2 {
		t.Fatalf("unexpected list body: err=%v len=%d", err, len(listBody.Artifacts))
	}

	// 2. SVG inline headers enforce script-src 'none' & nosniff.
	svgResp := e.apiCall(http.MethodGet, svgArt.ContentURL, "", nil)
	if svgResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 SVG, got %d", svgResp.StatusCode)
	}
	if got := svgResp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected nosniff, got %q", got)
	}
	if got := svgResp.Header.Get("Content-Security-Policy"); got == "" {
		t.Fatal("expected strict CSP on SVG")
	}

	// 3. HEAD & ETag / 304 Not Modified.
	headResp := e.apiCall(http.MethodHead, binArt.ContentURL, "", nil)
	if headResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 HEAD, got %d", headResp.StatusCode)
	}
	etag := headResp.Header.Get("ETag")
	if etag == "" || headResp.Header.Get("Accept-Ranges") != "bytes" {
		t.Fatalf("missing ETag/Accept-Ranges on HEAD: etag=%q accept-ranges=%q", etag, headResp.Header.Get("Accept-Ranges"))
	}
	notModResp := e.apiCall(http.MethodGet, binArt.ContentURL, "", map[string]string{"If-None-Match": etag})
	if notModResp.StatusCode != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified, got %d", notModResp.StatusCode)
	}

	// 4. RFC 9110 byte ranges (206 & 416).
	rangeResp := e.apiCall(http.MethodGet, binArt.ContentURL, "", map[string]string{"Range": "bytes=0-9"})
	if rangeResp.StatusCode != http.StatusPartialContent {
		t.Fatalf("expected 206 Partial Content, got %d", rangeResp.StatusCode)
	}
	if got := rangeResp.Header.Get("Content-Range"); got != "bytes 0-9/36" {
		t.Fatalf("unexpected Content-Range: %q", got)
	}
	if body := readBody(rangeResp); body != "0123456789" {
		t.Fatalf("unexpected range body: %q", body)
	}

	// 4b. RFC 9110 §13.1.5 If-Range: strong match -> 206; mismatch or weak ETag -> full 200 OK.
	ifRangeMatch := e.apiCall(http.MethodGet, binArt.ContentURL, "", map[string]string{"Range": "bytes=0-4", "If-Range": etag})
	if ifRangeMatch.StatusCode != http.StatusPartialContent || readBody(ifRangeMatch) != "01234" {
		t.Fatalf("expected 206 for matching If-Range, got %d", ifRangeMatch.StatusCode)
	}
	ifRangeMismatch := e.apiCall(http.MethodGet, binArt.ContentURL, "", map[string]string{"Range": "bytes=0-4", "If-Range": `"other"`})
	if ifRangeMismatch.StatusCode != http.StatusOK || len(readBody(ifRangeMismatch)) != 36 {
		t.Fatalf("expected 200 full body for mismatched If-Range, got %d", ifRangeMismatch.StatusCode)
	}
	ifRangeWeak := e.apiCall(http.MethodGet, binArt.ContentURL, "", map[string]string{"Range": "bytes=0-4", "If-Range": "W/" + etag})
	if ifRangeWeak.StatusCode != http.StatusOK || len(readBody(ifRangeWeak)) != 36 {
		t.Fatalf("expected 200 full body for weak ETag If-Range, got %d", ifRangeWeak.StatusCode)
	}

	badRangeResp := e.apiCall(http.MethodGet, binArt.ContentURL, "", map[string]string{"Range": "bytes=999-1000"})
	if badRangeResp.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		t.Fatalf("expected 416 Range Not Satisfiable, got %d", badRangeResp.StatusCode)
	}

	// 5. Delete requires sameOriginJSON, enforces agent research admission, and removes artifact.
	delNoOrigin := e.apiCall(http.MethodDelete, "/api/v1/projects/art-http/ide/artifacts/"+binArt.ID, "", nil)
	if delNoOrigin.StatusCode != http.StatusForbidden && delNoOrigin.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 403 or 415 DELETE without sameOriginJSON, got %d", delNoOrigin.StatusCode)
	}
	agentDelBlocked := e.apiCall(http.MethodDelete, "/api/v1/projects/art-http/ide/artifacts/"+binArt.ID, "{}", map[string]string{
		"Origin":          issuer,
		"Content-Type":    "application/json",
		"X-Mawam-Agent":   "true",
		"X-Mawam-Task-Id": "task-del-1",
	})
	if agentDelBlocked.StatusCode != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 Precondition Required for unresearched agent DELETE, got %d body=%s", agentDelBlocked.StatusCode, readBody(agentDelBlocked))
	}
	delResp := e.apiCall(http.MethodDelete, "/api/v1/projects/art-http/ide/artifacts/"+binArt.ID, "{}", map[string]string{"Origin": issuer, "Content-Type": "application/json"})
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 DELETE, got %d body=%s", delResp.StatusCode, readBody(delResp))
	}

	// 6. Unauthenticated access is denied.
	unauthEnv := newEnv(t, httpapi.Options{Projects: projStore, ProjectsDir: dir})
	if r := unauthEnv.apiCall(http.MethodGet, "/api/v1/projects/art-http/ide/artifacts", "", nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauth, got %d", r.StatusCode)
	}
}

func TestBrowserArtifactsPlayback(t *testing.T) {
	if os.Getenv("MAWAM_BROWSER_VERIFY") != "1" {
		t.Skip("set MAWAM_BROWSER_VERIFY=1 to run headless Chrome artifact playback verification")
	}
	if pinsJSON, pErr := execbroker.BuildHostTrustedPinsJSON("make", "python3", "ffmpeg", "ffprobe", "node", "pdftoppm"); pErr == nil {
		t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	}
	scriptPath := os.Getenv("MAWAM_BROWSER_SCRIPT")
	if scriptPath == "" {
		scriptPath = filepath.Join("testdata", "verify_artifacts_browser.mjs")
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
	app := httpapi.New(svc, httpapi.Options{
		WebDir:      webDir,
		Projects:    projStore,
		ProjectsDir: filepath.Join(dir, "projects"),
	})
	go func() { _ = app.Listener(ln) }()
	t.Cleanup(func() { _ = app.Shutdown() })
	time.Sleep(150 * time.Millisecond)

	cmd := exec.Command("node", scriptPath)
	cmd.Env = append(os.Environ(),
		"MAWAM_BASE_URL="+baseURL,
		"MAWAM_SESSION_COOKIE="+sessionTok,
	)
	out, runErr := cmd.CombinedOutput()
	t.Logf("Browser output:\n%s", string(out))
	if runErr != nil {
		t.Fatalf("Browser verification failed: %v", runErr)
	}
}
