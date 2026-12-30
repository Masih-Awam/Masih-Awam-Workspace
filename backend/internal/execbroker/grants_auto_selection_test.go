package execbroker

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

func TestAutomaticGrantSelectionFiltersComponentAndIsDeterministic(t *testing.T) {
	ctx := context.Background()
	gs := NewGrantStore(t.TempDir(), nil)
	base := IssueGrantRequest{
		Kind:         GrantKindDevSession,
		ActorID:      "agent-1",
		CredentialID: "cred-1",
		ProjectID:    "p1",
		Capability:   CapabilitySandboxDev,
		Tasks:        []string{"go_test", "lsp"},
		TTLSeconds:   300,
	}
	// Create multiple exact-component grants concurrently, then a broad fallback.
	type issued struct {
		component string
		grant     ExecutionGrant
	}
	results := make(chan issued, 4)
	var wg sync.WaitGroup
	for _, component := range []string{"apps/a", "apps/b", "apps/a", "apps/b"} {
		component := component
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := base
			req.Component = component
			g, err := gs.Issue(ctx, "owner", req)
			if err != nil {
				t.Errorf("Issue %s: %v", component, err)
				return
			}
			results <- issued{component: component, grant: g}
		}()
	}
	wg.Wait()
	close(results)
	byComponent := map[string][]ExecutionGrant{}
	for r := range results {
		byComponent[r.component] = append(byComponent[r.component], r.grant)
	}
	if len(byComponent["apps/a"]) != 2 || len(byComponent["apps/b"]) != 2 {
		t.Fatalf("expected two concurrent grants per component, got A=%d B=%d", len(byComponent["apps/a"]), len(byComponent["apps/b"]))
	}
	broadReq := base
	broadReq.Component = ""
	broad, err := gs.Issue(ctx, "owner", broadReq)
	if err != nil {
		t.Fatal(err)
	}
	// Deterministic winner within one component: newest IssuedAt, then smallest ID.
	expectedWinner := func(grants []ExecutionGrant) ExecutionGrant {
		best := grants[0]
		for _, g := range grants[1:] {
			if g.IssuedAt.After(best.IssuedAt) || (g.IssuedAt.Equal(best.IssuedAt) && g.ID < best.ID) {
				best = g
			}
		}
		return best
	}
	winnerA := expectedWinner(byComponent["apps/a"])
	winnerB := expectedWinner(byComponent["apps/b"])
	auth := func(component string) AuthorizeGrantRequest {
		return AuthorizeGrantRequest{
			ActorID: "agent-1", CredentialID: "cred-1", ProjectID: "p1", Capability: CapabilitySandboxDev,
			TaskID: "go_test", ExecutionLocation: ExecutionModeWorkspaceSandbox,
			Revision: 2, TreeDigest: "digest-2", Component: component,
		}
	}
	// Concurrent automatic selection must always filter by component and prefer exact over broad.
	var authWG sync.WaitGroup
	errCh := make(chan error, 32)
	for i := 0; i < 16; i++ {
		for component, wantID := range map[string]string{"apps/a": winnerA.ID, "apps/b": winnerB.ID} {
			component, wantID := component, wantID
			authWG.Add(1)
			go func() {
				defer authWG.Done()
				req := auth(component)
				g, aErr := gs.Authorize(ctx, req)
				if aErr != nil {
					errCh <- aErr
					return
				}
				if g.ID != wantID {
					errCh <- errors.New("selected grant " + g.ID + " want " + wantID + " for " + component)
				}
			}()
		}
	}
	authWG.Wait()
	close(errCh)
	for aErr := range errCh {
		t.Fatalf("concurrent automatic selection failed: %v", aErr)
	}
	// Broad fallback authorizes a different component and project-wide operations.
	fallback, err := gs.Authorize(ctx, auth("apps/c"))
	if err != nil || fallback.ID != broad.ID {
		t.Fatalf("broad fallback should authorize apps/c, got %+v err=%v", fallback, err)
	}
	projectWide, err := gs.Authorize(ctx, auth(""))
	if err != nil || projectWide.ID != broad.ID {
		t.Fatalf("broad grant should authorize project-wide request, got %+v err=%v", projectWide, err)
	}
	// Explicit grant-ID denial is never weakened or redirected to another valid grant.
	explicitWrong := auth("apps/b")
	explicitWrong.GrantID = winnerA.ID
	if _, err := gs.Authorize(ctx, explicitWrong); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("explicit wrong-component grant must deny, got %v", err)
	}

	// Project-wide automatic selection without a broad grant must deny; component mismatches do not leak.
	scopedOnly := NewGrantStore(t.TempDir(), nil)
	scopedReq := base
	scopedReq.Component = "apps/a"
	scopedGrant, err := scopedOnly.Issue(ctx, "owner", scopedReq)
	if err != nil {
		t.Fatal(err)
	}
	for _, component := range []string{"", "apps/b"} {
		req := auth(component)
		req.ActorID = base.ActorID
		req.CredentialID = base.CredentialID
		req.ProjectID = base.ProjectID
		req.Revision = 2
		req.TreeDigest = "d"
		if _, err := scopedOnly.Authorize(ctx, req); !errors.Is(err, ErrPolicyDenied) {
			t.Fatalf("scoped-only grant must deny automatic component %q, got %v", component, err)
		}
	}
	// Component-scoped grant cannot be used for project-wide verify.
	verifySrc := sourcefiles.NewService(t.TempDir(), nil)
	if _, err := verifySrc.InitBlank(ctx, "p1", "Verify", "u"); err != nil {
		t.Fatal(err)
	}
	verifyReq := scopedReq
	verifyReq.Tasks = []string{"verify"}
	verifyGrant, err := scopedOnly.Issue(ctx, "owner", verifyReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = scopedGrant
	vs := NewVerifyService(verifySrc, t.TempDir(), t.TempDir(), nil)
	vs.SetGrants(scopedOnly)
	if _, err := vs.Verify(ctx, VerifyRequest{
		ProjectID: "p1", ActorID: base.ActorID, CredentialID: base.CredentialID, GrantID: verifyGrant.ID,
	}); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("component-scoped grant must be denied for project-wide verify, got %v", err)
	}
}
