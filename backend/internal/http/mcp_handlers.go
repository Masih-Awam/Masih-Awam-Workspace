package httpapi

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"
)

func (s *server) mcpHandler(c *fiber.Ctx) error {
	if !s.authenticateMCP(c) {
		c.Set("WWW-Authenticate", fmt.Sprintf("Bearer resource_metadata=%q", s.requestOrigin(c)+"/.well-known/oauth-protected-resource"))
		return writeProblem(c, fiber.StatusUnauthorized, "unauthenticated", "Authentication is required to access the MCP endpoint.")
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
			if _, err := s.svc.UserInfo(c.UserContext(), strings.TrimSpace(auth[len(prefix):])); err == nil {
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
