package github

import (
	"context"
	"errors"
	"net/http"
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

type faultCommitProvider struct {
	*Client
	mu             sync.Mutex
	commitErrAfter bool
	commitErr      error
	failBranches   map[string]error
	extraBranches  []Branch
	branchCommits  map[string][]RemoteCommitSummary
	commitDetails  map[string]RemoteCommitDetail
}

func (p *faultCommitProvider) CommitOnBranch(ctx context.Context, tok, owner, repo, branch, expectedHead, msg string, adds []CommitFileChange, dels []string) (CommitResult, error) {
	p.mu.Lock()
	commitErrAfter := p.commitErrAfter
	commitErr := p.commitErr
	p.mu.Unlock()
	if commitErrAfter {
		res, err := p.Client.CommitOnBranch(ctx, tok, owner, repo, branch, expectedHead, msg, adds, dels)
		if err != nil {
			return res, err
		}
		p.mu.Lock()
		if p.commitDetails == nil {
			p.commitDetails = make(map[string]RemoteCommitDetail)
		}
		var parents []string
		if expectedHead != "" {
			parents = []string{expectedHead}
		}
		p.commitDetails[res.CommitSHA] = RemoteCommitDetail{
			SHA: res.CommitSHA, ShortSHA: res.CommitSHA, Message: msg, Parents: parents, HTMLURL: res.HTMLURL,
		}
		p.mu.Unlock()
		return CommitResult{}, commitErr
	}
	if commitErr != nil {
		return CommitResult{}, commitErr
	}
	res, err := p.Client.CommitOnBranch(ctx, tok, owner, repo, branch, expectedHead, msg, adds, dels)
	if err == nil {
		p.mu.Lock()
		if p.commitDetails == nil {
			p.commitDetails = make(map[string]RemoteCommitDetail)
		}
		var parents []string
		if expectedHead != "" {
			parents = []string{expectedHead}
		}
		p.commitDetails[res.CommitSHA] = RemoteCommitDetail{
			SHA: res.CommitSHA, ShortSHA: res.CommitSHA, Message: msg, Parents: parents, HTMLURL: res.HTMLURL,
		}
		p.mu.Unlock()
	}
	return res, err
}

func (p *faultCommitProvider) GetCommitDetail(ctx context.Context, tok, owner, repo, sha string) (RemoteCommitDetail, error) {
	p.mu.Lock()
	if d, ok := p.commitDetails[sha]; ok {
		p.mu.Unlock()
		return d, nil
	}
	p.mu.Unlock()
	return p.Client.GetCommitDetail(ctx, tok, owner, repo, sha)
}

func (p *faultCommitProvider) ListBranches(ctx context.Context, tok, owner, repo string, page, perPage int) ([]Branch, error) {
	p.mu.Lock()
	extra := append([]Branch(nil), p.extraBranches...)
	p.mu.Unlock()
	if len(extra) > 0 {
		return extra, nil
	}
	return p.Client.ListBranches(ctx, tok, owner, repo, page, perPage)
}

func (p *faultCommitProvider) ListCommits(ctx context.Context, tok, owner, repo, shaOrBranch string, page, perPage int) ([]RemoteCommitSummary, bool, error) {
	p.mu.Lock()
	if fErr := p.failBranches[shaOrBranch]; fErr != nil {
		p.mu.Unlock()
		return nil, false, fErr
	}
	if custom, ok := p.branchCommits[shaOrBranch]; ok {
		p.mu.Unlock()
		return custom, false, nil
	}
	p.mu.Unlock()
	return p.Client.ListCommits(ctx, tok, owner, repo, shaOrBranch, page, perPage)
}

func TestUnlinkRebindBlockedAndMandatoryGuardsEnforced(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	svc := newTestService(t, f)
	_, _ = svc.CompleteOAuth(ctx, "user-alice", "code_alice", "v")

	p := &domain.Project{
		ID: "hc-guard-1", OwnerID: "user-alice", Name: "Guard", Kind: "general",
		StackID: "go", AuthoringMode: domain.AuthoringModeHighCode,
		Data:      `{"id":"hc-guard-1","name":"Guard","kind":"general","stackId":"go","authoringMode":"highcode","version":1,"elements":[]}`,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := svc.projects.CreateProject(ctx, p); err != nil {
		t.Fatal(err)
	}
	_, _ = svc.sourceFiles.InitBlank(ctx, p.ID, "Guard", "alice")
	_, _ = svc.sourceFiles.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 1, Message: "v1",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n// v1\n"}},
	})
	created, err := svc.CreateRepository(ctx, "user-alice", p.ID, CreateRepoRequest{Name: "guard-repo"})
	if err != nil {
		t.Fatal(err)
	}

	// Omitted/stale guards on StagePaths must fail closed.
	if _, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{Paths: []string{"main.go"}}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput on omitted target guard, got %v", err)
	}
	if _, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedLocalRev: 99,
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict on stale local revision, got %v", err)
	}

	// Stage v1, then edit working tree to v2.
	st1, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedLocalRev: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = svc.sourceFiles.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 2, Message: "v2",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n// v2\n"}},
	})

	// Scoped file diffs must distinguish staged (HEAD vs v1) and working (v1 vs v2).
	stagedDiff, err := svc.ProjectFileDiffScoped(ctx, "user-alice", p.ID, "main.go", "", 3, "staged")
	if err != nil || stagedDiff.OriginalLabel != "HEAD (Committed)" || !strings.Contains(stagedDiff.LocalContent, "// v1") {
		t.Fatalf("unexpected staged scoped diff: %+v err=%v", stagedDiff, err)
	}
	workingDiff, err := svc.ProjectFileDiffScoped(ctx, "user-alice", p.ID, "main.go", "", 3, "working")
	if err != nil || workingDiff.OriginalLabel != "Staged Snapshot" || !strings.Contains(workingDiff.RemoteContent, "// v1") || !strings.Contains(workingDiff.LocalContent, "// v2") {
		t.Fatalf("unexpected working scoped diff: %+v err=%v", workingDiff, err)
	}

	// Unlink must fail closed while staged v1 exists (no silent discard).
	if err := svc.UnlinkProject(ctx, "user-alice", p.ID); !errors.Is(err, ErrDirtyLocal) {
		t.Fatalf("expected ErrDirtyLocal on UnlinkProject with staged v1, got %v", err)
	}

	// Omitted/stale digest on CommitLocal must fail closed.
	if _, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "missing digest", ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput on omitted staged digest, got %v", err)
	}
	if _, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "stale digest", ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedDigest: "wrong",
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict on stale staged digest, got %v", err)
	}

	if _, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "commit v1", ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedDigest: st1.StagedContentDigest,
	}); err != nil {
		t.Fatal(err)
	}

	// Unlink and LinkProject must both fail closed while pending commit exists.
	if err := svc.UnlinkProject(ctx, "user-alice", p.ID); !errors.Is(err, ErrDirtyLocal) {
		t.Fatalf("expected ErrDirtyLocal on UnlinkProject with pending commit, got %v", err)
	}
	if _, err := svc.LinkProject(ctx, "user-alice", p.ID, LinkProjectRequest{Owner: "alice", Repo: "guard-repo", Branch: "main"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict on LinkProject while pending work exists, got %v", err)
	}

	// Omitted pending tip/count guard on PushPendingCommits must fail closed.
	if _, err := svc.PushPendingCommits(ctx, "user-alice", p.ID, PushPendingRequest{
		ExpectEmptyRemote: true, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput on omitted pending guards, got %v", err)
	}
}

func TestInterruptedPushRecoveryAndLedgerValidation(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	dbPath := t.TempDir() + "/recovery.db"
	projectsDir := t.TempDir() + "/projects"
	cfg := config.GitHubConfig{ClientID: "Iv1.test", ClientSecret: "sec", CallbackURL: "http://localhost:8787/cb"}
	var sealKey [32]byte
	for i := range sealKey {
		sealKey[i] = byte(i + 1)
	}
	fp := &faultCommitProvider{
		Client:       NewTestClient(cfg, f.srv.URL, f.srv.URL, nil),
		failBranches: make(map[string]error),
	}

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
	svc := NewService(cfg, fp, repo, repo, src, projectsDir, sealKey)
	_, _ = svc.CompleteOAuth(ctx, "user-alice", "code_alice", "v")

	p := &domain.Project{
		ID: "hc-rec-1", OwnerID: "user-alice", Name: "Recovery", Kind: "general",
		StackID: "go", AuthoringMode: domain.AuthoringModeHighCode,
		Data:      `{"id":"hc-rec-1","name":"Recovery","kind":"general","stackId":"go","authoringMode":"highcode","version":1,"elements":[]}`,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	_ = svc.projects.CreateProject(ctx, p)
	_, _ = svc.sourceFiles.InitBlank(ctx, p.ID, "Recovery", "alice")
	_, _ = svc.sourceFiles.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 1, Message: "v1",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n// v1\n"}},
	})
	created, err := svc.CreateRepository(ctx, "user-alice", p.ID, CreateRepoRequest{Name: "rec-repo"})
	if err != nil {
		t.Fatal(err)
	}

	st1, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedLocalRev: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	c1, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "commit 1", ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedDigest: st1.StagedContentDigest,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = svc.sourceFiles.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 2, Message: "v2",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n// v1\n// v2\n"}},
	})
	st2, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedLocalRev: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	c2, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "commit 2", ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedDigest: st2.StagedContentDigest,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Simulate ambiguous remote write: remote commit succeeds, HTTP response fails.
	fp.mu.Lock()
	fp.commitErrAfter = true
	fp.commitErr = errors.New("502 bad gateway: response lost")
	fp.mu.Unlock()

	_, err = svc.PushPendingCommits(ctx, "user-alice", p.ID, PushPendingRequest{
		ExpectEmptyRemote: true, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
		ExpectedPendingCount: 2, ExpectedPendingTipID: c2.ID,
	})
	var pe *ProviderError
	if !errors.As(err, &pe) || pe.Code != "github_push_recovery_required" {
		t.Fatalf("expected github_push_recovery_required, got %v", err)
	}

	// Local commit c1 must be marked recovery_required and retained.
	storedC1, gErr := svc.repo.GetGitHubLocalCommit(ctx, p.ID, "user-alice", c1.ID)
	if gErr != nil || storedC1.Status != "recovery_required" {
		t.Fatalf("expected c1 recovery_required, got %+v err=%v", storedC1, gErr)
	}

	// Clear transport fault, refresh head, and retry PushPendingCommits:
	// c1 must reconcile against remote head and c2 must push cleanly!
	fp.mu.Lock()
	fp.commitErrAfter = false
	fp.commitErr = nil
	fp.mu.Unlock()

	stAfterFault, err := svc.ProjectStatus(ctx, "user-alice", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	pushRes, err := svc.PushPendingCommits(ctx, "user-alice", p.ID, PushPendingRequest{
		ExpectedRemoteHead: stAfterFault.RemoteHeadSHA, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
		ExpectedPendingCount: 2, ExpectedPendingTipID: c2.ID,
	})
	if err != nil || pushRes.PushedCount != 2 {
		t.Fatalf("expected recovery + remaining push to resolve 2 commits, got %+v err=%v", pushRes, err)
	}

	// Unified diff on c2 must compare v1 -> v2 (1 addition, not all lines as additions!).
	c2Diff, err := svc.GetCommitFileDiff(ctx, "user-alice", p.ID, c2.ID, "main.go")
	if err != nil || c2Diff.Additions != 1 || c2Diff.Deletions != 0 || !strings.Contains(c2Diff.Patch, "+// v2") {
		t.Fatalf("expected unified parent diff (+// v2, 1 addition), got %+v err=%v", c2Diff, err)
	}
}

func TestHistoryTopologicalSortPartialCoverageAndPinnedRefs(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	svc := newTestService(t, f)
	cfg := config.GitHubConfig{ClientID: "Iv1.test", ClientSecret: "sec", CallbackURL: "http://localhost:8787/cb"}
	fp := &faultCommitProvider{
		Client:       NewTestClient(cfg, f.srv.URL, f.srv.URL, nil),
		failBranches: map[string]error{"c_broken": &ProviderError{Sentinel: ErrForbidden, StatusCode: http.StatusForbidden, Code: "forbidden", Message: "denied"}},
		extraBranches: []Branch{
			{Name: "main", CommitSHA: "c_merge"},
			{Name: "feat/a", CommitSHA: "c_feat"},
			{Name: "broken-branch", CommitSHA: "c_broken"},
		},
		branchCommits: map[string][]RemoteCommitSummary{
			"c_merge": {
				// Intentionally give parent a newer timestamp to prove topological order wins over timestamp!
				{SHA: "c_merge", ShortSHA: "c_merge", Message: "merge", Timestamp: "2026-12-26T10:00:00Z", Parents: []string{"c_base"}},
				{SHA: "c_base", ShortSHA: "c_base", Message: "base", Timestamp: "2026-12-26T12:00:00Z", Parents: nil},
			},
			"c_feat": {
				{SHA: "c_feat", ShortSHA: "c_feat", Message: "feat", Timestamp: "2026-12-26T11:00:00Z", Parents: []string{"c_base"}},
				{SHA: "c_base", ShortSHA: "c_base", Message: "base", Timestamp: "2026-12-26T12:00:00Z", Parents: nil},
			},
		},
	}
	svc.provider = fp

	_, _ = svc.CompleteOAuth(ctx, "user-alice", "code_alice", "v")
	p := &domain.Project{
		ID: "hc-hist-1", OwnerID: "user-alice", Name: "Hist", Kind: "general",
		StackID: "go", AuthoringMode: domain.AuthoringModeHighCode,
		Data:      `{"id":"hc-hist-1","name":"Hist","kind":"general","stackId":"go","authoringMode":"highcode","version":1,"elements":[]}`,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	_ = svc.projects.CreateProject(ctx, p)
	_, _ = svc.sourceFiles.InitBlank(ctx, p.ID, "Hist", "alice")
	if _, err := svc.CreateRepository(ctx, "user-alice", p.ID, CreateRepoRequest{Name: "hist-repo"}); err != nil {
		t.Fatal(err)
	}

	hist, err := svc.GetHistory(ctx, "user-alice", p.ID, "main", "all", 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if hist.TotalBranches != 3 || len(hist.IncludedBranches) != 2 || len(hist.FailedBranches) != 1 {
		t.Fatalf("expected branch coverage metadata (3 total, 2 included, 1 failed), got %+v", hist)
	}
	// Topological invariant: c_merge and c_feat must both appear before c_base despite c_base having newer timestamp.
	idxOf := map[string]int{}
	for i, c := range hist.Commits {
		idxOf[c.SHA] = i
	}
	if !(idxOf["c_merge"] < idxOf["c_base"] && idxOf["c_feat"] < idxOf["c_base"]) {
		t.Fatalf("expected topological order (children before c_base), got %+v", hist.Commits)
	}
	if hist.PinnedRefs["main"] != "c_merge" {
		t.Fatalf("expected pinned ref main=c_merge, got %+v", hist.PinnedRefs)
	}

	// 404 on single branch must report unavailable (NOT empty).
	fp.mu.Lock()
	fp.failBranches["missing-branch"] = ErrNotFound
	fp.mu.Unlock()
	missHist, err := svc.GetHistory(ctx, "user-alice", p.ID, "missing-branch", "branch", 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if missHist.RemoteStatus != "unavailable" || !missHist.RemoteUnavailable {
		t.Fatalf("expected 404 branch to be unavailable (not empty), got %+v", missHist)
	}
}
