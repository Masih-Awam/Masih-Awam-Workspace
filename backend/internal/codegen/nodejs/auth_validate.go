package nodejs

import (
	"fmt"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
)

// ValidateProtectedRoutes enforces the fail-closed protected-route invariant (#20):
// a route marked protected (not AllowAnonymous) must never silently become anonymous
// because an authorization reference is missing or invalid.
// Ref: OWASP Authorization Cheat Sheet (Deny by Default / Fail Closed).
func ValidateProtectedRoutes(proj ir.IRProject) error {
	for _, h := range proj.Handlers {
		authID := strings.TrimSpace(h.AuthActionID)
		authType := strings.TrimSpace(h.AuthType)
		if authID != "" {
			if _, ok := proj.FindServerAction(authID); !ok {
				return fmt.Errorf("handler %q references missing auth action %q", h.Name, authID)
			}
			continue
		}
		hasProtectedOp := false
		for _, op := range h.Ops {
			if op.AllowAnonymous {
				continue
			}
			hasProtectedOp = true
			if strings.TrimSpace(op.AuthRole) != "" {
				return fmt.Errorf("protected route %s %s (%s) requires role %q without a valid auth action", op.Method, op.Path, h.Name, op.AuthRole)
			}
		}
		if hasProtectedOp && authType != "" && !strings.EqualFold(authType, "none") {
			return fmt.Errorf("handler %q declares auth type %q without a valid auth action", h.Name, authType)
		}
	}
	return nil
}
