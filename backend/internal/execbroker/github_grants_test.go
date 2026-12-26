package execbroker

import (
	"errors"
	"testing"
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
