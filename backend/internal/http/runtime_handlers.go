package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen/ir"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

const (
	maxRuntimeProxyRequestBodyBytes  = 16 << 20
	maxRuntimeProxyResponseBodyBytes = 64 << 20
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
	proj, _, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	projectID := proj.ID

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
	p, _, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	st, err := s.opt.Sandbox.StopRuntime(c.UserContext(), p.ID)
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(s.withProxyURL(st))
}

func (s *server) getRuntimeStatus(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	st, err := s.opt.Sandbox.RuntimeStatus(c.UserContext(), p.ID)
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(s.withProxyURL(st))
}

func (s *server) listRuntimeStatuses(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.opt.Projects == nil {
		return c.JSON([]any{})
	}
	projects, err := s.opt.Projects.ListProjects(c.UserContext())
	if err != nil {
		return err
	}
	allowed := make(map[string]bool, len(projects))
	for i := range projects {
		if canAccessProject(user, &projects[i]) {
			allowed[projects[i].ID] = true
		}
	}
	items, err := s.opt.Sandbox.ListRuntimeStatuses(c.UserContext())
	if err != nil {
		return sandboxProblem(c, err)
	}
	out := make([]any, 0, len(items))
	for i := range items {
		if !allowed[items[i].ProjectID] {
			continue
		}
		items[i] = s.withProxyURL(items[i])
		// Instance-wide listing never returns generated-app logs; callers use
		// the project-scoped status endpoint for authorized log details.
		items[i].Logs = nil
		out = append(out, items[i])
	}
	return c.JSON(out)
}

type cancelOnCloseReadCloser struct {
	rc        io.ReadCloser
	cancel    context.CancelFunc
	remaining int64
}

func (b *cancelOnCloseReadCloser) Read(p []byte) (int, error) {
	if b.remaining <= 0 {
		return 0, errors.New("runtime proxy response exceeded size limit")
	}
	if int64(len(p)) > b.remaining {
		p = p[:b.remaining]
	}
	n, err := b.rc.Read(p)
	b.remaining -= int64(n)
	if b.remaining == 0 {
		// Probe for an additional byte so exact-limit responses still EOF cleanly.
		var extra [1]byte
		m, probeErr := b.rc.Read(extra[:])
		if m > 0 {
			b.cancel()
			_ = b.rc.Close()
			return 0, errors.New("runtime proxy response exceeded size limit")
		}
		if probeErr != nil && !errors.Is(probeErr, io.EOF) {
			b.cancel()
			_ = b.rc.Close()
			return n, probeErr
		}
		if n > 0 {
			return n, nil
		}
		return 0, io.EOF
	}
	return n, err
}

func (b *cancelOnCloseReadCloser) Close() error {
	b.cancel()
	return b.rc.Close()
}

func (s *server) proxyRuntime(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedProject(c)
	if !ok {
		return err
	}
	projectID := p.ID
	tail := "/" + strings.TrimPrefix(c.Params("*"), "/")
	body := c.Body()
	if len(body) > maxRuntimeProxyRequestBodyBytes {
		return writeProblem(c, fiber.StatusRequestEntityTooLarge, "runtime_request_too_large", "Runtime proxy request body exceeds the configured limit.")
	}
	hdrs := make(http.Header)
	for k, v := range c.Request().Header.All() {
		hdrs.Add(string(k), string(v))
	}
	upstreamCtx, cancel := context.WithCancel(c.UserContext())
	resp, err := s.opt.Sandbox.ProxyRuntime(
		upstreamCtx,
		projectID,
		c.Method(),
		tail,
		string(c.Request().URI().QueryString()),
		filterRuntimeRequestHeaders(hdrs),
		body,
	)
	if err != nil {
		cancel()
		return sandboxProblem(c, err)
	}
	if resp.ContentLength > maxRuntimeProxyResponseBodyBytes {
		cancel()
		_ = resp.Body.Close()
		return writeProblem(c, fiber.StatusBadGateway, "runtime_response_too_large", "Runtime response exceeds the configured size limit.")
	}
	for k, vals := range filterRuntimeResponseHeaders(resp.Header, projectID, s.opt.SecureCookies) {
		for _, v := range vals {
			c.Response().Header.Add(k, v)
		}
	}
	// Workspace API responses are never shared-cacheable; generated backends
	// cannot relax this via their own Cache-Control header.
	c.Set("Cache-Control", "no-store")
	c.Status(resp.StatusCode)
	stream := &cancelOnCloseReadCloser{rc: resp.Body, cancel: cancel, remaining: maxRuntimeProxyResponseBodyBytes}
	streamSize := int(resp.ContentLength)
	if streamSize <= 0 {
		// Unknown/chunked or omitted Content-Length: stream until EOF while enforcing the bound.
		streamSize = -1
	}
	if err := c.SendStream(stream, streamSize); err != nil {
		_ = stream.Close()
		return err
	}
	return nil
}
