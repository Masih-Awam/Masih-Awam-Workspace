package mcpserver

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// ErrProjectAccessDenied is returned when an MCP or HTTP caller lacks access to the target project.
var ErrProjectAccessDenied = errors.New("project_access_denied: caller is not authorized for this project")

type authScopeKey struct{}

// AuthScope carries the authenticated caller's user identity and optional project-level grant list.
type AuthScope struct {
	UserID          string
	CredentialID    string
	IsOwnerSession  bool
	AllowedProjects []string
	Restricted      bool
	TokenExpiresAt  *time.Time
	TaskID          string
	EvidenceID      string
	DelegationID    string
	DelegationDepth int
}

// WithAuthScope attaches an AuthScope to ctx.
func WithAuthScope(ctx context.Context, scope AuthScope) context.Context {
	return context.WithValue(ctx, authScopeKey{}, scope)
}

// AuthScopeFromContext extracts AuthScope from ctx if present.
func AuthScopeFromContext(ctx context.Context) (AuthScope, bool) {
	scope, ok := ctx.Value(authScopeKey{}).(AuthScope)
	return scope, ok
}

// AuthorizeProject verifies that the caller's AuthScope (when present) permits access to p.
func AuthorizeProject(ctx context.Context, p *domain.Project) error {
	scope, ok := AuthScopeFromContext(ctx)
	if !ok {
		return nil
	}
	// Local stdio MCP has no remote user identity; keep that explicit local trust lane.
	if strings.TrimSpace(scope.UserID) == "" && strings.TrimSpace(scope.CredentialID) == "" {
		if scope.Restricted && !slices.Contains(scope.AllowedProjects, p.ID) {
			return ErrProjectAccessDenied
		}
		return nil
	}
	if !domain.CanAccessProject(p.OwnerID, scope.UserID) {
		return ErrProjectAccessDenied
	}
	if scope.Restricted && !slices.Contains(scope.AllowedProjects, p.ID) {
		return ErrProjectAccessDenied
	}
	return nil
}
