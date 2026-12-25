package httpapi

import (
	"errors"
	"log/slog"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/oidc"
)

func (s *server) mcpHandler(c *fiber.Ctx) error {
	if !s.authenticateMCP(c) {
		c.Set("WWW-Authenticate", `Bearer realm="mawam-mcp"`)
		return writeProblem(c, fiber.StatusUnauthorized, "unauthenticated", "Valid Bearer token authentication is required to access the MCP endpoint.")
	}
	if s.mcpHTTP == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "projects_not_configured", "Projects are not configured on this server.")
	}
	return adaptor.HTTPHandler(s.mcpHTTP)(c)
}

func (s *server) authenticateMCP(c *fiber.Ctx) bool {
	if auth := c.Get("Authorization"); auth != "" {
		const prefix = "Bearer "
		if len(auth) > len(prefix) && strings.EqualFold(auth[:len(prefix)], prefix) {
			if _, err := s.svc.AuthenticateMCPToken(c.UserContext(), strings.TrimSpace(auth[len(prefix):])); err == nil {
				return true
			} else {
				slog.Warn("mcp.auth.failed", "reason", err.Error(), "host", c.Hostname())
				return false
			}
		}
		slog.Warn("mcp.auth.failed", "reason", "malformed_authorization_header", "host", c.Hostname())
		return false
	}
	_, err := s.currentUser(c)
	return err == nil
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
	return c.JSON(fiber.Map{"active": false, "revoked": true})
}
