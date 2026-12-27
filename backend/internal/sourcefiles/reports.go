package sourcefiles

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	reportsDirName          = ".reports"
	ProvenanceAgentReported = "AGENT_REPORTED"
	MaxReportLogBytes       = 16 * 1024
	MaxReportBytes          = 64 * 1024
	MaxRetainedReports      = 100
)

var (
	ErrStaleReport   = errors.New("agent report does not match current committed revision")
	ErrInvalidReport = errors.New("invalid agent report")
)

// QuarantinedArtifactRef records an untrusted external artifact reference attached to an agent report.
type QuarantinedArtifactRef struct {
	Path        string `json:"path"`
	MediaType   string `json:"mediaType,omitempty"`
	SizeBytes   int64  `json:"sizeBytes"`
	SHA256      string `json:"sha256,omitempty"`
	Quarantined bool   `json:"quarantined"`
}

// AgentReportInput submits an untrusted, revision-bound execution report from an external agent session.
type AgentReportInput struct {
	Revision          int64                    `json:"revision"`
	TreeDigest        string                   `json:"treeDigest,omitempty"`
	SessionID         string                   `json:"sessionId,omitempty"`
	Environment       string                   `json:"environment,omitempty"`
	ExecutionLocation string                   `json:"executionLocation,omitempty"`
	ToolchainVersions map[string]string        `json:"toolchainVersions,omitempty"`
	GitSHA            string                   `json:"gitSha,omitempty"`
	CheckKind         string                   `json:"checkKind,omitempty"`
	TaskName          string                   `json:"taskName"`
	Command           string                   `json:"command,omitempty"`
	Status            string                   `json:"status"` // "passed" | "failed" | "skipped" | "blocked"
	ExitCode          int                      `json:"exitCode"`
	TestsTotal        int                      `json:"testsTotal,omitempty"`
	TestsPassed       int                      `json:"testsPassed,omitempty"`
	TestsFailed       int                      `json:"testsFailed,omitempty"`
	TestsSkipped      int                      `json:"testsSkipped,omitempty"`
	WarningsCount     int                      `json:"warningsCount,omitempty"`
	ErrorsCount       int                      `json:"errorsCount,omitempty"`
	CoverageMetrics   []ReportCoverageMetric   `json:"coverageMetrics,omitempty"`
	Summary           string                   `json:"summary"`
	LogExcerpt        string                   `json:"logExcerpt,omitempty"`
	Artifacts         []QuarantinedArtifactRef `json:"artifacts,omitempty"`
}

// AgentReport is a persisted untrusted report explicitly stamped Provenance=AGENT_REPORTED.
type AgentReport struct {
	ID                string                   `json:"id"`
	ProjectID         string                   `json:"projectId"`
	Revision          int64                    `json:"revision"`
	TreeDigest        string                   `json:"treeDigest"`
	Provenance        string                   `json:"provenance"`
	TrustedForPublish bool                     `json:"trustedForPublish"`
	SessionID         string                   `json:"sessionId,omitempty"`
	Author            string                   `json:"author,omitempty"`
	Environment       string                   `json:"environment,omitempty"`
	ExecutionLocation string                   `json:"executionLocation,omitempty"`
	ToolchainVersions map[string]string        `json:"toolchainVersions,omitempty"`
	GitSHA            string                   `json:"gitSha,omitempty"`
	CheckKind         string                   `json:"checkKind,omitempty"`
	TaskName          string                   `json:"taskName"`
	Command           string                   `json:"command,omitempty"`
	Status            string                   `json:"status"`
	ExitCode          int                      `json:"exitCode"`
	TestsTotal        int                      `json:"testsTotal,omitempty"`
	TestsPassed       int                      `json:"testsPassed,omitempty"`
	TestsFailed       int                      `json:"testsFailed,omitempty"`
	TestsSkipped      int                      `json:"testsSkipped,omitempty"`
	WarningsCount     int                      `json:"warningsCount,omitempty"`
	ErrorsCount       int                      `json:"errorsCount,omitempty"`
	CoverageMetrics   []ReportCoverageMetric   `json:"coverageMetrics,omitempty"`
	ReportDigest      string                   `json:"reportDigest,omitempty"`
	Summary           string                   `json:"summary"`
	LogExcerpt        string                   `json:"logExcerpt,omitempty"`
	Artifacts         []QuarantinedArtifactRef `json:"artifacts,omitempty"`
	SubmittedAt       time.Time                `json:"submittedAt"`
}

func isValidReportStatus(s string) bool {
	switch s {
	case "passed", "failed", "skipped", "blocked":
		return true
	default:
		return false
	}
}

// SubmitReport validates provenance/bounds and persists a revision-bound AGENT_REPORTED record.
func (s *Service) SubmitReport(ctx context.Context, projectID, author string, in AgentReportInput) (AgentReport, error) {
	if err := ctx.Err(); err != nil {
		return AgentReport{}, err
	}
	taskName := strings.TrimSpace(in.TaskName)
	status := strings.ToLower(strings.TrimSpace(in.Status))
	summary := strings.TrimSpace(in.Summary)
	command := strings.TrimSpace(in.Command)
	environment := strings.TrimSpace(in.Environment)
	sessionID := strings.TrimSpace(in.SessionID)
	if taskName == "" || len(taskName) > 128 ||
		!isValidReportStatus(status) ||
		summary == "" || len(summary) > 1024 ||
		len(command) > 512 ||
		len(environment) > 256 ||
		len(sessionID) > 128 {
		return AgentReport{}, ErrInvalidReport
	}
	if status == "passed" && (in.ExitCode != 0 || in.TestsFailed > 0 || in.WarningsCount > 0 || in.ErrorsCount > 0) {
		return AgentReport{}, ErrInvalidReport
	}
	if in.TestsTotal < 0 || in.TestsPassed < 0 || in.TestsFailed < 0 || in.TestsSkipped < 0 || in.WarningsCount < 0 || in.ErrorsCount < 0 {
		return AgentReport{}, ErrInvalidReport
	}
	cleanCov, ok := ValidateReportCoverageMetrics(in.CoverageMetrics)
	if !ok {
		return AgentReport{}, ErrInvalidReport
	}
	srcRoot, err := s.sourceRoot(projectID)
	if err != nil {
		return AgentReport{}, err
	}

	logExcerpt := in.LogExcerpt
	if len(logExcerpt) > MaxReportLogBytes {
		logExcerpt = logExcerpt[:MaxReportLogBytes]
	}

	var artifacts []QuarantinedArtifactRef
	for _, a := range in.Artifacts {
		if len(artifacts) >= 20 {
			break
		}
		p := strings.TrimSpace(a.Path)
		if p == "" {
			continue
		}
		artifacts = append(artifacts, QuarantinedArtifactRef{
			Path:        p,
			MediaType:   strings.TrimSpace(a.MediaType),
			SizeBytes:   a.SizeBytes,
			SHA256:      strings.TrimSpace(a.SHA256),
			Quarantined: true, // Always quarantined; external artifacts are untrusted.
		})
	}

	unlock := s.lockWrite(projectID)
	defer unlock()

	if _, statErr := os.Stat(srcRoot); errors.Is(statErr, os.ErrNotExist) {
		return AgentReport{}, ErrNotFound
	}

	var out AgentReport
	err = withFileLock(srcRoot, true, func() error {
		marker, exists, rErr := resolveCommittedMarker(srcRoot)
		if rErr != nil {
			return rErr
		}
		if !exists {
			return ErrNotFound
		}
		if in.Revision != marker.Revision {
			return ErrStaleReport
		}
		if trimmedDigest := strings.TrimSpace(in.TreeDigest); trimmedDigest == "" || trimmedDigest != marker.TreeDigest {
			return ErrStaleReport
		}

		now := time.Now().UTC()
		id := now.Format("20060102T150405.000000000Z") + "-" + uuid.NewString()[:8]
		rep := AgentReport{
			ID:                id,
			ProjectID:         projectID,
			Revision:          marker.Revision,
			TreeDigest:        marker.TreeDigest,
			Provenance:        ProvenanceAgentReported,
			TrustedForPublish: false,
			SessionID:         strings.TrimSpace(in.SessionID),
			Author:            author,
			Environment:       strings.TrimSpace(in.Environment),
			ExecutionLocation: strings.TrimSpace(in.ExecutionLocation),
			ToolchainVersions: in.ToolchainVersions,
			GitSHA:            strings.TrimSpace(in.GitSHA),
			CheckKind:         strings.TrimSpace(in.CheckKind),
			TaskName:          taskName,
			Command:           strings.TrimSpace(in.Command),
			Status:            status,
			ExitCode:          in.ExitCode,
			TestsTotal:        in.TestsTotal,
			TestsPassed:       in.TestsPassed,
			TestsFailed:       in.TestsFailed,
			TestsSkipped:      in.TestsSkipped,
			WarningsCount:     in.WarningsCount,
			ErrorsCount:       in.ErrorsCount,
			CoverageMetrics:   cleanCov,
			Summary:           summary,
			LogExcerpt:        logExcerpt,
			Artifacts:         artifacts,
			SubmittedAt:       now,
		}
		rep.ReportDigest = ComputeReportDigest(rep)
		raw, mErr := json.MarshalIndent(rep, "", "  ")
		if mErr != nil {
			return mErr
		}
		if len(raw) > MaxReportBytes {
			return ErrInvalidReport
		}

		repDir := filepath.Join(srcRoot, reportsDirName)
		if err := os.MkdirAll(repDir, 0o750); err != nil {
			return err
		}
		if err := writeAtomic(filepath.Join(repDir, id+".json"), append(raw, '\n'), 0o600); err != nil {
			return err
		}
		pruneOldReports(repDir, MaxRetainedReports)
		out = rep
		return nil
	})
	return out, err
}

// ListReports returns persisted AGENT_REPORTED records ordered newest first.
func (s *Service) ListReports(ctx context.Context, projectID string, revision int64, limit int) ([]AgentReport, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > MaxRetainedReports {
		limit = MaxRetainedReports
	}
	srcRoot, err := s.sourceRoot(projectID)
	if err != nil {
		return nil, err
	}
	unlock := s.lockRead(projectID)
	defer unlock()

	repDir := filepath.Join(srcRoot, reportsDirName)
	if _, statErr := os.Stat(repDir); errors.Is(statErr, os.ErrNotExist) {
		return []AgentReport{}, nil
	}
	var out []AgentReport
	err = withFileLock(srcRoot, false, func() error {
		entries, rErr := os.ReadDir(repDir)
		if rErr != nil {
			return rErr
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			raw, fErr := os.ReadFile(filepath.Join(repDir, entry.Name()))
			if fErr != nil {
				continue
			}
			var rep AgentReport
			if json.Unmarshal(raw, &rep) != nil {
				continue
			}
			if revision > 0 && rep.Revision != revision {
				continue
			}
			out = append(out, rep)
		}
		sort.Slice(out, func(i, j int) bool {
			return out[i].SubmittedAt.After(out[j].SubmittedAt)
		})
		if len(out) > limit {
			out = out[:limit]
		}
		return nil
	})
	return out, err
}

func pruneOldReports(repDir string, keep int) {
	entries, err := os.ReadDir(repDir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	if len(names) <= keep {
		return
	}
	sort.Strings(names)
	for i := 0; i < len(names)-keep; i++ {
		_ = os.Remove(filepath.Join(repDir, names[i]))
	}
}
