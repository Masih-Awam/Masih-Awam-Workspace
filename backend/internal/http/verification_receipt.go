package httpapi

import (
	"strings"
)

// ExactCoverageEvidence records exact covered/total counts for low-code verification.
type ExactCoverageEvidence struct {
	TargetsCovered  int    `json:"targets_covered"`
	TargetsTotal    int    `json:"targets_total"`
	NodesCovered    int    `json:"nodes_covered"`
	NodesTotal      int    `json:"nodes_total"`
	BranchesCovered int    `json:"branches_covered"`
	BranchesTotal   int    `json:"branches_total"`
	Status          string `json:"status"`
}

// VerificationReceipt is the unified v2 revision-bound verification wire contract shared across Go and TypeScript.
type VerificationReceipt struct {
	SchemaVersion           int                    `json:"schema_version"`
	AccountID               string                 `json:"account_id"`
	ProjectID               string                 `json:"project_id"`
	ContractRevision        int                    `json:"contract_revision"`
	ContractDigest          string                 `json:"contract_digest"`
	BaseRevision            string                 `json:"base_revision"`
	AppliedRevision         string                 `json:"applied_revision"`
	CandidateDigest         string                 `json:"candidate_digest"`
	GenerationRunID         string                 `json:"generation_run_id"`
	RunID                   string                 `json:"run_id"`
	IssuedAt                string                 `json:"issued_at"`
	Status                  string                 `json:"status"`
	Applied                 bool                   `json:"applied"`
	RequirementResults      map[string]string      `json:"requirement_results"`
	CompilerDiagnostics     []string               `json:"compiler_diagnostics"`
	CompilerWarnings        int                    `json:"compiler_warnings"`
	TestsPassed             bool                   `json:"tests_passed"`
	CoveragePercent         float64                `json:"coverage_percent"`
	ExactCoverage           *ExactCoverageEvidence `json:"exact_coverage,omitempty"`
	MeaningfulAssertions    int                    `json:"meaningful_assertions"`
	UnavailableCapabilities []string               `json:"unavailable_capabilities,omitempty"`
	BrowserVerified         bool                   `json:"browser_verified"`
	BrowserErrors           []string               `json:"browser_errors"`
	Viewports               []string               `json:"viewports"`
	ToolchainAvailable      bool                   `json:"toolchain_available"`
}

// ServerReceiptInput holds authoritative server-side verification results (never untrusted client claims).
type ServerReceiptInput struct {
	AccountID            string
	ProjectID            string
	ContractRevision     int
	ContractDigest       string
	BaseRevision         string
	AppliedRevision      string
	CandidateDigest      string
	GenerationRunID      string
	RunID                string
	IssuedAt             string
	Verified             bool
	ToolchainAvailable   bool
	CompilerDiagnostics  []string
	TestsPassed          bool
	ExactCoverage        *ExactCoverageEvidence
	MeaningfulAssertions int
	BrowserVerified      bool
	BrowserErrors        []string
	Viewports            []string
	RequirementIDs       []string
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
// server-owned execution results (never from untrusted client-supplied verification claims).
func BuildServerVerifiedReceipt(in ServerReceiptInput) VerificationReceipt {
	compilerDiagnostics := sanitizeReceiptMessages(in.CompilerDiagnostics, 100, 1900)
	browserErrors := sanitizeReceiptMessages(in.BrowserErrors, 50, 1900)
	status := "failed"
	if !in.ToolchainAvailable {
		status = "blocked"
	} else if in.Verified && in.TestsPassed && len(compilerDiagnostics) == 0 {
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
		case status == "passed" && in.BrowserVerified:
			reqResults[trimmed] = "passed"
		case status == "failed":
			reqResults[trimmed] = "failed"
		default:
			reqResults[trimmed] = "skipped"
		}
	}
	covPct := 0.0
	if in.ExactCoverage != nil && in.ExactCoverage.TargetsTotal > 0 {
		covPct = float64(in.ExactCoverage.TargetsCovered) * 100 / float64(in.ExactCoverage.TargetsTotal)
	}
	viewports := in.Viewports
	if viewports == nil {
		viewports = []string{}
	}
	return VerificationReceipt{
		SchemaVersion:        2,
		AccountID:            in.AccountID,
		ProjectID:            in.ProjectID,
		ContractRevision:     in.ContractRevision,
		ContractDigest:       in.ContractDigest,
		BaseRevision:         in.BaseRevision,
		AppliedRevision:      in.AppliedRevision,
		CandidateDigest:      in.CandidateDigest,
		GenerationRunID:      in.GenerationRunID,
		RunID:                in.RunID,
		IssuedAt:             in.IssuedAt,
		Status:               status,
		Applied:              true,
		RequirementResults:   reqResults,
		CompilerDiagnostics:  compilerDiagnostics,
		CompilerWarnings:     0,
		TestsPassed:          in.TestsPassed && in.ToolchainAvailable,
		CoveragePercent:      covPct,
		ExactCoverage:        in.ExactCoverage,
		MeaningfulAssertions: in.MeaningfulAssertions,
		BrowserVerified:      in.BrowserVerified,
		BrowserErrors:        browserErrors,
		Viewports:            viewports,
		ToolchainAvailable:   in.ToolchainAvailable,
	}
}
