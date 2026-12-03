package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func extractBackendEnv(raw string) map[string]string {
	env := make(map[string]string)
	var doc struct {
		Elements []struct {
			Kind  string `json:"kind"`
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"elements"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return env
	}
	for _, el := range doc.Elements {
		if el.Kind == "siteProperty" && strings.TrimSpace(el.Name) != "" {
			env[strings.TrimSpace(el.Name)] = el.Value
		}
	}
	return env
}

func (s *server) withProxyURL(st toolchain.RuntimeStatus) toolchain.RuntimeStatus {
	st.ProxyURL = "/api/runtime/" + st.ProjectID
	return st
}

func (s *server) startRuntime(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	projectID := c.Params("project")
	if !domain.ValidProjectID(projectID) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_project"})
	}
	if s.opt.Projects == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "projects_not_configured"})
	}
	proj, err := s.opt.Projects.ProjectByID(c.UserContext(), projectID)
	if errors.Is(err, domain.ErrNotFound) {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "not_found"})
	}
	if err != nil {
		return err
	}

	_, metaPath, _ := s.artifactPaths(projectID)
	if metaPath == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "no_published_artifact", "message": "Publish the backend first with 1-Click Publish."})
	}
	rawMeta, err := os.ReadFile(metaPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "no_published_artifact", "message": "Publish the backend first with 1-Click Publish."})
		}
		return err
	}
	var art codegenArtifact
	if err := json.Unmarshal(rawMeta, &art); err != nil || len(art.Files) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "no_published_artifact", "message": "Published artifact has no files."})
	}

	st, err := s.opt.Sandbox.StartRuntime(c.UserContext(), projectID, toolchain.RuntimeStartRequest{
		Stack: proj.StackID,
		Files: art.Files,
		Env:   extractBackendEnv(proj.Data),
	})
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(s.withProxyURL(st))
}

func (s *server) stopRuntime(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	projectID := c.Params("project")
	if !domain.ValidProjectID(projectID) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_project"})
	}
	st, err := s.opt.Sandbox.StopRuntime(c.UserContext(), projectID)
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(s.withProxyURL(st))
}

func (s *server) getRuntimeStatus(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	projectID := c.Params("project")
	if !domain.ValidProjectID(projectID) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_project"})
	}
	st, err := s.opt.Sandbox.RuntimeStatus(c.UserContext(), projectID)
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(s.withProxyURL(st))
}

func (s *server) listRuntimeStatuses(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	items, err := s.opt.Sandbox.ListRuntimeStatuses(c.UserContext())
	if err != nil {
		return sandboxProblem(c, err)
	}
	for i := range items {
		items[i] = s.withProxyURL(items[i])
	}
	return c.JSON(items)
}

func (s *server) proxyRuntime(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	projectID := c.Params("project")
	if !domain.ValidProjectID(projectID) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_project"})
	}
	tail := "/" + strings.TrimPrefix(c.Params("*"), "/")
	hdrs := make(http.Header)
	c.Request().Header.VisitAll(func(k, v []byte) {
		hdrs.Add(string(k), string(v))
	})
	resp, err := s.opt.Sandbox.ProxyRuntime(
		c.UserContext(),
		projectID,
		c.Method(),
		tail,
		string(c.Request().URI().QueryString()),
		hdrs,
		c.Body(),
	)
	if err != nil {
		return sandboxProblem(c, err)
	}
	defer resp.Body.Close()

	for k, vals := range resp.Header {
		if strings.EqualFold(k, "Content-Length") || strings.EqualFold(k, "Transfer-Encoding") {
			continue
		}
		for _, v := range vals {
			c.Response().Header.Add(k, v)
		}
	}
	c.Status(resp.StatusCode)
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	return c.Send(body)
}

const previewShellHTML = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>UI/UX Live Preview</title>
    <style>
      html, body { margin: 0; padding: 0; width: 100%; height: 100%; overflow: hidden; background: #ffffff; }
      #frame { width: 100%; height: 100%; border: 0; display: block; }
    </style>
  </head>
  <body>
    <iframe id="frame" title="UI/UX Live Preview"></iframe>
    <script>
      (function () {
        var frame = document.getElementById("frame");
        frame.addEventListener("load", function () {
          try {
            var doc = frame.contentDocument;
            if (!doc) return;
            doc.addEventListener("click", function (event) {
              var link = event.target && event.target.closest ? event.target.closest("a[href]") : null;
              if (!link) return;
              var href = link.getAttribute("href") || "";
              if (!href || href.startsWith("#") || /^(https?:|mailto:|tel:|javascript:)/i.test(href)) return;
              event.preventDefault();
              if (window.parent && window.parent !== window) {
                window.parent.postMessage({ type: "preview-navigate", href: href }, window.location.origin);
              }
            });
          } catch (_) {}
        });
        window.addEventListener("message", function (event) {
          if (event.origin !== window.location.origin) return;
          var data = event.data;
          if (!data || data.type !== "render" || typeof data.html !== "string") return;
          frame.srcdoc = data.html;
        });
        if (window.parent && window.parent !== window) {
          window.parent.postMessage({ type: "preview-shell-ready" }, window.location.origin);
        }
      })();
    </script>
  </body>
</html>
`

func (s *server) servePreviewShell(c *fiber.Ctx) error {
	c.Set("Content-Type", "text/html; charset=utf-8")
	return c.SendString(previewShellHTML)
}
