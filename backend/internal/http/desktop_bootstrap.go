package httpapi

import "github.com/gofiber/fiber/v2"

// desktopBootstrapHTML is deliberately static and inert: no scripts, styles
// from the network, forms, links, images, or privileged desktop bridge. The
// native shell loads it first, installs and verifies its navigation policy,
// and only then navigates the WebView to the real Studio origin.
const desktopBootstrapHTML = `<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Masih Awam Workspace</title></head>
<body style="margin:0;background:#0b0c0e;color:#f4f4f5;font:14px system-ui,sans-serif;display:grid;min-height:100vh;place-items:center">
<main data-mawam-bootstrap="inert"><h1 style="font-size:16px;font-weight:600;margin:0">Starting Masih Awam Workspace…</h1></main>
</body>
</html>
`

func (s *server) desktopBootstrap(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	c.Type("html", "utf-8")
	return c.Status(fiber.StatusOK).SendString(desktopBootstrapHTML)
}
