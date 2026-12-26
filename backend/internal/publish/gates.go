package publish

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// ServerReceiptInput holds authoritative server-side verification results (never untrusted client claims).
type ServerReceiptInput struct {
	AccountID               string
	ProjectID               string
	ContractRevision        int
	ContractDigest          string
	BaseRevision            string
	AppliedRevision         string
	CandidateDigest         string
	GenerationRunID         string
	RunID                   string
	IssuedAt                string
	SnapshotDigest          string
	ArtifactDigest          string
	SBOMDigest              string
	Verified                bool
	Applied                 bool
	ToolchainAvailable      bool
	CompilerDiagnostics     []string
	CompilerWarnings        int
	TestsPassed             bool
	ExactCoverage           *ExactCoverageEvidence
	MeaningfulAssertions    int
	UnavailableCapabilities []string
	BrowserVerified         bool
	BrowserErrors           []string
	Viewports               []string
	RequirementIDs          []string
	RequirementEvidence     map[string]string
}

func sanitizeReceiptMessages(items []string, maxItems, maxLen int) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if len(trimmed) > maxLen {
			trimmed = trimmed[:maxLen-3] + "..."
		}
		out = append(out, trimmed)
		if len(out) >= maxItems {
			break
		}
	}
	return out
}

// BuildServerVerifiedReceipt constructs a v2 VerificationReceipt exclusively from
// server-owned execution results.
func BuildServerVerifiedReceipt(in ServerReceiptInput) VerificationReceipt {
	compilerDiagnostics := sanitizeReceiptMessages(in.CompilerDiagnostics, 100, 1900)
	browserErrors := sanitizeReceiptMessages(in.BrowserErrors, 50, 1900)
	status := "failed"
	if !in.ToolchainAvailable {
		status = "blocked"
	} else if in.Verified && in.TestsPassed && len(compilerDiagnostics) == 0 && in.CompilerWarnings == 0 {
		status = "passed"
	}
	reqResults := make(map[string]string, len(in.RequirementIDs))
	for _, id := range in.RequirementIDs {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			continue
		}
		switch {
		case !in.ToolchainAvailable:
			reqResults[trimmed] = "blocked"
		case in.RequirementEvidence != nil && in.RequirementEvidence[trimmed] != "":
			reqResults[trimmed] = in.RequirementEvidence[trimmed]
		case status == "failed":
			reqResults[trimmed] = "failed"
		default:
			reqResults[trimmed] = "unverified"
		}
	}
	covPct := 0.0
	if in.ExactCoverage != nil && in.ExactCoverage.TargetsTotal > 0 {
		covPct = float64(in.ExactCoverage.TargetsCovered) * 100 / float64(in.ExactCoverage.TargetsTotal)
		if in.ExactCoverage.NodesTotal > 0 {
			nodePct := float64(in.ExactCoverage.NodesCovered) * 100 / float64(in.ExactCoverage.NodesTotal)
			if nodePct < covPct {
				covPct = nodePct
			}
		}
		if in.ExactCoverage.BranchesTotal > 0 {
			branchPct := float64(in.ExactCoverage.BranchesCovered) * 100 / float64(in.ExactCoverage.BranchesTotal)
			if branchPct < covPct {
				covPct = branchPct
			}
		}
	}
	viewports := in.Viewports
	if viewports == nil {
		viewports = []string{}
	}
	return VerificationReceipt{
		SchemaVersion:           2,
		PolicyVersion:           governance.PolicyVersion,
		SBOMDigest:              in.SBOMDigest,
		AccountID:               in.AccountID,
		ProjectID:               in.ProjectID,
		ContractRevision:        in.ContractRevision,
		ContractDigest:          in.ContractDigest,
		BaseRevision:            in.BaseRevision,
		AppliedRevision:         in.AppliedRevision,
		CandidateDigest:         in.CandidateDigest,
		GenerationRunID:         in.GenerationRunID,
		RunID:                   in.RunID,
		IssuedAt:                in.IssuedAt,
		Status:                  status,
		Applied:                 in.Applied,
		SnapshotDigest:          in.SnapshotDigest,
		ArtifactDigest:          in.ArtifactDigest,
		RequirementResults:      reqResults,
		CompilerDiagnostics:     compilerDiagnostics,
		CompilerWarnings:        in.CompilerWarnings,
		TestsPassed:             in.TestsPassed && in.ToolchainAvailable,
		CoveragePercent:         covPct,
		ExactCoverage:           in.ExactCoverage,
		MeaningfulAssertions:    in.MeaningfulAssertions,
		UnavailableCapabilities: in.UnavailableCapabilities,
		BrowserVerified:         in.BrowserVerified,
		BrowserErrors:           browserErrors,
		Viewports:               viewports,
		ToolchainAvailable:      in.ToolchainAvailable,
	}
}

// GateEvaluation holds the server-authoritative result of evaluating all publish gates.
type GateEvaluation struct {
	Verified                bool
	PublishReady            bool
	Status                  string
	ArtifactState           ArtifactState
	Checks                  []CheckResult
	CompilerDiagnostics     []string
	CompilerWarnings        int
	TestsPassed             bool
	BrowserVerified         bool
	BrowserErrors           []string
	Viewports               []string
	UnavailableCapabilities []string
}

// EvaluateGates evaluates all required checks fail-closed against the sandbox verification result.
func EvaluateGates(
	prep *PreparedBuild,
	verifyRes toolchain.VerifyResult,
	covCheck CheckResult,
	expectedRoutes []string,
	toolchainStatus ArtifactState,
	toolchainMsg string,
) GateEvaluation {
	matchSteps := func(id string, fallback func(lower string) bool) []toolchain.VerifyStep {
		var out []toolchain.VerifyStep
		for _, st := range verifyRes.Steps {
			if st.ID != "" {
				if st.ID == id {
					out = append(out, st)
				}
				continue
			}
			if fallback(strings.ToLower(st.Name)) {
				out = append(out, st)
			}
		}
		return out
	}

	classifyStep := func(id, name string, required bool, matched []toolchain.VerifyStep, extraFail string) CheckResult {
		if len(matched) == 0 {
			if extraFail != "" {
				return CheckResult{ID: id, Name: name, Status: CheckFailed, Required: required, Detail: extraFail}
			}
			if toolchainStatus == StateToolchainNotInstalled || toolchainStatus == StateUnverified {
				return CheckResult{ID: id, Name: name, Status: CheckUnavailable, Required: required, Detail: toolchainMsg}
			}
			if !required {
				return CheckResult{ID: id, Name: name, Status: CheckNotApplicable, Required: false, Detail: "Not applicable for this project kind."}
			}
			return CheckResult{ID: id, Name: name, Status: CheckUnavailable, Required: required, Detail: "Check was not reported by the sandbox verifier."}
		}
		for _, st := range matched {
			if !st.OK {
				detail := strings.TrimSpace(st.Output)
				if detail == "" {
					detail = st.Name + " failed."
				}
				return CheckResult{ID: id, Name: name, Status: CheckFailed, Required: required, Detail: detail}
			}
		}
		for _, st := range matched {
			if st.Warning {
				detail := strings.TrimSpace(st.Output)
				if detail == "" {
					detail = st.Name + " reported a warning."
				}
				return CheckResult{ID: id, Name: name, Status: CheckFailed, Required: required, Detail: detail}
			}
		}
		if extraFail != "" {
			return CheckResult{ID: id, Name: name, Status: CheckFailed, Required: required, Detail: extraFail}
		}
		return CheckResult{ID: id, Name: name, Status: CheckPassed, Required: required}
	}

	buildSteps := matchSteps("build", func(l string) bool {
		if strings.Contains(l, "build") || strings.Contains(l, "compile") {
			return true
		}
		return prep.IsBackend && (strings.Contains(l, "tsc") || strings.Contains(l, "typecheck"))
	})
	lintSteps := matchSteps("lint", func(l string) bool {
		return strings.Contains(l, "lint") || strings.Contains(l, "biome") || strings.Contains(l, "eslint") || strings.Contains(l, "format")
	})
	testSteps := matchSteps("tests", func(l string) bool {
		return (strings.Contains(l, "test") || strings.Contains(l, "vitest") || strings.Contains(l, "jest")) && !strings.Contains(l, "coverage")
	})
	auditSteps := matchSteps("audit", func(l string) bool {
		return strings.Contains(l, "audit") || strings.Contains(l, "vuln") || strings.Contains(l, "security")
	})
	browserSteps := matchSteps("browser", func(l string) bool {
		return strings.Contains(l, "browser") || strings.Contains(l, "playwright") || strings.Contains(l, "e2e") || strings.Contains(l, "render")
	})

	securityCheck := CheckResult{
		ID:       "security",
		Name:     "security",
		Status:   CheckUnavailable,
		Required: true,
		Detail:   "Dependency vulnerability audit evidence is missing.",
	}
	if toolchainStatus == StateToolchainNotInstalled || toolchainStatus == StateUnverified {
		securityCheck.Detail = toolchainMsg
	} else if verifyRes.Audit != nil {
		if len(verifyRes.Audit.Vulnerabilities) > 0 {
			securityCheck = CheckResult{
				ID:       "security",
				Name:     "security",
				Status:   CheckFailed,
				Required: true,
				Detail:   fmt.Sprintf("%d dependency vulnerabilities detected.", len(verifyRes.Audit.Vulnerabilities)),
			}
		} else if !verifyRes.Audit.OK {
			securityCheck = CheckResult{
				ID:       "security",
				Name:     "security",
				Status:   CheckFailed,
				Required: true,
				Detail:   "Dependency vulnerability audit failed.",
			}
		} else {
			securityCheck = CheckResult{ID: "security", Name: "security", Status: CheckPassed, Required: true}
		}
	} else if len(auditSteps) > 0 {
		for _, st := range auditSteps {
			if !st.OK {
				securityCheck = CheckResult{
					ID:       "security",
					Name:     "security",
					Status:   CheckFailed,
					Required: true,
					Detail:   "Dependency vulnerability audit step failed without structured report.",
				}
				break
			}
		}
	}

	var browserErrors, viewports []string
	browserVerified := false
	var missingRoutes []string
	missingMobileOrDesktop := false
	if verifyRes.Browser != nil {
		viewports = verifyRes.Browser.Viewports
		browserErrors = append(browserErrors, verifyRes.Browser.Errors...)
		if len(expectedRoutes) > 0 {
			seenRoute := make(map[string]bool, len(verifyRes.Browser.Routes))
			for _, r := range verifyRes.Browser.Routes {
				seenRoute[r] = true
			}
			for _, exp := range expectedRoutes {
				if !seenRoute[exp] {
					missingRoutes = append(missingRoutes, exp)
				}
			}
		}
		hasViewports := hasDesktopAndMobileViewports(verifyRes.Browser.Viewports)
		missingMobileOrDesktop = !hasViewports
		browserVerified = verifyRes.Browser.OK &&
			hasViewports &&
			len(verifyRes.Browser.Routes) > 0 &&
			len(missingRoutes) == 0 &&
			len(verifyRes.Browser.Errors) == 0
	}
	for _, st := range browserSteps {
		if !st.OK {
			browserErrors = append(browserErrors, st.Name+": "+strings.TrimSpace(st.Output))
			browserVerified = false
		}
	}
	browserFail := ""
	if len(browserErrors) > 0 {
		browserFail = strings.Join(browserErrors, "; ")
	} else if len(missingRoutes) > 0 {
		browserFail = "Headless browser verification missed expected routes: " + strings.Join(missingRoutes, ", ")
		browserErrors = append(browserErrors, browserFail)
	} else if verifyRes.Browser != nil && missingMobileOrDesktop {
		browserFail = "Headless browser verification requires both desktop and mobile viewports."
		browserErrors = append(browserErrors, browserFail)
	} else if verifyRes.Browser != nil && (!verifyRes.Browser.OK || len(verifyRes.Browser.Viewports) == 0 || len(verifyRes.Browser.Routes) == 0) {
		browserFail = "Headless browser verification requires non-empty viewports, routes, and passing render."
	}
	browserRequired := !prep.IsBackend
	browserCheck := classifyStep("browser", "browser", browserRequired, browserSteps, browserFail)
	if browserRequired && verifyRes.Browser == nil && browserCheck.Status == CheckPassed {
		browserCheck = CheckResult{
			ID:       "browser",
			Name:     "browser",
			Status:   CheckUnavailable,
			Required: true,
			Detail:   "Headless browser verification evidence is missing.",
		}
	}
	if !browserRequired {
		browserCheck = CheckResult{ID: "browser", Name: "browser", Status: CheckNotApplicable, Required: false, Detail: "Not applicable for backend projects."}
	}

	maxLinesCheck := evaluateMaxFileLinesCheck(verifyRes.Files)
	checks := []CheckResult{
		{ID: "validation", Name: "validation", Status: CheckPassed, Required: true},
		{ID: "assets", Name: "assets", Status: CheckPassed, Required: true},
		{ID: "codegen", Name: "codegen", Status: CheckPassed, Required: true},
		maxLinesCheck,
		classifyStep("build", "build", true, buildSteps, ""),
		classifyStep("lint", "lint", true, lintSteps, ""),
		classifyStep("tests", "tests", true, testSteps, ""),
		covCheck,
		securityCheck,
		browserCheck,
	}

	var compilerDiagnostics []string
	compilerWarnings := 0
	testsPassed := toolchainStatus == "" && verifyRes.OK
	for _, st := range verifyRes.Steps {
		if st.Warning {
			compilerWarnings++
		}
		lower := strings.ToLower(st.Name)
		if !st.OK {
			if !strings.Contains(lower, "playwright") && !strings.Contains(lower, "e2e") && !strings.Contains(lower, "browser") {
				compilerDiagnostics = append(compilerDiagnostics, st.Name+": "+strings.TrimSpace(st.Output))
			}
			if strings.Contains(lower, "test") || strings.Contains(lower, "vitest") {
				testsPassed = false
			}
		}
	}
	if covCheck.Status == CheckFailed {
		compilerWarnings++
	}

	var unavailable []string
	allRequiredOK := true
	for _, ch := range checks {
		if ch.Status == CheckUnavailable {
			unavailable = append(unavailable, ch.ID)
		}
		if ch.Required && ch.Status != CheckPassed {
			allRequiredOK = false
		}
	}

	verified := toolchainStatus == "" && verifyRes.OK && allRequiredOK && compilerWarnings == 0 && len(browserErrors) == 0
	status := "failed"
	artState := StateFailed
	switch {
	case toolchainStatus != "":
		status = string(toolchainStatus)
		artState = toolchainStatus
		verified = false
	case verified:
		status = "verified"
		artState = StatePublishReady
	}

	return GateEvaluation{
		Verified:                verified,
		PublishReady:            verified,
		Status:                  status,
		ArtifactState:           artState,
		Checks:                  checks,
		CompilerDiagnostics:     compilerDiagnostics,
		CompilerWarnings:        compilerWarnings,
		TestsPassed:             testsPassed,
		BrowserVerified:         browserVerified,
		BrowserErrors:           browserErrors,
		Viewports:               viewports,
		UnavailableCapabilities: unavailable,
	}
}

func hasDesktopAndMobileViewports(viewports []string) bool {
	hasDesktop, hasMobile := false, false
	for _, vp := range viewports {
		norm := strings.ToLower(strings.TrimSpace(vp))
		switch {
		case norm == "desktop":
			hasDesktop = true
		case norm == "mobile":
			hasMobile = true
		case strings.Contains(norm, "x"):
			parts := strings.SplitN(norm, "x", 2)
			w, err := strconv.Atoi(strings.TrimSpace(parts[0]))
			if err == nil && w > 0 {
				if w >= 1024 {
					hasDesktop = true
				} else if w <= 480 {
					hasMobile = true
				}
			}
		}
	}
	return hasDesktop && hasMobile
}

func evaluateMaxFileLinesCheck(files []toolchain.File) CheckResult {
	if len(files) == 0 {
		return CheckResult{ID: "max_file_lines", Name: "max_file_lines", Status: CheckPassed, Required: true, Detail: "No generated files to inspect."}
	}
	fileMap := make(map[string][]byte, len(files))
	for _, f := range files {
		fileMap[f.Path] = []byte(f.Content)
	}
	violations := governance.CheckFilesLineLimits(fileMap)
	if len(violations) > 0 {
		return CheckResult{
			ID:       "max_file_lines",
			Name:     "max_file_lines",
			Status:   CheckFailed,
			Required: true,
			Detail:   governance.FormatLineViolations(violations),
		}
	}
	return CheckResult{ID: "max_file_lines", Name: "max_file_lines", Status: CheckPassed, Required: true}
}
