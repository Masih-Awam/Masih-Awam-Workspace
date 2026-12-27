package execbroker

import (
	"errors"
	"testing"
	"time"
)

func TestGitHubGrantStoreLifecycleAndEnforcement(t *testing.T) {
	gs := NewGitHubGrantStore(t.TempDir())

	// 1. Issue valid single-use grant with strict identity + revision bindings
	g, err := gs.Issue(IssueGitHubGrantRequest{
		ActorID:            "user-1",
		CredentialID:       "mcp:tok-1",
		ProjectID:          "proj-1",
		ConnectionUserID:   "user-1",
		GitHubUserID:       101,
		InstallationID:     7,
		RepoID:             42,
		Branch:             "feat/a",
		Operation:          "commit_push",
		ExpectedLocalRev:   3,
		ExpectedRemoteHead: "abc123",
	}, "user-1")
	if err != nil || g.ID == "" {
		t.Fatalf("Issue failed: %v", err)
	}

	// 2. Negative checks: cross-project, wrong actor, wrong credential, wrong GitHubUserID, stale revision/head, wrong branch
	negatives := []struct {
		name string
		req  AuthorizeGitHubGrantRequest
	}{
		{"wrong project", AuthorizeGitHubGrantRequest{GrantID: g.ID, ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-2", ConnectionUserID: "user-1", GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "feat/a", Operation: "commit_push", ExpectedLocalRev: 3, ExpectedRemoteHead: "abc123"}},
		{"wrong actor", AuthorizeGitHubGrantRequest{GrantID: g.ID, ActorID: "user-2", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1", GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "feat/a", Operation: "commit_push", ExpectedLocalRev: 3, ExpectedRemoteHead: "abc123"}},
		{"wrong credential", AuthorizeGitHubGrantRequest{GrantID: g.ID, ActorID: "user-1", CredentialID: "mcp:tok-2", ProjectID: "proj-1", ConnectionUserID: "user-1", GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "feat/a", Operation: "commit_push", ExpectedLocalRev: 3, ExpectedRemoteHead: "abc123"}},
		{"wrong github user", AuthorizeGitHubGrantRequest{GrantID: g.ID, ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1", GitHubUserID: 999, InstallationID: 7, RepoID: 42, Branch: "feat/a", Operation: "commit_push", ExpectedLocalRev: 3, ExpectedRemoteHead: "abc123"}},
		{"wrong installation", AuthorizeGitHubGrantRequest{GrantID: g.ID, ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1", GitHubUserID: 101, InstallationID: 999, RepoID: 42, Branch: "feat/a", Operation: "commit_push", ExpectedLocalRev: 3, ExpectedRemoteHead: "abc123"}},
		{"stale local rev", AuthorizeGitHubGrantRequest{GrantID: g.ID, ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1", GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "feat/a", Operation: "commit_push", ExpectedLocalRev: 4, ExpectedRemoteHead: "abc123"}},
		{"stale remote head", AuthorizeGitHubGrantRequest{GrantID: g.ID, ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1", GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "feat/a", Operation: "commit_push", ExpectedLocalRev: 3, ExpectedRemoteHead: "def456"}},
		{"wrong branch", AuthorizeGitHubGrantRequest{GrantID: g.ID, ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1", GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "main", Operation: "commit_push", ExpectedLocalRev: 3, ExpectedRemoteHead: "abc123"}},
	}
	for _, tc := range negatives {
		if _, err := gs.AuthorizeAndConsume(tc.req); !errors.Is(err, ErrGrantDenied) {
			t.Errorf("%s: expected ErrGrantDenied, got %v", tc.name, err)
		}
	}

	// 3. Valid consume succeeds once, replay is denied
	validReq := AuthorizeGitHubGrantRequest{
		GrantID: g.ID, ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "feat/a", Operation: "commit_push", ExpectedLocalRev: 3, ExpectedRemoteHead: "abc123",
	}
	if _, err := gs.AuthorizeAndConsume(validReq); err != nil {
		t.Fatalf("expected valid grant consume, got %v", err)
	}
	if _, err := gs.AuthorizeAndConsume(validReq); !errors.Is(err, ErrGrantDenied) {
		t.Fatalf("expected replay denial, got %v", err)
	}

	// 4. RevokeByUser revokes all active grants for user-1
	g2, err := gs.Issue(IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "main", Operation: "pull", ExpectedLocalRev: 3, ExpectedRemoteHead: "abc123",
	}, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	gs.RevokeByUser("user-1", "github_auth_changed")
	if _, err := gs.AuthorizeAndConsume(AuthorizeGitHubGrantRequest{
		GrantID: g2.ID, ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "main", Operation: "pull", ExpectedLocalRev: 3, ExpectedRemoteHead: "abc123",
	}); !errors.Is(err, ErrGrantRevoked) {
		t.Fatalf("expected ErrGrantRevoked after RevokeByUser, got %v", err)
	}
}

func TestGitHubGrantIssueTargetAndDevBranchBinding(t *testing.T) {
	gs := NewGitHubGrantStore(t.TempDir())

	// Issue-targeted ops require IssueNumber > 0.
	for _, op := range []string{"issue_update", "issue_close", "issue_reopen", "issue_comment_edit"} {
		if _, err := gs.Issue(IssueGitHubGrantRequest{
			ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
			GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "dev/alice", Operation: op,
		}, "user-1"); !errors.Is(err, ErrGrantDenied) {
			t.Fatalf("expected ErrGrantDenied for %s without issueNumber, got %v", op, err)
		}
	}

	// Issue-targeted grant rejects cross-issue, cross-repo, cross-project, and replay.
	gi, err := gs.Issue(IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "dev/alice", Operation: "issue_close", IssueNumber: 64,
	}, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gs.AuthorizeAndConsume(AuthorizeGitHubGrantRequest{
		GrantID: gi.ID, ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "dev/alice", Operation: "issue_close", IssueNumber: 65,
	}); !errors.Is(err, ErrGrantDenied) {
		t.Fatalf("expected cross-issue denial, got %v", err)
	}
	if _, err := gs.AuthorizeAndConsume(AuthorizeGitHubGrantRequest{
		GrantID: gi.ID, ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 99, Branch: "dev/alice", Operation: "issue_close", IssueNumber: 64,
	}); !errors.Is(err, ErrGrantDenied) {
		t.Fatalf("expected cross-repo denial, got %v", err)
	}
	if _, err := gs.AuthorizeAndConsume(AuthorizeGitHubGrantRequest{
		GrantID: gi.ID, ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "dev/alice", Operation: "issue_close", IssueNumber: 64,
	}); err != nil {
		t.Fatalf("expected valid issue_close consume, got %v", err)
	}
	if _, err := gs.AuthorizeAndConsume(AuthorizeGitHubGrantRequest{
		GrantID: gi.ID, ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "dev/alice", Operation: "issue_close", IssueNumber: 64,
	}); !errors.Is(err, ErrGrantDenied) {
		t.Fatalf("expected replay denial, got %v", err)
	}

	// ensure_dev_branch requires BaseBranch and rejects mismatched BaseBranch.
	if _, err := gs.Issue(IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "dev/alice", Operation: "ensure_dev_branch",
	}, "user-1"); !errors.Is(err, ErrGrantDenied) {
		t.Fatal("expected ErrGrantDenied when ensure_dev_branch omits baseBranch")
	}
	gdb, err := gs.Issue(IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "dev/alice", BaseBranch: "main", Operation: "ensure_dev_branch",
	}, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gs.AuthorizeAndConsume(AuthorizeGitHubGrantRequest{
		GrantID: gdb.ID, ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "dev/alice", BaseBranch: "release", Operation: "ensure_dev_branch",
	}); !errors.Is(err, ErrGrantDenied) {
		t.Fatalf("expected baseBranch mismatch denial, got %v", err)
	}
}

func TestGitHubGrantStoreListRevokeAndReload(t *testing.T) {
	workRoot := t.TempDir()
	gs := NewGitHubGrantStore(workRoot)
	g1, err := gs.Issue(IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "dev/alice", Operation: "issue_create",
	}, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if list := gs.ListByProject("proj-1"); len(list) != 1 || list[0].ID != g1.ID {
		t.Fatalf("unexpected ListByProject: %+v", list)
	}
	if list := gs.ListByProject("proj-other"); len(list) != 0 {
		t.Fatalf("expected empty ListByProject for proj-other, got %+v", list)
	}

	// Reload from disk preserves grants.
	gsReload := NewGitHubGrantStore(workRoot)
	if list := gsReload.ListByProject("proj-1"); len(list) != 1 || list[0].ID != g1.ID {
		t.Fatalf("expected reloaded grant from disk, got %+v", list)
	}

	// Revoke prevents consumption and handles missing/wrong-project errors.
	if err := gsReload.Revoke("proj-other", g1.ID, "user-1", "cleanup"); !errors.Is(err, ErrGrantDenied) {
		t.Fatalf("expected ErrGrantDenied on wrong project revoke, got %v", err)
	}
	if err := gsReload.Revoke("proj-1", g1.ID, "user-1", "cleanup"); err != nil {
		t.Fatalf("Revoke failed: %v", err)
	}
	if _, err := gsReload.AuthorizeAndConsume(AuthorizeGitHubGrantRequest{
		GrantID: g1.ID, ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "dev/alice", Operation: "issue_create",
	}); err == nil {
		t.Fatal("expected revoked grant to fail consume")
	}

	// Expired grant cannot be consumed.
	gExp, err := gsReload.Issue(IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "dev/alice", Operation: "issue_create",
		TTLSeconds: 1,
	}, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	gsReload.mu.Lock()
	gExpMut := gsReload.grants[gExp.ID]
	gExpMut.ExpiresAt = gExpMut.IssuedAt.Add(-time.Second)
	gsReload.grants[gExp.ID] = gExpMut
	gsReload.mu.Unlock()
	if _, err := gsReload.AuthorizeAndConsume(AuthorizeGitHubGrantRequest{
		GrantID: gExp.ID, ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "dev/alice", Operation: "issue_create",
	}); err == nil {
		t.Fatal("expected expired grant to fail consume")
	}
}
