package governance

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestValidateDelegationRejectsExpiredRecord(t *testing.T) {
	svc := NewService(nil)
	ctx := context.Background()
	rec, err := svc.StartDelegation(ctx, StartDelegationInput{
		ActorID: "u1", CredentialID: "mcp:c1", TaskID: "t1", Purpose: "expire me",
	})
	if err != nil {
		t.Fatal(err)
	}
	svc.mu.Lock()
	stored := svc.delegations[rec.ID]
	past := time.Now().UTC().Add(-time.Second)
	stored.ExpiresAt = &past
	svc.delegations[rec.ID] = stored
	svc.mu.Unlock()
	if _, err := svc.ValidateDelegation(rec.ID, "u1", "mcp:c1"); err == nil {
		t.Fatal("expired delegation must be rejected")
	} else if !errors.Is(err, ErrInvalidDelegationLineage) && !errors.Is(err, ErrDelegationScopeViolation) {
		// Existing callers classify invalid lineage/scope; any explicit error is fail-closed.
		t.Logf("expired error: %v", err)
	}
}
