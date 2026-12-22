package mcpserver

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

type verifyPublishOutput struct {
	ProjectID           string              `json:"projectId"`
	PublishReady        bool                `json:"publishReady"`
	Verified            bool                `json:"verified"`
	VerificationStatus  string              `json:"verificationStatus,omitempty"`
	ValidationErrors    int                 `json:"validationErrors"`
	ValidationWarnings  int                 `json:"validationWarnings"`
	GeneratedFilesCount int                 `json:"generatedFilesCount"`
	CoveragePercent     float64             `json:"coveragePercent"`
	CoverageWarning     string              `json:"coverageWarning,omitempty"`
	CodegenError        string              `json:"codegenError,omitempty"`
	PublishMessage      string              `json:"publishMessage,omitempty"`
	Steps               []PublishStep       `json:"steps,omitempty"`
	BrowserErrors       []string            `json:"browserErrors,omitempty"`
	MissingAssets       []string            `json:"missingAssets,omitempty"`
	NextRequiredStep    string              `json:"nextRequiredStep,omitempty"`
	Diagnostics         []studio.Diagnostic `json:"diagnostics"`
}

func registerPublishTools(s *mcp.Server, deps Dependencies) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_verify_publish",
		Title:       "Run & Verify 1-Click Publish",
		Description: "MANDATORY PRE-COMPLETION GATE: runs full project_validate (requiring 0 errors AND 0 warnings), verifies all referenced assets exist, and executes the real 1-Click Publish pipeline (React/Node.js codegen + sandbox TypeScript/lint/unit-test/Vite build/headless browser verification + artifact packaging). Fix any error in diagnostics, steps, or browserErrors before finishing.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDInput) (*mcp.CallToolResult, verifyPublishOutput, error) {
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, verifyPublishOutput{}, actionableErr(err)
		}
		diags := studio.ValidateProject(*p)
		if diags == nil {
			diags = []studio.Diagnostic{}
		}
		errCount, warnCount := 0, 0
		for _, d := range diags {
			switch d.Severity {
			case "error":
				errCount++
			case "warning":
				warnCount++
			}
		}

		missingAssets := findMissingScreenAssets(p.Data)
		if deps.Publish != nil {
			if errCount > 0 || warnCount > 0 || len(missingAssets) > 0 {
				return nil, verifyPublishOutput{
					ProjectID:          p.ID,
					PublishReady:       false,
					Verified:           false,
					VerificationStatus: "blocked_by_validation",
					ValidationErrors:   errCount,
					ValidationWarnings: warnCount,
					PublishMessage:     "Fix all validation errors/warnings and missing assets before running 1-Click Publish build.",
					MissingAssets:      missingAssets,
					NextRequiredStep:   "BLOCKED: Do NOT report completion. Fix every error/warning in diagnostics and missingAssets, then re-run project_verify_publish until publishReady=true.",
					Diagnostics:        diags,
				}, nil
			}
			pubRes, pubErr := deps.Publish(ctx, p.ID)
			if pubErr != nil {
				return nil, verifyPublishOutput{}, actionableErr(pubErr)
			}
			steps := make([]PublishStep, 0, len(pubRes.Steps))
			for _, st := range pubRes.Steps {
				out := st.Output
				limit := 400
				if !st.OK {
					limit = 4000
				}
				if len(out) > limit {
					out = out[:limit] + "...(truncated)"
				}
				steps = append(steps, PublishStep{
					Name:       st.Name,
					OK:         st.OK,
					Warning:    st.Warning,
					DurationMs: st.DurationMs,
					Output:     out,
				})
			}
			hasStepWarn := false
			for _, st := range steps {
				if st.Warning {
					hasStepWarn = true
					break
				}
			}
			ready := pubRes.OK && pubRes.Verified && errCount == 0 && warnCount == 0 && pubRes.CoverageWarning == "" && !hasStepWarn
			nextStep := "Publish verification passed (publishReady=true, 0 errors, 0 warnings). Confirm ui_preview_screenshot(fullPage=true) on desktop & mobile was inspected AFTER your final edit before reporting to the user."
			if !ready {
				nextStep = "BLOCKED: Do NOT report completion. Fix every failure/warning in steps, coverageWarning, diagnostics, or browserErrors and re-run project_verify_publish until publishReady=true and verified=true."
			}
			return nil, verifyPublishOutput{
				ProjectID:           p.ID,
				PublishReady:        ready,
				Verified:            pubRes.Verified,
				VerificationStatus:  pubRes.VerificationStatus,
				ValidationErrors:    errCount,
				ValidationWarnings:  warnCount,
				GeneratedFilesCount: pubRes.GeneratedFilesCount,
				CoveragePercent:     pubRes.CoveragePercent,
				CoverageWarning:     pubRes.CoverageWarning,
				PublishMessage:      pubRes.Message,
				Steps:               steps,
				BrowserErrors:       pubRes.BrowserErrors,
				MissingAssets:       missingAssets,
				NextRequiredStep:    nextStep,
				Diagnostics:         diags,
			}, nil
		}

		var genFiles []toolchain.File
		var codegenErr string
		irProj, parseErr := codegen.ParseProjectJSON(p.ID, p.Data)
		if parseErr != nil {
			codegenErr = parseErr.Error()
		} else if p.Kind == "backend" {
			genFiles, parseErr = codegen.GenerateNodeJS(irProj)
			if parseErr != nil {
				codegenErr = parseErr.Error()
			}
		} else {
			genFiles, parseErr = codegen.GenerateReact(irProj)
			if parseErr != nil {
				codegenErr = parseErr.Error()
			}
		}

		ready := errCount == 0 && warnCount == 0 && codegenErr == "" && len(missingAssets) == 0 && len(genFiles) > 0
		nextStep := "Publish verification passed (publishReady=true, 0 errors, 0 warnings). Confirm ui_preview_screenshot(fullPage=true) on desktop & mobile was inspected AFTER your final edit before reporting to the user."
		if !ready {
			nextStep = "BLOCKED: Do NOT report completion. Fix every error/warning in diagnostics, codegenError, or missingAssets and re-run project_verify_publish until publishReady=true."
		}
		return nil, verifyPublishOutput{
			ProjectID:           p.ID,
			PublishReady:        ready,
			Verified:            ready,
			VerificationStatus:  "codegen_only",
			ValidationErrors:    errCount,
			ValidationWarnings:  warnCount,
			GeneratedFilesCount: len(genFiles),
			CodegenError:        codegenErr,
			MissingAssets:       missingAssets,
			NextRequiredStep:    nextStep,
			Diagnostics:         diags,
		}, nil
	})
}

func findMissingScreenAssets(rawData string) []string {
	doc, err := studio.ParseDocument(rawData)
	if err != nil {
		return nil
	}
	rawEls, _ := doc["elements"].([]any)
	knownAssets := map[string]bool{}
	for _, raw := range rawEls {
		el, ok := raw.(map[string]any)
		if ok && stringProp(el, "kind") == "asset" {
			knownAssets[stringProp(el, "id")] = true
		}
	}
	var missing []string
	var walk func(ws []any)
	walk = func(ws []any) {
		for _, raw := range ws {
			w, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if props, ok := w["props"].(map[string]any); ok {
				if aid, _ := props["asset"].(string); strings.TrimSpace(aid) != "" && !knownAssets[aid] {
					missing = append(missing, aid)
				}
			}
			if kids, ok := w["children"].([]any); ok {
				walk(kids)
			}
		}
	}
	for _, raw := range rawEls {
		el, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		k := stringProp(el, "kind")
		if k == "screen" || k == "block" {
			if ws, ok := el["widgets"].([]any); ok {
				walk(ws)
			}
		}
	}
	return missing
}
