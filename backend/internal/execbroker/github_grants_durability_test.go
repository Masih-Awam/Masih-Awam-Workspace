package execbroker

import (
	"errors"
	"os"
	"testing"
)

func TestGitHubGrantConsumePersistFailureFailsClosedAcrossRestart(t *testing.T) {
	root := t.TempDir()
	gs := NewGitHubGrantStore(root)
	req := IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "main", Operation: "issue_create",
	}
	g, err := gs.Issue(req, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	consume := AuthorizeGitHubGrantRequest{
		GrantID: g.ID, ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "main", Operation: "issue_create",
	}
	// Replace the tombstone path with a directory so the durable tombstone write fails.
	tbPath := gs.tombstoneFile()
	if err := os.Remove(tbPath); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.Mkdir(tbPath, 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := gs.AuthorizeAndConsume(consume); err == nil {
		t.Fatal("expected consume persistence failure")
	}
	if _, err := gs.Issue(req, "user-1"); !errors.Is(err, ErrCorruptGrantStore) {
		t.Fatalf("expected ErrCorruptGrantStore after persistence failure, got %v", err)
	}
	gsRestart := NewGitHubGrantStore(root)
	if _, err := gsRestart.AuthorizeAndConsume(consume); !errors.Is(err, ErrCorruptGrantStore) {
		t.Fatalf("expected ErrCorruptGrantStore after restart, got %v", err)
	}
	if list := gsRestart.ListByProject("proj-1"); len(list) != 0 {
		t.Fatalf("expected no grants listed when store failed closed, got %+v", list)
	}
}

func TestGitHubGrantCorruptStoreLoadsFailClosed(t *testing.T) {
	root := t.TempDir()
	gs := NewGitHubGrantStore(root)
	req := IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "main", Operation: "issue_create",
	}
	g, err := gs.Issue(req, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(gs.grantsFile(), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	reloaded := NewGitHubGrantStore(root)
	if _, err := reloaded.AuthorizeAndConsume(AuthorizeGitHubGrantRequest{
		GrantID: g.ID, ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "main", Operation: "issue_create",
	}); !errors.Is(err, ErrCorruptGrantStore) {
		t.Fatalf("expected corrupt store to deny with ErrCorruptGrantStore, got %v", err)
	}
	if err := reloaded.Revoke("proj-1", g.ID, "user-1", "cleanup"); !errors.Is(err, ErrCorruptGrantStore) {
		t.Fatalf("expected corrupt store revoke to fail closed, got %v", err)
	}
}

func TestGitHubGrantRevokePersistFailureFailsClosedAcrossRestart(t *testing.T) {
	root := t.TempDir()
	gs := NewGitHubGrantStore(root)
	g, err := gs.Issue(IssueGitHubGrantRequest{
		ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "main", Operation: "issue_create",
	}, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(gs.tombstoneFile()); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.Mkdir(gs.tombstoneFile(), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := gs.Revoke("proj-1", g.ID, "user-1", "forced"); err == nil {
		t.Fatal("expected revoke persistence failure")
	}
	restarted := NewGitHubGrantStore(root)
	if _, err := restarted.AuthorizeAndConsume(AuthorizeGitHubGrantRequest{
		GrantID: g.ID, ActorID: "user-1", CredentialID: "mcp:tok-1", ProjectID: "proj-1", ConnectionUserID: "user-1",
		GitHubUserID: 101, InstallationID: 7, RepoID: 42, Branch: "main", Operation: "issue_create",
	}); !errors.Is(err, ErrCorruptGrantStore) {
		t.Fatalf("expected ErrCorruptGrantStore after failed revoke restart, got %v", err)
	}
}
