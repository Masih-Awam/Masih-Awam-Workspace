package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/mcpserver"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
)

func (s *server) mcpHandler(c *fiber.Ctx) error {
	if err := s.mcpOriginGuard(c); err != nil {
		return writeProblem(c, fiber.StatusForbidden, "cross_origin_refused", err.Error())
	}
	scope, ok := s.authenticateMCP(c)
	if !ok {
		c.Set("WWW-Authenticate", `Bearer realm="mawam-mcp"`)
		return writeProblem(c, fiber.StatusUnauthorized, "unauthenticated", "Valid Bearer token authentication is required to access the MCP endpoint.")
	}
	if err := s.bindMCPDelegationScope(c, &scope); err != nil {
		return writeProblem(c, fiber.StatusForbidden, "nested_delegation_forbidden", err.Error())
	}
	if s.mcpHTTP == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "projects_not_configured", "Projects are not configured on this server.")
	}
	scopeCtx := mcpserver.WithAuthScope(c.UserContext(), scope)
	return adaptor.HTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mcpHTTP.ServeHTTP(w, r.WithContext(scopeCtx))
	}))(c)
}

// mcpOriginGuard enforces the HTTP MCP origin/host boundary. Non-browser CLI clients
// authenticate with a Bearer token and no browser Fetch Metadata and may use any Host;
// browser/form requests and cookie-authenticated sessions must stay on the configured
// origin, and cross-site Origins are always rejected.
func (s *server) mcpOriginGuard(c *fiber.Ctx) error {
	origin := strings.TrimSpace(c.Get("Origin"))
	browserContext := origin != "" || strings.TrimSpace(c.Get("Sec-Fetch-Site")) != ""
	if origin != "" && !s.originAllowed(origin) {
		return errors.New("cross-origin MCP request refused")
	}
	if site := strings.ToLower(strings.TrimSpace(c.Get("Sec-Fetch-Site"))); site != "" && site != "same-origin" && site != "none" {
		return errors.New("cross-site MCP request refused")
	}
	auth := strings.TrimSpace(c.Get("Authorization"))
	isBearer := len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ")
	hasSessionCookie := strings.TrimSpace(c.Cookies(sessionCookie)) != "" || strings.TrimSpace(c.Cookies(ssoSessionCookie)) != ""
	if (!isBearer && (browserContext || hasSessionCookie)) || (isBearer && browserContext) {
		if !s.originAllowed(s.requestOrigin(c)) {
			return errors.New("MCP Host does not match the configured origin")
		}
	}
	return nil
}

func (s *server) bindMCPDelegationScope(c *fiber.Ctx, scope *mcpserver.AuthScope) error {
	delID := strings.TrimSpace(c.Get("X-Mawam-Delegation-Id"))
	rawDepth := strings.TrimSpace(c.Get("X-Mawam-Delegation-Depth"))
	if rawDepth != "" {
		d, err := strconv.Atoi(rawDepth)
		if err != nil || d < 0 {
			return errors.New("invalid X-Mawam-Delegation-Depth header")
		}
		if d > 0 && delID == "" {
			return errors.New("X-Mawam-Delegation-Id is required when delegation depth > 0")
		}
	}
	if delID == "" {
		return nil
	}
	if s.governance == nil {
		return errors.New("governance service unavailable to verify delegation lineage")
	}
	rec, err := s.governance.ValidateDelegation(delID, scope.UserID, scope.CredentialID)
	if err != nil {
		return err
	}
	// Delegation can only narrow (never widen) the parent scope's project allowlist.
	if rec.Restricted {
		if scope.Restricted {
			intersection := make([]string, 0, len(scope.AllowedProjects))
			for _, p := range scope.AllowedProjects {
				if slices.Contains(rec.AllowedProjects, p) {
					intersection = append(intersection, p)
				}
			}
			if len(intersection) == 0 {
				return errors.New("delegation project scope is outside parent credential scope")
			}
			scope.AllowedProjects = intersection
		} else {
			scope.AllowedProjects = slices.Clone(rec.AllowedProjects)
		}
		scope.Restricted = true
	}
	if rec.TaskID != "" {
		if scope.TaskID != "" && scope.TaskID != rec.TaskID {
			return errors.New("delegation task scope mismatch")
		}
		scope.TaskID = rec.TaskID
	}
	scope.DelegationID = rec.ID
	scope.DelegationDepth = rec.Depth
	return nil
}

func (s *server) authenticateMCP(c *fiber.Ctx) (mcpserver.AuthScope, bool) {
	taskID := strings.TrimSpace(c.Get("X-Mawam-Task-Id"))
	evidenceID := strings.TrimSpace(c.Get("X-Mawam-Evidence-Id"))
	if auth := c.Get("Authorization"); auth != "" {
		const prefix = "Bearer "
		if len(auth) > len(prefix) && strings.EqualFold(auth[:len(prefix)], prefix) {
			rawTok := strings.TrimSpace(auth[len(prefix):])
			if strings.HasPrefix(rawTok, "mawam_del_") && s.governance != nil {
				if rec, err := s.governance.AuthenticateLeafToken(rawTok); err == nil {
					if strings.HasPrefix(rec.CredentialID, "mcp:") && s.svc != nil {
						parentTokenID := strings.TrimPrefix(rec.CredentialID, "mcp:")
						if !s.svc.IsMCPTokenActive(c.UserContext(), rec.RootActorID, parentTokenID) {
							s.governance.RevokeDelegationsByCredential(rec.CredentialID)
							slog.Warn("mcp.auth.leaf_parent_inactive", "delegationId", rec.ID, "host", c.Hostname())
							return mcpserver.AuthScope{}, false
						}
					}
					if taskID != "" && rec.TaskID != "" && taskID != rec.TaskID {
						slog.Warn("mcp.auth.leaf_task_mismatch", "delegationId", rec.ID, "host", c.Hostname())
						return mcpserver.AuthScope{}, false
					}
					return mcpserver.AuthScope{
						UserID:          rec.RootActorID,
						CredentialID:    "del:" + rec.ID,
						IsOwnerSession:  false,
						Restricted:      rec.Restricted,
						AllowedProjects: slices.Clone(rec.AllowedProjects),
						TokenExpiresAt:  rec.ExpiresAt,
						TaskID:          rec.TaskID,
						EvidenceID:      evidenceID,
						DelegationID:    rec.ID,
						DelegationDepth: rec.Depth,
					}, true
				} else {
					slog.Warn("mcp.auth.leaf_failed", "reason", err.Error(), "host", c.Hostname())
					return mcpserver.AuthScope{}, false
				}
			}
			if tok, err := s.svc.AuthenticateMCPToken(c.UserContext(), rawTok); err == nil {
				return mcpserver.AuthScope{
					UserID:          tok.UserID,
					CredentialID:    "mcp:" + tok.ID,
					IsOwnerSession:  len(tok.AllowedProjects) == 0,
					AllowedProjects: tok.AllowedProjects,
					Restricted:      len(tok.AllowedProjects) > 0,
					TokenExpiresAt:  &tok.ExpiresAt,
					TaskID:          taskID,
					EvidenceID:      evidenceID,
				}, true
			} else {
				slog.Warn("mcp.auth.failed", "reason", err.Error(), "host", c.Hostname())
				return mcpserver.AuthScope{}, false
			}
		}
		slog.Warn("mcp.auth.failed", "reason", "malformed_authorization_header", "host", c.Hostname())
		return mcpserver.AuthScope{}, false
	}
	user, err := s.currentUser(c)
	if err != nil {
		return mcpserver.AuthScope{}, false
	}
	return mcpserver.AuthScope{
		UserID:         user.ID,
		CredentialID:   sessionCredentialID(c, user.ID),
		IsOwnerSession: true,
		TaskID:         taskID,
		EvidenceID:     evidenceID,
	}, true
}

func mcpTokenPayload(tok *oidc.ActiveMCPToken) fiber.Map {
	return fiber.Map{
		"active":     true,
		"id":         tok.ID,
		"token":      tok.Token,
		"createdAt":  tok.CreatedAt,
		"expiresAt":  tok.ExpiresAt,
		"ttlSeconds": int64(oidc.MCPTokenTTL.Seconds()),
	}
}

func (s *server) getMCPToken(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	user, err := s.currentUser(c)
	if err != nil {
		return writeProblem(c, fiber.StatusUnauthorized, "unauthenticated", "Sign in to view your MCP Bearer token.")
	}
	tok, err := s.svc.GetActiveMCPToken(c.UserContext(), user.ID)
	if errors.Is(err, domain.ErrNotFound) {
		return c.JSON(fiber.Map{"active": false})
	}
	if err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "mcp_token_read_failed", "Failed to load MCP Bearer token.")
	}
	return c.JSON(mcpTokenPayload(tok))
}

func (s *server) ensureMCPToken(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	user, err := s.currentUser(c)
	if err != nil {
		return writeProblem(c, fiber.StatusUnauthorized, "unauthenticated", "Sign in to generate an MCP Bearer token.")
	}
	tok, err := s.svc.EnsureActiveMCPToken(c.UserContext(), user.ID)
	if err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "mcp_token_create_failed", "Failed to generate MCP Bearer token.")
	}
	return c.JSON(mcpTokenPayload(tok))
}

func (s *server) revokeMCPToken(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	user, err := s.currentUser(c)
	if err != nil {
		return writeProblem(c, fiber.StatusUnauthorized, "unauthenticated", "Sign in to revoke your MCP Bearer token.")
	}
	if err := s.svc.RevokeMCPTokens(c.UserContext(), user.ID); err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "mcp_token_revoke_failed", "Failed to revoke MCP Bearer token.")
	}
	if s.governance != nil {
		s.governance.RevokeDelegationsByActor(user.ID)
	}
	return c.JSON(fiber.Map{"active": false, "revoked": true})
}
