package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func extractRuntimeEnvs(raw string) (allEnv map[string]string, publicEnv map[string]string) {
	allEnv = make(map[string]string)
	publicEnv = make(map[string]string)
	var doc struct {
		Kind     string `json:"kind"`
		Elements []struct {
			Kind       string `json:"kind"`
			Name       string `json:"name"`
			Value      string `json:"value"`
			Visibility string `json:"visibility"`
		} `json:"elements"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return allEnv, publicEnv
	}
	for _, el := range doc.Elements {
		name := strings.TrimSpace(el.Name)
		if el.Kind != "siteProperty" || name == "" {
			continue
		}
		allEnv[name] = el.Value
		if snake := strings.ToUpper(ir.ToSnake(name)); snake != "" && snake != name {
			allEnv[snake] = el.Value
		}
		if ir.NormalizeEnvVisibility(el.Visibility, name, doc.Kind) == ir.EnvVisibilityPublic {
			publicEnv[name] = el.Value
		}
	}
	return allEnv, publicEnv
}

func (s *server) withProxyURL(st toolchain.RuntimeStatus) toolchain.RuntimeStatus {
	st.ProxyURL = "/api/v1/runtime/" + st.ProjectID
	return st
}

func (s *server) startRuntime(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	projectID := c.Params("project")
	if !domain.ValidProjectID(projectID) {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_project", "Invalid project identifier.")
	}
	if s.opt.Projects == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "projects_not_configured", "Projects are not configured on this server.")
	}
	proj, err := s.opt.Projects.ProjectByID(c.UserContext(), projectID)
	if errors.Is(err, domain.ErrNotFound) {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Project not found.")
	}
	if err != nil {
		return err
	}

	svc := s.publishService()
	store := svc.Store()
	if store.BaseDir(projectID) == "" {
		msg := "Publish the backend first with 1-Click Publish."
		return writeProblemWithExtensions(c, fiber.StatusBadRequest, "no_published_artifact", msg, map[string]any{"message": msg})
	}
	var startReq struct {
		AllowHistorical bool `json:"allowHistorical"`
	}
	if len(c.Body()) > 0 {
		_ = json.Unmarshal(c.Body(), &startReq)
	}
	art, envSnap, hasBoundEnv, err := store.LoadLatestForRuntime(c.UserContext(), projectID, svc.RevalidateFunc(projectID))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			msg := "Publish the backend first with 1-Click Publish."
			return writeProblemWithExtensions(c, fiber.StatusBadRequest, "no_published_artifact", msg, map[string]any{"message": msg})
		}
		return err
	}
	if len(art.Files) == 0 {
		msg := "Published artifact has no files."
		return writeProblemWithExtensions(c, fiber.StatusBadRequest, "no_published_artifact", msg, map[string]any{"message": msg})
	}
	if !art.Verified {
		msg := "Latest artifact is not verified. Fix verification failures and run 1-Click Publish before starting runtime."
		return writeProblemWithExtensions(c, fiber.StatusConflict, "artifact_not_verified", msg, map[string]any{"message": msg, "verificationStatus": art.VerificationStatus})
	}
	if art.Stale && !startReq.AllowHistorical {
		msg := "Published artifact is stale relative to the current model or dependencies. Re-run 1-Click Publish or pass allowHistorical=true to run the previous verified generation."
		return writeProblemWithExtensions(c, fiber.StatusConflict, "artifact_stale", msg, map[string]any{"message": msg, "verificationStatus": "stale"})
	}
	if !hasBoundEnv {
		msg := "Published artifact is missing snapshot-bound runtime configuration. Re-run 1-Click Publish before starting runtime."
		return writeProblemWithExtensions(c, fiber.StatusConflict, "runtime_env_missing", msg, map[string]any{"message": msg})
	}

	stack := art.Stack
	if stack == "" {
		stack = proj.StackID
	}
	runtimeReq := toolchain.RuntimeStartRequest{
		Stack:     stack,
		Files:     art.Files,
		PublicEnv: envSnap.PublicEnv,
	}
	if stack != "react" {
		runtimeReq.Env = envSnap.AllEnv
	}
	st, err := s.opt.Sandbox.StartRuntime(c.UserContext(), projectID, runtimeReq)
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
		return writeProblem(c, fiber.StatusBadRequest, "invalid_project", "Invalid project identifier.")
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
		return writeProblem(c, fiber.StatusBadRequest, "invalid_project", "Invalid project identifier.")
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
		return writeProblem(c, fiber.StatusBadRequest, "invalid_project", "Invalid project identifier.")
	}
	tail := "/" + strings.TrimPrefix(c.Params("*"), "/")
	hdrs := make(http.Header)
	for k, v := range c.Request().Header.All() {
		hdrs.Add(string(k), string(v))
	}
	resp, err := s.opt.Sandbox.ProxyRuntime(
		c.UserContext(),
		projectID,
		c.Method(),
		tail,
		string(c.Request().URI().QueryString()),
		filterRuntimeRequestHeaders(hdrs),
		c.Body(),
	)
	if err != nil {
		return sandboxProblem(c, err)
	}
	defer func() { _ = resp.Body.Close() }()

	for k, vals := range filterRuntimeResponseHeaders(resp.Header, projectID, s.opt.SecureCookies) {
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
