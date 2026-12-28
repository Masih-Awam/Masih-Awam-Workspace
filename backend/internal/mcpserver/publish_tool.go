package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// PublishCheckResult reports the status of a single publish verification gate.
type PublishCheckResult struct {
	Name   string `json:"name"`
	Status string `json:"status"` // "passed" | "failed" | "skipped" | "unavailable"
	Detail string `json:"detail,omitempty"`
}

type verifyPublishOutput struct {
	ProjectID           string               `json:"projectId"`
	PublishReady        bool                 `json:"publishReady"`
	Verified            bool                 `json:"verified"`
	Stale               bool                 `json:"stale,omitempty"`
	VerificationStatus  string               `json:"verificationStatus,omitempty"`
	SnapshotDigest      string               `json:"snapshotDigest,omitempty"`
	ArtifactDigest      string               `json:"artifactDigest,omitempty"`
	ValidationErrors    int                  `json:"validationErrors"`
	ValidationWarnings  int                  `json:"validationWarnings"`
	GeneratedFilesCount int                  `json:"generatedFilesCount"`
	CoveragePercent     float64              `json:"coveragePercent"`
	CoverageWarning     string               `json:"coverageWarning,omitempty"`
	CodegenError        string               `json:"codegenError,omitempty"`
	PublishMessage      string               `json:"publishMessage,omitempty"`
	Checks              []PublishCheckResult `json:"checks"`
	Steps               []PublishStep        `json:"steps,omitempty"`
	BrowserErrors       []string             `json:"browserErrors,omitempty"`
	MissingAssets       []string             `json:"missingAssets,omitempty"`
	NextRequiredStep    string               `json:"nextRequiredStep,omitempty"`
	Diagnostics         []studio.Diagnostic  `json:"diagnostics"`
}

func registerPublishTools(s *mcp.Server, deps Dependencies) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_verify_publish",
		Title:       "Run & Verify Explicit 1-Click Publish",
		Description: "MANUAL-ONLY EXPLICIT PUBLICATION GATE (separate from agent-owned development handoff): call ONLY when the user explicitly requests publication; never invoke automatically to finish development. Runs full project_validate (requiring 0 errors AND 0 warnings), verifies all referenced assets exist, and executes code generation. On HTTP MCP with a sandbox verifier attached, it also runs the real 1-Click Publish pipeline. Standalone stdio runs validation and codegen only and never reports verified=true or publishReady=true.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDInput) (*mcp.CallToolResult, verifyPublishOutput, error) {
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, verifyPublishOutput{}, actionableErr(err)
		}
		curRev := ""
		if doc, dErr := studio.ParseDocument(p.Data); dErr == nil {
			curRev = fmt.Sprintf("%d", studio.VersionOf(doc))
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, curRev); err != nil {
			return nil, verifyPublishOutput{}, err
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
		if errCount > 0 || warnCount > 0 || len(missingAssets) > 0 {
			return nil, verifyPublishOutput{
				ProjectID:          p.ID,
				PublishReady:       false,
				Verified:           false,
				VerificationStatus: "blocked_by_validation",
				ValidationErrors:   errCount,
				ValidationWarnings: warnCount,
				PublishMessage:     "Fix all validation errors/warnings and missing assets before running 1-Click Publish build.",
				Checks:             buildValidationFailedChecks(errCount, warnCount, len(missingAssets)),
				MissingAssets:      missingAssets,
				NextRequiredStep:   "BLOCKED: Do NOT report completion. Fix every error/warning in diagnostics and missingAssets, then re-run project_verify_publish.",
				Diagnostics:        diags,
			}, nil
		}

		if deps.Publish != nil {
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
			if len(pubRes.Diagnostics) > 0 {
				diags = pubRes.Diagnostics
				errCount, warnCount = 0, 0
				for _, d := range diags {
					switch d.Severity {
					case "error":
						errCount++
					case "warning":
						warnCount++
					}
				}
			}
			if len(pubRes.MissingAssets) > 0 {
				missingAssets = pubRes.MissingAssets
			}
			checks := pubRes.Checks
			if len(checks) == 0 {
				checks = buildHTTPPublishChecks(p.Kind, pubRes, steps)
			}
			allRequiredPassed := requiredChecksPassed(p.Kind, checks)
			verified := pubRes.OK && pubRes.Verified && !pubRes.Stale && pubRes.VerificationStatus == "verified" && allRequiredPassed && len(pubRes.BrowserErrors) == 0 && pubRes.CoverageWarning == "" && !hasStepWarn
			ready := verified && errCount == 0 && warnCount == 0 && len(missingAssets) == 0 && (len(pubRes.Checks) == 0 || pubRes.PublishReady)
			status := pubRes.VerificationStatus
			if status == "" {
				if verified {
					status = "verified"
				} else {
					status = "failed"
				}
			} else if status == "verified" && !verified {
				status = "failed"
			}
			nextStep := "Publish verification passed (publishReady=true, verified=true, 0 errors, 0 warnings). Confirm ui_preview_screenshot(fullPage=true) on desktop & mobile was inspected AFTER your final edit before reporting to the user."
			if !ready {
				nextStep = "BLOCKED: Do NOT report completion. Fix every failed, unavailable, or skipped check in checks, steps, coverageWarning, diagnostics, or browserErrors and re-run project_verify_publish until publishReady=true and verified=true."
			}
			return nil, verifyPublishOutput{
				ProjectID:           p.ID,
				PublishReady:        ready,
				Verified:            verified,
				Stale:               pubRes.Stale,
				VerificationStatus:  status,
				SnapshotDigest:      pubRes.SnapshotDigest,
				ArtifactDigest:      pubRes.ArtifactDigest,
				ValidationErrors:    errCount,
				ValidationWarnings:  warnCount,
				GeneratedFilesCount: pubRes.GeneratedFilesCount,
				CoveragePercent:     pubRes.CoveragePercent,
				CoverageWarning:     pubRes.CoverageWarning,
				PublishMessage:      pubRes.Message,
				Checks:              checks,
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
		} else {
			switch p.Kind {
			case "backend":
				genFiles, parseErr = codegen.GenerateNodeJS(irProj)
			case "fullstack":
				genFiles, parseErr = codegen.GenerateNextJS(irProj)
			default:
				genFiles, parseErr = codegen.GenerateReact(irProj)
			}
			if parseErr != nil {
				codegenErr = parseErr.Error()
			}
		}

		if codegenErr != "" || len(genFiles) == 0 {
			if codegenErr == "" {
				codegenErr = "code generation produced 0 files"
			}
			return nil, verifyPublishOutput{
				ProjectID:           p.ID,
				PublishReady:        false,
				Verified:            false,
				VerificationStatus:  "codegen_failed",
				ValidationErrors:    errCount,
				ValidationWarnings:  warnCount,
				GeneratedFilesCount: len(genFiles),
				CodegenError:        codegenErr,
				PublishMessage:      "Code generation failed in standalone stdio mode.",
				Checks:              buildStdioCodegenFailedChecks(codegenErr),
				MissingAssets:       missingAssets,
				NextRequiredStep:    "BLOCKED: Fix codegenError and re-run project_verify_publish.",
				Diagnostics:         diags,
			}, nil
		}

		return nil, verifyPublishOutput{
			ProjectID:           p.ID,
			PublishReady:        false,
			Verified:            false,
			VerificationStatus:  "codegen_only",
			ValidationErrors:    errCount,
			ValidationWarnings:  warnCount,
			GeneratedFilesCount: len(genFiles),
			PublishMessage:      "Validation and code generation passed, but sandbox verification (build, lint, tests, coverage, browser) did not run because standalone stdio has no sandbox verifier attached.",
			Checks:              buildStdioCodegenOnlyChecks(len(genFiles)),
			MissingAssets:       missingAssets,
			NextRequiredStep:    "NOT PUBLISH-READY (codegen_only): Standalone stdio has no sandbox verifier attached. Run full sandbox verification via HTTP MCP or Studio Publish before reporting the project as publish-ready.",
			Diagnostics:         diags,
		}, nil
	})
}

const stdioUnavailableDetail = "Standalone stdio has no sandbox verifier attached; run via HTTP MCP or Studio Publish."

func buildValidationFailedChecks(errCount, warnCount, missingAssets int) []PublishCheckResult {
	parts := make([]string, 0, 3)
	if errCount > 0 {
		parts = append(parts, "validation errors present")
	}
	if warnCount > 0 {
		parts = append(parts, "validation warnings present")
	}
	if missingAssets > 0 {
		parts = append(parts, "missing referenced assets")
	}
	detail := strings.Join(parts, "; ")
	skipDetail := "Skipped because validation failed."
	return []PublishCheckResult{
		{Name: "validation", Status: "failed", Detail: detail},
		{Name: "codegen", Status: "skipped", Detail: skipDetail},
		{Name: "build", Status: "skipped", Detail: skipDetail},
		{Name: "lint", Status: "skipped", Detail: skipDetail},
		{Name: "tests", Status: "skipped", Detail: skipDetail},
		{Name: "coverage", Status: "skipped", Detail: skipDetail},
		{Name: "browser", Status: "skipped", Detail: skipDetail},
	}
}

func buildStdioCodegenFailedChecks(codegenErr string) []PublishCheckResult {
	skipDetail := "Skipped because code generation failed."
	return []PublishCheckResult{
		{Name: "validation", Status: "passed"},
		{Name: "codegen", Status: "failed", Detail: codegenErr},
		{Name: "build", Status: "skipped", Detail: skipDetail},
		{Name: "lint", Status: "skipped", Detail: skipDetail},
		{Name: "tests", Status: "skipped", Detail: skipDetail},
		{Name: "coverage", Status: "skipped", Detail: skipDetail},
		{Name: "browser", Status: "skipped", Detail: skipDetail},
	}
}

func buildStdioCodegenOnlyChecks(genCount int) []PublishCheckResult {
	codegenDetail := "Generated source files locally; sandbox build/lint/tests/coverage/browser not executed."
	if genCount == 0 {
		codegenDetail = "No files generated."
	}
	return []PublishCheckResult{
		{Name: "validation", Status: "passed"},
		{Name: "codegen", Status: "passed", Detail: codegenDetail},
		{Name: "build", Status: "unavailable", Detail: stdioUnavailableDetail},
		{Name: "lint", Status: "unavailable", Detail: stdioUnavailableDetail},
		{Name: "tests", Status: "unavailable", Detail: stdioUnavailableDetail},
		{Name: "coverage", Status: "unavailable", Detail: stdioUnavailableDetail},
		{Name: "browser", Status: "unavailable", Detail: stdioUnavailableDetail},
	}
}

func buildHTTPPublishChecks(projKind string, pubRes PublishResult, steps []PublishStep) []PublishCheckResult {
	matchSteps := func(match func(lower string) bool) []PublishStep {
		var out []PublishStep
		for _, st := range steps {
			if match(strings.ToLower(st.Name)) {
				out = append(out, st)
			}
		}
		return out
	}

	classify := func(name string, matched []PublishStep, extraFail string) PublishCheckResult {
		if len(matched) == 0 {
			if extraFail != "" {
				return PublishCheckResult{Name: name, Status: "failed", Detail: extraFail}
			}
			switch pubRes.VerificationStatus {
			case "toolchain_not_installed", "unverified", "unsupported_stack":
				return PublishCheckResult{Name: name, Status: "unavailable", Detail: pubRes.Message}
			case "blocked_by_validation", "codegen_failed", "invalid_model", "redis_required":
				return PublishCheckResult{Name: name, Status: "skipped", Detail: pubRes.Message}
			default:
				if name == "browser" && projKind == "backend" {
					return PublishCheckResult{Name: name, Status: "skipped", Detail: "Not applicable for backend projects."}
				}
				return PublishCheckResult{Name: name, Status: "unavailable", Detail: "Check was not reported by the publish pipeline."}
			}
		}
		for _, st := range matched {
			if !st.OK {
				detail := strings.TrimSpace(st.Output)
				if detail == "" {
					detail = st.Name + " failed."
				}
				return PublishCheckResult{Name: name, Status: "failed", Detail: detail}
			}
		}
		for _, st := range matched {
			if st.Warning {
				detail := strings.TrimSpace(st.Output)
				if detail == "" {
					detail = st.Name + " reported a warning."
				}
				return PublishCheckResult{Name: name, Status: "failed", Detail: detail}
			}
		}
		if extraFail != "" {
			return PublishCheckResult{Name: name, Status: "failed", Detail: extraFail}
		}
		return PublishCheckResult{Name: name, Status: "passed"}
	}

	codegenSteps := matchSteps(func(l string) bool {
		return strings.Contains(l, "generate") || strings.Contains(l, "codegen")
	})
	codegenCheck := classify("codegen", codegenSteps, "")
	if len(codegenSteps) == 0 {
		switch pubRes.VerificationStatus {
		case "codegen_failed", "invalid_model", "redis_required", "unsupported_stack":
			codegenCheck = PublishCheckResult{Name: "codegen", Status: "failed", Detail: pubRes.Message}
		default:
			if pubRes.GeneratedFilesCount > 0 {
				codegenCheck = PublishCheckResult{Name: "codegen", Status: "passed"}
			}
		}
	}

	buildSteps := matchSteps(func(l string) bool {
		if strings.Contains(l, "build") || strings.Contains(l, "compile") {
			return true
		}
		// Backend Node.js verification has no production bundler step. Its TypeScript
		// typecheck is the compile check for that stack; for browser stacks it must not
		// stand in for the production build that is required before publish readiness.
		return projKind == "backend" && (strings.Contains(l, "tsc") || strings.Contains(l, "typecheck"))
	})
	lintSteps := matchSteps(func(l string) bool {
		return strings.Contains(l, "lint") || strings.Contains(l, "biome") || strings.Contains(l, "eslint") || strings.Contains(l, "format")
	})
	testSteps := matchSteps(func(l string) bool {
		return (strings.Contains(l, "test") || strings.Contains(l, "vitest") || strings.Contains(l, "jest")) && !strings.Contains(l, "coverage")
	})
	coverageSteps := matchSteps(func(l string) bool {
		return strings.Contains(l, "coverage")
	})
	browserSteps := matchSteps(func(l string) bool {
		return strings.Contains(l, "browser") || strings.Contains(l, "playwright") || strings.Contains(l, "e2e") || strings.Contains(l, "render")
	})

	browserFail := ""
	if len(pubRes.BrowserErrors) > 0 {
		browserFail = strings.Join(pubRes.BrowserErrors, "; ")
	}

	return []PublishCheckResult{
		{Name: "validation", Status: "passed"},
		codegenCheck,
		classify("build", buildSteps, ""),
		classify("lint", lintSteps, ""),
		classify("tests", testSteps, ""),
		classify("coverage", coverageSteps, pubRes.CoverageWarning),
		classify("browser", browserSteps, browserFail),
	}
}

func requiredChecksPassed(projKind string, checks []PublishCheckResult) bool {
	byName := make(map[string]string, len(checks))
	for _, ch := range checks {
		byName[ch.Name] = ch.Status
	}
	required := []string{"validation", "codegen", "build", "lint", "tests", "coverage"}
	if _, hasMaxLines := byName["max_file_lines"]; hasMaxLines {
		required = append(required, "max_file_lines")
	}
	if _, hasSec := byName["security"]; hasSec {
		required = append(required, "security")
	}
	if projKind != "backend" {
		required = append(required, "browser")
	}
	for _, name := range required {
		st := byName[name]
		if name == "coverage" && st == "not_applicable" {
			continue
		}
		if st != "passed" {
			return false
		}
	}
	return true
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
