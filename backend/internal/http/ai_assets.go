package httpapi

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
)

// styleIDPattern is a style id as the assistant names them: lowercase words joined by hyphens.
var styleIDPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

const (
	maxStyleIDLength   = 60
	maxStyleImageBytes = 512 << 10
)

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

// designSystemImage serves the sample image of one visual style the assistant offers. The images are public files of
// the assistant service; the browser asks this server instead of calling that service itself. Only a plain style id
// is taken, the address it fetches is built here and never from the request, no credential is sent, and only a small
// PNG is passed on.
func (s *server) designSystemImage(c *fiber.Ctx) error {
	_, ai, ok, err := s.requireAssistant(c)
	if !ok {
		return err
	}
	id := c.Params("id")
	if len(id) > maxStyleIDLength || !styleIDPattern.MatchString(id) {
		return writeProblem(c, fiber.StatusNotFound, "image_not_found", "There is no such style image.")
	}
	ctx, cancel := context.WithTimeout(c.UserContext(), 10*time.Second)
	defer cancel()
	resp, err := ai.client.Public(ctx, "/assets/design-systems/"+id+".png")
	if err != nil {
		return assistantProblem(c, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return writeProblem(c, fiber.StatusNotFound, "image_not_found", "There is no such style image.")
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxStyleImageBytes+1))
	if resp.StatusCode != http.StatusOK || readErr != nil || len(body) > maxStyleImageBytes ||
		!strings.HasPrefix(resp.Header.Get("Content-Type"), "image/png") || !bytes.HasPrefix(body, pngSignature) {
		slog.Warn("style image not usable", "id", id, "status", resp.StatusCode, "bytes", len(body))
		return writeProblem(c, fiber.StatusBadGateway, "assistant_unavailable", "Masih Awam did not give a usable image.")
	}
	c.Set("Content-Type", "image/png")
	c.Set("Cache-Control", "private, max-age=86400")
	c.Set("X-Content-Type-Options", "nosniff")
	return c.Send(body)
}
