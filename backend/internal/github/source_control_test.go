package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

func TestPersistentStagingLocalCommitAndFIFOPush(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	svc := newTestService(t, f)
	_, _ = svc.CompleteOAuth(ctx, "user-alice", "code_alice", "v")

	p := &domain.Project{
		ID:            "hc-sc-1",
		OwnerID:       "user-alice",
		Name:          "HC SC",
		AuthoringMode: domain.AuthoringModeHighCode,
		Kind:          "general",
		StackID:       "go",
		Data:          `{"id":"hc-sc-1","name":"HC SC","kind":"general","stackId":"go","authoringMode":"highcode","version":1,"elements":[]}`,
		CreatedAt:     time.Now().UTC(),
		UpdatedAt:     time.Now().UTC(),
	}
	if err := svc.projects.CreateProject(ctx, p); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.sourceFiles.InitBlank(ctx, p.ID, "HC SC", "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.sourceFiles.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "init",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "main.go", Content: "package main\nfunc main() {}\n"},
			{Op: "upsert", Path: "README.md", Content: "# Initial\n"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	created, err := svc.CreateRepository(ctx, "user-alice", p.ID, CreateRepoRequest{Name: "sc-repo"})
	if err != nil || !created.Linked {
		t.Fatalf("CreateRepository failed: %+v %v", created, err)
	}

	// Stage only main.go -> exact staged bytes must survive a subsequent edit to main.go.
	st, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{Paths: []string{"main.go"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(st.StagedDiffs) != 1 || st.StagedDiffs[0].Path != "main.go" {
		t.Fatalf("expected main.go staged, got %+v", st.StagedDiffs)
	}

	// Edit main.go AFTER staging -> subsequent edit must appear in UnstagedDiffs while staged snapshot stays intact.
	if _, err := svc.sourceFiles.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 2,
		Message:          "edit after stage",
		Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n// edited later\n"}},
	}); err != nil {
		t.Fatal(err)
	}
	st2, err := svc.ProjectStatus(ctx, "user-alice", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(st2.StagedDiffs) != 1 || len(st2.UnstagedDiffs) < 2 {
		t.Fatalf("expected 1 staged + >=2 unstaged, got staged=%+v unstaged=%+v", st2.StagedDiffs, st2.UnstagedDiffs)
	}

	// Empty staging commit must fail closed.
	_ = svc.repo.ClearGitHubStagedEntries(ctx, p.ID, "user-alice", st2.Binding.RepoID, "main")
	if _, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{Message: "empty"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput on empty staging, got %v", err)
	}

	// Re-stage main.go (v2) and commit locally: must make ZERO GitHub commit calls.
	if _, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{Paths: []string{"main.go"}}); err != nil {
		t.Fatal(err)
	}
	c1, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{Message: "local commit 1"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(c1.ID, "local_") || c1.Status != "pending" {
		t.Fatalf("expected local pending commit, got %+v", c1)
	}
	f.mu.Lock()
	remoteCommitsSoFar := f.nextCommit
	f.mu.Unlock()
	if remoteCommitsSoFar != 0 {
		t.Fatalf("expected zero GitHub commits during local CommitLocal, got %d", remoteCommitsSoFar)
	}

	// Stage README.md and create a second pending local commit.
	if _, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{Paths: []string{"README.md"}}); err != nil {
		t.Fatal(err)
	}
	c2, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{Message: "local commit 2"})
	if err != nil {
		t.Fatal(err)
	}
	if c2.ParentLocalID != c1.ID {
		t.Fatalf("expected c2 parent %q, got %q", c1.ID, c2.ParentLocalID)
	}

	// Pull and SwitchBranch must fail closed while pending commits exist.
	if _, err := svc.Pull(ctx, "user-alice", p.ID, PullRequestParams{ExpectedLocalRev: 3, ExpectedRemoteHead: "head_pending", ExpectedRepoID: st2.Binding.RepoID}); !errors.Is(err, ErrDirtyLocal) {
		t.Fatalf("expected ErrDirtyLocal on Pull with pending commits, got %v", err)
	}
	if _, err := svc.SwitchBranch(ctx, "user-alice", p.ID, "main", false, true); !errors.Is(err, ErrDirtyLocal) {
		t.Fatalf("expected ErrDirtyLocal on SwitchBranch with pending commits, got %v", err)
	}

	// Push pending commits in FIFO order -> maps to real GitHub SHAs.
	pushRes, err := svc.PushPendingCommits(ctx, "user-alice", p.ID, PushPendingRequest{
		ExpectEmptyRemote: true,
		ExpectedRepoID:    st2.Binding.RepoID,
		ExpectedBranch:    "main",
	})
	if err != nil {
		t.Fatal(err)
	}
	if pushRes.PushedCount != 2 || len(pushRes.ResolvedCommits) != 2 {
		t.Fatalf("expected 2 pushed commits, got %+v", pushRes)
	}
	if pushRes.ResolvedCommits[0].RemoteCommitSHA == "" || pushRes.ResolvedCommits[1].RemoteCommitSHA == "" {
		t.Fatalf("expected resolved GitHub SHAs, got %+v", pushRes.ResolvedCommits)
	}

	// Verify History works for local/remote commits.
	hist, err := svc.GetHistory(ctx, "user-alice", p.ID, "main", 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if hist.Branch != "main" {
		t.Fatalf("expected branch main, got %+v", hist)
	}
}

func TestHistoryClientListAndDetail(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/repos/alice/demo/commits/sha2"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sha":      "sha2000000",
				"html_url": "https://github.com/alice/demo/commit/sha2000000",
				"commit":   map[string]any{"message": "feat: two", "author": map[string]any{"name": "Alice", "date": "2026-12-26T00:00:00Z"}},
				"author":   map[string]any{"login": "alice"},
				"parents":  []map[string]any{{"sha": "sha1000000"}},
				"files":    []map[string]any{{"filename": "main.go", "status": "modified", "additions": 2, "deletions": 1, "patch": "@@ -1 +1 @@\n-a\n+b"}},
			})
		case strings.HasPrefix(r.URL.Path, "/repos/alice/demo/commits"):
			w.Header().Set("Link", `<https://api.github.com/repos/alice/demo/commits?page=2>; rel="next"`)
			_ = json.NewEncoder(w).Encode([]map[string]any{{
				"sha":      "sha2000000",
				"html_url": "https://github.com/alice/demo/commit/sha2000000",
				"commit":   map[string]any{"message": "feat: two", "author": map[string]any{"name": "Alice", "date": "2026-12-26T00:00:00Z"}},
				"author":   map[string]any{"login": "alice"},
				"parents":  []map[string]any{{"sha": "sha1000000"}},
			}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfg := config.GitHubConfig{ClientID: "Iv1.test", ClientSecret: "sec", CallbackURL: srv.URL + "/cb"}
	client := NewTestClient(cfg, srv.URL, srv.URL, nil)
	commits, hasMore, err := client.ListCommits(context.Background(), "tok", "alice", "demo", "main", 1, 20)
	if err != nil || !hasMore || len(commits) != 1 || len(commits[0].Parents) != 1 {
		t.Fatalf("unexpected ListCommits result: commits=%+v hasMore=%v err=%v", commits, hasMore, err)
	}
	detail, err := client.GetCommitDetail(context.Background(), "tok", "alice", "demo", "sha2")
	if err != nil || len(detail.Files) != 1 || detail.Files[0].Patch == "" {
		t.Fatalf("unexpected GetCommitDetail result: detail=%+v err=%v", detail, err)
	}
}
