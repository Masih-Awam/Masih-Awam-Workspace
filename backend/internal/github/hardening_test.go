package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func TestSelectiveCommitPreservesUnstagedAndTracksExactRemoteBaseline(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	svc := newTestService(t, f)
	_, _ = svc.CompleteOAuth(ctx, "user-alice", "code_alice", "v")

	hcProj := &domain.Project{
		ID: "sel-1", Name: "Selective HC", Kind: "general", StackID: "go", AuthoringMode: "highcode", OwnerID: "user-alice",
		Data: `{"id":"sel-1","name":"Selective HC","kind":"general","stackId":"go","authoringMode":"highcode","version":1,"elements":[]}`,
	}
	if err := svc.projects.CreateProject(ctx, hcProj); err != nil {
		t.Fatal(err)
	}
	_, _ = svc.sourceFiles.InitBlank(ctx, "sel-1", "Selective HC", "alice")
	_, _ = svc.sourceFiles.ApplyChangeset(ctx, "sel-1", sourcefiles.ChangesetRequest{
		ExpectedRevision: 1, Message: "seed",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "a.txt", Content: "a1"},
			{Op: "upsert", Path: "b.txt", Content: "b1"},
		},
	})
	created, err := svc.CreateRepository(ctx, "user-alice", "sel-1", CreateRepoRequest{Name: "sel-repo"})
	if err != nil {
		t.Fatal(err)
	}
	initPush, err := svc.CommitAndPush(ctx, "user-alice", "sel-1", CommitPushRequest{
		Message: "init", ExpectedLocalRev: 2, ExpectEmptyRemote: true, ExpectedRepoID: created.Repository.ID,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Modify a.txt, delete b.txt, and add untracked.txt locally.
	_, _ = svc.sourceFiles.ApplyChangeset(ctx, "sel-1", sourcefiles.ChangesetRequest{
		ExpectedRevision: 2, Message: "local edits",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "a.txt", Content: "a2"},
			{Op: "delete", Path: "b.txt"},
			{Op: "upsert", Path: "untracked.txt", Content: "u1"},
		},
	})

	// Explicit empty paths [] must be rejected (not treated as commit-all).
	if _, err := svc.CommitAndPush(ctx, "user-alice", "sel-1", CommitPushRequest{
		Message: "empty sel", ExpectedLocalRev: 3, ExpectedRemoteHead: initPush.CommitSHA, ExpectedRepoID: created.Repository.ID,
		Paths: []string{},
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for explicit empty paths, got %v", err)
	}

	// Unknown or policy-blocked path must be rejected.
	if _, err := svc.CommitAndPush(ctx, "user-alice", "sel-1", CommitPushRequest{
		Message: "unknown sel", ExpectedLocalRev: 3, ExpectedRemoteHead: initPush.CommitSHA, ExpectedRepoID: created.Repository.ID,
		Paths: []string{"does-not-exist.txt"},
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for unknown path, got %v", err)
	}

	// Subset commit #1: commit only a.txt.
	p1, err := svc.CommitAndPush(ctx, "user-alice", "sel-1", CommitPushRequest{
		Message: "only a", ExpectedLocalRev: 3, ExpectedRemoteHead: initPush.CommitSHA, ExpectedRepoID: created.Repository.ID,
		Paths: []string{"a.txt"},
	})
	if err != nil {
		t.Fatalf("selective commit #1 failed: %v", err)
	}
	if p1.Binding.Status != "outgoing" {
		t.Fatalf("expected status=outgoing after partial commit, got %q", p1.Binding.Status)
	}

	// Status after partial commit must still show b.txt deleted and untracked.txt added.
	st1, err := svc.ProjectStatus(ctx, "user-alice", "sel-1")
	if err != nil || st1.SyncState != "outgoing" {
		t.Fatalf("expected outgoing after partial commit, got %+v err=%v", st1, err)
	}
	if len(st1.Diffs) != 2 {
		t.Fatalf("expected 2 remaining diffs (b.txt deleted, untracked.txt added), got %+v", st1.Diffs)
	}

	// Subset commit #2: commit untracked.txt while b.txt deletion remains unstaged.
	p2, err := svc.CommitAndPush(ctx, "user-alice", "sel-1", CommitPushRequest{
		Message: "only untracked", ExpectedLocalRev: 3, ExpectedRemoteHead: p1.CommitSHA, ExpectedRepoID: created.Repository.ID,
		Paths: []string{"untracked.txt"},
	})
	if err != nil {
		t.Fatalf("selective commit #2 failed: %v", err)
	}
	st2, err := svc.ProjectStatus(ctx, "user-alice", "sel-1")
	if err != nil || st2.SyncState != "outgoing" || len(st2.Diffs) != 1 || st2.Diffs[0].Path != "b.txt" {
		t.Fatalf("expected only b.txt deletion remaining, got %+v err=%v", st2, err)
	}

	// Remote advances concurrently -> status must be diverged and Pull without overwrite_local must fail.
	repoState := f.repos["alice/sel-repo"]
	remoteCopy := map[string][]byte{}
	for k, v := range repoState.commits[p2.CommitSHA] {
		remoteCopy[k] = v
	}
	remoteCopy["remote.txt"] = []byte("from-remote")
	repoState.commits["remote_adv"] = remoteCopy
	repoState.branches["main"] = "remote_adv"

	stDiv, err := svc.ProjectStatus(ctx, "user-alice", "sel-1")
	if err != nil || stDiv.SyncState != "diverged" {
		t.Fatalf("expected diverged when remote advances with unstaged local deletion, got %+v err=%v", stDiv, err)
	}
	if _, err := svc.Pull(ctx, "user-alice", "sel-1", PullRequestParams{
		ExpectedLocalRev: 3, ExpectedRemoteHead: "remote_adv", ExpectedRepoID: created.Repository.ID,
	}); !errors.Is(err, ErrDiverged) {
		t.Fatalf("expected ErrDiverged on Pull with unstaged local changes, got %v", err)
	}

	// Low-Code partial bundle commit must be denied.
	lcProj := &domain.Project{
		ID: "sel-lc", Name: "Selective LC", Kind: "frontend", StackID: "react", AuthoringMode: "lowcode", OwnerID: "user-alice",
		Data: `{"id":"sel-lc","name":"Selective LC","kind":"frontend","stackId":"react","authoringMode":"lowcode","version":1,"elements":[]}`,
	}
	_ = svc.projects.CreateProject(ctx, lcProj)
	lcRepo, err := svc.CreateRepository(ctx, "user-alice", "sel-lc", CreateRepoRequest{Name: "sel-lc-repo"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CommitAndPush(ctx, "user-alice", "sel-lc", CommitPushRequest{
		Message: "partial lc", ExpectedLocalRev: 1, ExpectEmptyRemote: true, ExpectedRepoID: lcRepo.Repository.ID,
		Paths: []string{BundleModelFile},
	}); !errors.Is(err, ErrPolicyBlocked) {
		t.Fatalf("expected ErrPolicyBlocked for partial Low-Code bundle commit, got %v", err)
	}
}

func TestPinnedFileDiffAndImmutableTargetGuards(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	svc := newTestService(t, f)
	_, _ = svc.CompleteOAuth(ctx, "user-alice", "code_alice", "v")

	hcProj := &domain.Project{
		ID: "pin-1", Name: "Pin HC", Kind: "general", StackID: "go", AuthoringMode: "highcode", OwnerID: "user-alice",
		Data: `{"id":"pin-1","name":"Pin HC","kind":"general","stackId":"go","authoringMode":"highcode","version":1,"elements":[]}`,
	}
	_ = svc.projects.CreateProject(ctx, hcProj)
	_, _ = svc.sourceFiles.InitBlank(ctx, "pin-1", "Pin HC", "alice")
	created, err := svc.CreateRepository(ctx, "user-alice", "pin-1", CreateRepoRequest{Name: "pin-repo"})
	if err != nil {
		t.Fatal(err)
	}
	pushRes, err := svc.CommitAndPush(ctx, "user-alice", "pin-1", CommitPushRequest{
		Message: "init", ExpectedLocalRev: 1, ExpectEmptyRemote: true, ExpectedRepoID: created.Repository.ID,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Concurrent CreateRepository on already-linked project must fail closed (ErrConflict).
	if _, err := svc.CreateRepository(ctx, "user-alice", "pin-1", CreateRepoRequest{Name: "pin-repo-2"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict when creating repo for already-linked project, got %v", err)
	}

	// Stale expectedRepoId / expectedBranch rejected on CommitAndPush.
	if _, err := svc.CommitAndPush(ctx, "user-alice", "pin-1", CommitPushRequest{
		Message: "wrong repo", ExpectedLocalRev: 1, ExpectedRemoteHead: pushRes.CommitSHA, ExpectedRepoID: 999999,
	}); !errors.Is(err, ErrRepoIdentityChanged) {
		t.Fatalf("expected ErrRepoIdentityChanged, got %v", err)
	}
	if _, err := svc.CommitAndPush(ctx, "user-alice", "pin-1", CommitPushRequest{
		Message: "wrong branch", ExpectedLocalRev: 1, ExpectedRemoteHead: pushRes.CommitSHA, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "other",
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for mismatched expectedBranch, got %v", err)
	}

	// ProjectFileDiffPinned rejects stale remoteHead and stale localRev.
	if _, err := svc.ProjectFileDiffPinned(ctx, "user-alice", "pin-1", "README.md", "stale_sha", 1); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for stale remoteHead in ProjectFileDiffPinned, got %v", err)
	}
	if _, err := svc.ProjectFileDiffPinned(ctx, "user-alice", "pin-1", "README.md", pushRes.CommitSHA, 99); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for stale localRev in ProjectFileDiffPinned, got %v", err)
	}
	diff, err := svc.ProjectFileDiffPinned(ctx, "user-alice", "pin-1", "README.md", pushRes.CommitSHA, 1)
	if err != nil || diff.RepoID != created.Repository.ID || diff.Branch != "main" {
		t.Fatalf("unexpected pinned diff: %+v err=%v", diff, err)
	}
}

func TestDeviceFlowHardeningPacingConcurrencySessionAndURI(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "dev-hard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(db) })
	_ = store.Migrate(db)
	repo := store.NewRepo(db)
	projStore, _ := store.NewFileProjectStore(dir)
	bus := studio.NewEventBus()
	defer bus.Close()
	srcSvc := sourcefiles.NewService(dir, bus)

	var upstreamPolls atomic.Int32
	var badURI atomic.Bool
	pollGate := make(chan struct{})
	var gateOnce sync.Once

	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/login/device/code":
			uri := "https://github.com/login/device"
			if badURI.Load() {
				uri = "https://evil.example/login/device"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code":      "dc_hard",
				"user_code":        "HARD-1234",
				"verification_uri": uri,
				"expires_in":       900,
				"interval":         5,
			})
		case "/login/oauth/access_token":
			n := upstreamPolls.Add(1)
			if n == 1 {
				<-pollGate
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "authorization_pending"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()

	cfg := config.GitHubConfig{ClientID: config.DefaultGitHubAppClientID, AppSlug: config.DefaultGitHubAppSlug}
	provider := NewTestClient(cfg, ghSrv.URL, ghSrv.URL, nil)
	var key [32]byte
	svc := NewService(cfg, provider, repo, projStore, srcSvc, dir, key)
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	svc.SetDeviceFlowClockForTest(func() time.Time { return now })

	// 1. Malicious verification_uri must be rejected.
	badURI.Store(true)
	if _, err := svc.StartDeviceFlowForSession(ctx, "u1", "sess-1"); err == nil {
		t.Fatal("expected malicious verification_uri to be rejected")
	}
	badURI.Store(false)

	// 2. Server-enforced poll interval: immediate poll does NOT hit GitHub upstream.
	start, err := svc.StartDeviceFlowForSession(ctx, "u1", "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	early, err := svc.PollDeviceFlowForSession(ctx, "u1", "sess-1", start.FlowID)
	if err != nil || early.Status != "pending" || upstreamPolls.Load() != 0 {
		t.Fatalf("expected early poll to be server-paced without upstream call, got %+v polls=%d err=%v", early, upstreamPolls.Load(), err)
	}

	// 3. Cross-session poll is rejected.
	now = now.Add(6 * time.Second)
	wrongSess, err := svc.PollDeviceFlowForSession(ctx, "u1", "sess-other", start.FlowID)
	if err != nil || wrongSess.Status != "expired" {
		t.Fatalf("expected cross-session poll to fail closed, got %+v err=%v", wrongSess, err)
	}

	// 4. Concurrent in-flight poll protection: second poll while first is in-flight does not call upstream.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = svc.PollDeviceFlowForSession(ctx, "u1", "sess-1", start.FlowID)
	}()
	for upstreamPolls.Load() == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	concurrentRes, err := svc.PollDeviceFlowForSession(ctx, "u1", "sess-1", start.FlowID)
	if err != nil || concurrentRes.Status != "pending" || upstreamPolls.Load() != 1 {
		t.Fatalf("expected concurrent poll to be suppressed while in-flight, got %+v polls=%d err=%v", concurrentRes, upstreamPolls.Load(), err)
	}
	gateOnce.Do(func() { close(pollGate) })
	wg.Wait()

	// 5. Session cancellation (logout) revokes flow.
	svc.CancelDeviceFlowsForSession("sess-1")
	now = now.Add(10 * time.Second)
	afterCancel, err := svc.PollDeviceFlowForSession(ctx, "u1", "sess-1", start.FlowID)
	if err != nil || afterCancel.Status != "expired" {
		t.Fatalf("expected expired after session cancel, got %+v err=%v", afterCancel, err)
	}
}

func TestDeviceFlowCancellationDuringUpstreamPollPreventsReconnect(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := store.Open("sqlite", filepath.Join(dir, "dev-race.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(db) })
	_ = store.Migrate(db)
	repo := store.NewRepo(db)
	projStore, _ := store.NewFileProjectStore(dir)
	bus := studio.NewEventBus()
	defer bus.Close()
	srcSvc := sourcefiles.NewService(dir, bus)

	inUserFetch := make(chan struct{})
	releaseUserFetch := make(chan struct{})
	var userOnce sync.Once
	var releaseOnce sync.Once
	var codeSeq atomic.Int32

	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/login/device/code":
			n := codeSeq.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"device_code":      "dc_" + string(rune('0'+n)),
				"user_code":        "RACE-1234",
				"verification_uri": "https://github.com/login/device",
				"expires_in":       900,
				"interval":         5,
			})
		case "/login/oauth/access_token":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  "ghu_stale_token",
				"refresh_token": "ghr_stale_token",
				"expires_in":    28800,
			})
		case "/user":
			userOnce.Do(func() { close(inUserFetch) })
			<-releaseUserFetch
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 808, "login": "alice", "name": "Alice"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()

	cfg := config.GitHubConfig{ClientID: config.DefaultGitHubAppClientID, AppSlug: config.DefaultGitHubAppSlug}
	provider := NewTestClient(cfg, ghSrv.URL, ghSrv.URL, nil)
	var key [32]byte
	svc := NewService(cfg, provider, repo, projStore, srcSvc, dir, key)
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	svc.SetDeviceFlowClockForTest(func() time.Time { return now })

	// 1. Logout/CancelDeviceFlowsForSession during GetAuthenticatedUser must NOT persist tokens.
	start1, err := svc.StartDeviceFlowForSession(ctx, "u-race", "sess-a")
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(6 * time.Second)
	var wg sync.WaitGroup
	var pollRes DeviceFlowPollDTO
	var pollErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		pollRes, pollErr = svc.PollDeviceFlowForSession(ctx, "u-race", "sess-a", start1.FlowID)
	}()
	<-inUserFetch
	svc.CancelDeviceFlowsForSession("sess-a")
	releaseOnce.Do(func() { close(releaseUserFetch) })
	wg.Wait()
	if pollErr != nil || pollRes.Status != "expired" {
		t.Fatalf("expected expired when session cancelled mid-poll, got %+v err=%v", pollRes, pollErr)
	}
	st, err := svc.ConnectionStatus(ctx, "u-race")
	if err != nil || st.Connected {
		t.Fatalf("expected account to remain disconnected after cancelled poll, got %+v err=%v", st, err)
	}

	// 2. Starting a second simultaneous flow on the same session supersedes the first flow.
	f1, err := svc.StartDeviceFlowForSession(ctx, "u-race", "sess-b")
	if err != nil {
		t.Fatal(err)
	}
	f2, err := svc.StartDeviceFlowForSession(ctx, "u-race", "sess-b")
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(6 * time.Second)
	res1, err := svc.PollDeviceFlowForSession(ctx, "u-race", "sess-b", f1.FlowID)
	if err != nil || res1.Status != "expired" {
		t.Fatalf("expected superseded flow f1 to be expired, got %+v err=%v", res1, err)
	}
	res2, err := svc.PollDeviceFlowForSession(ctx, "u-race", "sess-b", f2.FlowID)
	if err != nil || res2.Status != "connected" {
		t.Fatalf("expected active flow f2 to succeed, got %+v err=%v", res2, err)
	}
}

func TestProjectStatusDefersLocalTreeWhenUnlinked(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	svc := newTestService(t, f)

	// Unlinked project should return unlinked cleanly without calling loadLocalPortableTree (LocalRevision & LocalDigest stay zero).
	if err := svc.projects.CreateProject(ctx, &domain.Project{
		ID: "unlinked-1", Name: "Unlinked", Kind: "frontend", StackID: "react", AuthoringMode: "lowcode", OwnerID: "user-alice",
		Data: `{"id":"unlinked-1","name":"Unlinked","kind":"frontend","stackId":"react","authoringMode":"lowcode","version":3,"elements":[]}`,
	}); err != nil {
		t.Fatal(err)
	}
	st, err := svc.ProjectStatus(ctx, "user-alice", "unlinked-1")
	if err != nil || st.SyncState != "unlinked" || st.Linked || st.LocalRevision != 0 || st.LocalDigest != "" {
		t.Fatalf("expected unlinked status without local tree loading, got %+v err=%v", st, err)
	}
}
