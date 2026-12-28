package httpapi

import (
	"crypto/subtle"

	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
)

// runtimeIdentity answers a fresh client challenge with an HMAC proof computed
// from the mode-0600 metadata secret. The secret itself is never transmitted.
func (s *server) runtimeIdentity(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	if s.opt.RuntimeIdentity == nil || s.opt.RuntimeToken == "" {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Runtime identity is not enabled.")
	}
	challenge := c.Get(launch.IdentityChallengeHeader)
	if !launch.ValidRuntimeChallenge(challenge) {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Resource not found.")
	}
	payload := *s.opt.RuntimeIdentity
	payload.Proof = launch.RuntimeIdentityProof(s.opt.RuntimeToken, challenge, payload)
	return c.JSON(payload)
}

// runtimeShutdown accepts an authenticated, challenge-bound graceful shutdown
// request. Requests without a valid proof are indistinguishable from 404.
func (s *server) runtimeShutdown(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	if s.opt.RuntimeIdentity == nil || s.opt.RuntimeToken == "" || s.opt.RuntimeShutdown == nil {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Runtime control is not enabled.")
	}
	challenge := c.Get(launch.IdentityChallengeHeader)
	provided := c.Get(launch.ShutdownProofHeader)
	if !launch.ValidRuntimeChallenge(challenge) || provided == "" {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Resource not found.")
	}
	expected := launch.RuntimeShutdownProof(s.opt.RuntimeToken, challenge, s.opt.RuntimeIdentity.InstanceID)
	if len(provided) != len(expected) || subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Resource not found.")
	}
	shutdown := s.opt.RuntimeShutdown
	c.Status(fiber.StatusAccepted)
	err := c.JSON(fiber.Map{"status": "shutting_down"})
	go func() {
		// Let the HTTP response flush before Fiber begins graceful shutdown.
		time.Sleep(25 * time.Millisecond)
		shutdown()
	}()
	return err
}
