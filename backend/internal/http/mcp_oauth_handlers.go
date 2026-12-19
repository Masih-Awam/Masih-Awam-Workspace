package httpapi

import (
	"github.com/gofiber/fiber/v2"
)

// oauthProtectedResource serves RFC 9728 Protected Resource Metadata so Streamable HTTP
// MCP clients discover the Workspace OAuth 2.1 authorization server automatically.
func (s *server) oauthProtectedResource(c *fiber.Ctx) error {
	origin := s.requestOrigin(c)
	c.Set("Cache-Control", "public, max-age=300")
	return c.JSON(fiber.Map{
		"resource":                 origin + "/mcp",
		"authorization_servers":    []string{s.svc.Issuer()},
		"bearer_methods_supported": []string{"header"},
		"scopes_supported":         []string{"openid", "profile", "email", "offline_access"},
	})
}

// oauthAuthorizationServer serves RFC 8414 Authorization Server Metadata for MCP OAuth 2.1 clients.
func (s *server) oauthAuthorizationServer(c *fiber.Ctx) error {
	c.Set("Cache-Control", "public, max-age=300")
	return c.JSON(s.svc.OAuthAuthorizationServerMetadata())
}

type oauthRegisterRequest struct {
	ClientName   string   `json:"client_name"`
	RedirectURIs []string `json:"redirect_uris"`
}

// oauthRegisterClient handles RFC 7591 Dynamic Client Registration restricted to loopback/native URIs.
func (s *server) oauthRegisterClient(c *fiber.Ctx) error {
	var req oauthRegisterRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":             "invalid_client_metadata",
			"error_description": "Request body must be valid JSON.",
		})
	}
	client, err := s.svc.RegisterMCPClient(c.UserContext(), req.ClientName, req.RedirectURIs)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error":             "invalid_redirect_uri",
			"error_description": err.Error(),
		})
	}
	c.Set("Cache-Control", "no-store")
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"client_id":                  client.ID,
		"client_name":                client.Name,
		"redirect_uris":              client.RedirectURIs,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
}
