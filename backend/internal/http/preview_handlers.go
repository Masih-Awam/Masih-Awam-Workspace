package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
)

func previewBrokerError(c *fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, execbroker.ErrPreviewNotRunning):
		return writeProblem(c, fiber.StatusNotFound, "preview_not_running", err.Error())
	case errors.Is(err, execbroker.ErrPreviewStale):
		return writeProblem(c, fiber.StatusConflict, "preview_stale", err.Error())
	case errors.Is(err, execbroker.ErrPreviewBlocked):
		return writeProblem(c, fiber.StatusForbidden, "preview_blocked", err.Error())
	case errors.Is(err, execbroker.ErrPreviewRedirectBlocked):
		return writeProblem(c, fiber.StatusBadGateway, "preview_redirect_blocked", err.Error())
	case errors.Is(err, execbroker.ErrPreviewRequestTooLarge):
		return writeProblem(c, fiber.StatusRequestEntityTooLarge, "preview_request_too_large", "Preview request body exceeds the proxy limit.")
	case errors.Is(err, execbroker.ErrPreviewResponseTooLarge):
		return writeProblem(c, fiber.StatusBadGateway, "preview_response_too_large", "Preview response exceeds the proxy limit.")
	case errors.Is(err, execbroker.ErrAnnotationNotFound):
		return writeProblem(c, fiber.StatusNotFound, "annotation_not_found", err.Error())
	case errors.Is(err, execbroker.ErrNoOpenAPISpec):
		return writeProblem(c, fiber.StatusNotFound, "openapi_not_applicable", err.Error())
	case errors.Is(err, execbroker.ErrInvalidOpenAPISpec), errors.Is(err, execbroker.ErrInvalidWorkloadDescriptor):
		return writeProblem(c, fiber.StatusUnprocessableEntity, "invalid_workload_spec", err.Error())
	case errors.Is(err, execbroker.ErrMediaNotFound):
		return writeProblem(c, fiber.StatusNotFound, "media_not_found", err.Error())
	case errors.Is(err, execbroker.ErrMediaEngineBlocked):
		return writeProblem(c, fiber.StatusForbidden, "media_engine_blocked", err.Error())
	case errors.Is(err, execbroker.ErrArtifactNotFound):
		return writeProblem(c, fiber.StatusNotFound, "artifact_not_found", err.Error())
	case errors.Is(err, execbroker.ErrArtifactInvalid), errors.Is(err, execbroker.ErrArtifactPathRejected), errors.Is(err, execbroker.ErrArtifactOutputMissing):
		return writeProblem(c, fiber.StatusUnprocessableEntity, "artifact_invalid", err.Error())
	case errors.Is(err, execbroker.ErrArtifactQuotaExceeded):
		return writeProblem(c, fiber.StatusRequestEntityTooLarge, "artifact_quota_exceeded", err.Error())
	case errors.Is(err, execbroker.ErrInvalidTimeline):
		return writeProblem(c, fiber.StatusUnprocessableEntity, "invalid_timeline", err.Error())
	default:
		return execBrokerError(c, err)
	}
}

func (s *server) getIDEWorkload(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	desc, err := execbroker.DescribeWorkload(c.UserContext(), s.sourceFiles, p.ID)
	if err != nil {
		if errors.Is(err, execbroker.ErrInvalidWorkloadDescriptor) {
			return previewBrokerError(c, err)
		}
		return sourceFilesError(c, err)
	}
	return c.JSON(desc)
}

func (s *server) startIDEPreview(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.previewMgr == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "preview_unavailable", "Preview manager is not configured.")
	}
	var body struct {
		GrantID string `json:"grantId,omitempty"`
	}
	if len(c.Body()) > 0 {
		_ = json.Unmarshal(c.Body(), &body)
	}
	st, err := s.previewMgr.Start(c.UserContext(), p.ID, user.ID, "session:"+user.ID, body.GrantID, true)
	if err != nil {
		return previewBrokerError(c, err)
	}
	return c.JSON(st)
}

func (s *server) stopIDEPreview(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.previewMgr == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "preview_unavailable", "Preview manager is not configured.")
	}
	if err := s.previewMgr.Stop(p.ID, user.ID, "session:"+user.ID, true); err != nil {
		return previewBrokerError(c, err)
	}
	return c.JSON(fiber.Map{"projectId": p.ID, "stopped": true})
}

func (s *server) getIDEPreviewStatus(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.previewMgr == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "preview_unavailable", "Preview manager is not configured.")
	}
	st, err := s.previewMgr.Status(c.UserContext(), p.ID)
	if err != nil {
		return previewBrokerError(c, err)
	}
	return c.JSON(st)
}

func (s *server) getIDEPreviewLogs(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.previewMgr == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "preview_unavailable", "Preview manager is not configured.")
	}
	offset, _ := strconv.Atoi(c.Query("offset"))
	logs, nextOffset, truncated, err := s.previewMgr.Logs(p.ID, offset)
	if err != nil {
		return previewBrokerError(c, err)
	}
	return c.JSON(fiber.Map{
		"projectId":  p.ID,
		"logs":       logs,
		"nextOffset": nextOffset,
		"truncated":  truncated,
	})
}

func (s *server) proxyIDEPreview(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.previewMgr == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "preview_unavailable", "Preview manager is not configured.")
	}
	relPath := "/" + strings.TrimPrefix(c.Params("*"), "/")
	rawQuery := string(c.Request().URI().QueryString())
	resp, err := s.previewMgr.ProxyHTTPForOrigin(c.UserContext(), p.ID, c.Method(), relPath, rawQuery, c.Body(), c.Get("Content-Type"), s.canonicalOrigin(c))
	if err != nil {
		return previewBrokerError(c, err)
	}
	if resp.ContentType != "" {
		c.Set("Content-Type", resp.ContentType)
	}
	c.Set("Content-Security-Policy", execbroker.PreviewCSPHeader)
	c.Set("X-Frame-Options", "SAMEORIGIN")
	c.Set("Cross-Origin-Opener-Policy", "same-origin")
	c.Set("Cross-Origin-Resource-Policy", "same-origin")
	c.Set("Referrer-Policy", "no-referrer")
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Cache-Control", "no-store")
	return c.Status(resp.StatusCode).Send(resp.Body)
}

func (s *server) requestIDEPreviewAPI(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.previewMgr == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "preview_unavailable", "Preview manager is not configured.")
	}
	var body struct {
		Method string `json:"method"`
		Path   string `json:"path"`
		Body   string `json:"body,omitempty"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid preview API request payload.")
	}
	method := strings.ToUpper(strings.TrimSpace(body.Method))
	if method == "" {
		method = http.MethodGet
	}
	if method != http.MethodGet && method != http.MethodHead && method != http.MethodPost {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Only GET, HEAD, and POST preview requests are allowed.")
	}
	relPath := strings.TrimSpace(body.Path)
	if relPath == "" {
		relPath = "/"
	}
	resp, err := s.previewMgr.ProxyHTTP(c.UserContext(), p.ID, method, relPath, "", []byte(body.Body), "application/json")
	if err != nil {
		return previewBrokerError(c, err)
	}
	return c.JSON(fiber.Map{
		"statusCode":  resp.StatusCode,
		"contentType": resp.ContentType,
		"body":        string(resp.Body),
	})
}

func (s *server) listIDEAnnotations(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.annotations == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "annotations_unavailable", "Annotation store is not configured.")
	}
	items, err := s.annotations.List(c.UserContext(), p.ID, c.Query("status"))
	if err != nil {
		return previewBrokerError(c, err)
	}
	return c.JSON(fiber.Map{"projectId": p.ID, "annotations": items})
}

func (s *server) createIDEAnnotation(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.annotations == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "annotations_unavailable", "Annotation store is not configured.")
	}
	var req execbroker.CreateAnnotationRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid annotation payload.")
	}
	req.ProjectID = p.ID
	// Bind revision and digest server-side; dom_pick requires an active running preview.
	var boundRev int64
	var boundDigest string
	var previewRunning bool
	if s.previewMgr != nil {
		if st, sErr := s.previewMgr.Status(c.UserContext(), p.ID); sErr == nil && st.Running && st.Revision > 0 {
			previewRunning = true
			boundRev = st.Revision
			boundDigest = st.TreeDigest
		}
	}
	if strings.EqualFold(strings.TrimSpace(req.CaptureSource), "dom_pick") && !previewRunning {
		return writeProblem(c, fiber.StatusBadRequest, "preview_not_running", "DOM element capture requires an active running preview.")
	}
	if boundRev <= 0 {
		tree, tErr := s.sourceFiles.Tree(c.UserContext(), p.ID)
		if tErr != nil {
			return sourceFilesError(c, tErr)
		}
		boundRev = tree.Revision
		boundDigest = tree.TreeDigest
	}
	req.Revision = boundRev
	req.TreeDigest = boundDigest

	item, err := s.annotations.Create(c.UserContext(), user.ID, req)
	if err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", err.Error())
	}
	return c.Status(fiber.StatusCreated).JSON(item)
}

func (s *server) updateIDEAnnotation(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.annotations == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "annotations_unavailable", "Annotation store is not configured.")
	}
	var req execbroker.UpdateAnnotationRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid annotation update payload.")
	}
	if strings.EqualFold(strings.TrimSpace(req.Status), "resolved") {
		tree, tErr := s.sourceFiles.Tree(c.UserContext(), p.ID)
		if tErr != nil {
			return sourceFilesError(c, tErr)
		}
		if req.ResolvedRevision > tree.Revision {
			return writeProblem(c, fiber.StatusBadRequest, "bad_request", "resolvedRevision exceeds latest committed revision.")
		}
	}
	item, err := s.annotations.Update(c.UserContext(), p.ID, c.Params("annotationId"), user.ID, req)
	if err != nil {
		if strings.Contains(err.Error(), "resolutionNote") || strings.Contains(err.Error(), "resolvedRevision") {
			return writeProblem(c, fiber.StatusBadRequest, "bad_request", err.Error())
		}
		return previewBrokerError(c, err)
	}
	return c.JSON(item)
}

func (s *server) getIDEOpenAPI(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	info, _, err := execbroker.InspectOpenAPI(c.UserContext(), s.sourceFiles, p.ID)
	if err != nil {
		return previewBrokerError(c, err)
	}
	return c.JSON(info)
}

func (s *server) getIDEOpenAPISpec(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	_, raw, err := execbroker.InspectOpenAPI(c.UserContext(), s.sourceFiles, p.ID)
	if err != nil {
		return previewBrokerError(c, err)
	}
	c.Set("Content-Type", "application/json; charset=utf-8")
	return c.SendString(raw)
}

func (s *server) getIDEOpenAPIDocs(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	info, raw, err := execbroker.InspectOpenAPI(c.UserContext(), s.sourceFiles, p.ID)
	if err != nil {
		return previewBrokerError(c, err)
	}
	c.Set("Content-Type", "text/html; charset=utf-8")
	c.Set("Content-Security-Policy", execbroker.ScalarDocsCSPHeader)
	c.Set("X-Content-Type-Options", "nosniff")
	return c.SendString(execbroker.RenderProjectScalarHTML(info.Title, raw))
}

func (s *server) verifyIDEOpenAPI(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	report, err := execbroker.RunOpenAPIContractCheck(c.UserContext(), s.sourceFiles, s.previewMgr, p.ID)
	if err != nil {
		return previewBrokerError(c, err)
	}
	return c.JSON(report)
}

func (s *server) inspectIDESQL(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	res, err := execbroker.InspectSQLWorkspace(c.UserContext(), s.sourceFiles, p.ID)
	if err != nil {
		return sourceFilesError(c, err)
	}
	return c.JSON(res)
}

func (s *server) queryIDESQL(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.opt.Sandbox == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "sandbox_connector_unavailable", "Read-only database inspection requires the sandboxed connector service per AGENTS.md §§5–6.")
	}
	var body struct {
		SQL     string `json:"sql"`
		MaxRows int    `json:"maxRows,omitempty"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return writeProblem(c, fiber.StatusBadRequest, "bad_request", "Invalid SQL inspection query.")
	}
	if strings.TrimSpace(body.SQL) == "" {
		return writeProblem(c, fiber.StatusBadRequest, "empty_sql", "SQL query text is required.")
	}
	res, err := s.opt.Sandbox.Data(c.UserContext(), p.ID, projectdb.DataRequest{
		Action:   projectdb.ActionQuery,
		SQL:      body.SQL,
		ReadOnly: true,
		MaxRows:  body.MaxRows,
	})
	if err != nil {
		if errors.Is(err, sandbox.ErrNotConfigured) {
			return writeProblem(c, fiber.StatusServiceUnavailable, "sandbox_connector_unavailable", "Read-only database inspection requires the sandboxed connector service per AGENTS.md §§5–6.")
		}
		return sandboxProblem(c, err)
	}
	if !res.OK {
		return writeProblem(c, fiber.StatusBadRequest, "sql_query_rejected", res.Message)
	}
	return c.JSON(res)
}

func (s *server) migrateIDESQL(c *fiber.Ctx) error {
	_, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	return execBrokerError(c, execbroker.BlockRawSQLMigration())
}

func (s *server) getIDEMedia(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.mediaMgr == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "media_unavailable", "Media manager is not configured.")
	}
	spec, renders, err := s.mediaMgr.Describe(c.UserContext(), p.ID)
	if err != nil {
		return previewBrokerError(c, err)
	}
	return c.JSON(fiber.Map{
		"projectId": p.ID,
		"spec":      spec,
		"renders":   renders,
	})
}

func (s *server) renderIDEMedia(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.mediaMgr == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "media_unavailable", "Media manager is not configured.")
	}
	var body struct {
		GrantID string `json:"grantId,omitempty"`
	}
	if len(c.Body()) > 0 {
		_ = json.Unmarshal(c.Body(), &body)
	}
	rec, err := s.mediaMgr.Render(c.UserContext(), p.ID, user.ID, "session:"+user.ID, body.GrantID, true)
	if err != nil {
		return previewBrokerError(c, err)
	}
	return c.JSON(rec)
}

func (s *server) cancelIDEMedia(c *fiber.Ctx) error {
	p, user, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.mediaMgr == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "media_unavailable", "Media manager is not configured.")
	}
	var body struct {
		RenderID string `json:"renderId"`
	}
	_ = json.Unmarshal(c.Body(), &body)
	canceled, cErr := s.mediaMgr.Cancel(p.ID, body.RenderID, user.ID, "session:"+user.ID, true)
	if cErr != nil {
		return previewBrokerError(c, cErr)
	}
	return c.JSON(fiber.Map{"projectId": p.ID, "renderId": body.RenderID, "canceled": canceled})
}

func (s *server) getIDEMediaArtifact(c *fiber.Ctx) error {
	p, _, ok, err := s.loadAuthorizedHighCodeProject(c)
	if !ok {
		return err
	}
	if s.mediaMgr == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "media_unavailable", "Media manager is not configured.")
	}
	filePath, _, err := s.mediaMgr.ArtifactPath(p.ID, c.Params("renderId"))
	if err != nil {
		return previewBrokerError(c, err)
	}
	c.Set("Content-Type", "video/mp4")
	c.Set("X-Content-Type-Options", "nosniff")
	return c.SendFile(filePath, false)
}
