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
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/mcpserver"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

type codegenArtifact struct {
	// OK reports whether generation AND verification both succeeded (fail-closed:
	// unverified sandbox-skipped builds report OK=false; see Verified & VerificationStatus).
	OK                  bool                   `json:"ok"`
	Generated           bool                   `json:"generated"`
	Verified            bool                   `json:"verified"`
	VerificationStatus  string                 `json:"verificationStatus"`
	Stack               string                 `json:"stack"`
	Framework           string                 `json:"framework"`
	Steps               []toolchain.VerifyStep `json:"steps"`
	Files               []toolchain.File       `json:"files"`
	Sync                *codegen.SyncReport    `json:"sync,omitempty"`
	HasZip              bool                   `json:"hasZip"`
	GeneratedAt         time.Time              `json:"generatedAt"`
	Message             string                 `json:"message,omitempty"`
	VerificationReceipt *VerificationReceipt   `json:"verification_receipt,omitempty"`
}

func (s *server) listToolchains(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	items, err := s.opt.Sandbox.ListToolchains(c.UserContext())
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
	item, err := s.opt.Sandbox.InstallToolchain(c.UserContext(), c.Params("stack"), req.Profiles...)
	if err != nil {
		return sandboxProblem(c, err)
	}
	slog.Info("toolchain installed", "user", user.Email, "stack", item.Stack, "version", item.Installed, "profiles", item.Profiles)
	return c.JSON(item)
}

func (s *server) artifactPaths(projectID string) (dir, metaPath, zipPath string) {
	if s.opt.ProjectsDir == "" {
		return "", "", ""
	}
	dir = filepath.Join(s.opt.ProjectsDir, projectID, "published")
	return dir, filepath.Join(dir, "artifact.json"), filepath.Join(dir, "source.zip")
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
	proj, err := s.opt.Projects.ProjectByID(c.UserContext(), projectID)
	if errors.Is(err, domain.ErrNotFound) {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Project not found.")
	}
	if err != nil {
		return err
	}
	isNodeBackend := proj.Kind == "backend" && proj.StackID == "nodejs"
	isReactFrontend := proj.Kind == "frontend" && proj.StackID == "react"
	isNextFullstack := proj.Kind == "fullstack" && proj.StackID == "nextjs"
	if !isNodeBackend && !isReactFrontend && !isNextFullstack {
		msg := "Code generation currently supports Backend Node.js, Frontend React, and Full-stack Next.js projects."
		return writeProblemWithExtensions(c, fiber.StatusBadRequest, "unsupported_stack", msg, map[string]any{"message": msg})
	}

	ir, err := codegen.ParseProjectJSON(proj.ID, proj.Data)
	if err != nil {
		return writeProblemWithExtensions(c, fiber.StatusBadRequest, "invalid_model", err.Error(), map[string]any{"message": err.Error()})
	}
	if len(ir.Workflows) > 0 && !ir.RedisEnabled {
		msg := "Workflows require Redis for durable queues and SLA timers. Enable Redis in Project Settings."
		return writeProblemWithExtensions(c, fiber.StatusBadRequest, "redis_required", msg, map[string]any{"message": msg})
	}

	appendAppliedMigrations := func(journals []domain.MigrationJournal, sourceProj *domain.Project) {
		sorted := make([]domain.MigrationJournal, len(journals))
		copy(sorted, journals)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i].Version < sorted[j].Version })
		baseOffset := 0
		for _, existing := range ir.Migrations {
			if existing.Version > baseOffset {
				baseOffset = existing.Version
			}
		}
		added := 0
		for _, m := range sorted {
			if m.Status != domain.MigrationApplied {
				continue
			}
			var stmts []projectdb.Statement
			_ = json.Unmarshal([]byte(m.StatementsJSON), &stmts)
			var ups, downs []string
			for _, st := range stmts {
				if strings.TrimSpace(st.SQL) != "" {
					ups = append(ups, strings.TrimSpace(st.SQL))
				}
			}
			for i := len(stmts) - 1; i >= 0; i-- {
				if strings.TrimSpace(stmts[i].DownSQL) != "" {
					downs = append(downs, strings.TrimSpace(stmts[i].DownSQL))
				}
			}
			ver := baseOffset + m.Version
			ir.Migrations = append(ir.Migrations, codegen.IRMigration{
				Version:   ver,
				Name:      m.Summary,
				Summary:   m.Summary,
				Status:    m.Status,
				Engine:    m.Engine,
				UpSQL:     strings.Join(ups, "\n\n"),
				DownSQL:   strings.Join(downs, "\n\n"),
				CreatedAt: m.CreatedAt.UTC().Format(time.RFC3339),
			})
			added++
		}
		if added > 0 && sourceProj != nil && ir.DatabaseSourceID == "" {
			ir.DatabaseSourceID = sourceProj.ID
			ir.DatabaseSourceName = sourceProj.Name
		}
	}

	if s.opt.Migrations != nil {
		if journals, jErr := s.opt.Migrations.ListMigrations(c.UserContext(), proj.ID); jErr == nil {
			appendAppliedMigrations(journals, proj)
		}
	}

	for _, impID := range ir.ImportedProjectIDs {
		impProj, impErr := s.opt.Projects.ProjectByID(c.UserContext(), impID)
		if impErr != nil || impProj == nil || impProj.Kind != "database" {
			continue
		}
		if impIR, parseErr := codegen.ParseProjectJSON(impProj.ID, impProj.Data); parseErr == nil {
			ir.MergeDatabaseProject(impIR)
		}
		if s.opt.Migrations != nil {
			if journals, jErr := s.opt.Migrations.ListMigrations(c.UserContext(), impProj.ID); jErr == nil {
				appendAppliedMigrations(journals, impProj)
			}
		}
	}

	genStart := time.Now()
	var files []toolchain.File
	verifyStack := "nodejs"
	switch {
	case isNextFullstack:
		verifyStack = "nextjs"
		if ir.DesignSystemID != "" {
			if dsProj, dsErr := s.opt.Projects.ProjectByID(c.UserContext(), ir.DesignSystemID); dsErr == nil && dsProj != nil && dsProj.Kind == "design" {
				if dsIR, parseErr := codegen.ParseProjectJSON(dsProj.ID, dsProj.Data); parseErr == nil {
					ir.MergeDesignSystem(dsIR)
					ir.ResolveComponentWidgets()
				}
			}
		}
		if assetsDir := s.projectAssetsDir(proj.ID); assetsDir != "" {
			for i := range ir.Assets {
				if len(ir.Assets[i].Data) == 0 && ir.Assets[i].StorageKey != "" {
					if key, ok := safeAssetStorageKey(ir.Assets[i].StorageKey); ok {
						if data, rErr := os.ReadFile(filepath.Join(assetsDir, key)); rErr == nil {
							ir.Assets[i].Data = data
						}
					}
				}
			}
		}
		var fontCache string
		if s.opt.ProjectsDir != "" {
			fontCache = filepath.Join(s.opt.ProjectsDir, "_font-cache")
		}
		fontFiles := codegen.BundleReactFonts(c.UserContext(), fontCache, &ir, nil)
		files, err = codegen.GenerateNextJS(ir)
		if err == nil && len(fontFiles) > 0 {
			files = append(files, fontFiles...)
		}
	case isReactFrontend:
		verifyStack = "react"
		if ir.DesignSystemID != "" {
			if dsProj, dsErr := s.opt.Projects.ProjectByID(c.UserContext(), ir.DesignSystemID); dsErr == nil && dsProj != nil && dsProj.Kind == "design" {
				if dsIR, parseErr := codegen.ParseProjectJSON(dsProj.ID, dsProj.Data); parseErr == nil {
					ir.MergeDesignSystem(dsIR)
					ir.ResolveComponentWidgets()
				}
			}
		}
		if assetsDir := s.projectAssetsDir(proj.ID); assetsDir != "" {
			for i := range ir.Assets {
				if len(ir.Assets[i].Data) == 0 && ir.Assets[i].StorageKey != "" {
					if key, ok := safeAssetStorageKey(ir.Assets[i].StorageKey); ok {
						if data, rErr := os.ReadFile(filepath.Join(assetsDir, key)); rErr == nil {
							ir.Assets[i].Data = data
						}
					}
				}
			}
		}
		var fontCache string
		if s.opt.ProjectsDir != "" {
			fontCache = filepath.Join(s.opt.ProjectsDir, "_font-cache")
		}
		fontFiles := codegen.BundleReactFonts(c.UserContext(), fontCache, &ir, nil)
		files, err = codegen.GenerateReact(ir)
		if err == nil && len(fontFiles) > 0 {
			files = append(files, fontFiles...)
		}
	default:
		files, err = codegen.GenerateNodeJS(ir)
	}
	if err != nil {
		slog.Error("codegen failed", append([]any{"path", c.Path(), "method", c.Method(), "project_id", projectID, "err", err}, traceLogFields(c)...)...)
		return writeProblem(c, fiber.StatusInternalServerError, "codegen_failed", "Code generation failed.")
	}
	genStep := toolchain.VerifyStep{
		Name:       "Generate IR & Code",
		OK:         true,
		DurationMs: time.Since(genStart).Milliseconds(),
		Output:     ir.StackID + " / " + ir.FrameworkID,
	}

	var verifyRes toolchain.VerifyResult
	verificationStatus := "failed"
	{
		var verifyErr error
		var routes []string
		if isReactFrontend || isNextFullstack {
			routes = publishPreviewRoutes(ir, isNextFullstack)
		}
		verifyRes, verifyErr = s.opt.Sandbox.VerifyToolchain(c.UserContext(), verifyStack, files, routes)
		if errors.Is(verifyErr, sandbox.ErrToolchainNotInstalled) {
			msg := "Node.js toolchain is not installed in the sandbox. Click Install Node.js to format, lint, typecheck, and run unit tests."
			return writeProblemWithExtensions(c, fiber.StatusConflict, "toolchain_not_installed", msg, map[string]any{"stack": "nodejs", "message": msg})
		}
		if errors.Is(verifyErr, sandbox.ErrNotConfigured) {
			// Fail-closed verification state: code was generated, but sandbox verification
			// did not run, so it must NOT be surfaced as OK/verified.
			verifyRes = toolchain.VerifyResult{
				OK:      false,
				Files:   files,
				Message: "Generated code (unverified: sandbox not configured).",
			}
			verificationStatus = "unverified"
		} else if verifyErr != nil {
			return sandboxProblem(c, verifyErr)
		} else if verifyRes.OK {
			verificationStatus = "verified"
		}
	}

	covStep, _, _ := buildCoverageVerifyStep(ir, verifyRes)
	allSteps := append([]toolchain.VerifyStep{genStep}, verifyRes.Steps...)
	allSteps = append(allSteps, covStep)
	finalFiles := verifyRes.Files
	if len(finalFiles) == 0 {
		finalFiles = files
	}

	zipBytes, err := codegen.BuildZIP(finalFiles)
	if err != nil {
		slog.Error("codegen zip failed", append([]any{"path", c.Path(), "method", c.Method(), "project_id", projectID, "err", err}, traceLogFields(c)...)...)
		return writeProblem(c, fiber.StatusInternalServerError, "zip_failed", "Failed to package generated code archive.")
	}

	var syncReport *codegen.SyncReport
	if dir, _, _ := s.artifactPaths(projectID); dir != "" {
		if sr, syncErr := codegen.SyncDirectory(filepath.Join(dir, "source"), filepath.Join(dir, "manifest.json"), finalFiles); syncErr == nil {
			syncReport = &sr
		}
	}

	artifact := codegenArtifact{
		OK:                 verifyRes.OK,
		Generated:          true,
		Verified:           verificationStatus == "verified",
		VerificationStatus: verificationStatus,
		Stack:              ir.StackID,
		Framework:          ir.FrameworkID,
		Steps:              allSteps,
		Files:              finalFiles,
		Sync:               syncReport,
		HasZip:             len(zipBytes) > 0,
		GeneratedAt:        time.Now().UTC(),
		Message:            verifyRes.Message,
	}

	{
		var bind struct {
			ContractRevision int      `json:"contract_revision"`
			ContractDigest   string   `json:"contract_digest"`
			BaseRevision     string   `json:"base_revision"`
			CandidateDigest  string   `json:"candidate_digest"`
			GenerationRunID  string   `json:"generation_run_id"`
			RequirementIDs   []string `json:"requirement_ids"`
		}
		if len(c.Body()) > 0 {
			_ = json.Unmarshal(c.Body(), &bind)
		}
		accountID := user.ID
		appliedRev := proj.ID
		var compilerDiagnostics, browserErrors, viewports []string
		testsPassed := verificationStatus == "verified"
		browserVerified := false
		for _, step := range verifyRes.Steps {
			lower := strings.ToLower(step.Name)
			if !step.OK {
				if strings.Contains(lower, "playwright") || strings.Contains(lower, "e2e") || strings.Contains(lower, "browser") {
					browserErrors = append(browserErrors, step.Name+": "+strings.TrimSpace(step.Output))
				} else {
					compilerDiagnostics = append(compilerDiagnostics, step.Name+": "+strings.TrimSpace(step.Output))
				}
				if strings.Contains(lower, "test") || strings.Contains(lower, "vitest") {
					testsPassed = false
				}
			}
		}
		// Browser evidence comes only from the headless render the sandbox actually ran, never from a step name.
		if b := verifyRes.Browser; b != nil {
			browserVerified = b.OK && len(b.Viewports) > 0
			viewports = b.Viewports
			browserErrors = append(browserErrors, b.Errors...)
		}
		var exactCoverage *ExactCoverageEvidence
		meaningfulAssertions := 0
		if isReactFrontend {
			exactCoverage, meaningfulAssertions = measuredExactCoverage(ir, verifyRes)
		}
		// Coverage and assertions are what the generated tests measured in the sandbox, never declared counts.
		receipt := BuildServerVerifiedReceipt(ServerReceiptInput{
			AccountID:            accountID,
			ProjectID:            proj.ID,
			ContractRevision:     bind.ContractRevision,
			ContractDigest:       bind.ContractDigest,
			BaseRevision:         bind.BaseRevision,
			AppliedRevision:      appliedRev,
			CandidateDigest:      bind.CandidateDigest,
			GenerationRunID:      bind.GenerationRunID,
			RunID:                uuid.NewString(),
			IssuedAt:             time.Now().UTC().Format(time.RFC3339),
			Verified:             verificationStatus == "verified",
			ToolchainAvailable:   verificationStatus != "unverified",
			CompilerDiagnostics:  compilerDiagnostics,
			TestsPassed:          testsPassed,
			ExactCoverage:        exactCoverage,
			MeaningfulAssertions: meaningfulAssertions,
			BrowserVerified:      browserVerified,
			BrowserErrors:        browserErrors,
			Viewports:            viewports,
			RequirementIDs:       bind.RequirementIDs,
		})
		artifact.VerificationReceipt = &receipt
	}

	if dir, metaPath, zipPath := s.artifactPaths(projectID); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err == nil {
			if rawMeta, err := json.MarshalIndent(artifact, "", "  "); err == nil {
				_ = os.WriteFile(metaPath, rawMeta, 0o600)
			}
			_ = os.WriteFile(zipPath, zipBytes, 0o600)
		}
	}

	slog.Info("project codegen completed", "user", user.Email, "project", projectID, "framework", ir.FrameworkID, "ok", artifact.OK, "files", len(finalFiles))
	return c.JSON(artifact)
}

// runMCPPublish executes the full 1-Click Publish pipeline (codegen, sandbox build/lint/test/browser verification,
// and artifact packaging) for the MCP project_verify_publish tool.
func (s *server) runMCPPublish(ctx context.Context, projectID string) (mcpserver.PublishResult, error) {
	if s.opt.Projects == nil {
		return mcpserver.PublishResult{}, errors.New("projects are not configured on this server")
	}
	proj, err := s.opt.Projects.ProjectByID(ctx, projectID)
	if err != nil {
		return mcpserver.PublishResult{}, err
	}
	isNodeBackend := proj.Kind == "backend" && proj.StackID == "nodejs"
	isReactFrontend := proj.Kind == "frontend" && proj.StackID == "react"
	isNextFullstack := proj.Kind == "fullstack" && proj.StackID == "nextjs"
	if !isNodeBackend && !isReactFrontend && !isNextFullstack {
		return mcpserver.PublishResult{
			OK:                 false,
			Verified:           false,
			VerificationStatus: "unsupported_stack",
			Message:            "1-Click Publish currently supports Backend Node.js, Frontend React, and Full-stack Next.js projects.",
		}, nil
	}

	ir, err := codegen.ParseProjectJSON(proj.ID, proj.Data)
	if err != nil {
		return mcpserver.PublishResult{OK: false, Verified: false, VerificationStatus: "invalid_model", Message: err.Error()}, nil
	}
	if len(ir.Workflows) > 0 && !ir.RedisEnabled {
		return mcpserver.PublishResult{OK: false, Verified: false, VerificationStatus: "redis_required", Message: "Workflows require Redis for durable queues and SLA timers. Enable Redis in Project Settings."}, nil
	}

	genStart := time.Now()
	var files []toolchain.File
	verifyStack := "nodejs"
	switch {
	case isNextFullstack:
		verifyStack = "nextjs"
		if ir.DesignSystemID != "" {
			if dsProj, dsErr := s.opt.Projects.ProjectByID(ctx, ir.DesignSystemID); dsErr == nil && dsProj != nil && dsProj.Kind == "design" {
				if dsIR, parseErr := codegen.ParseProjectJSON(dsProj.ID, dsProj.Data); parseErr == nil {
					ir.MergeDesignSystem(dsIR)
					ir.ResolveComponentWidgets()
				}
			}
		}
		if assetsDir := s.projectAssetsDir(proj.ID); assetsDir != "" {
			for i := range ir.Assets {
				if len(ir.Assets[i].Data) == 0 && ir.Assets[i].StorageKey != "" {
					if key, ok := safeAssetStorageKey(ir.Assets[i].StorageKey); ok {
						if data, rErr := os.ReadFile(filepath.Join(assetsDir, key)); rErr == nil {
							ir.Assets[i].Data = data
						}
					}
				}
			}
		}
		var fontCache string
		if s.opt.ProjectsDir != "" {
			fontCache = filepath.Join(s.opt.ProjectsDir, "_font-cache")
		}
		fontFiles := codegen.BundleReactFonts(ctx, fontCache, &ir, nil)
		files, err = codegen.GenerateNextJS(ir)
		if err == nil && len(fontFiles) > 0 {
			files = append(files, fontFiles...)
		}
	case isReactFrontend:
		verifyStack = "react"
		if ir.DesignSystemID != "" {
			if dsProj, dsErr := s.opt.Projects.ProjectByID(ctx, ir.DesignSystemID); dsErr == nil && dsProj != nil && dsProj.Kind == "design" {
				if dsIR, parseErr := codegen.ParseProjectJSON(dsProj.ID, dsProj.Data); parseErr == nil {
					ir.MergeDesignSystem(dsIR)
					ir.ResolveComponentWidgets()
				}
			}
		}
		if assetsDir := s.projectAssetsDir(proj.ID); assetsDir != "" {
			for i := range ir.Assets {
				if len(ir.Assets[i].Data) == 0 && ir.Assets[i].StorageKey != "" {
					if key, ok := safeAssetStorageKey(ir.Assets[i].StorageKey); ok {
						if data, rErr := os.ReadFile(filepath.Join(assetsDir, key)); rErr == nil {
							ir.Assets[i].Data = data
						}
					}
				}
			}
		}
		var fontCache string
		if s.opt.ProjectsDir != "" {
			fontCache = filepath.Join(s.opt.ProjectsDir, "_font-cache")
		}
		fontFiles := codegen.BundleReactFonts(ctx, fontCache, &ir, nil)
		files, err = codegen.GenerateReact(ir)
		if err == nil && len(fontFiles) > 0 {
			files = append(files, fontFiles...)
		}
	default:
		files, err = codegen.GenerateNodeJS(ir)
	}
	if err != nil {
		return mcpserver.PublishResult{OK: false, Verified: false, VerificationStatus: "codegen_failed", Message: err.Error()}, nil
	}

	genStep := mcpserver.PublishStep{
		Name:       "Generate IR & Code",
		OK:         true,
		DurationMs: time.Since(genStart).Milliseconds(),
		Output:     ir.StackID + " / " + ir.FrameworkID,
	}

	var routes []string
	if isReactFrontend || isNextFullstack {
		routes = publishPreviewRoutes(ir, isNextFullstack)
	}
	verifyRes, verifyErr := s.opt.Sandbox.VerifyToolchain(ctx, verifyStack, files, routes)
	if errors.Is(verifyErr, sandbox.ErrToolchainNotInstalled) {
		return mcpserver.PublishResult{
			OK:                  false,
			Verified:            false,
			VerificationStatus:  "toolchain_not_installed",
			GeneratedFilesCount: len(files),
			Steps:               []mcpserver.PublishStep{genStep},
			Message:             "Node.js toolchain is not installed in the sandbox. Install Node.js toolchain in Studio first.",
		}, nil
	}
	if errors.Is(verifyErr, sandbox.ErrNotConfigured) {
		return mcpserver.PublishResult{
			OK:                  false,
			Verified:            false,
			VerificationStatus:  "unverified",
			GeneratedFilesCount: len(files),
			Steps:               []mcpserver.PublishStep{genStep},
			Message:             "Sandbox is not configured on this server; cannot run 1-Click Publish verification.",
		}, nil
	}
	if verifyErr != nil {
		return mcpserver.PublishResult{}, verifyErr
	}

	finalFiles := verifyRes.Files
	if len(finalFiles) == 0 {
		finalFiles = files
	}
	steps := []mcpserver.PublishStep{genStep}
	for _, st := range verifyRes.Steps {
		steps = append(steps, mcpserver.PublishStep{
			Name:       st.Name,
			OK:         st.OK,
			Warning:    st.Warning,
			DurationMs: st.DurationMs,
			Output:     st.Output,
		})
	}
	covStep, covPct, covWarn := buildCoverageVerifyStep(ir, verifyRes)
	steps = append(steps, mcpserver.PublishStep{
		Name:       covStep.Name,
		OK:         covStep.OK,
		Warning:    covStep.Warning,
		DurationMs: covStep.DurationMs,
		Output:     covStep.Output,
	})
	var browserErrors []string
	if verifyRes.Browser != nil {
		browserErrors = append(browserErrors, verifyRes.Browser.Errors...)
	}
	status := "failed"
	if verifyRes.OK {
		status = "verified"
		if zipBytes, zErr := codegen.BuildZIP(finalFiles); zErr == nil {
			if dir, metaPath, zipPath := s.artifactPaths(projectID); dir != "" {
				if mkErr := os.MkdirAll(dir, 0o755); mkErr == nil {
					var syncReport *codegen.SyncReport
					if sr, syncErr := codegen.SyncDirectory(filepath.Join(dir, "source"), filepath.Join(dir, "manifest.json"), finalFiles); syncErr == nil {
						syncReport = &sr
					}
					artifact := codegenArtifact{
						OK:                 true,
						Generated:          true,
						Verified:           true,
						VerificationStatus: status,
						Stack:              ir.StackID,
						Framework:          ir.FrameworkID,
						Steps:              append([]toolchain.VerifyStep{{Name: genStep.Name, OK: true, DurationMs: genStep.DurationMs, Output: genStep.Output}}, verifyRes.Steps...),
						Files:              finalFiles,
						Sync:               syncReport,
						HasZip:             len(zipBytes) > 0,
						GeneratedAt:        time.Now().UTC(),
						Message:            verifyRes.Message,
					}
					if rawMeta, mErr := json.MarshalIndent(artifact, "", "  "); mErr == nil {
						_ = os.WriteFile(metaPath, rawMeta, 0o600)
					}
					_ = os.WriteFile(zipPath, zipBytes, 0o600)
				}
			}
		}
	}

	return mcpserver.PublishResult{
		OK:                  verifyRes.OK,
		Verified:            verifyRes.OK,
		VerificationStatus:  status,
		GeneratedFilesCount: len(finalFiles),
		CoveragePercent:     covPct,
		CoverageWarning:     covWarn,
		Steps:               steps,
		BrowserErrors:       browserErrors,
		Message:             verifyRes.Message,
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
	_, metaPath, _ := s.artifactPaths(projectID)
	if metaPath == "" {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Codegen artifact not found.")
	}
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Codegen artifact not found.")
	}
	c.Set("Content-Type", "application/json")
	return c.Send(raw)
}

func (s *server) downloadCodegen(c *fiber.Ctx) error {
	if _, ok, err := s.requireUser(c); !ok {
		return err
	}
	projectID := c.Params("project")
	if !domain.ValidProjectID(projectID) {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_project", "Invalid project identifier.")
	}
	_, _, zipPath := s.artifactPaths(projectID)
	if zipPath == "" {
		return writeProblem(c, fiber.StatusNotFound, "not_found", "Codegen archive not found.")
	}
	zipBytes, err := os.ReadFile(zipPath)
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
	dir, _, _ := s.artifactPaths(projectID)
	if dir == "" {
		msg := "Generated source code not found. Run 1-Click Publish first before running unit tests."
		return writeProblemWithExtensions(c, fiber.StatusConflict, "code_not_generated", msg, map[string]any{"message": msg})
	}
	manifestPath := filepath.Join(dir, "manifest.json")
	sourceDir := filepath.Join(dir, "source")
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
	if _, metaPath, _ := s.artifactPaths(projectID); metaPath != "" {
		if rawMeta, mErr := os.ReadFile(metaPath); mErr == nil {
			var meta codegenArtifact
			if json.Unmarshal(rawMeta, &meta) == nil && (meta.Stack == "react" || meta.Stack == "nextjs") {
				testStack = meta.Stack
			}
		}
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
