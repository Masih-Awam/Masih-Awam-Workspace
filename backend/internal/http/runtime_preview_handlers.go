package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/uiux"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
)

func (s *server) servePreviewShell(c *fiber.Ctx) error {
	c.Set("Content-Type", "text/html; charset=utf-8")
	return c.SendString(previewShellHTML)
}

func (s *server) renderScreenVideo(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	projectID := c.Params("project")
	screenID := strings.TrimSpace(c.Params("screenId"))
	if !domain.ValidProjectID(projectID) || screenID == "" {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_request", "Invalid project or screen identifier.")
	}
	if s.opt.Projects == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "projects_not_configured", "Projects are not configured on this server.")
	}
	if s.opt.Sandbox == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "sandbox_not_configured", "The sandbox service is not configured.")
	}
	proj, err := s.opt.Projects.ProjectByID(c.UserContext(), projectID)
	if errors.Is(err, domain.ErrNotFound) {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Project not found.")
	}
	if err != nil {
		return err
	}

	var doc struct {
		UIUXShell string `json:"uiuxShell"`
		Elements  []struct {
			ID    string `json:"id"`
			Kind  string `json:"kind"`
			Name  string `json:"name"`
			Route string `json:"route"`
			HTML  string `json:"html"`
			Shell string `json:"shell"`
		} `json:"elements"`
	}
	if err := json.Unmarshal([]byte(proj.Data), &doc); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_project_design", "The project design JSON could not be parsed.")
	}

	var screenHTML, screenName string
	for _, el := range doc.Elements {
		if el.ID == screenID {
			screenHTML = uiux.ComposeHTML(el.Name, el.Route, el.HTML, el.Shell, doc.UIUXShell)
			screenName = el.Name
			break
		}
	}
	if strings.TrimSpace(screenHTML) == "" {
		return writeProblem(c, fiber.StatusNotFound, "screen_not_found", "Screen not found or has no HTML.")
	}

	var body struct {
		Width       int     `json:"width"`
		Height      int     `json:"height"`
		FPS         int     `json:"fps"`
		DurationS   float64 `json:"durationS"`
		Format      string  `json:"format"`
		AllScenes   bool    `json:"allScenes"`
		AudioBase64 string  `json:"audioBase64"`
		AudioExt    string  `json:"audioExt"`
	}
	if len(c.Body()) > 0 {
		if err := c.BodyParser(&body); err != nil {
			return writeProblem(c, fiber.StatusBadRequest, "invalid_body", "Invalid video render request body.")
		}
	}

	req := sandbox.VideoRenderRequest{
		HTML:        screenHTML,
		Width:       body.Width,
		Height:      body.Height,
		FPS:         body.FPS,
		DurationS:   body.DurationS,
		Format:      body.Format,
		AudioBase64: body.AudioBase64,
		AudioExt:    body.AudioExt,
	}
	if body.AllScenes {
		var scenes []sandbox.VideoSceneInput
		for _, el := range doc.Elements {
			if el.Kind != "screen" || strings.TrimSpace(el.HTML) == "" {
				continue
			}
			composed := uiux.ComposeHTML(el.Name, el.Route, el.HTML, el.Shell, doc.UIUXShell)
			scenes = append(scenes, sandbox.VideoSceneInput{
				HTML:      composed,
				DurationS: 0, // Let each scene read its own window.__mawamTimeline.duration
			})
		}
		if len(scenes) > 0 {
			req.Scenes = scenes
		}
	}

	resp, err := s.opt.Sandbox.RenderVideo(c.UserContext(), req)
	if errors.Is(err, sandbox.ErrToolchainNotInstalled) {
		return writeProblemWithExtensions(c, fiber.StatusConflict, "toolchain_not_installed", "Video renderer toolchain is not installed.", map[string]any{"stack": "video"})
	}
	if errors.Is(err, sandbox.ErrNotConfigured) || errors.Is(err, sandbox.ErrUnavailable) {
		slog.Warn("video render sandbox unavailable", append([]any{"path", c.Path(), "method", c.Method(), "project_id", projectID, "err", err}, traceLogFields(c)...)...)
		return writeProblem(c, fiber.StatusServiceUnavailable, "sandbox_unavailable", "The sandbox service is temporarily unavailable.")
	}
	if err != nil {
		slog.Error("video render failed", append([]any{"path", c.Path(), "method", c.Method(), "project_id", projectID, "err", err}, traceLogFields(c)...)...)
		return writeProblem(c, fiber.StatusBadGateway, "video_render_failed", "Video rendering failed.")
	}
	defer func() { _ = resp.Body.Close() }()

	filename := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, strings.TrimSpace(screenName))
	filename = strings.Trim(filename, "-")
	if filename == "" {
		filename = "screen"
	}
	if body.AllScenes {
		filename += "-full"
	}

	contentType := "video/mp4"
	ext := ".mp4"
	if strings.TrimSpace(body.Format) == "webm-alpha" {
		contentType = "video/webm"
		ext = ".webm"
	}

	c.Set("Content-Type", contentType)
	c.Set("Content-Disposition", `attachment; filename="`+filename+ext+`"`)
	if cl := resp.Header.Get("Content-Length"); cl != "" {
		c.Set("Content-Length", cl)
	}
	_, copyErr := io.Copy(c.Response().BodyWriter(), resp.Body)
	return copyErr
}
