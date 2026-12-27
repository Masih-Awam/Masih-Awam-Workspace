package sourcefiles

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// MinAgentCoverageThreshold is the strict >90% coverage bar (90.00% fails).
const MinAgentCoverageThreshold = 90.0

// ReportCoverageMetric records one measured coverage metric for a specific scope (package/file/model).
type ReportCoverageMetric struct {
	Scope   string  `json:"scope"`
	Metric  string  `json:"metric"` // e.g. "statement", "line", "branch", "function", "semantic_target"
	Percent float64 `json:"percent"`
}

// DevelopmentAcceptanceStatus summarizes revision-bound AGENT_REPORTED development readiness,
// intentionally separate from server-verified TRUSTED_VERIFIED publication.
type DevelopmentAcceptanceStatus struct {
	ProjectID                  string        `json:"projectId"`
	AuthoringMode              string        `json:"authoringMode"`
	Revision                   int64         `json:"revision"`
	TreeDigest                 string        `json:"treeDigest"`
	GitSHA                     string        `json:"gitSha,omitempty"`
	Provenance                 string        `json:"provenance"`
	TrustedForPublish          bool          `json:"trustedForPublish"`
	DevelopmentAcceptance      string        `json:"developmentAcceptance"` // "ready_for_leader_review" | "failed" | "blocked" | "missing"
	PublicationStatus          string        `json:"publicationStatus"`
	SandboxInvocationsRequired int           `json:"sandboxInvocationsRequired"`
	Reasons                    []string      `json:"reasons,omitempty"`
	CurrentReports             []AgentReport `json:"currentReports"`
	HistoricalReportCount      int           `json:"historicalReportCount"`
}

// ValidateReportCoverageMetrics normalizes and validates coverage metric entries.
func ValidateReportCoverageMetrics(in []ReportCoverageMetric) ([]ReportCoverageMetric, bool) {
	if len(in) == 0 {
		return nil, true
	}
	out := make([]ReportCoverageMetric, 0, len(in))
	for _, m := range in {
		sc := strings.TrimSpace(m.Scope)
		mt := strings.TrimSpace(m.Metric)
		if sc == "" || mt == "" || m.Percent < 0 || m.Percent > 100 {
			return nil, false
		}
		out = append(out, ReportCoverageMetric{Scope: sc, Metric: mt, Percent: m.Percent})
	}
	return out, true
}

// ComputeReportDigest returns a deterministic SHA-256 digest of an AgentReport's immutable fields.
func ComputeReportDigest(rep AgentReport) string {
	copyRep := rep
	copyRep.ReportDigest = ""
	raw, _ := json.Marshal(copyRep)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// EvaluateDevelopmentAcceptance evaluates whether current revision-bound AGENT_REPORTED
// reports satisfy >90% coverage, 0 warnings/errors, and matching Git SHA (when linked).
func EvaluateDevelopmentAcceptance(
	projectID, authoringMode string,
	reports []AgentReport,
	currentRevision int64,
	currentDigest, expectedGitSHA string,
) DevelopmentAcceptanceStatus {
	out := DevelopmentAcceptanceStatus{
		ProjectID:                  projectID,
		AuthoringMode:              authoringMode,
		Revision:                   currentRevision,
		TreeDigest:                 currentDigest,
		GitSHA:                     strings.TrimSpace(expectedGitSHA),
		Provenance:                 ProvenanceAgentReported,
		TrustedForPublish:          false,
		PublicationStatus:          "separate_explicit_operation",
		SandboxInvocationsRequired: 0,
		CurrentReports:             []AgentReport{},
	}

	for _, r := range reports {
		if r.Revision == currentRevision && r.TreeDigest == currentDigest {
			out.CurrentReports = append(out.CurrentReports, r)
		} else {
			out.HistoricalReportCount++
		}
	}
	if len(out.CurrentReports) == 0 {
		out.DevelopmentAcceptance = "missing"
		out.Reasons = []string{"no AGENT_REPORTED execution report matches the current revision and digest"}
		return out
	}

	var failReasons []string
	var blockReasons []string
	hasCoverage := false
	gitMatched := out.GitSHA == ""

	for _, r := range out.CurrentReports {
		if r.Status == "failed" || r.ExitCode != 0 || r.TestsFailed > 0 || r.WarningsCount > 0 || r.ErrorsCount > 0 {
			failReasons = append(failReasons, fmt.Sprintf("report %s (%s): status=%s exitCode=%d failed=%d warnings=%d errors=%d",
				r.TaskName, r.ID, r.Status, r.ExitCode, r.TestsFailed, r.WarningsCount, r.ErrorsCount))
		}
		if r.Status == "blocked" || r.Status == "skipped" || r.TestsSkipped > 0 {
			blockReasons = append(blockReasons, fmt.Sprintf("report %s (%s): status=%s skipped=%d",
				r.TaskName, r.ID, r.Status, r.TestsSkipped))
		}
		if out.GitSHA != "" && strings.TrimSpace(r.GitSHA) != "" {
			if strings.TrimSpace(r.GitSHA) != out.GitSHA {
				failReasons = append(failReasons, fmt.Sprintf("report %s gitSha %q does not match expected %q", r.TaskName, r.GitSHA, out.GitSHA))
			} else {
				gitMatched = true
			}
		}
		for _, cm := range r.CoverageMetrics {
			hasCoverage = true
			if cm.Percent <= MinAgentCoverageThreshold {
				failReasons = append(failReasons, fmt.Sprintf("coverage %s (%s) = %.2f%% does not exceed %.0f%%", cm.Scope, cm.Metric, cm.Percent, MinAgentCoverageThreshold))
			}
		}
	}

	if out.GitSHA != "" && !gitMatched {
		failReasons = append(failReasons, fmt.Sprintf("no current report is bound to expected gitSha %q", out.GitSHA))
	}
	if !hasCoverage {
		blockReasons = append(blockReasons, "missing measured coverage metrics (>90% required)")
	}

	switch {
	case len(failReasons) > 0:
		out.DevelopmentAcceptance = "failed"
		out.Reasons = failReasons
	case len(blockReasons) > 0:
		out.DevelopmentAcceptance = "blocked"
		out.Reasons = blockReasons
	default:
		out.DevelopmentAcceptance = "ready_for_leader_review"
	}
	return out
}
