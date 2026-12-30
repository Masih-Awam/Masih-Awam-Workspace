package execbroker

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestGrantStoreComponentScopeEnforcementAndAudit(t *testing.T) {
	ctx := context.Background()
	workRoot := t.TempDir()
	gs := NewGrantStore(workRoot, nil)
	baseReq := IssueGrantRequest{
		Kind:         GrantKindDevSession,
		ActorID:      "agent-1",
		CredentialID: "cred-1",
		ProjectID:    "p1",
		Capability:   CapabilitySandboxDev,
		Tasks:        []string{"go_test", "lsp"},
		Component:    "apps/api",
		TTLSeconds:   300,
	}
	grant, err := gs.Issue(ctx, "owner", baseReq)
	if err != nil {
		t.Fatalf("issue component-scoped grant: %v", err)
	}
	if grant.Component != "apps/api" {
		t.Fatalf("grant component not persisted: %+v", grant)
	}
	allow := AuthorizeGrantRequest{
		GrantID: grant.ID, ActorID: "agent-1", CredentialID: "cred-1", ProjectID: "p1",
		Capability: CapabilitySandboxDev, TaskID: "go_test", ExecutionLocation: ExecutionModeWorkspaceSandbox,
		Revision: 2, TreeDigest: "digest-2", Component: "apps/api",
	}
	if _, err := gs.Authorize(ctx, allow); err != nil {
		t.Fatalf("matching component should authorize: %v", err)
	}
	for name, req := range map[string]AuthorizeGrantRequest{
		"other-component": func() AuthorizeGrantRequest { r := allow; r.Component = "apps/web"; return r }(),
		"empty-component": func() AuthorizeGrantRequest { r := allow; r.Component = ""; return r }(),
	} {
		if _, err := gs.Authorize(ctx, req); !errors.Is(err, ErrPolicyDenied) {
			t.Fatalf("%s: expected ErrPolicyDenied, got %v", name, err)
		}
	}
	// Broad legacy grant (empty component) remains compatible with scoped and unscoped requests.
	broadReq := baseReq
	broadReq.Component = ""
	broad, err := gs.Issue(ctx, "owner", broadReq)
	if err != nil {
		t.Fatal(err)
	}
	for _, component := range []string{"", "apps/api", "apps/web"} {
		req := allow
		req.GrantID = broad.ID
		req.Component = component
		if _, err := gs.Authorize(ctx, req); err != nil {
			t.Fatalf("broad grant should authorize component %q: %v", component, err)
		}
	}
	// Invalid component scopes are rejected at issuance.
	for _, bad := range []string{"../escape", "/abs", `a\b`, "a:b", "a\x00b", strings.Repeat("x", 257)} {
		req := baseReq
		req.Component = bad
		if _, err := gs.Issue(ctx, "owner", req); !errors.Is(err, ErrPolicyDenied) {
			t.Fatalf("invalid component %q must be denied, got %v", bad, err)
		}
	}
	// Single-shot component grant enforces scope and consumes only on matching component.
	ssReq := baseReq
	ssReq.Kind = GrantKindSingleShot
	ssReq.Revision = 2
	ssReq.TreeDigest = "digest-2"
	ssReq.Tasks = []string{"go_test"}
	ss, err := gs.Issue(ctx, "owner", ssReq)
	if err != nil {
		t.Fatal(err)
	}
	wrong := allow
	wrong.GrantID = ss.ID
	wrong.Component = "apps/web"
	if _, err := gs.Authorize(ctx, wrong); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("single-shot wrong component must deny, got %v", err)
	}
	right := allow
	right.GrantID = ss.ID
	right.Revision = 2
	right.TreeDigest = "digest-2"
	if _, err := gs.Authorize(ctx, right); err != nil {
		t.Fatalf("single-shot matching component should authorize: %v", err)
	}
	// Persistence keeps component scope across restart.
	reloaded := NewGrantStore(workRoot, nil)
	found := false
	for _, g := range reloaded.List("p1") {
		if g.ID == grant.ID {
			found = g.Component == "apps/api"
		}
	}
	if !found {
		t.Fatal("component scope not persisted across restart")
	}
	// Audit records component on issuance and denial/use.
	var sawIssue, sawUse, sawDeny bool
	for _, ev := range reloaded.ListAudit("p1", 100) {
		if ev.Component != "apps/api" && ev.Component != "apps/web" && ev.Component != "" {
			t.Fatalf("unexpected audit component: %+v", ev)
		}
		if ev.Action == "issued" && ev.Component == "apps/api" {
			sawIssue = true
		}
		if ev.Action == "used" && ev.Component == "apps/api" && ev.GrantID == grant.ID {
			sawUse = true
		}
		if ev.Action == "denied" && ev.Component == "apps/web" && ev.GrantID == grant.ID {
			sawDeny = true
		}
	}
	if !sawIssue || !sawUse || !sawDeny {
		t.Fatalf("audit missing component evidence: issue=%v use=%v deny=%v", sawIssue, sawUse, sawDeny)
	}
}
