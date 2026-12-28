package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/mcpserver"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/publish"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func (s *server) publishService() *publish.Service {
	return publish.NewService(publish.Dependencies{
		Projects:    s.opt.Projects,
		Migrations:  s.opt.Migrations,
		Sandbox:     s.opt.Sandbox,
		ProjectsDir: s.opt.ProjectsDir,
		AssetsDir:   s.projectAssetsDir,
	})
}

func (s *server) listToolchains(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	var items []toolchain.Item
	var err error
	if c.Query("recheck") == "1" {
		items, err = s.opt.Sandbox.RecheckToolchains(c.UserContext())
	} else {
		items, err = s.opt.Sandbox.ListToolchains(c.UserContext())
	}
	if err != nil {
		return sandboxProblem(c, err)
	}
	return c.JSON(items)
}

func (s *server) installToolchain(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	var req toolchain.InstallToolchainRequest
	if len(bytes.TrimSpace(c.Body())) > 0 {
		if err := json.Unmarshal(c.Body(), &req); err != nil {
			return writeProblem(c, fiber.StatusBadRequest, "invalid_request", "Invalid toolchain install request body.")
		}
	}
	item, err := s.opt.Sandbox.InstallToolchain(dependency.WithActor(c.UserContext(), user.ID), c.Params("stack"), req.Profiles...)
	if err != nil {
		return sandboxProblem(c, err)
	}
	slog.Info("toolchain installed", "user", user.Email, "stack", item.Stack, "version", item.Installed, "profiles", item.Profiles)
	return c.JSON(item)
}

func (s *server) runCodegen(c *fiber.Ctx) error {
	user, ok, err := s.requireUser(c)
	if !ok {
		return err
	}
	if s.opt.Projects == nil {
		return writeProblem(c, fiber.StatusServiceUnavailable, "projects_not_configured", "Projects are not configured on this server.")
	}
	projectID := c.Params("project")
	if !domain.ValidProjectID(projectID) {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_project", "Invalid project identifier.")
	}
	if s.opt.Projects != nil {
		if proj, pErr := s.opt.Projects.ProjectByID(c.UserContext(), projectID); pErr == nil {
			if !canAccessProject(user, proj) {
				return writeProblem(c, fiber.StatusForbidden, "project_access_denied", "You do not have permission to access this project.")
			}
			var ver int64 = 1
			if doc, dErr := studio.ParseDocument(proj.Data); dErr == nil {
				ver = studio.VersionOf(doc)
			}
			if admitted, aErr := s.admitAgentRESTMutation(c, user, proj.ID, "", proj.AuthoringMode, strconv.FormatInt(ver, 10)); !admitted {
				return aErr
			}
		}
	}

	var bind publish.BindRequest
	if len(bytes.TrimSpace(c.Body())) > 0 {
		_ = json.Unmarshal(c.Body(), &bind)
	}

	unlock := s.lockProjectPublish(projectID)
	defer unlock()

	art, err := s.publishService().Publish(c.UserContext(), publish.Request{
		ProjectID: projectID,
		AccountID: user.ID,
		Trigger:   "studio",
		Bind:      bind,
	})
	if errors.Is(err, domain.ErrNotFound) {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Project not found.")
	}
	if err != nil {
		return sandboxProblem(c, err)
	}

	switch art.ArtifactState {
	case publish.StateToolchainNotInstalled:
		return writeProblemWithExtensions(c, fiber.StatusConflict, "toolchain_not_installed", art.Message, map[string]any{"stack": "nodejs", "message": art.Message})
	case publish.StateUnsupportedStack:
		return writeProblemWithExtensions(c, fiber.StatusBadRequest, "unsupported_stack", art.Message, map[string]any{"message": art.Message})
	case publish.StateInvalidModel:
		return writeProblemWithExtensions(c, fiber.StatusBadRequest, "invalid_model", art.Message, map[string]any{"message": art.Message})
	case publish.StateRedisRequired:
		return writeProblemWithExtensions(c, fiber.StatusBadRequest, "redis_required", art.Message, map[string]any{"message": art.Message})
	case publish.StateCodegenFailed:
		slog.Error("codegen failed", append([]any{"path", c.Path(), "method", c.Method(), "project_id", projectID, "err", art.Message}, traceLogFields(c)...)...)
		return writeProblem(c, fiber.StatusInternalServerError, "codegen_failed", "Code generation failed.")
	}

	slog.Info("project codegen completed", "user", user.Email, "project", projectID, "framework", art.Framework, "ok", art.OK, "files", len(art.Files))
	return c.JSON(art)
}

// runMCPPublish executes the shared 1-Click Publish pipeline for the MCP project_verify_publish tool.
func (s *server) runMCPPublish(ctx context.Context, projectID string) (mcpserver.PublishResult, error) {
	if s.opt.Projects == nil {
		return mcpserver.PublishResult{}, errors.New("projects are not configured on this server")
	}

	unlock := s.lockProjectPublish(projectID)
	defer unlock()

	art, err := s.publishService().Publish(ctx, publish.Request{
		ProjectID: projectID,
		Trigger:   "mcp",
	})
	if err != nil {
		return mcpserver.PublishResult{}, err
	}

	steps := make([]mcpserver.PublishStep, 0, len(art.Steps))
	for _, st := range art.Steps {
		steps = append(steps, mcpserver.PublishStep{
			Name:       st.Name,
			OK:         st.OK,
			Warning:    st.Warning,
			DurationMs: st.DurationMs,
			Output:     st.Output,
		})
	}
	checks := make([]mcpserver.PublishCheckResult, 0, len(art.Checks))
	for _, ch := range art.Checks {
		checks = append(checks, mcpserver.PublishCheckResult{
			Name:   ch.Name,
			Status: string(ch.Status),
			Detail: ch.Detail,
		})
	}
	var snapDigest string
	if art.Snapshot != nil {
		snapDigest = art.Snapshot.SnapshotDigest
	}

	return mcpserver.PublishResult{
		OK:                  art.OK,
		Verified:            art.Verified,
		PublishReady:        art.PublishReady,
		Stale:               art.Stale,
		VerificationStatus:  art.VerificationStatus,
		SnapshotDigest:      snapDigest,
		ArtifactDigest:      art.ArtifactDigest,
		GeneratedFilesCount: len(art.Files),
		CoveragePercent:     art.CoveragePercent,
		CoverageWarning:     art.CoverageWarning,
		Checks:              checks,
		Steps:               steps,
		BrowserErrors:       art.BrowserErrors,
		Diagnostics:         art.Diagnostics,
		MissingAssets:       art.MissingAssets,
		Message:             art.Message,
	}, nil
}

func (s *server) getLatestCodegen(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	projectID := c.Params("project")
	if !domain.ValidProjectID(projectID) {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_project", "Invalid project identifier.")
	}
	svc := s.publishService()
	art, _, err := svc.Store().LoadLatest(c.UserContext(), projectID, svc.RevalidateFunc(projectID))
	if err != nil {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Codegen artifact not found.")
	}
	return c.JSON(art)
}

func (s *server) downloadCodegen(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	projectID := c.Params("project")
	if !domain.ValidProjectID(projectID) {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_project", "Invalid project identifier.")
	}
	zipBytes, err := s.publishService().Store().LoadZip(projectID)
	if err != nil {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Codegen archive not found.")
	}
	c.Set("Content-Type", "application/zip")
	c.Set("Content-Disposition", `attachment; filename="`+projectID+`-source.zip"`)
	return c.Send(zipBytes)
}

func (s *server) runGeneratedTests(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	projectID := c.Params("project")
	if !domain.ValidProjectID(projectID) {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_project", "Invalid project identifier.")
	}
	store := s.publishService().Store()
	manifestPath, sourceDir := store.CurrentSourcePaths(projectID)
	if manifestPath == "" {
		msg := "Generated source code not found. Run 1-Click Publish first before running unit tests."
		return writeProblemWithExtensions(c, fiber.StatusConflict, "code_not_generated", msg, map[string]any{"message": msg})
	}
	rawManifest, err := os.ReadFile(manifestPath)
	if err != nil {
		msg := "Generated source code not found. Run 1-Click Publish first before running unit tests."
		return writeProblemWithExtensions(c, fiber.StatusConflict, "code_not_generated", msg, map[string]any{"message": msg})
	}
	var manifest codegen.SyncManifest
	if err := json.Unmarshal(rawManifest, &manifest); err != nil || len(manifest.Files) == 0 {
		msg := "Generated source code not found. Run 1-Click Publish first before running unit tests."
		return writeProblemWithExtensions(c, fiber.StatusConflict, "code_not_generated", msg, map[string]any{"message": msg})
	}

	files := make([]toolchain.File, 0, len(manifest.Files))
	for _, entry := range manifest.Files {
		diskPath := filepath.Join(sourceDir, filepath.FromSlash(entry.Path))
		contentBytes, readErr := os.ReadFile(diskPath)
		if readErr != nil {
			msg := "Generated source files are incomplete on disk. Run 1-Click Publish to regenerate."
			return writeProblemWithExtensions(c, fiber.StatusConflict, "code_not_generated", msg, map[string]any{"message": msg})
		}
		file := toolchain.File{Path: entry.Path, Content: string(contentBytes)}
		if !utf8.Valid(contentBytes) {
			// An image or a font, read back from disk: it travels as base64, since JSON cannot hold raw bytes.
			file = toolchain.File{Path: entry.Path, Content: base64.StdEncoding.EncodeToString(contentBytes), Encoding: "base64"}
		}
		files = append(files, file)
	}

	var req struct {
		SuiteIDs []string `json:"suiteIds"`
		CaseID   string   `json:"caseId"`
	}
	if len(c.Body()) > 0 {
		_ = c.BodyParser(&req)
	}

	var nameRegex string
	if strings.TrimSpace(req.CaseID) != "" {
		nameRegex = `\[case:` + regexpQuoteMeta(strings.TrimSpace(req.CaseID)) + `\]`
	} else if len(req.SuiteIDs) > 0 {
		parts := make([]string, 0, len(req.SuiteIDs))
		for _, id := range req.SuiteIDs {
			trimmed := strings.TrimSpace(id)
			if trimmed != "" {
				parts = append(parts, `\[suite:`+regexpQuoteMeta(trimmed)+`\]`)
			}
		}
		if len(parts) > 0 {
			nameRegex = strings.Join(parts, "|")
		}
	}

	testStack := "nodejs"
	svc := s.publishService()
	if meta, _, mErr := store.LoadLatest(c.UserContext(), projectID, svc.RevalidateFunc(projectID)); mErr == nil && (meta.Stack == "react" || meta.Stack == "nextjs") {
		testStack = meta.Stack
	}

	res, runErr := s.opt.Sandbox.RunToolchainTests(c.UserContext(), testStack, files, nameRegex)
	if errors.Is(runErr, sandbox.ErrToolchainNotInstalled) {
		msg := "Node.js toolchain is not installed in the sandbox. Run 1-Click Publish to install it."
		return writeProblemWithExtensions(c, fiber.StatusConflict, "toolchain_not_installed", msg, map[string]any{"stack": "nodejs", "message": msg})
	}
	if errors.Is(runErr, sandbox.ErrNotConfigured) {
		msg := "Sandbox test runner is not configured."
		return writeProblemWithExtensions(c, fiber.StatusServiceUnavailable, "sandbox_not_configured", msg, map[string]any{"message": msg})
	}
	if runErr != nil {
		return sandboxProblem(c, runErr)
	}
	return c.JSON(res)
}

func regexpQuoteMeta(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if strings.ContainsRune(`\.+*?()|[]{}^$`, rune(c)) {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}
