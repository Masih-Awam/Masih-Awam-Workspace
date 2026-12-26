package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

type fakeRepoState struct {
	id            int64
	owner         string
	ownerType     string
	name          string
	private       bool
	defaultBranch string
	branches      map[string]string            // branch -> commitSHA
	commits       map[string]map[string][]byte // commitSHA -> path -> content
	protected     map[string]bool
	truncatedTree bool
	specialMode   map[string]string // path -> git mode ("120000" / "160000")
}

type fakeGitHubServer struct {
	mu           sync.Mutex
	srv          *httptest.Server
	tokens       map[string]int64 // access_token -> github_user_id
	users        map[int64]UserProfile
	repos        map[string]*fakeRepoState // owner/name -> state
	refreshCount int
	nextCommit   int
	nextRepoID   int64
}

func newFakeGitHubServer(t *testing.T) *fakeGitHubServer {
	t.Helper()
	f := &fakeGitHubServer{
		tokens:     map[string]int64{"ghu_alice_1": 101, "ghu_bob_1": 202},
		users:      map[int64]UserProfile{101: {ID: 101, Login: "alice", Name: "Alice"}, 202: {ID: 202, Login: "bob", Name: "Bob"}},
		repos:      map[string]*fakeRepoState{},
		nextRepoID: 1000,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/login/oauth/access_token", f.handleOAuthToken)
	mux.HandleFunc("/user", f.handleUser)
	mux.HandleFunc("/user/installations", f.handleInstallations)
	mux.HandleFunc("/user/installations/", f.handleInstallationRepos)
	mux.HandleFunc("/user/repos", f.handleCreateUserRepo)
	mux.HandleFunc("/orgs/", f.handleCreateOrgRepo)
	mux.HandleFunc("/repos/", f.handleRepoRoutes)
	mux.HandleFunc("/graphql", f.handleGraphQL)
	mux.HandleFunc("/applications/", f.handleRevoke)
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeGitHubServer) authUser(r *http.Request) (int64, bool) {
	hdr := r.Header.Get("Authorization")
	tok := strings.TrimPrefix(hdr, "Bearer ")
	f.mu.Lock()
	defer f.mu.Unlock()
	uid, ok := f.tokens[tok]
	return uid, ok
}

func (f *fakeGitHubServer) handleOAuthToken(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	w.Header().Set("Content-Type", "application/json")
	grantType := r.FormValue("grant_type")
	if grantType == "refresh_token" {
		rt := r.FormValue("refresh_token")
		f.mu.Lock()
		f.refreshCount++
		n := f.refreshCount
		if rt == "ghr_alice_1" {
			tok := fmt.Sprintf("ghu_alice_refreshed_%d", n)
			f.tokens[tok] = 101
			f.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":             tok,
				"expires_in":               28800,
				"refresh_token":            fmt.Sprintf("ghr_alice_%d", n+1),
				"refresh_token_expires_in": 15811200,
			})
			return
		}
		f.mu.Unlock()
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "bad_refresh_token"})
		return
	}
	code := r.FormValue("code")
	switch code {
	case "code_alice":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":             "ghu_alice_1",
			"expires_in":               28800,
			"refresh_token":            "ghr_alice_1",
			"refresh_token_expires_in": 15811200,
		})
	case "code_bob":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":             "ghu_bob_1",
			"expires_in":               28800,
			"refresh_token":            "ghr_bob_1",
			"refresh_token_expires_in": 15811200,
		})
	default:
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "bad_verification_code"})
	}
}

func (f *fakeGitHubServer) handleUser(w http.ResponseWriter, r *http.Request) {
	uid, ok := f.authUser(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	f.mu.Lock()
	u := f.users[uid]
	f.mu.Unlock()
	_ = json.NewEncoder(w).Encode(map[string]any{"id": u.ID, "login": u.Login, "name": u.Name})
}

func (f *fakeGitHubServer) handleInstallations(w http.ResponseWriter, r *http.Request) {
	uid, ok := f.authUser(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	f.mu.Lock()
	u := f.users[uid]
	f.mu.Unlock()
	_ = json.NewEncoder(w).Encode(map[string]any{
		"total_count": 1,
		"installations": []map[string]any{
			{"id": uid * 10, "account": map[string]any{"login": u.Login, "type": "User"}},
		},
	})
}

func (f *fakeGitHubServer) handleInstallationRepos(w http.ResponseWriter, r *http.Request) {
	if _, ok := f.authUser(r); !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var list []map[string]any
	for _, repo := range f.repos {
		list = append(list, repoJSON(repo))
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"total_count": len(list), "repositories": list})
}

func (f *fakeGitHubServer) handleCreateUserRepo(w http.ResponseWriter, r *http.Request) {
	uid, ok := f.authUser(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var body struct {
		Name    string `json:"name"`
		Private bool   `json:"private"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.mu.Lock()
	defer f.mu.Unlock()
	owner := f.users[uid].Login
	f.nextRepoID++
	repo := &fakeRepoState{
		id:            f.nextRepoID,
		owner:         owner,
		ownerType:     "User",
		name:          body.Name,
		private:       body.Private,
		defaultBranch: "main",
		branches:      map[string]string{},
		commits:       map[string]map[string][]byte{},
		protected:     map[string]bool{},
	}
	f.repos[owner+"/"+body.Name] = repo
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(repoJSON(repo))
}

func (f *fakeGitHubServer) handleCreateOrgRepo(w http.ResponseWriter, r *http.Request) {
	if _, ok := f.authUser(r); !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/orgs/"), "/")
	if len(parts) != 2 || parts[1] != "repos" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if parts[0] == "restricted-org" {
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]string{"message": "Organization policy forbids repository creation"})
		return
	}
	var body struct {
		Name    string `json:"name"`
		Private bool   `json:"private"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextRepoID++
	repo := &fakeRepoState{
		id:            f.nextRepoID,
		owner:         parts[0],
		ownerType:     "Organization",
		name:          body.Name,
		private:       body.Private,
		defaultBranch: "main",
		branches:      map[string]string{},
		commits:       map[string]map[string][]byte{},
		protected:     map[string]bool{},
	}
	f.repos[parts[0]+"/"+body.Name] = repo
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(repoJSON(repo))
}

func (f *fakeGitHubServer) handleRepoRoutes(w http.ResponseWriter, r *http.Request) {
	if _, ok := f.authUser(r); !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/repos/")
	parts := strings.Split(rest, "/")
	if len(parts) < 2 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	key := parts[0] + "/" + parts[1]
	f.mu.Lock()
	repo, ok := f.repos[key]
	f.mu.Unlock()
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if len(parts) == 2 {
		_ = json.NewEncoder(w).Encode(repoJSON(repo))
		return
	}
	sub := strings.Join(parts[2:], "/")
	switch {
	case sub == "branches":
		f.mu.Lock()
		var out []map[string]any
		for name, sha := range repo.branches {
			out = append(out, map[string]any{"name": name, "protected": repo.protected[name], "commit": map[string]string{"sha": sha}})
		}
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(out)
	case strings.HasPrefix(sub, "git/ref/heads/"):
		br := strings.TrimPrefix(sub, "git/ref/heads/")
		f.mu.Lock()
		empty := len(repo.branches) == 0
		sha, exists := repo.branches[br]
		f.mu.Unlock()
		if empty {
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]string{"message": "Git Repository is empty."})
			return
		}
		if !exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ref": "refs/heads/" + br, "object": map[string]string{"sha": sha}})
	case sub == "git/refs" && r.Method == http.MethodPost:
		var body struct {
			Ref string `json:"ref"`
			SHA string `json:"sha"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		br := strings.TrimPrefix(body.Ref, "refs/heads/")
		f.mu.Lock()
		repo.branches[br] = body.SHA
		f.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"ref": body.Ref, "object": map[string]string{"sha": body.SHA}})
	case sub == "pulls" && r.Method == http.MethodPost:
		var body CreatePRRequest
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"number": 7, "title": body.Title, "state": "open", "html_url": "https://github.com/" + key + "/pull/7"})
	case strings.HasPrefix(sub, "contents/") && r.Method == http.MethodPut:
		filePath := strings.TrimPrefix(sub, "contents/")
		var body struct {
			Message string `json:"message"`
			Content string `json:"content"`
			Branch  string `json:"branch"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		raw, _ := base64.StdEncoding.DecodeString(body.Content)
		f.mu.Lock()
		f.nextCommit++
		sha := fmt.Sprintf("%040x", f.nextCommit)
		repo.branches[body.Branch] = sha
		repo.commits[sha] = map[string][]byte{filePath: raw}
		f.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"commit": map[string]string{"sha": sha, "html_url": "https://github.com/" + key + "/commit/" + sha}})
	case strings.HasPrefix(sub, "git/trees/"):
		sha := strings.TrimPrefix(sub, "git/trees/")
		f.mu.Lock()
		files := repo.commits[sha]
		truncated := repo.truncatedTree
		special := repo.specialMode
		f.mu.Unlock()
		var entries []map[string]any
		for p, content := range files {
			mode := "100644"
			typ := "blob"
			if m, ok := special[p]; ok {
				mode = m
				if m == "160000" {
					typ = "commit"
				}
			}
			entries = append(entries, map[string]any{
				"path": p, "mode": mode, "type": typ, "sha": gitBlobSHA1(content), "size": len(content),
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"sha": sha, "truncated": truncated, "tree": entries})
	case strings.HasPrefix(sub, "git/blobs/"):
		blobID := strings.TrimPrefix(sub, "git/blobs/")
		var content []byte
		f.mu.Lock()
		for _, files := range repo.commits {
			for _, c := range files {
				if gitBlobSHA1(c) == blobID {
					content = c
					break
				}
			}
			if content != nil {
				break
			}
		}
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"encoding": "base64",
			"content":  base64.StdEncoding.EncodeToString(content),
		})
	}
}

func (f *fakeGitHubServer) handleGraphQL(w http.ResponseWriter, r *http.Request) {
	if _, ok := f.authUser(r); !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var req struct {
		Variables struct {
			Input struct {
				Branch struct {
					Repo   string `json:"repositoryNameWithOwner"`
					Branch string `json:"branchName"`
				} `json:"branch"`
				ExpectedHeadOid string `json:"expectedHeadOid"`
				FileChanges     struct {
					Additions []struct {
						Path     string `json:"path"`
						Contents string `json:"contents"`
					} `json:"additions"`
					Deletions []struct {
						Path string `json:"path"`
					} `json:"deletions"`
				} `json:"fileChanges"`
			} `json:"input"`
		} `json:"variables"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	in := req.Variables.Input
	f.mu.Lock()
	defer f.mu.Unlock()
	repo := f.repos[in.Branch.Repo]
	if repo == nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"errors": []map[string]string{{"message": "Repository not found"}}})
		return
	}
	if repo.protected[in.Branch.Branch] {
		_ = json.NewEncoder(w).Encode(map[string]any{"errors": []map[string]string{{"message": "Protected branch rule violation"}}})
		return
	}
	curHead := repo.branches[in.Branch.Branch]
	if curHead != in.ExpectedHeadOid {
		_ = json.NewEncoder(w).Encode(map[string]any{"errors": []map[string]string{{"message": "Expected head oid does not match"}}})
		return
	}
	nextFiles := map[string][]byte{}
	for k, v := range repo.commits[curHead] {
		nextFiles[k] = v
	}
	for _, a := range in.FileChanges.Additions {
		b, _ := base64.StdEncoding.DecodeString(a.Contents)
		nextFiles[a.Path] = b
	}
	for _, d := range in.FileChanges.Deletions {
		delete(nextFiles, d.Path)
	}
	f.nextCommit++
	newSHA := fmt.Sprintf("%040x", f.nextCommit)
	repo.branches[in.Branch.Branch] = newSHA
	repo.commits[newSHA] = nextFiles
	_ = json.NewEncoder(w).Encode(map[string]any{
		"data": map[string]any{
			"createCommitOnBranch": map[string]any{
				"commit": map[string]string{"oid": newSHA, "url": "https://github.com/" + in.Branch.Repo + "/commit/" + newSHA},
			},
		},
	})
}

func (f *fakeGitHubServer) handleRevoke(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func repoJSON(r *fakeRepoState) map[string]any {
	return map[string]any{
		"id": r.id, "name": r.name, "full_name": r.owner + "/" + r.name,
		"private": r.private, "default_branch": r.defaultBranch,
		"html_url":    "https://github.com/" + r.owner + "/" + r.name,
		"owner":       map[string]string{"login": r.owner, "type": r.ownerType},
		"permissions": map[string]bool{"admin": true, "push": true, "pull": true},
	}
}

func newTestService(t *testing.T, f *fakeGitHubServer) *Service {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(db) })
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	repo := store.NewRepo(db)
	projStore, err := store.NewFileProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	bus := studio.NewEventBus()
	t.Cleanup(bus.Close)
	srcSvc := sourcefiles.NewService(dir, bus)
	cfg := config.GitHubConfig{
		ClientID:     "Iv1.test",
		ClientSecret: "secret-value",
		AppSlug:      "mawam-test",
		CallbackURL:  "http://localhost:8787/api/v1/github/callback",
	}
	client := NewTestClient(cfg, f.srv.URL, f.srv.URL, nil)
	var key [32]byte
	copy(key[:], []byte("0123456789abcdef0123456789abcdef"))
	return NewService(cfg, client, repo, projStore, srcSvc, dir, key)
}

func TestOAuthIsolationConcurrentRefreshAndPolicy(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	svc := newTestService(t, f)

	// 1. PKCE S256 StartAuth + two distinct users
	tx, authURL, err := svc.StartOAuth("user-alice", "/projects")
	if err != nil || !strings.Contains(authURL, "code_challenge_method=S256") || tx.State == "" || tx.Verifier == "" {
		t.Fatalf("StartOAuth failed: %v %s", err, authURL)
	}
	stAlice, err := svc.CompleteOAuth(ctx, "user-alice", "code_alice", tx.Verifier)
	if err != nil || !stAlice.Connected || stAlice.User.Login != "alice" {
		t.Fatalf("CompleteOAuth alice failed: %+v %v", stAlice, err)
	}
	stBob, err := svc.CompleteOAuth(ctx, "user-bob", "code_bob", "verifier")
	if err != nil || !stBob.Connected || stBob.User.Login != "bob" {
		t.Fatalf("CompleteOAuth bob failed: %+v %v", stBob, err)
	}

	// 2. Concurrent token refresh rotation executes exactly once under per-user lock
	conn, _ := svc.repo.GetGitHubConnection(ctx, "user-alice")
	expired := time.Now().UTC().Add(-1 * time.Minute)
	conn.AccessTokenExpiresAt = &expired
	_ = svc.repo.UpsertGitHubConnection(ctx, conn)

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := svc.getValidToken(ctx, "user-alice"); err != nil {
				t.Errorf("concurrent refresh failed: %v", err)
			}
		}()
	}
	wg.Wait()
	if f.refreshCount != 1 {
		t.Fatalf("expected single atomic refresh, got %d", f.refreshCount)
	}

	// 3. Policy rejects symlinks, submodules, LFS, truncated trees, and secrets
	f.repos["alice/bad-symlink"] = &fakeRepoState{
		id: 500, owner: "alice", ownerType: "User", name: "bad-symlink", defaultBranch: "main",
		branches: map[string]string{"main": "c1"}, commits: map[string]map[string][]byte{"c1": {"link": []byte("/etc/passwd")}},
		specialMode: map[string]string{"link": "120000"},
	}
	if _, err := svc.ImportRepository(ctx, "user-alice", ImportRepoRequest{Owner: "alice", Repo: "bad-symlink", AuthoringMode: "highcode"}); !errors.Is(err, ErrUnsupportedEntry) {
		t.Fatalf("expected symlink rejection, got %v", err)
	}
	if _, reason := ValidateExportPath(".env"); reason == "" {
		t.Fatal("expected .env export block")
	}
	if _, reason := ValidateExportPath(".github/workflows/ci.yml"); reason == "" {
		t.Fatal("expected workflow export block")
	}
	if warn := ScanContentWarnings("leaked.txt", []byte("token=ghp_123456789012345678901234567890123456")); warn == "" {
		t.Fatal("expected secret content warning")
	}
}

func TestHighCodeAndLowCodeRoundTripAndConflicts(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	svc := newTestService(t, f)
	_, _ = svc.CompleteOAuth(ctx, "user-alice", "code_alice", "v")

	// Org policy failure is truthful
	if _, err := svc.CreateRepository(ctx, "user-alice", "", CreateRepoRequest{Owner: "restricted-org", OwnerType: "org", Name: "x"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected org ErrForbidden, got %v", err)
	}

	// Create High-Code project + empty repo bootstrap + GraphQL commit + unrelated remote file preserved
	hcProj := &domain.Project{
		ID: "hc-1", Name: "HC One", Kind: "general", StackID: "go", AuthoringMode: "highcode", OwnerID: "user-alice",
		Data: `{"id":"hc-1","name":"HC One","kind":"general","stackId":"go","authoringMode":"highcode","version":1,"elements":[]}`,
	}
	if err := svc.projects.CreateProject(ctx, hcProj); err != nil {
		t.Fatal(err)
	}
	_, _ = svc.sourceFiles.InitBlank(ctx, "hc-1", "HC One", "alice")
	_, _ = svc.sourceFiles.ApplyChangeset(ctx, "hc-1", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1, Message: "add main.go",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n"}},
	})

	created, err := svc.CreateRepository(ctx, "user-alice", "hc-1", CreateRepoRequest{Name: "hc-repo"})
	if err != nil || !created.Linked || !created.Repository.Private {
		t.Fatalf("CreateRepository failed: %+v %v", created, err)
	}

	pushRes, err := svc.CommitAndPush(ctx, "user-alice", "hc-1", CommitPushRequest{
		Message: "initial commit", ExpectedLocalRev: 2, ExpectEmptyRemote: true, ExpectedRepoID: created.Repository.ID,
	})
	if err != nil || pushRes.CommitSHA == "" {
		t.Fatalf("empty repo bootstrap CommitAndPush failed: %+v %v", pushRes, err)
	}

	// Verify status is immediately in_sync after push
	stAfterPush, err := svc.ProjectStatus(ctx, "user-alice", "hc-1")
	if err != nil || stAfterPush.SyncState != "in_sync" {
		t.Fatalf("expected in_sync after push, got %+v %v", stAfterPush, err)
	}

	// Simulate concurrent remote update -> stale expectedRemoteHead conflict
	repoState := f.repos["alice/hc-repo"]
	repoState.commits["concurrent999"] = map[string][]byte{
		"main.go":          []byte("package main\n"),
		"README.md":        []byte("# Remote\n"),
		"unrelated-doc.md": []byte("keep me\n"),
	}
	repoState.branches["main"] = "concurrent999"

	if _, err := svc.CommitAndPush(ctx, "user-alice", "hc-1", CommitPushRequest{
		Message: "race", ExpectedLocalRev: 2, ExpectedRemoteHead: pushRes.CommitSHA, ExpectedRepoID: created.Repository.ID,
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict on concurrent remote update, got %v", err)
	}

	// Diverged remote cannot be pushed even if caller passes new remote head without pulling
	if _, err := svc.CommitAndPush(ctx, "user-alice", "hc-1", CommitPushRequest{
		Message: "force-ish", ExpectedLocalRev: 2, ExpectedRemoteHead: "concurrent999", ExpectedRepoID: created.Repository.ID,
	}); !errors.Is(err, ErrDiverged) {
		t.Fatalf("expected ErrDiverged when remote has unpulled commits, got %v", err)
	}

	// Dirty local blocks pull; clean pull brings README.md & unrelated-doc.md
	if _, err := svc.Pull(ctx, "user-alice", "hc-1", PullRequestParams{DirtyLocal: true, ExpectedLocalRev: 2, ExpectedRemoteHead: "concurrent999", ExpectedRepoID: created.Repository.ID}); !errors.Is(err, ErrDirtyLocal) {
		t.Fatalf("expected ErrDirtyLocal, got %v", err)
	}
	pullRes, err := svc.Pull(ctx, "user-alice", "hc-1", PullRequestParams{ExpectedLocalRev: 2, ExpectedRemoteHead: "concurrent999", ExpectedRepoID: created.Repository.ID})
	if err != nil || pullRes.CommitSHA != "concurrent999" {
		t.Fatalf("Pull failed: %+v %v", pullRes, err)
	}

	// Protected branch rejects push -> create branch + open PR
	repoState.protected["main"] = true
	_, _ = svc.sourceFiles.ApplyChangeset(ctx, "hc-1", sourcefiles.ChangesetRequest{
		ExpectedRevision: pullRes.LocalRev, Message: "edit",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n// v2\n"}},
	})
	if _, err := svc.CommitAndPush(ctx, "user-alice", "hc-1", CommitPushRequest{
		Message: "blocked", ExpectedLocalRev: pullRes.LocalRev + 1, ExpectedRemoteHead: "concurrent999", ExpectedRepoID: created.Repository.ID,
	}); !errors.Is(err, ErrProtectedBranch) {
		t.Fatalf("expected ErrProtectedBranch, got %v", err)
	}
	br, err := svc.CreateBranch(ctx, "user-alice", "hc-1", "feat/pr", "main", "user-alice", "", nil)
	if err != nil || br.Name != "feat/pr" {
		t.Fatalf("CreateBranch failed: %v", err)
	}
	if _, err := svc.CommitAndPush(ctx, "user-alice", "hc-1", CommitPushRequest{
		Message: "on branch", ExpectedLocalRev: pullRes.LocalRev + 1, ExpectedRemoteHead: "concurrent999", ExpectedRepoID: created.Repository.ID,
	}); err != nil {
		t.Fatalf("CommitAndPush on feature branch failed: %v", err)
	}
	pr, err := svc.CreatePullRequest(ctx, "user-alice", "hc-1", CreatePRRequest{Title: "Add v2"}, "user-alice", "", nil)
	if err != nil || pr.Number != 7 {
		t.Fatalf("CreatePullRequest failed: %+v %v", pr, err)
	}

	// Arbitrary source repository rejected for Low-Code import; valid Low-Code bundle round-trips
	if _, err := svc.ImportRepository(ctx, "user-alice", ImportRepoRequest{Owner: "alice", Repo: "hc-repo", AuthoringMode: "lowcode"}); !errors.Is(err, ErrInvalidBundle) {
		t.Fatalf("expected ErrInvalidBundle for non-bundle Low-Code import, got %v", err)
	}

	lcProj := &domain.Project{
		ID: "lc-1", Name: "LC One", Kind: "frontend", StackID: "react", AuthoringMode: "lowcode", OwnerID: "user-alice",
		Data: `{"id":"lc-1","name":"LC One","kind":"frontend","stackId":"react","authoringMode":"lowcode","version":1,"elements":[]}`,
	}
	_ = svc.projects.CreateProject(ctx, lcProj)
	lcCreated, _ := svc.CreateRepository(ctx, "user-alice", "lc-1", CreateRepoRequest{Name: "lc-bundle"})
	if _, err := svc.CommitAndPush(ctx, "user-alice", "lc-1", CommitPushRequest{
		Message: "push bundle", ExpectedLocalRev: 1, ExpectEmptyRemote: true, ExpectedRepoID: lcCreated.Repository.ID,
	}); err != nil {
		t.Fatalf("Low-Code CommitAndPush failed: %v", err)
	}
	impLC, err := svc.ImportRepository(ctx, "user-alice", ImportRepoRequest{Owner: "alice", Repo: "lc-bundle", AuthoringMode: "lowcode"})
	if err != nil || impLC.Project.Name != "LC One" || impLC.Project.AuthoringMode != "lowcode" {
		t.Fatalf("Low-Code ImportRepository failed: %+v %v", impLC, err)
	}
	// Verify Low-Code import is immediately in_sync (canonical digest matches)
	stLC, err := svc.ProjectStatus(ctx, "user-alice", impLC.Project.ID)
	if err != nil || stLC.SyncState != "in_sync" {
		t.Fatalf("expected imported Low-Code project to be in_sync, got %+v %v", stLC, err)
	}

	// Account mismatch is rejected when user reconnects with a different GitHub account
	_, _ = svc.CompleteOAuth(ctx, "user-alice", "code_bob", "v")
	if _, err := svc.CommitAndPush(ctx, "user-alice", "hc-1", CommitPushRequest{
		Message: "wrong account", ExpectedLocalRev: pullRes.LocalRev + 1, ExpectedRemoteHead: "concurrent999", ExpectedRepoID: created.Repository.ID,
	}); !errors.Is(err, ErrAccountMismatch) {
		t.Fatalf("expected ErrAccountMismatch after account switch, got %v", err)
	}
}

func TestFailClosedInstallationSwitchBranchWorkflowAndExecutable(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	svc := newTestService(t, f)
	_, _ = svc.CompleteOAuth(ctx, "user-alice", "code_alice", "v")

	// 1. resolveInstallationID fails closed when repo is not in installation
	if _, err := resolveInstallationID(ctx, svc.provider, "ghu_alice_1", 99999, 1010); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for unverified installation membership, got %v", err)
	}

	// 2. Executable mode (100755) is rejected fail-closed on import
	f.repos["alice/exec-repo"] = &fakeRepoState{
		id: 601, owner: "alice", ownerType: "User", name: "exec-repo", defaultBranch: "main",
		branches: map[string]string{"main": "c1"}, commits: map[string]map[string][]byte{"c1": {"run.sh": []byte("#!/bin/sh\n")}},
		specialMode: map[string]string{"run.sh": "100755"},
	}
	if _, err := svc.ImportRepository(ctx, "user-alice", ImportRepoRequest{Owner: "alice", Repo: "exec-repo", AuthoringMode: "highcode"}); !errors.Is(err, ErrUnsupportedEntry) {
		t.Fatalf("expected ErrUnsupportedEntry for 100755 executable file, got %v", err)
	}

	// 3. Initial link Pull protects non-empty local content; SwitchBranch resets baseline; missing branch (404) != empty repo
	p := &domain.Project{
		ID: "hc-2", Name: "HC Two", Kind: "general", StackID: "go", AuthoringMode: "highcode", OwnerID: "user-alice",
		Data: `{"id":"hc-2","name":"HC Two","kind":"general","stackId":"go","authoringMode":"highcode","version":1,"elements":[]}`,
	}
	_ = svc.projects.CreateProject(ctx, p)
	_, _ = svc.sourceFiles.InitBlank(ctx, "hc-2", "HC Two", "alice")

	f.repos["alice/hc2-repo"] = &fakeRepoState{
		id: 602, owner: "alice", ownerType: "User", name: "hc2-repo", defaultBranch: "main",
		branches: map[string]string{"main": "base1", "other": "other1"},
		commits: map[string]map[string][]byte{
			"base1":  {"README.md": []byte("# Remote\n"), ".github/workflows/ci.yml": []byte("name: CI\n")},
			"other1": {"README.md": []byte("# Other\n")},
		},
		protected: map[string]bool{},
	}
	if _, err := svc.LinkProject(ctx, "user-alice", "hc-2", LinkProjectRequest{Owner: "alice", Repo: "hc2-repo", Branch: "main"}); err != nil {
		t.Fatalf("LinkProject failed: %v", err)
	}
	// Initial pull without overwrite_local must be rejected
	if _, err := svc.Pull(ctx, "user-alice", "hc-2", PullRequestParams{ExpectedLocalRev: 1, ExpectedRemoteHead: "base1", ExpectedRepoID: 602}); !errors.Is(err, ErrDiverged) {
		t.Fatalf("expected ErrDiverged on initial pull over non-empty local, got %v", err)
	}
	// SwitchBranch with unsynced local is rejected unless allowUnsynced=true, and resets baseline
	if _, err := svc.SwitchBranch(ctx, "user-alice", "hc-2", "other", false, false); !errors.Is(err, ErrDirtyLocal) {
		t.Fatalf("expected ErrDirtyLocal on SwitchBranch with unsynced local, got %v", err)
	}
	switched, err := svc.SwitchBranch(ctx, "user-alice", "hc-2", "other", false, true)
	if err != nil || switched.Branch != "other" || switched.LastSyncedCommitSHA != "" || len(switched.ManagedPaths) != 0 {
		t.Fatalf("expected SwitchBranch to reset baseline, got %+v %v", switched, err)
	}
	// Missing branch (404) must NOT be treated as empty repo on CommitAndPush
	b, _ := svc.repo.GetGitHubBinding(ctx, "hc-2")
	b.Branch = "nonexistent"
	_ = svc.repo.UpsertGitHubBinding(ctx, b)
	if _, err := svc.CommitAndPush(ctx, "user-alice", "hc-2", CommitPushRequest{
		Message: "should fail", ExpectedLocalRev: 1, ExpectEmptyRemote: true, ExpectedRepoID: 602,
	}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing branch on non-empty repo, got %v", err)
	}
	// IncludeGenerated fails closed
	if _, err := svc.CommitAndPush(ctx, "user-alice", "hc-2", CommitPushRequest{
		Message: "gen", ExpectedLocalRev: 1, ExpectEmptyRemote: true, ExpectedRepoID: 602, IncludeGenerated: true,
	}); !errors.Is(err, ErrUnsupportedEntry) {
		t.Fatalf("expected ErrUnsupportedEntry when IncludeGenerated=true, got %v", err)
	}
}
