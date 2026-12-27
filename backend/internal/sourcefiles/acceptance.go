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
	Metric  string  `json:"metric"` // "statement" | "line" | "branch" | "function" | "semantic_target" | "semantic_node" | "semantic_branch"
	Percent float64 `json:"percent"`
}

// DevelopmentAcceptanceStatus summarizes revision-bound AGENT_REPORTED development readiness,
// intentionally separate from server-verified TRUSTED_VERIFIED publication.
type DevelopmentAcceptanceStatus struct {
	ProjectID                      string             `json:"projectId"`
	AuthoringMode                  string             `json:"authoringMode"`
	Revision                       int64              `json:"revision"`
	TreeDigest                     string             `json:"treeDigest"`
	GitLinkage                     *TrustedGitLinkage `json:"gitLinkage,omitempty"`
	Provenance                     string             `json:"provenance"`
	TrustedForPublish              bool               `json:"trustedForPublish"`
	DevelopmentAcceptance          string             `json:"developmentAcceptance"` // "ready_for_leader_review" | "failed" | "blocked" | "missing"
	VerificationMode               string             `json:"verificationMode"`      // "wip_pending" | "final_failed" | "final_ready"
	FullVerificationRequiredForWIP bool               `json:"fullVerificationRequiredForWip"`
	AutoCIRequired                 bool               `json:"autoCiRequired"`
	PublicationStatus              string             `json:"publicationStatus"`
	SandboxInvocationsRequired     int                `json:"sandboxInvocationsRequired"`
	Manifest                       AcceptanceManifest `json:"manifest"`
	Reasons                        []string           `json:"reasons,omitempty"`
	CurrentReports                 []AgentReport      `json:"currentReports"`
	SupersededReportCount          int                `json:"supersededReportCount"`
	HistoricalReportCount          int                `json:"historicalReportCount"`
}

// ValidateReportCoverageMetrics normalizes, validates metric names, and rejects duplicate (scope, metric) pairs.
func ValidateReportCoverageMetrics(in []ReportCoverageMetric) ([]ReportCoverageMetric, bool) {
	if len(in) == 0 {
		return nil, true
	}
	seen := make(map[string]bool, len(in))
	out := make([]ReportCoverageMetric, 0, len(in))
	for _, m := range in {
		sc := strings.TrimSpace(m.Scope)
		mt := strings.TrimSpace(m.Metric)
		if sc == "" || !IsValidCoverageMetric(mt) || m.Percent < 0 || m.Percent > 100 {
			return nil, false
		}
		key := sc + "|" + mt
		if seen[key] {
			return nil, false
		}
		seen[key] = true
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
// reports satisfy the stack-aware manifest, >90% per-scope/metric coverage, 0 warnings/errors,
// and trusted GitHub linkage (with rerun supersession on the same revision).
func EvaluateDevelopmentAcceptance(
	projectID, authoringMode string,
	reports []AgentReport,
	currentRevision int64,
	currentDigest string,
	manifest AcceptanceManifest,
	linkage *TrustedGitLinkage,
) DevelopmentAcceptanceStatus {
	out := DevelopmentAcceptanceStatus{
		ProjectID:                      projectID,
		AuthoringMode:                  authoringMode,
		Revision:                       currentRevision,
		TreeDigest:                     currentDigest,
		GitLinkage:                     linkage,
		Provenance:                     ProvenanceAgentReported,
		TrustedForPublish:              false,
		VerificationMode:               "wip_pending",
		FullVerificationRequiredForWIP: false,
		AutoCIRequired:                 false,
		PublicationStatus:              "separate_explicit_operation",
		SandboxInvocationsRequired:     0,
		Manifest:                       manifest,
		CurrentReports:                 []AgentReport{},
	}

	// Group current-revision reports by (effectiveStack, CheckKind); latest submission per key supersedes older ones on same revision.
	singleLang := ""
	if len(manifest.Languages) == 1 {
		singleLang = manifest.Languages[0]
	}
	type stackKindKey struct{ stack, kind string }
	latestByKey := map[stackKindKey]AgentReport{}
	var untypedCurrent []AgentReport
	for _, r := range reports {
		if r.Revision != currentRevision || r.TreeDigest != currentDigest {
			out.HistoricalReportCount++
			continue
		}
		kind := strings.TrimSpace(r.CheckKind)
		if kind == "" {
			untypedCurrent = append(untypedCurrent, r)
			continue
		}
		st := strings.ToLower(strings.TrimSpace(r.Stack))
		if st == "" && singleLang != "" {
			st = singleLang
		}
		key := stackKindKey{stack: st, kind: kind}
		prev, exists := latestByKey[key]
		if !exists || r.SubmittedAt.After(prev.SubmittedAt) || (r.SubmittedAt.Equal(prev.SubmittedAt) && r.ID > prev.ID) {
			if exists {
				out.SupersededReportCount++
			}
			latestByKey[key] = r
		} else {
			out.SupersededReportCount++
		}
	}

	activeReports := make([]AgentReport, 0, len(latestByKey)+len(untypedCurrent))
	for _, r := range latestByKey {
		activeReports = append(activeReports, r)
	}
	activeReports = append(activeReports, untypedCurrent...)
	out.CurrentReports = activeReports

	if manifest.BlockedReason != "" {
		out.DevelopmentAcceptance = "blocked"
		out.Reasons = []string{manifest.BlockedReason}
		return out
	}
	if len(manifest.RequiredCoverageScopes) == 0 {
		out.DevelopmentAcceptance = "blocked"
		out.Reasons = []string{"manifest requires at least one verifiable coverage scope"}
		return out
	}

	if len(activeReports) == 0 {
		out.DevelopmentAcceptance = "missing"
		out.Reasons = []string{"no AGENT_REPORTED execution report matches the current revision and digest"}
		return out
	}

	var failReasons []string
	var blockReasons []string

	// Build allowed scope->metric lookup from manifest.
	allowedScopes := map[string]map[string]bool{}
	for _, reqScope := range manifest.RequiredCoverageScopes {
		mSet := map[string]bool{}
		for _, mt := range reqScope.Metrics {
			mSet[mt] = true
		}
		allowedScopes[reqScope.Scope] = mSet
	}

	reportedCov := map[string]map[string]float64{}

	for _, r := range activeReports {
		if r.Status == "failed" || r.ExitCode != 0 || r.TestsFailed > 0 || r.WarningsCount > 0 || r.ErrorsCount > 0 {
			failReasons = append(failReasons, fmt.Sprintf("report %s (%s): status=%s exitCode=%d failed=%d warnings=%d errors=%d",
				r.TaskName, r.ID, r.Status, r.ExitCode, r.TestsFailed, r.WarningsCount, r.ErrorsCount))
		}
		if r.Status == "blocked" || r.Status == "skipped" || r.TestsSkipped > 0 {
			blockReasons = append(blockReasons, fmt.Sprintf("report %s (%s): status=%s skipped=%d",
				r.TaskName, r.ID, r.Status, r.TestsSkipped))
		}
		if r.CheckKind == "unit_tests" && r.Status == "passed" && (r.TestsTotal <= 0 || r.TestsPassed <= 0) {
			failReasons = append(failReasons, fmt.Sprintf("unit_tests report %s must record nonzero passing tests", r.ID))
		}
		if r.Status == "passed" && (strings.TrimSpace(r.Command) == "" || strings.TrimSpace(r.ExecutionLocation) == "" || len(r.ToolchainVersions) == 0) {
			failReasons = append(failReasons, fmt.Sprintf("report %s (%s) missing required command, executionLocation, or toolchainVersions", r.TaskName, r.ID))
		}
		for _, cm := range r.CoverageMetrics {
			allowedMetrics, ok := allowedScopes[cm.Scope]
			if !ok {
				failReasons = append(failReasons, fmt.Sprintf("unknown coverage scope %q not present in canonical manifest", cm.Scope))
				continue
			}
			if !allowedMetrics[cm.Metric] {
				failReasons = append(failReasons, fmt.Sprintf("disallowed coverage metric %q for scope %q", cm.Metric, cm.Scope))
				continue
			}
			if _, ok := reportedCov[cm.Scope]; !ok {
				reportedCov[cm.Scope] = map[string]float64{}
			}
			if _, dup := reportedCov[cm.Scope][cm.Metric]; dup {
				failReasons = append(failReasons, fmt.Sprintf("duplicate coverage metric %s for scope %s", cm.Metric, cm.Scope))
				continue
			}
			reportedCov[cm.Scope][cm.Metric] = cm.Percent
			if cm.Percent <= MinAgentCoverageThreshold {
				failReasons = append(failReasons, fmt.Sprintf("coverage %s (%s) = %.2f%% does not exceed %.0f%%", cm.Scope, cm.Metric, cm.Percent, MinAgentCoverageThreshold))
			}
		}
	}

	// Verify all required check categories per stack from manifest have active reports.
	if len(manifest.RequiredStackChecks) > 0 {
		for _, reqStack := range manifest.RequiredStackChecks {
			for _, reqKind := range reqStack.CheckKinds {
				if _, ok := latestByKey[stackKindKey{stack: reqStack.Stack, kind: reqKind}]; !ok {
					if len(manifest.Languages) > 1 {
						blockReasons = append(blockReasons, fmt.Sprintf("missing required checkKind %q for stack %q", reqKind, reqStack.Stack))
					} else {
						blockReasons = append(blockReasons, fmt.Sprintf("missing required checkKind %q", reqKind))
					}
				}
			}
		}
	} else {
		for _, reqKind := range manifest.RequiredCheckKinds {
			if _, ok := latestByKey[stackKindKey{stack: singleLang, kind: reqKind}]; !ok {
				blockReasons = append(blockReasons, fmt.Sprintf("missing required checkKind %q", reqKind))
			}
		}
	}

	// Verify every required scope and metric in manifest is covered >90%.
	for _, reqScope := range manifest.RequiredCoverageScopes {
		gotMetrics, ok := reportedCov[reqScope.Scope]
		if !ok {
			blockReasons = append(blockReasons, fmt.Sprintf("missing coverage for required scope %q", reqScope.Scope))
			continue
		}
		for _, mt := range reqScope.Metrics {
			if _, has := gotMetrics[mt]; !has {
				blockReasons = append(blockReasons, fmt.Sprintf("missing %s coverage metric for scope %q", mt, reqScope.Scope))
			}
		}
	}

	// Verify trusted GitHub linkage and full 40-hex SHA binding on EVERY active report contributing to acceptance.
	if linkage == nil || !linkage.Linked || !linkage.InSync || !IsValidFullGitSHA(linkage.RemoteHeadSHA) {
		reason := "trusted GitHub linkage and in-sync 40-hex remoteHeadSha are required"
		if linkage != nil && strings.TrimSpace(linkage.BlockReason) != "" {
			reason = linkage.BlockReason
		}
		blockReasons = append(blockReasons, reason)
	} else {
		for _, r := range activeReports {
			if !IsValidFullGitSHA(r.GitSHA) || r.GitSHA != linkage.RemoteHeadSHA {
				failReasons = append(failReasons, fmt.Sprintf("report %s (%s) gitSha %q does not match linked remoteHeadSha %q", r.TaskName, r.CheckKind, r.GitSHA, linkage.RemoteHeadSHA))
			}
		}
	}

	switch {
	case len(failReasons) > 0:
		out.DevelopmentAcceptance = "failed"
		out.VerificationMode = "final_failed"
		out.Reasons = failReasons
	case len(blockReasons) > 0:
		out.DevelopmentAcceptance = "blocked"
		out.VerificationMode = "wip_pending"
		out.Reasons = blockReasons
	default:
		out.DevelopmentAcceptance = "ready_for_leader_review"
		out.VerificationMode = "final_ready"
	}
	return out
}
