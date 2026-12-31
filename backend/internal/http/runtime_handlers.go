package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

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
	eof       bool
}

func (b *cancelOnCloseReadCloser) Read(p []byte) (int, error) {
	if b.eof {
		return 0, io.EOF
	}
	if b.remaining <= 0 {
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
			return 0, probeErr
		}
		b.eof = true
		return 0, io.EOF
	}
	if int64(len(p)) > b.remaining {
		p = p[:b.remaining]
	}
	n, err := b.rc.Read(p)
	b.remaining -= int64(n)
	if b.remaining == 0 && err == nil {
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
		b.eof = true
		if n > 0 {
			return n, nil
		}
		return 0, io.EOF
	}
	if errors.Is(err, io.EOF) {
		b.eof = true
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
	reqLimit := s.runtimeProxyRequestLimit
	if reqLimit <= 0 {
		reqLimit = maxRuntimeProxyRequestBodyBytes
	}
	respLimit := s.runtimeProxyResponseLimit
	if respLimit <= 0 {
		respLimit = maxRuntimeProxyResponseBodyBytes
	}
	body := c.Body()
	if int64(len(body)) > reqLimit {
		return writeProblem(c, fiber.StatusRequestEntityTooLarge, "runtime_request_too_large", "Runtime proxy request body exceeds the configured limit.")
	}
	hdrs := make(http.Header)
	for k, v := range c.Request().Header.All() {
		hdrs.Add(string(k), string(v))
	}
	timeout := s.runtimeProxyUpstreamTimeout
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	upstreamCtx, cancel := context.WithTimeout(c.UserContext(), timeout)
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
		deadline := errors.Is(err, context.DeadlineExceeded) || errors.Is(upstreamCtx.Err(), context.DeadlineExceeded)
		cancel()
		if deadline {
			return writeProblem(c, fiber.StatusGatewayTimeout, "runtime_upstream_timeout", "Runtime upstream response timed out.")
		}
		return sandboxProblem(c, err)
	}
	if resp.ContentLength > respLimit {
		cancel()
		_ = resp.Body.Close()
		return writeProblem(c, fiber.StatusBadGateway, "runtime_response_too_large", "Runtime response exceeds the configured size limit.")
	}
	applyHeaders := func() {
		for k, vals := range filterRuntimeResponseHeaders(resp.Header, projectID, s.opt.SecureCookies) {
			for _, v := range vals {
				c.Response().Header.Add(k, v)
			}
		}
		// Workspace API responses are never shared-cacheable; generated backends
		// cannot relax this via their own Cache-Control header.
		c.Set("Cache-Control", "no-store")
	}
	if c.Method() == http.MethodHead {
		applyHeaders()
		if resp.ContentLength >= 0 {
			c.Set("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
		}
		_ = resp.Body.Close()
		cancel()
		return c.Status(resp.StatusCode).Send(nil)
	}
	var spillFile *os.File
	bodyReader := io.ReadCloser(resp.Body)
	streamSize := resp.ContentLength
	if streamSize <= 0 {
		// Unknown/chunked or omitted Content-Length: buffer bounded bytes to a temporary
		// file first so exact/oversized/incomplete responses get a deterministic status
		// instead of a partially written success response.
		tmp, err := os.CreateTemp("", "mawam-runtime-proxy-*")
		if err != nil {
			_ = resp.Body.Close()
			cancel()
			return writeProblem(c, fiber.StatusBadGateway, "runtime_proxy_error", "Runtime proxy response could not be buffered.")
		}
		spillFile = tmp
		written, copyErr := io.Copy(tmp, io.LimitReader(resp.Body, respLimit+1))
		_ = resp.Body.Close()
		cleanupTmp := func() {
			name := tmp.Name()
			_ = tmp.Close()
			_ = os.Remove(name)
		}
		if copyErr != nil {
			cleanupTmp()
			deadline := errors.Is(copyErr, context.DeadlineExceeded) || errors.Is(upstreamCtx.Err(), context.DeadlineExceeded)
			cancel()
			if deadline {
				return writeProblem(c, fiber.StatusGatewayTimeout, "runtime_upstream_timeout", "Runtime upstream response timed out.")
			}
			return writeProblem(c, fiber.StatusBadGateway, "runtime_upstream_incomplete", "Runtime upstream response ended unexpectedly.")
		}
		if written > respLimit {
			cleanupTmp()
			cancel()
			return writeProblem(c, fiber.StatusBadGateway, "runtime_response_too_large", "Runtime response exceeds the configured size limit.")
		}
		if _, err := tmp.Seek(0, io.SeekStart); err != nil {
			cleanupTmp()
			cancel()
			return writeProblem(c, fiber.StatusBadGateway, "runtime_proxy_error", "Runtime proxy response could not be read.")
		}
		cancel()
		bodyReader = tmp
		streamSize = written
	}
	applyHeaders()
	c.Status(resp.StatusCode)
	if spillFile != nil {
		file := spillFile
		c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
			name := file.Name()
			defer func() {
				_ = file.Close()
				_ = os.Remove(name)
				cancel()
			}()
			if _, err := io.Copy(w, file); err != nil {
				return
			}
			_ = w.Flush()
		})
		return nil
	}
	stream := &cancelOnCloseReadCloser{rc: bodyReader, cancel: cancel, remaining: respLimit}
	if err := c.SendStream(stream, int(streamSize)); err != nil {
		_ = stream.Close()
		return err
	}
	return nil
}
