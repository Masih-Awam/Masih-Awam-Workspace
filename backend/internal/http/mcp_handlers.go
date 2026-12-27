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
