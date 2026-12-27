package mcpserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

type exportGeneratedSourceInput struct {
	ProjectID string `json:"projectId" jsonschema:"Low-Code project identifier"`
	Cursor    string `json:"cursor,omitempty" jsonschema:"Optional pagination cursor (last file path)"`
	MaxFiles  int    `json:"maxFiles,omitempty" jsonschema:"Optional max files per page (max 200)"`
}

type exportedGeneratedFile struct {
	Path    string `json:"path"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
	Content string `json:"content"`
}

type exportGeneratedSourceOutput struct {
	ProjectID                  string                  `json:"projectId"`
	Kind                       string                  `json:"kind"`
	StackID                    string                  `json:"stackId"`
	Revision                   int64                   `json:"revision"`
	SnapshotDigest             string                  `json:"snapshotDigest"`
	TotalFiles                 int                     `json:"totalFiles"`
	HasMore                    bool                    `json:"hasMore"`
	NextCursor                 string                  `json:"nextCursor,omitempty"`
	SandboxInvocationsRequired int                     `json:"sandboxInvocationsRequired"`
	Files                      []exportedGeneratedFile `json:"files"`
}

type projectReportSubmitInput struct {
	ProjectID         string                               `json:"projectId" jsonschema:"Workspace project identifier (High-Code or Low-Code)"`
	Revision          int64                                `json:"revision" jsonschema:"Exact canonical revision this report was executed against"`
	TreeDigest        string                               `json:"treeDigest" jsonschema:"Exact treeDigest (High-Code) or snapshotDigest (Low-Code) for the revision"`
	SessionID         string                               `json:"sessionId,omitempty" jsonschema:"External agent session identifier"`
	Environment       string                               `json:"environment,omitempty" jsonschema:"Actual external execution environment (OS/arch/toolchain)"`
	ExecutionLocation string                               `json:"executionLocation,omitempty" jsonschema:"Where checks ran (e.g. external_cloud_agent, local_agent)"`
	ToolchainVersions map[string]string                    `json:"toolchainVersions,omitempty" jsonschema:"Measured toolchain versions (e.g. {\"go\":\"1.27\",\"node\":\"22\"})"`
	GitSHA            string                               `json:"gitSha,omitempty" jsonschema:"Pushed Git commit SHA bound to this report"`
	CheckKind         string                               `json:"checkKind,omitempty" jsonschema:"Check category (unit_tests, lint, typecheck, build, audit, full_gate)"`
	TaskName          string                               `json:"taskName" jsonschema:"Task name (e.g. full-gate, unit-tests, lint, build)"`
	Command           string                               `json:"command,omitempty" jsonschema:"Exact command executed"`
	Status            string                               `json:"status" jsonschema:"passed, failed, skipped, or blocked"`
	ExitCode          int                                  `json:"exitCode,omitempty" jsonschema:"Process exit code"`
	TestsTotal        int                                  `json:"testsTotal,omitempty" jsonschema:"Total tests executed"`
	TestsPassed       int                                  `json:"testsPassed,omitempty" jsonschema:"Tests passed"`
	TestsFailed       int                                  `json:"testsFailed,omitempty" jsonschema:"Tests failed"`
	TestsSkipped      int                                  `json:"testsSkipped,omitempty" jsonschema:"Tests skipped"`
	WarningsCount     int                                  `json:"warningsCount,omitempty" jsonschema:"Linter/compiler/audit warning count"`
	ErrorsCount       int                                  `json:"errorsCount,omitempty" jsonschema:"Error count"`
	CoverageMetrics   []sourcefiles.ReportCoverageMetric   `json:"coverageMetrics,omitempty" jsonschema:"Measured coverage per scope and metric (>90% required)"`
	Summary           string                               `json:"summary" jsonschema:"Concise outcome summary"`
	LogExcerpt        string                               `json:"logExcerpt,omitempty" jsonschema:"Bounded log excerpt (max 16 KiB)"`
	Artifacts         []sourcefiles.QuarantinedArtifactRef `json:"artifacts,omitempty" jsonschema:"Optional untrusted artifact metadata references (always quarantined)"`
}

type projectDevStatusInput struct {
	ProjectID      string `json:"projectId" jsonschema:"Workspace project identifier (High-Code or Low-Code)"`
	ExpectedGitSHA string `json:"expectedGitSha,omitempty" jsonschema:"Optional expected Git commit SHA to verify report binding"`
}

func generateLowCodeFiles(p *domain.Project) (int64, string, []toolchain.File, error) {
	doc, err := studio.ParseDocument(p.Data)
	if err != nil {
		return 0, "", nil, err
	}
	rev := studio.VersionOf(doc)
	irProj, err := codegen.ParseProjectJSON(p.ID, p.Data)
	if err != nil {
		return 0, "", nil, err
	}
	var files []toolchain.File
	switch p.Kind {
	case "backend":
		files, err = codegen.GenerateNodeJS(irProj)
	case "fullstack":
		files, err = codegen.GenerateNextJS(irProj)
	default:
		files, err = codegen.GenerateReact(irProj)
	}
	if err != nil {
		return 0, "", nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	h := sha256.New()
	h.Write([]byte(p.Data))
	h.Write([]byte{0})
	for _, f := range files {
		h.Write([]byte(f.Path))
		h.Write([]byte{0})
		h.Write([]byte(f.Content))
		h.Write([]byte{0})
	}
	return rev, hex.EncodeToString(h.Sum(nil)), files, nil
}

func lowCodeReportsDir(projectsDir, projectID string) string {
	return filepath.Join(projectsDir, projectID, ".reports")
}

func submitLowCodeReport(projectsDir, projectID, author string, curRev int64, curDigest string, in projectReportSubmitInput) (sourcefiles.AgentReport, error) {
	taskName := strings.TrimSpace(in.TaskName)
	status := strings.ToLower(strings.TrimSpace(in.Status))
	summary := strings.TrimSpace(in.Summary)
	if taskName == "" || summary == "" || (status != "passed" && status != "failed" && status != "skipped" && status != "blocked") {
		return sourcefiles.AgentReport{}, sourcefiles.ErrInvalidReport
	}
	if status == "passed" && (in.ExitCode != 0 || in.TestsFailed > 0 || in.WarningsCount > 0 || in.ErrorsCount > 0) {
		return sourcefiles.AgentReport{}, sourcefiles.ErrInvalidReport
	}
	if in.Revision != curRev || strings.TrimSpace(in.TreeDigest) != curDigest {
		return sourcefiles.AgentReport{}, sourcefiles.ErrStaleReport
	}
	cleanCov, ok := sourcefiles.ValidateReportCoverageMetrics(in.CoverageMetrics)
	if !ok {
		return sourcefiles.AgentReport{}, sourcefiles.ErrInvalidReport
	}
	now := time.Now().UTC()
	id := now.Format("20060102T150405.000000000Z") + "-" + uuid.NewString()[:8]
	rep := sourcefiles.AgentReport{
		ID:                id,
		ProjectID:         projectID,
		Revision:          curRev,
		TreeDigest:        curDigest,
		Provenance:        sourcefiles.ProvenanceAgentReported,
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
		LogExcerpt:        in.LogExcerpt,
		SubmittedAt:       now,
	}
	rep.ReportDigest = sourcefiles.ComputeReportDigest(rep)
	if strings.TrimSpace(projectsDir) != "" {
		dir := lowCodeReportsDir(projectsDir, projectID)
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return sourcefiles.AgentReport{}, err
		}
		raw, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			return sourcefiles.AgentReport{}, err
		}
		if err := os.WriteFile(filepath.Join(dir, id+".json"), append(raw, '\n'), 0o600); err != nil {
			return sourcefiles.AgentReport{}, err
		}
	}
	return rep, nil
}

func listLowCodeReports(projectsDir, projectID string) []sourcefiles.AgentReport {
	if strings.TrimSpace(projectsDir) == "" {
		return nil
	}
	entries, err := os.ReadDir(lowCodeReportsDir(projectsDir, projectID))
	if err != nil {
		return nil
	}
	var out []sourcefiles.AgentReport
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, rErr := os.ReadFile(filepath.Join(lowCodeReportsDir(projectsDir, projectID), e.Name()))
		if rErr != nil {
			continue
		}
		var rep sourcefiles.AgentReport
		if json.Unmarshal(raw, &rep) == nil {
			out = append(out, rep)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SubmittedAt.After(out[j].SubmittedAt) })
	return out
}

func registerDevAcceptanceTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_export_generated_source",
		Title:       "Export Low-Code Generated Source for Agent Compute",
		Description: "Deterministically generate and export revision-bound Low-Code source files (with SHA-256 digests and snapshotDigest) so external agents can run lint/typecheck/tests/coverage in agent-owned compute without Workspace sandbox.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in exportGeneratedSourceInput) (*mcp.CallToolResult, exportGeneratedSourceOutput, error) {
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, exportGeneratedSourceOutput{}, actionableErr(err)
		}
		if domain.NormalizeAuthoringMode(p.AuthoringMode) == domain.AuthoringModeHighCode {
			return nil, exportGeneratedSourceOutput{}, fmt.Errorf("use source_checkout for High-Code project %q", p.ID)
		}
		rev, digest, files, err := generateLowCodeFiles(p)
		if err != nil {
			return nil, exportGeneratedSourceOutput{}, err
		}
		limit := in.MaxFiles
		if limit <= 0 || limit > 200 {
			limit = 200
		}
		start := 0
		if cursor := strings.TrimSpace(in.Cursor); cursor != "" {
			for i, f := range files {
				if f.Path > cursor {
					start = i
					break
				}
				start = len(files)
			}
		}
		end := min(len(files), start+limit)
		outFiles := make([]exportedGeneratedFile, 0, end-start)
		for _, f := range files[start:end] {
			sum := sha256.Sum256([]byte(f.Content))
			outFiles = append(outFiles, exportedGeneratedFile{
				Path:    f.Path,
				SHA256:  hex.EncodeToString(sum[:]),
				Size:    int64(len(f.Content)),
				Content: f.Content,
			})
		}
		nextCursor := ""
		hasMore := end < len(files)
		if hasMore && len(outFiles) > 0 {
			nextCursor = outFiles[len(outFiles)-1].Path
		}
		return nil, exportGeneratedSourceOutput{
			ProjectID:                  p.ID,
			Kind:                       p.Kind,
			StackID:                    p.StackID,
			Revision:                   rev,
			SnapshotDigest:             digest,
			TotalFiles:                 len(files),
			HasMore:                    hasMore,
			NextCursor:                 nextCursor,
			SandboxInvocationsRequired: 0,
			Files:                      outFiles,
		}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_report_submit",
		Title:       "Submit Revision-Bound Development Report (High-Code & Low-Code)",
		Description: "Submit an untrusted AGENT_REPORTED execution report from agent-owned compute bound to the exact canonical revision and digest. Stamped AGENT_REPORTED (trustedForPublish=false).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectReportSubmitInput) (*mcp.CallToolResult, sourcefiles.AgentReport, error) {
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, sourcefiles.AgentReport{}, actionableErr(err)
		}
		mode := domain.NormalizeAuthoringMode(p.AuthoringMode)
		if mode == domain.AuthoringModeHighCode {
			if deps.SourceFiles == nil {
				return nil, sourcefiles.AgentReport{}, fmt.Errorf("source service not configured")
			}
			rep, rErr := deps.SourceFiles.SubmitReport(ctx, p.ID, scopeAuthor(ctx), sourcefiles.AgentReportInput{
				Revision:          in.Revision,
				TreeDigest:        in.TreeDigest,
				SessionID:         in.SessionID,
				Environment:       in.Environment,
				ExecutionLocation: in.ExecutionLocation,
				ToolchainVersions: in.ToolchainVersions,
				GitSHA:            in.GitSHA,
				CheckKind:         in.CheckKind,
				TaskName:          in.TaskName,
				Command:           in.Command,
				Status:            in.Status,
				ExitCode:          in.ExitCode,
				TestsTotal:        in.TestsTotal,
				TestsPassed:       in.TestsPassed,
				TestsFailed:       in.TestsFailed,
				TestsSkipped:      in.TestsSkipped,
				WarningsCount:     in.WarningsCount,
				ErrorsCount:       in.ErrorsCount,
				CoverageMetrics:   in.CoverageMetrics,
				Summary:           in.Summary,
				LogExcerpt:        in.LogExcerpt,
				Artifacts:         in.Artifacts,
			})
			if rErr != nil {
				return nil, sourcefiles.AgentReport{}, sourceToolErr(rErr)
			}
			return nil, rep, nil
		}
		rev, digest, _, gErr := generateLowCodeFiles(p)
		if gErr != nil {
			return nil, sourcefiles.AgentReport{}, gErr
		}
		rep, rErr := submitLowCodeReport(deps.ProjectsDir, p.ID, scopeAuthor(ctx), rev, digest, in)
		if rErr != nil {
			return nil, sourcefiles.AgentReport{}, sourceToolErr(rErr)
		}
		return nil, rep, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_development_status",
		Title:       "Inspect Revision-Bound Development Acceptance Status",
		Description: "Evaluate AGENT_REPORTED development acceptance (>90% coverage, 0 warnings/errors, revision/Git SHA binding) separately from explicit TRUSTED_VERIFIED publication. Requires zero Workspace sandbox invocations.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectDevStatusInput) (*mcp.CallToolResult, sourcefiles.DevelopmentAcceptanceStatus, error) {
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, sourcefiles.DevelopmentAcceptanceStatus{}, actionableErr(err)
		}
		mode := domain.NormalizeAuthoringMode(p.AuthoringMode)
		if mode == domain.AuthoringModeHighCode {
			if deps.SourceFiles == nil {
				return nil, sourcefiles.DevelopmentAcceptanceStatus{}, fmt.Errorf("source service not configured")
			}
			tree, tErr := deps.SourceFiles.Tree(ctx, p.ID)
			if tErr != nil {
				return nil, sourcefiles.DevelopmentAcceptanceStatus{}, sourceToolErr(tErr)
			}
			reports, rErr := deps.SourceFiles.ListReports(ctx, p.ID, 0, sourcefiles.MaxRetainedReports)
			if rErr != nil {
				return nil, sourcefiles.DevelopmentAcceptanceStatus{}, sourceToolErr(rErr)
			}
			return nil, sourcefiles.EvaluateDevelopmentAcceptance(p.ID, mode, reports, tree.Revision, tree.TreeDigest, in.ExpectedGitSHA), nil
		}
		rev, digest, _, gErr := generateLowCodeFiles(p)
		if gErr != nil {
			return nil, sourcefiles.DevelopmentAcceptanceStatus{}, gErr
		}
		reports := listLowCodeReports(deps.ProjectsDir, p.ID)
		return nil, sourcefiles.EvaluateDevelopmentAcceptance(p.ID, mode, reports, rev, digest, in.ExpectedGitSHA), nil
	})
}
