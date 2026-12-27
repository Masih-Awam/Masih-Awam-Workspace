package governance

import (
	"context"
	"errors"
	"testing"
)

func TestSingleDepthDelegationLifecycleAndFailClosed(t *testing.T) {
	svc := NewService(nil)
	ctx := context.Background()

	// Missing required fields fail closed.
	if _, err := svc.StartDelegation(ctx, StartDelegationInput{ActorID: "u1"}); !errors.Is(err, ErrInvalidDelegationLineage) {
		t.Fatalf("expected ErrInvalidDelegationLineage for missing taskId, got %v", err)
	}
	if _, err := svc.StartDelegation(ctx, StartDelegationInput{ActorID: "u1", TaskID: "t1"}); !errors.Is(err, ErrInvalidDelegationLineage) {
		t.Fatalf("expected ErrInvalidDelegationLineage for missing purpose, got %v", err)
	}
	if _, err := svc.StartDelegation(ctx, StartDelegationInput{ActorID: "u1", TaskID: "t1", Purpose: "leaf", ParentDepth: -1}); !errors.Is(err, ErrInvalidDelegationLineage) {
		t.Fatalf("expected ErrInvalidDelegationLineage for negative depth, got %v", err)
	}

	// Direct leaf sub-agent (depth 0 -> 1) is allowed.
	rec, err := svc.StartDelegation(ctx, StartDelegationInput{
		ActorID:      "u1",
		CredentialID: "mcp:c1",
		TaskID:       "t1",
		Purpose:      "Write unit tests",
		AllowedPaths: []string{"backend/internal/governance/"},
	})
	if err != nil {
		t.Fatalf("StartDelegation depth 0->1 failed: %v", err)
	}
	if rec.Depth != 1 || rec.MaxDepth != MaxDelegationDepth || rec.Status != "active" {
		t.Fatalf("unexpected delegation record: %+v", rec)
	}

	// Nested delegation via ParentDelegationID is rejected fail-closed even if claimed ParentDepth == 0.
	if _, err := svc.StartDelegation(ctx, StartDelegationInput{
		ActorID:            "u1",
		CredentialID:       "mcp:c1",
		TaskID:             "t1",
		ParentDelegationID: rec.ID,
		ParentDepth:        0,
		Purpose:            "Nested grand-child",
	}); !errors.Is(err, ErrNestedDelegationForbidden) {
		t.Fatalf("expected ErrNestedDelegationForbidden via ParentDelegationID, got %v", err)
	}

	// Nested delegation via ParentDepth >= 1 is rejected fail-closed.
	if _, err := svc.StartDelegation(ctx, StartDelegationInput{
		ActorID:     "u1",
		TaskID:      "t1",
		ParentDepth: 1,
		Purpose:     "Nested via depth",
	}); !errors.Is(err, ErrNestedDelegationForbidden) {
		t.Fatalf("expected ErrNestedDelegationForbidden via ParentDepth, got %v", err)
	}

	// Unknown ParentDelegationID is rejected.
	if _, err := svc.StartDelegation(ctx, StartDelegationInput{
		ActorID:            "u1",
		TaskID:             "t1",
		ParentDelegationID: "del-unknown",
		Purpose:            "Forged parent",
	}); !errors.Is(err, ErrInvalidDelegationLineage) {
		t.Fatalf("expected ErrInvalidDelegationLineage for unknown parent, got %v", err)
	}

	// ValidateDelegation binds actor & credential.
	if _, err := svc.ValidateDelegation(rec.ID, "u1", "mcp:c1"); err != nil {
		t.Fatalf("ValidateDelegation valid failed: %v", err)
	}
	if _, err := svc.ValidateDelegation(rec.ID, "u2", "mcp:c1"); !errors.Is(err, ErrDelegationScopeViolation) {
		t.Fatalf("expected actor mismatch rejection, got %v", err)
	}
	if _, err := svc.ValidateDelegation(rec.ID, "u1", "mcp:other"); !errors.Is(err, ErrDelegationScopeViolation) {
		t.Fatalf("expected credential mismatch rejection, got %v", err)
	}
	if _, err := svc.ValidateDelegation("del-missing", "u1", "mcp:c1"); !errors.Is(err, ErrInvalidDelegationLineage) {
		t.Fatalf("expected unknown delegation rejection, got %v", err)
	}

	// ListDelegations filters properly.
	list := svc.ListDelegations("u1", "t1")
	if len(list) != 1 || list[0].ID != rec.ID {
		t.Fatalf("unexpected ListDelegations result: %+v", list)
	}

	// CompleteDelegation marks completed and subsequent ValidateDelegation fails closed.
	done, err := svc.CompleteDelegation(rec.ID, "u1", "mcp:c1")
	if err != nil || done.Status != "completed" || done.CompletedAt == nil {
		t.Fatalf("CompleteDelegation failed: %+v err=%v", done, err)
	}
	if _, err := svc.ValidateDelegation(rec.ID, "u1", "mcp:c1"); !errors.Is(err, ErrInvalidDelegationLineage) {
		t.Fatalf("expected completed delegation to fail validation, got %v", err)
	}
	if _, err := svc.AuthenticateLeafToken(rec.LeafToken); !errors.Is(err, ErrInvalidDelegationLineage) {
		t.Fatalf("expected completed leaf token to fail authentication, got %v", err)
	}
}

func TestLeafTokenAuthenticationAndBoundaries(t *testing.T) {
	svc := NewService(nil)
	ctx := context.Background()
	rec, err := svc.StartDelegation(ctx, StartDelegationInput{
		ActorID: "u1", CredentialID: "mcp:c1", TaskID: "t1", Purpose: "leaf work",
	})
	if err != nil || rec.LeafToken == "" {
		t.Fatalf("expected LeafToken on StartDelegation, got %+v err=%v", rec, err)
	}
	authRec, err := svc.AuthenticateLeafToken(rec.LeafToken)
	if err != nil || authRec.ID != rec.ID || authRec.Depth != 1 {
		t.Fatalf("AuthenticateLeafToken failed: %+v err=%v", authRec, err)
	}
	if _, err := svc.AuthenticateLeafToken("invalid"); !errors.Is(err, ErrInvalidDelegationLineage) {
		t.Fatal("expected invalid leaf token rejection")
	}
	if _, err := svc.AuthenticateLeafToken("mawam_del_00000000000000000000000000000000"); !errors.Is(err, ErrInvalidDelegationLineage) {
		t.Fatal("expected unknown leaf token rejection")
	}
}

func TestPolicySummaryAndDelegationEdgeCases(t *testing.T) {
	sum := Summary()
	if sum.PolicyVersion != PolicyVersion || sum.MaxFileLines != 800 || sum.MaxDelegationDepth != 1 || sum.MinCoveragePercent != 90 || !sum.CoverageStrictGreaterThan {
		t.Fatalf("unexpected Summary(): %+v", sum)
	}
	if len(sum.Standards) < 5 {
		t.Fatalf("expected ApplicableStandards entries, got %+v", sum.Standards)
	}

	svc := NewService(nil)
	ctx := context.Background()
	if got := svc.ListDelegations("", ""); len(got) != 0 {
		t.Fatalf("expected empty ListDelegations, got %+v", got)
	}
	rec, err := svc.StartDelegation(ctx, StartDelegationInput{
		ActorID: "u1", CredentialID: "mcp:c1", TaskID: "t1", Purpose: "subtask",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartDelegation(ctx, StartDelegationInput{ActorID: "", TaskID: "t1", Purpose: "x"}); err == nil {
		t.Fatal("expected error for blank ActorID")
	}
	if _, err := svc.CompleteDelegation("del-missing", "u1", "mcp:c1"); !errors.Is(err, ErrInvalidDelegationLineage) {
		t.Fatalf("expected ErrInvalidDelegationLineage for missing id, got %v", err)
	}
	if _, err := svc.CompleteDelegation(rec.ID, "u2", "mcp:c1"); !errors.Is(err, ErrDelegationScopeViolation) {
		t.Fatalf("expected ErrDelegationScopeViolation for actor mismatch, got %v", err)
	}
	done1, err := svc.CompleteDelegation(rec.ID, "u1", "mcp:c1")
	if err != nil || done1.Status != "completed" {
		t.Fatalf("CompleteDelegation failed: %+v err=%v", done1, err)
	}
	// Idempotent second completion returns completed record without error.
	done2, err := svc.CompleteDelegation(rec.ID, "u1", "mcp:c1")
	if err != nil || done2.Status != "completed" {
		t.Fatalf("idempotent CompleteDelegation failed: %+v err=%v", done2, err)
	}
	if got := svc.ListDelegations("u1", "t-other"); len(got) != 0 {
		t.Fatalf("expected 0 delegations for t-other, got %+v", got)
	}
	if got := svc.ListDelegations("u-other", ""); len(got) != 0 {
		t.Fatalf("expected 0 delegations for u-other, got %+v", got)
	}
}
