package httpapi

import (
	"crypto/subtle"

	"github.com/gofiber/fiber/v2"
)

// runtimeIdentity is a token-authenticated local proof endpoint used by the
// CLI/desktop launcher to verify it is attaching to the exact runtime recorded
// in mode-0600 profile metadata, not a foreign listener or spoofed header.
func (s *server) runtimeIdentity(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	if s.opt.RuntimeIdentity == nil || s.opt.RuntimeToken == "" {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Runtime identity is not enabled.")
	}
	provided := c.Get("X-Mawam-Runtime-Token")
	if len(provided) != len(s.opt.RuntimeToken) || subtle.ConstantTimeCompare([]byte(provided), []byte(s.opt.RuntimeToken)) != 1 {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Resource not found.")
	}
	return c.JSON(s.opt.RuntimeIdentity)
}
