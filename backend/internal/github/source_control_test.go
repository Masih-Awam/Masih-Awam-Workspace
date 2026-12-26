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
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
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
	initSt, err := svc.ProjectStatus(ctx, "user-alice", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	ghUID, instID := initSt.Binding.GitHubUserID, initSt.Binding.InstallationID

	// Stage only main.go -> exact staged bytes must survive a subsequent edit to main.go.
	st, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedLocalRev: 2, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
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
	if _, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "empty", ExpectedRepoID: st2.Binding.RepoID, ExpectedBranch: "main", ExpectedDigest: "nonempty",
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput on empty staging, got %v", err)
	}

	// Re-stage main.go (v2) and commit locally: must make ZERO GitHub commit calls.
	stBeforeC1, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedLocalRev: 3, ExpectedRepoID: st2.Binding.RepoID, ExpectedBranch: "main",
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if err != nil {
		t.Fatal(err)
	}
	c1, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "local commit 1", ExpectedRepoID: st2.Binding.RepoID, ExpectedBranch: "main", ExpectedDigest: stBeforeC1.StagedContentDigest,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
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
	stBeforeC2, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"README.md"}, ExpectedLocalRev: 3, ExpectedRepoID: st2.Binding.RepoID, ExpectedBranch: "main",
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if err != nil {
		t.Fatal(err)
	}
	c2, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "local commit 2", ExpectedRepoID: st2.Binding.RepoID, ExpectedBranch: "main", ExpectedDigest: stBeforeC2.StagedContentDigest,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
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
		ExpectEmptyRemote: true, ExpectedRepoID: st2.Binding.RepoID, ExpectedBranch: "main",
		ExpectedPendingCount: 2, ExpectedPendingTipID: c2.ID,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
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

	// Verify History works for local/remote commits and file diff loads on demand.
	hist, err := svc.GetHistory(ctx, "user-alice", p.ID, "main", "all", 1, 20)
	if err != nil || hist.Scope != "all" {
		t.Fatalf("expected branch main scope all, got %+v err=%v", hist, err)
	}
	if len(hist.Commits) > 0 {
		fd, fErr := svc.GetCommitFileDiff(ctx, "user-alice", p.ID, hist.Commits[0].SHA, "main.go")
		if fErr != nil && !errors.Is(fErr, ErrNotFound) {
			t.Fatalf("unexpected GetCommitFileDiff error: %v", fErr)
		}
		_ = fd
	}
}

func TestRestartPersistencePostPushDirtyBaselineAndSecretBypassPrevention(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	dbPath := t.TempDir() + "/restart.db"
	projectsDir := t.TempDir() + "/projects"
	cfg := config.GitHubConfig{ClientID: "Iv1.test", ClientSecret: "sec", CallbackURL: "http://localhost:8787/cb"}
	var sealKey [32]byte
	for i := range sealKey {
		sealKey[i] = byte(i + 1)
	}

	openSvc := func() *Service {
		db, err := store.Open("sqlite", dbPath)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = store.Close(db) })
		if err := store.Migrate(db); err != nil {
			t.Fatal(err)
		}
		repo := store.NewRepo(db)
		src := sourcefiles.NewService(projectsDir, studio.NewEventBus())
		client := NewTestClient(cfg, f.srv.URL, f.srv.URL, nil)
		return NewService(cfg, client, repo, repo, src, projectsDir, sealKey)
	}

	svc1 := openSvc()
	_, _ = svc1.CompleteOAuth(ctx, "user-alice", "code_alice", "v")
	p := &domain.Project{
		ID:            "hc-restart-1",
		OwnerID:       "user-alice",
		Name:          "HC Restart",
		AuthoringMode: domain.AuthoringModeHighCode,
		Kind:          "general",
		StackID:       "go",
		Data:          `{"id":"hc-restart-1","name":"HC Restart","kind":"general","stackId":"go","authoringMode":"highcode","version":1,"elements":[]}`,
		CreatedAt:     time.Now().UTC(),
		UpdatedAt:     time.Now().UTC(),
	}
	if err := svc1.projects.CreateProject(ctx, p); err != nil {
		t.Fatal(err)
	}
	_, _ = svc1.sourceFiles.InitBlank(ctx, p.ID, "HC Restart", "alice")
	_, _ = svc1.sourceFiles.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "v1",
		Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n// v1\n"}},
	})
	created, err := svc1.CreateRepository(ctx, "user-alice", p.ID, CreateRepoRequest{Name: "restart-repo"})
	if err != nil {
		t.Fatal(err)
	}
	initSt, err := svc1.ProjectStatus(ctx, "user-alice", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	ghUID, instID := initSt.Binding.GitHubUserID, initSt.Binding.InstallationID

	// Stage v1, then edit working tree to v2 (with a secret in an unstaged file!).
	stV1, err := svc1.StagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedLocalRev: 2, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if err != nil {
		t.Fatal(err)
	}
	rawAWS := "AKIA" + "IOSFODNN7EXAMPLE"
	if _, err := svc1.sourceFiles.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 2,
		Message:          "v2 dirty with unstaged secret",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "main.go", Content: "package main\n// v2 dirty\n"},
			{Op: "upsert", Path: "unstaged-secret.txt", Content: "key=" + rawAWS + "\n"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Legacy CommitAndPush MUST fail closed while staged changes exist.
	if _, err := svc1.CommitAndPush(ctx, "user-alice", p.ID, CommitPushRequest{
		Message: "bypass", ExpectedLocalRev: 3, ExpectEmptyRemote: true, ExpectedRepoID: created.Repository.ID, ConfirmSensitive: true,
	}); !errors.Is(err, ErrDirtyLocal) {
		t.Fatalf("expected ErrDirtyLocal on legacy CommitAndPush with staged entries, got %v", err)
	}

	// CommitLocal of clean staged v1 MUST succeed even though unstaged working tree has rawAWS!
	c1, err := svc1.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "commit v1", ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedDigest: stV1.StagedContentDigest,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if err != nil {
		t.Fatalf("expected clean staged CommitLocal to succeed despite unstaged secret, got %v", err)
	}

	// Simulate server restart by opening a fresh Service on the same SQLite DB file.
	svc2 := openSvc()
	stRestart, err := svc2.ProjectStatus(ctx, "user-alice", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stRestart.PendingCommits) != 1 || stRestart.PendingCommits[0].ID != c1.ID {
		t.Fatalf("expected pending commit %s to survive restart, got %+v", c1.ID, stRestart.PendingCommits)
	}

	// Local file diff on pending commit works offline/on-demand.
	localDiff, err := svc2.GetCommitFileDiff(ctx, "user-alice", p.ID, c1.ID, "main.go")
	if err != nil || !strings.Contains(localDiff.Patch, "+// v1") {
		t.Fatalf("expected local pending commit patch for v1, got %+v err=%v", localDiff, err)
	}

	// Push pending v1 -> must succeed AND leave v2 working edits dirty (NOT marked in_sync!).
	if _, err := svc2.PushPendingCommits(ctx, "user-alice", p.ID, PushPendingRequest{
		ExpectEmptyRemote: true, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
		ExpectedPendingCount: 1, ExpectedPendingTipID: c1.ID,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	}); err != nil {
		t.Fatal(err)
	}
	stAfterPush, err := svc2.ProjectStatus(ctx, "user-alice", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !stAfterPush.HasLocalChanges || stAfterPush.SyncState != "outgoing" {
		t.Fatalf("expected post-push dirty v2 to remain outgoing/HasLocalChanges, got syncState=%s hasLocal=%v", stAfterPush.SyncState, stAfterPush.HasLocalChanges)
	}

	// Legacy CommitAndPush of unstaged-secret.txt MUST fail closed even if ConfirmSensitive=true.
	if _, err := svc2.CommitAndPush(ctx, "user-alice", p.ID, CommitPushRequest{
		Message: "leak", ExpectedLocalRev: 3, ExpectedRemoteHead: stAfterPush.RemoteHeadSHA, ExpectedRepoID: created.Repository.ID, ConfirmSensitive: true,
	}); !errors.Is(err, ErrPolicyBlocked) {
		t.Fatalf("expected ErrPolicyBlocked on high-confidence secret even with ConfirmSensitive=true, got %v", err)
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
