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
