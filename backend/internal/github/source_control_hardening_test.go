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
	mu               sync.Mutex
	commitCalls      int
	failOnCommitCall int
	commitErrAfter   bool
	commitErr        error
	failBranches     map[string]error
	extraBranches    []Branch
	branchCommits    map[string][]RemoteCommitSummary
	commitDetails    map[string]RemoteCommitDetail
	treeOverride     map[string]TreeSnapshot
}

func (p *faultCommitProvider) CommitOnBranch(ctx context.Context, tok, owner, repo, branch, expectedHead, msg string, adds []CommitFileChange, dels []string) (CommitResult, error) {
	p.mu.Lock()
	p.commitCalls++
	callNum := p.commitCalls
	failOn := p.failOnCommitCall
	commitErrAfter := p.commitErrAfter
	commitErr := p.commitErr
	p.mu.Unlock()
	if failOn > 0 && callNum == failOn {
		return CommitResult{}, commitErr
	}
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
	if commitErr != nil && failOn == 0 {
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

func (p *faultCommitProvider) FetchTreeEntries(ctx context.Context, tok, owner, repo, commitSHA string) (TreeSnapshot, error) {
	p.mu.Lock()
	if ov, ok := p.treeOverride[commitSHA]; ok {
		p.mu.Unlock()
		return ov, nil
	}
	p.mu.Unlock()
	return p.Client.FetchTreeEntries(ctx, tok, owner, repo, commitSHA)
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
	initSt, err := svc.ProjectStatus(ctx, "user-alice", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	ghUID, instID := initSt.Binding.GitHubUserID, initSt.Binding.InstallationID

	// Omitted/stale guards on StagePaths must fail closed.
	if _, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{Paths: []string{"main.go"}}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput on omitted target guard, got %v", err)
	}
	// Omitted GitHubUserID guard must fail closed.
	if _, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedLocalRev: 2,
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput on omitted ExpectedGitHubUserID, got %v", err)
	}
	if _, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedLocalRev: 99,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict on stale local revision, got %v", err)
	}

	// Stage v1, then edit working tree to v2.
	st1, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedLocalRev: 2,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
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

	// Omitted/stale digest on UnstagePaths must fail closed.
	if _, err := svc.UnstagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput on omitted staged digest during UnstagePaths, got %v", err)
	}
	if _, err := svc.UnstagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
		ExpectedStagedDigest: "wrong", ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict on stale staged digest during UnstagePaths, got %v", err)
	}

	// Omitted/stale digest on CommitLocal must fail closed.
	if _, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "missing digest", ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput on omitted staged digest, got %v", err)
	}
	if _, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "stale digest", ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedDigest: "wrong",
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict on stale staged digest, got %v", err)
	}

	if _, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "commit v1", ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedDigest: st1.StagedContentDigest,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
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
	initSt, err := svc.ProjectStatus(ctx, "user-alice", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	ghUID, instID := initSt.Binding.GitHubUserID, initSt.Binding.InstallationID

	st1, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedLocalRev: 2,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if err != nil {
		t.Fatal(err)
	}
	c1, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "commit 1", ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedDigest: st1.StagedContentDigest,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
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
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if err != nil {
		t.Fatal(err)
	}
	c2, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "commit 2", ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedDigest: st2.StagedContentDigest,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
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
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	var pe *ProviderError
	if !errors.As(err, &pe) || pe.Code != "github_push_recovery_required" {
		t.Fatalf("expected github_push_recovery_required, got %v", err)
	}

	// Local commit c1 must be marked recovery_required and retained.
	storedC1, gErr := svc.repo.GetGitHubLocalCommit(ctx, p.ID, "user-alice", c1.ID)
	if gErr != nil || storedC1.Status != "recovery_required" || storedC1.PushCandidateRemoteSHA != "" {
		t.Fatalf("expected c1 recovery_required with unknown candidate SHA, got %+v err=%v", storedC1, gErr)
	}

	// Clear transport fault, refresh head, and retry PushPendingCommits:
	// when no candidate SHA was recorded (lost response), automatic recovery MUST fail closed.
	fp.mu.Lock()
	fp.commitErrAfter = false
	fp.commitErr = nil
	fp.mu.Unlock()

	stAfterFault, err := svc.ProjectStatus(ctx, "user-alice", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.PushPendingCommits(ctx, "user-alice", p.ID, PushPendingRequest{
		ExpectedRemoteHead: stAfterFault.RemoteHeadSHA, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
		ExpectedPendingCount: 2, ExpectedPendingTipID: c2.ID,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if !errors.As(err, &pe) || pe.Code != "github_push_recovery_required" {
		t.Fatalf("expected fail-closed github_push_recovery_required for unknown candidate SHA, got %v", err)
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

func TestExactRecoveryVerificationAndPostWriteDBFailure(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	dbPath := t.TempDir() + "/db-fail-rec.db"
	projectsDir := t.TempDir() + "/projects"
	cfg := config.GitHubConfig{ClientID: "Iv1.test", ClientSecret: "sec", CallbackURL: "http://localhost:8787/cb"}
	var sealKey [32]byte
	for i := range sealKey {
		sealKey[i] = byte(i + 1)
	}
	fp := &faultCommitProvider{Client: NewTestClient(cfg, f.srv.URL, f.srv.URL, nil), failBranches: make(map[string]error)}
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
		ID: "hc-dbfail-1", OwnerID: "user-alice", Name: "DBFail", Kind: "general",
		StackID: "go", AuthoringMode: domain.AuthoringModeHighCode,
		Data:      `{"id":"hc-dbfail-1","name":"DBFail","kind":"general","stackId":"go","authoringMode":"highcode","version":1,"elements":[]}`,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	_ = svc.projects.CreateProject(ctx, p)
	_, _ = svc.sourceFiles.InitBlank(ctx, p.ID, "DBFail", "alice")
	_, _ = svc.sourceFiles.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 1, Message: "v1",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n// v1\n"}},
	})
	created, err := svc.CreateRepository(ctx, "user-alice", p.ID, CreateRepoRequest{Name: "dbfail-repo"})
	if err != nil {
		t.Fatal(err)
	}
	initSt, _ := svc.ProjectStatus(ctx, "user-alice", p.ID)
	ghUID, instID := initSt.Binding.GitHubUserID, initSt.Binding.InstallationID

	st1, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedLocalRev: 2,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if err != nil {
		t.Fatal(err)
	}
	c1, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "commit v1", ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedDigest: st1.StagedContentDigest,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Inject real SQLite post-write transaction failure when marking status = 'pushed'.
	if err := db.Exec(`CREATE TRIGGER fail_pushed_tx BEFORE UPDATE ON git_hub_local_commits WHEN NEW.status = 'pushed' BEGIN SELECT RAISE(ABORT, 'injected_db_tx_failure'); END;`).Error; err != nil {
		t.Fatal(err)
	}
	_, err = svc.PushPendingCommits(ctx, "user-alice", p.ID, PushPendingRequest{
		ExpectEmptyRemote: true, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
		ExpectedPendingCount: 1, ExpectedPendingTipID: c1.ID,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	var pe *ProviderError
	if !errors.As(err, &pe) || pe.Code != "github_push_recovery_required" {
		t.Fatalf("expected github_push_recovery_required on DB tx failure, got %v", err)
	}
	stored, _ := svc.repo.GetGitHubLocalCommit(ctx, p.ID, "user-alice", c1.ID)
	if stored.Status != "recovery_required" || stored.PushCandidateRemoteSHA == "" {
		t.Fatalf("expected recovery_required with PushCandidateRemoteSHA set, got %+v", stored)
	}
	origCandidate := stored.PushCandidateRemoteSHA

	// Drop trigger, then test mode mismatch and unsupported entries BEFORE clean known-candidate recovery.
	if err := db.Exec(`DROP TRIGGER fail_pushed_tx;`).Error; err != nil {
		t.Fatal(err)
	}
	tok, _, tErr := svc.getValidToken(ctx, "user-alice")
	if tErr != nil {
		t.Fatal(tErr)
	}
	realSnap, rErr := fp.Client.FetchTreeEntries(ctx, tok, "alice", "dbfail-repo", origCandidate)
	if rErr != nil {
		t.Fatal(rErr)
	}

	// 1) Different file mode (Executable: true) must fail closed and preserve origCandidate.
	execSnap := realSnap
	execEntries := make(map[string]TreeEntryMeta, len(realSnap.Entries))
	for k, v := range realSnap.Entries {
		v.Executable = true
		execEntries[k] = v
	}
	execSnap.Entries = execEntries
	fp.mu.Lock()
	fp.treeOverride = map[string]TreeSnapshot{origCandidate: execSnap}
	fp.mu.Unlock()
	_, err = svc.PushPendingCommits(ctx, "user-alice", p.ID, PushPendingRequest{
		ExpectedRemoteHead: origCandidate, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
		ExpectedPendingCount: 1, ExpectedPendingTipID: c1.ID,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if !errors.As(err, &pe) || pe.Code != "github_push_recovery_required" {
		t.Fatalf("expected fail-closed recovery_required on mode mismatch, got %v", err)
	}

	// 2) Unsupported/omitted tree entry must fail closed and preserve origCandidate.
	unsupSnap := realSnap
	unsupSnap.Unsupported = []SnapshotWarning{{Path: "sub", Reason: "submodule"}}
	fp.mu.Lock()
	fp.treeOverride = map[string]TreeSnapshot{origCandidate: unsupSnap}
	fp.mu.Unlock()
	_, err = svc.PushPendingCommits(ctx, "user-alice", p.ID, PushPendingRequest{
		ExpectedRemoteHead: origCandidate, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
		ExpectedPendingCount: 1, ExpectedPendingTipID: c1.ID,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if !errors.As(err, &pe) || pe.Code != "github_push_recovery_required" {
		t.Fatalf("expected fail-closed recovery_required on unsupported entry, got %v", err)
	}

	// 3) Clear tree override: known-candidate recovery succeeds with ZERO duplicate CommitOnBranch calls!
	fp.mu.Lock()
	fp.treeOverride = nil
	callsBeforeRec := fp.commitCalls
	fp.mu.Unlock()
	recRes, err := svc.PushPendingCommits(ctx, "user-alice", p.ID, PushPendingRequest{
		ExpectedRemoteHead: origCandidate, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
		ExpectedPendingCount: 1, ExpectedPendingTipID: c1.ID,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if err != nil || recRes.PushedCount != 1 || fp.commitCalls != callsBeforeRec {
		t.Fatalf("expected known-candidate recovery with 0 duplicate commits, got res=%+v err=%v calls=%d/%d", recRes, err, fp.commitCalls, callsBeforeRec)
	}
}

func TestInitialNonEmptyRemoteBaselineAndScopedDiffError(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	svc := newTestService(t, f)
	_, _ = svc.CompleteOAuth(ctx, "user-alice", "code_alice", "v")

	// Seed an existing non-empty remote repo (A).
	fp := &faultCommitProvider{Client: NewTestClient(config.GitHubConfig{ClientID: "Iv1.test", ClientSecret: "sec", CallbackURL: "http://localhost:8787/cb"}, f.srv.URL, f.srv.URL, nil), failBranches: make(map[string]error)}
	svc.provider = fp

	p := &domain.Project{
		ID: "hc-nonempty-1", OwnerID: "user-alice", Name: "NonEmpty", Kind: "general",
		StackID: "go", AuthoringMode: domain.AuthoringModeHighCode,
		Data:      `{"id":"hc-nonempty-1","name":"NonEmpty","kind":"general","stackId":"go","authoringMode":"highcode","version":1,"elements":[]}`,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	_ = svc.projects.CreateProject(ctx, p)
	_, _ = svc.sourceFiles.InitBlank(ctx, p.ID, "NonEmpty", "alice")
	_, _ = svc.sourceFiles.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 1, Message: "local",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n"}},
	})
	created, err := svc.CreateRepository(ctx, "user-alice", p.ID, CreateRepoRequest{Name: "init-nonempty"})
	if err != nil {
		t.Fatal(err)
	}
	initSt, _ := svc.ProjectStatus(ctx, "user-alice", p.ID)
	ghUID, instID := initSt.Binding.GitHubUserID, initSt.Binding.InstallationID

	// Stage against proven empty remote, commit locally.
	st1, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedLocalRev: 2,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if err != nil {
		t.Fatal(err)
	}
	c1, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "commit on empty", ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedDigest: st1.StagedContentDigest,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Remote concurrently receives commit B while binding LastSyncedCommitSHA is still empty:
	// PushPendingCommits MUST fail closed even with AllowNonEmptyRemote=true!
	tok, _, tErr := svc.getValidToken(ctx, "user-alice")
	if tErr != nil {
		t.Fatal(tErr)
	}
	resB, err := fp.CommitOnBranch(ctx, tok, "alice", "init-nonempty", "main", "", "concurrent B", []CommitFileChange{{Path: "other.txt", Content: []byte("B")}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.PushPendingCommits(ctx, "user-alice", p.ID, PushPendingRequest{
		ExpectedRemoteHead: resB.CommitSHA, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
		ExpectedPendingCount: 1, ExpectedPendingTipID: c1.ID, AllowNonEmptyRemote: true,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	var pe *ProviderError
	if !errors.As(err, &pe) || pe.Code != "github_remote_not_empty" {
		t.Fatalf("expected github_remote_not_empty when proven-empty commit hits non-empty remote B, got %v", err)
	}

	// Unsynced non-empty remote link MUST fail closed on StagePaths and ProjectFileDiffScoped(staged).
	if _, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedLocalRev: 2,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	}); !errors.As(err, &pe) || pe.Code != "github_initial_sync_required" {
		t.Fatalf("expected github_initial_sync_required on unsynced non-empty StagePaths, got %v", err)
	}
	if _, err := svc.ProjectFileDiffScoped(ctx, "user-alice", p.ID, "main.go", "", 2, "staged"); !errors.As(err, &pe) || pe.Code != "github_initial_sync_required" {
		t.Fatalf("expected github_initial_sync_required on unsynced non-empty ProjectFileDiffScoped, got %v", err)
	}
}

func TestPartialFIFOPushRetryOnNonEmptySyncedBranch(t *testing.T) {
	ctx := context.Background()
	f := newFakeGitHubServer(t)
	svc := newTestService(t, f)
	cfg := config.GitHubConfig{ClientID: "Iv1.test", ClientSecret: "sec", CallbackURL: "http://localhost:8787/cb"}
	fp := &faultCommitProvider{Client: NewTestClient(cfg, f.srv.URL, f.srv.URL, nil), failBranches: make(map[string]error)}
	svc.provider = fp
	_, _ = svc.CompleteOAuth(ctx, "user-alice", "code_alice", "v")

	p := &domain.Project{
		ID: "hc-fifo-1", OwnerID: "user-alice", Name: "FIFO", Kind: "general",
		StackID: "go", AuthoringMode: domain.AuthoringModeHighCode,
		Data:      `{"id":"hc-fifo-1","name":"FIFO","kind":"general","stackId":"go","authoringMode":"highcode","version":1,"elements":[]}`,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	_ = svc.projects.CreateProject(ctx, p)
	_, _ = svc.sourceFiles.InitBlank(ctx, p.ID, "FIFO", "alice")
	_, _ = svc.sourceFiles.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 1, Message: "A",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n// A\n"}},
	})
	created, err := svc.CreateRepository(ctx, "user-alice", p.ID, CreateRepoRequest{Name: "fifo-repo"})
	if err != nil {
		t.Fatal(err)
	}
	initSt, _ := svc.ProjectStatus(ctx, "user-alice", p.ID)
	ghUID, instID := initSt.Binding.GitHubUserID, initSt.Binding.InstallationID

	// Push initial commit A so branch is non-empty and synced (LastSyncedCommitSHA == A).
	stA, err := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedLocalRev: 2,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if err != nil {
		t.Fatal(err)
	}
	cA, err := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "A", ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedDigest: stA.StagedContentDigest,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if err != nil {
		t.Fatal(err)
	}
	pushA, err := svc.PushPendingCommits(ctx, "user-alice", p.ID, PushPendingRequest{
		ExpectEmptyRemote: true, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
		ExpectedPendingCount: 1, ExpectedPendingTipID: cA.ID,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Create two local commits C1 and C2 on top of non-empty synced branch A.
	_, _ = svc.sourceFiles.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 2, Message: "C1",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n// C1\n"}},
	})
	st1, _ := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedLocalRev: 3,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	_, _ = svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "C1", ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedDigest: st1.StagedContentDigest,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	_, _ = svc.sourceFiles.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 3, Message: "C2",
		Ops: []sourcefiles.ChangeOp{{Op: "upsert", Path: "main.go", Content: "package main\n// C2\n"}},
	})
	st2, _ := svc.StagePaths(ctx, "user-alice", p.ID, StageRequest{
		Paths: []string{"main.go"}, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedLocalRev: 4,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	c2, _ := svc.CommitLocal(ctx, "user-alice", p.ID, LocalCommitRequest{
		Message: "C2", ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main", ExpectedDigest: st2.StagedContentDigest,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})

	// Fail the 2nd CommitOnBranch in this batch (C1 succeeds, C2 gets deterministic pre-write ErrForbidden).
	fp.mu.Lock()
	fp.commitCalls = 0
	fp.failOnCommitCall = 2
	fp.commitErr = &ProviderError{Sentinel: ErrForbidden, StatusCode: http.StatusForbidden, Code: "forbidden", Message: "denied"}
	fp.mu.Unlock()

	_, err = svc.PushPendingCommits(ctx, "user-alice", p.ID, PushPendingRequest{
		ExpectedRemoteHead: pushA.CommitSHA, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
		ExpectedPendingCount: 2, ExpectedPendingTipID: c2.ID,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden on 2nd commit in FIFO push, got %v", err)
	}

	// Clear fault, refresh status (head == C1), and retry PushPendingCommits for C2 -> MUST succeed!
	fp.mu.Lock()
	fp.failOnCommitCall = 0
	fp.commitErr = nil
	fp.mu.Unlock()

	stRetry, err := svc.ProjectStatus(ctx, "user-alice", p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stRetry.PendingCommits) != 1 || stRetry.PendingCommits[0].ID != c2.ID {
		t.Fatalf("expected only C2 pending after partial FIFO push, got %+v", stRetry.PendingCommits)
	}
	retryRes, err := svc.PushPendingCommits(ctx, "user-alice", p.ID, PushPendingRequest{
		ExpectedRemoteHead: stRetry.RemoteHeadSHA, ExpectedRepoID: created.Repository.ID, ExpectedBranch: "main",
		ExpectedPendingCount: 1, ExpectedPendingTipID: c2.ID,
		ExpectedGitHubUserID: ghUID, ExpectedInstallationID: instID,
	})
	if err != nil || retryRes.PushedCount != 1 {
		t.Fatalf("expected C2 retry push to succeed cleanly, got %+v err=%v", retryRes, err)
	}
}
