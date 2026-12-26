package execbroker

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestGrantStoreLifecycleSessionsRevocationAndAudit(t *testing.T) {
	ctx := context.Background()
	workRoot := t.TempDir()

	var revokedIDs []string
	gs := NewGrantStore(workRoot, func(grantID string) {
		revokedIDs = append(revokedIDs, grantID)
	})

	// 1. Default-deny & mandatory credentialId
	if _, err := gs.Authorize(ctx, AuthorizeGrantRequest{
		ActorID:           "agent-1",
		CredentialID:      "cred-1",
		ProjectID:         "p1",
		Capability:        CapabilitySandboxDev,
		TaskID:            "go_test",
		ExecutionLocation: ExecutionModeWorkspaceSandbox,
		Revision:          2,
		TreeDigest:        "digest-r2",
	}); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected default-deny ErrPolicyDenied, got %v", err)
	}
	if _, err := gs.Issue(ctx, "owner", IssueGrantRequest{
		Kind:       GrantKindDevSession,
		ActorID:    "agent-1",
		ProjectID:  "p1",
		Capability: CapabilitySandboxDev,
		Tasks:      []string{"go_test"},
	}); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied when credentialId is empty, got %v", err)
	}

	// 2. Reserved/unapproved operations denied at issuance
	if _, err := gs.Issue(ctx, "owner", IssueGrantRequest{
		Kind:         GrantKindSingleShot,
		ActorID:      "agent-1",
		CredentialID: "cred-1",
		ProjectID:    "p1",
		Capability:   CapabilitySandboxDev,
		Tasks:        []string{"go_get"},
		Revision:     2,
		TreeDigest:   "digest-r2",
	}); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied for go_get grant, got %v", err)
	}
	if _, err := gs.Issue(ctx, "owner", IssueGrantRequest{
		Kind:         GrantKindSingleShot,
		ActorID:      "agent-1",
		CredentialID: "cred-1",
		ProjectID:    "p1",
		Capability:   CapabilityDependencyRestore,
		Tasks:        []string{"go_mod_download"},
		Registries:   []string{"evil.example.com"},
		Revision:     2,
		TreeDigest:   "digest-r2",
	}); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied for unapproved registry, got %v", err)
	}
	if _, err := gs.Issue(ctx, "owner", IssueGrantRequest{
		Kind:         GrantKindDevSession,
		ActorID:      "agent-1",
		CredentialID: "cred-1",
		ProjectID:    "p1",
		Capability:   CapabilityDependencyRestore,
		Tasks:        []string{"go_mod_download"},
		Registries:   []string{"proxy.golang.org"},
	}); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected ErrPolicyDenied for dev_session dependency.restore, got %v", err)
	}

	// 3. Issue single_shot grant bound to exact actor, credential, project, task, revision, treeDigest
	g1, err := gs.Issue(ctx, "owner", IssueGrantRequest{
		Kind:         GrantKindSingleShot,
		ActorID:      "agent-1",
		CredentialID: "cred-1",
		ProjectID:    "p1",
		Capability:   CapabilitySandboxDev,
		Tasks:        []string{"go_test"},
		Revision:     2,
		TreeDigest:   "digest-r2",
		TTLSeconds:   60,
	})
	if err != nil {
		t.Fatalf("Issue single_shot: %v", err)
	}
	if _, err := gs.Authorize(ctx, AuthorizeGrantRequest{
		GrantID:           g1.ID,
		ActorID:           "agent-1",
		CredentialID:      "cred-1",
		ProjectID:         "p1",
		Capability:        CapabilitySandboxDev,
		TaskID:            "go_test",
		ExecutionLocation: ExecutionModeWorkspaceSandbox,
		Revision:          2,
		TreeDigest:        "digest-r2",
	}); err != nil {
		t.Fatalf("expected single_shot authorize to succeed: %v", err)
	}

	// Wrong actor, credential, project, task, or stale revision rejected
	for _, bad := range []AuthorizeGrantRequest{
		{GrantID: g1.ID, ActorID: "agent-2", CredentialID: "cred-1", ProjectID: "p1", Capability: CapabilitySandboxDev, TaskID: "go_test", Revision: 2, TreeDigest: "digest-r2"},
		{GrantID: g1.ID, ActorID: "agent-1", CredentialID: "cred-2", ProjectID: "p1", Capability: CapabilitySandboxDev, TaskID: "go_test", Revision: 2, TreeDigest: "digest-r2"},
		{GrantID: g1.ID, ActorID: "agent-1", CredentialID: "cred-1", ProjectID: "p2", Capability: CapabilitySandboxDev, TaskID: "go_test", Revision: 2, TreeDigest: "digest-r2"},
		{GrantID: g1.ID, ActorID: "agent-1", CredentialID: "cred-1", ProjectID: "p1", Capability: CapabilitySandboxDev, TaskID: "go_build", Revision: 2, TreeDigest: "digest-r2"},
		{GrantID: g1.ID, ActorID: "agent-1", CredentialID: "cred-1", ProjectID: "p1", Capability: CapabilitySandboxDev, TaskID: "go_test", Revision: 3, TreeDigest: "digest-r3"},
	} {
		if _, err := gs.Authorize(ctx, bad); !errors.Is(err, ErrPolicyDenied) {
			t.Fatalf("expected ErrPolicyDenied for %+v, got %v", bad, err)
		}
	}

	// 4. Reusable dev_session works across new revisions within approved low-risk tasks for bound credential
	sess, err := gs.Issue(ctx, "owner", IssueGrantRequest{
		Kind:         GrantKindDevSession,
		ActorID:      "agent-1",
		CredentialID: "cred-1",
		ProjectID:    "p1",
		Capability:   CapabilitySandboxDev,
		Tasks:        []string{"go_test", "lsp"},
		TTLSeconds:   120,
	})
	if err != nil {
		t.Fatalf("Issue dev_session: %v", err)
	}
	for _, rev := range []int64{2, 3, 4} {
		if _, err := gs.Authorize(ctx, AuthorizeGrantRequest{
			ActorID:           "agent-1",
			CredentialID:      "cred-1",
			ProjectID:         "p1",
			Capability:        CapabilitySandboxDev,
			TaskID:            "go_test",
			ExecutionLocation: ExecutionModeWorkspaceSandbox,
			Revision:          rev,
			TreeDigest:        "digest",
		}); err != nil {
			t.Fatalf("expected dev_session valid at r%d: %v", rev, err)
		}
	}

	// 5. Persistence across GrantStore restart
	gsReloaded := NewGrantStore(workRoot, func(grantID string) {
		revokedIDs = append(revokedIDs, grantID)
	})
	if len(gsReloaded.List("p1")) != 2 {
		t.Fatalf("expected 2 persisted grants after reload, got %d", len(gsReloaded.List("p1")))
	}

	// 6. Revocation blocks reuse and fires onRevoke callback
	if _, err := gsReloaded.Revoke(ctx, "owner", "p1", sess.ID, "session ended"); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if len(revokedIDs) == 0 || revokedIDs[len(revokedIDs)-1] != sess.ID {
		t.Fatalf("expected onRevoke callback for %s, got %v", sess.ID, revokedIDs)
	}
	if _, err := gsReloaded.Authorize(ctx, AuthorizeGrantRequest{
		ActorID:           "agent-1",
		CredentialID:      "cred-1",
		ProjectID:         "p1",
		Capability:        CapabilitySandboxDev,
		TaskID:            "go_test",
		ExecutionLocation: ExecutionModeWorkspaceSandbox,
		Revision:          5,
		TreeDigest:        "digest-r5",
	}); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("expected revoked dev_session to deny reuse, got %v", err)
	}

	// 7. Expiration enforcement
	gExp, err := gsReloaded.Issue(ctx, "owner", IssueGrantRequest{
		Kind:         GrantKindSingleShot,
		ActorID:      "agent-1",
		CredentialID: "cred-1",
		ProjectID:    "p1",
		Capability:   CapabilitySandboxDev,
		Tasks:        []string{"go_vet"},
		Revision:     5,
		TreeDigest:   "digest-r5",
		TTLSeconds:   1,
	})
	if err != nil {
		t.Fatal(err)
	}
	gsReloaded.mu.Lock()
	gsReloaded.grants[gExp.ID].ExpiresAt = time.Now().UTC().Add(-1 * time.Second)
	gsReloaded.mu.Unlock()
	if _, err := gsReloaded.Authorize(ctx, AuthorizeGrantRequest{
		GrantID:      gExp.ID,
		ActorID:      "agent-1",
		CredentialID: "cred-1",
		ProjectID:    "p1",
		Capability:   CapabilitySandboxDev,
		TaskID:       "go_vet",
		Revision:     5,
		TreeDigest:   "digest-r5",
	}); !errors.Is(err, ErrPolicyDenied) || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("expected expired grant denial, got %v", err)
	}

	// 8. Audit trail contains issued, used, denied, revoked, expired events
	audit := gsReloaded.ListAudit("p1", 50)
	if len(audit) < 6 {
		t.Fatalf("expected >= 6 audit events, got %d", len(audit))
	}
}
