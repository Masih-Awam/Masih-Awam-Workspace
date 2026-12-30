package execbroker

import (
	"slices"
	"strings"
	"time"
)

// selectDevSessionLocked chooses an active reusable dev_session matching every
// authorization dimension, including component scope. An exact component grant
// is preferred over an explicitly broad (project-wide) grant, with a deterministic
// issuance-time then grant-ID tie-break so map iteration cannot change admission.
func (gs *GrantStore) selectDevSessionLocked(req AuthorizeGrantRequest, taskID, callerCredID string, now time.Time) *ExecutionGrant {
	reqComponent := strings.TrimSpace(req.Component)
	var exactComponent, broadGrant *ExecutionGrant
	for _, g := range gs.grants {
		if g.Kind != GrantKindDevSession || g.ProjectID != req.ProjectID || g.ActorID != req.ActorID || g.Capability != req.Capability {
			continue
		}
		if g.CredentialID == "" || g.CredentialID != callerCredID {
			continue
		}
		if g.RevokedAt != nil || !now.Before(g.ExpiresAt) {
			continue
		}
		if req.ExecutionLocation != "" && g.ExecutionLocation != req.ExecutionLocation {
			continue
		}
		if !slices.Contains(g.Tasks, taskID) {
			continue
		}
		grantComponent := strings.TrimSpace(g.Component)
		if grantComponent != "" && grantComponent != reqComponent {
			continue
		}
		if grantComponent != "" {
			if exactComponent == nil || g.IssuedAt.After(exactComponent.IssuedAt) || (g.IssuedAt.Equal(exactComponent.IssuedAt) && g.ID < exactComponent.ID) {
				exactComponent = g
			}
		} else if broadGrant == nil || g.IssuedAt.After(broadGrant.IssuedAt) || (g.IssuedAt.Equal(broadGrant.IssuedAt) && g.ID < broadGrant.ID) {
			broadGrant = g
		}
	}
	if exactComponent != nil {
		return exactComponent
	}
	return broadGrant
}
