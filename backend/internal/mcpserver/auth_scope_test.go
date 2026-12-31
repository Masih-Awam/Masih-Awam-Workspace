package mcpserver

import (
	"context"
	"errors"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

func TestAuthorizeProjectRemoteScopeLocalStdioAndOwnerIsolation(t *testing.T) {
	pA := &domain.Project{ID: "p-a", OwnerID: "user-a"}
	pB := &domain.Project{ID: "p-b", OwnerID: "user-b"}

	// Trusted in-process callers without an AuthScope remain allowed by existing callers.
	if err := AuthorizeProject(context.Background(), pB); err != nil {
		t.Fatalf("trusted no-scope caller denied: %v", err)
	}
	// Local stdio lane has no remote identity and keeps intentional local trust.
	stdioCtx := WithAuthScope(context.Background(), AuthScope{TaskID: "local-stdio"})
	if err := AuthorizeProject(stdioCtx, pA); err != nil {
		t.Fatalf("local stdio trust lane denied: %v", err)
	}
	if err := AuthorizeProject(stdioCtx, pB); err != nil {
		t.Fatalf("local stdio trust lane must allow all projects: %v", err)
	}
	// Restricted local stdio (e.g. delegated/task-narrowed) still enforces project allowlist.
	restrictedStdio := WithAuthScope(context.Background(), AuthScope{Restricted: true, AllowedProjects: []string{"p-a"}})
	if err := AuthorizeProject(restrictedStdio, pA); err != nil {
		t.Fatalf("restricted local stdio allowed project denied: %v", err)
	}
	if err := AuthorizeProject(restrictedStdio, pB); !errors.Is(err, ErrProjectAccessDenied) {
		t.Fatalf("restricted local stdio missing-scope project must be denied, got %v", err)
	}
	// Remote authenticated identity: owner allowed, other user denied with no existence oracle.
	remoteOwnerA := WithAuthScope(context.Background(), AuthScope{UserID: "user-a", CredentialID: "mcp:full"})
	if err := AuthorizeProject(remoteOwnerA, pA); err != nil {
		t.Fatalf("remote owner denied own project: %v", err)
	}
	if err := AuthorizeProject(remoteOwnerA, pB); !errors.Is(err, ErrProjectAccessDenied) {
		t.Fatalf("remote non-owner must be denied, got %v", err)
	}
	// Remote restricted token: allowed project passes, missing scope and other owner fail.
	remoteScoped := WithAuthScope(context.Background(), AuthScope{UserID: "user-a", CredentialID: "mcp:scoped", Restricted: true, AllowedProjects: []string{"p-a"}})
	if err := AuthorizeProject(remoteScoped, pA); err != nil {
		t.Fatalf("remote scoped token allowed project denied: %v", err)
	}
	if err := AuthorizeProject(remoteScoped, pB); !errors.Is(err, ErrProjectAccessDenied) {
		t.Fatalf("remote scoped token missing-scope project must be denied, got %v", err)
	}
	// A credential-bearing request without a verified remote principal must not inherit stdio trust.
	remoteNoPrincipal := WithAuthScope(context.Background(), AuthScope{CredentialID: "mcp:orphan"})
	if err := AuthorizeProject(remoteNoPrincipal, pA); !errors.Is(err, ErrProjectAccessDenied) {
		t.Fatalf("credential without principal must fail closed, got %v", err)
	}
}
