package mcpserver

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/workspace"
)

type sourceCheckoutInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	Revision  int64  `json:"revision,omitempty" jsonschema:"Optional immutable revision number (defaults to current)"`
	Cursor    string `json:"cursor,omitempty" jsonschema:"Pagination cursor (last path from previous page)"`
	MaxFiles  int    `json:"maxFiles,omitempty" jsonschema:"Optional maximum files per page (max 200)"`
	MaxBytes  int    `json:"maxBytes,omitempty" jsonschema:"Optional maximum content bytes per page (max 2 MiB)"`
}

type sourceCheckpointInput struct {
	ProjectID           string                     `json:"projectId" jsonschema:"The unique project identifier"`
	IdempotencyKey      string                     `json:"idempotencyKey" jsonschema:"Unique key for idempotent checkpoint retries"`
	ExpectedRevision    int64                      `json:"expectedRevision" jsonschema:"Expected base revision for OCC"`
	ExpectedBaseDigests map[string]string          `json:"expectedBaseDigests,omitempty" jsonschema:"Optional map of path -> expected SHA-256 hex (empty string means file must not exist)"`
	Message             string                     `json:"message" jsonschema:"Short commit/checkpoint summary"`
	Ops                 []sourcefiles.ChangeOp     `json:"ops" jsonschema:"Atomic file operations (upsert, delete, rename)"`
	Handoff             *sourcefiles.HandoffUpdate `json:"handoff,omitempty" jsonschema:"Optional persistent handoff update committed with this checkpoint"`
}

type sourceHandoffUpdateInput struct {
	ProjectID          string                    `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedRevision   int64                     `json:"expectedRevision" jsonschema:"Expected current source revision for OCC"`
	ExpectedTreeDigest string                    `json:"expectedTreeDigest" jsonschema:"Expected current tree digest for exact revision binding"`
	SessionID          string                    `json:"sessionId,omitempty" jsonschema:"Caller session identifier"`
	Goals              []string                  `json:"goals,omitempty" jsonschema:"Project goals"`
	Progress           string                    `json:"progress,omitempty" jsonschema:"Current progress summary"`
	Tasks              []sourcefiles.HandoffTask `json:"tasks,omitempty" jsonschema:"Tracked tasks with status"`
	Blockers           []string                  `json:"blockers,omitempty" jsonschema:"Active blockers"`
	NextSteps          []string                  `json:"nextSteps,omitempty" jsonschema:"Recommended next steps for resuming agent"`
	ReportRefs         []string                  `json:"reportRefs,omitempty" jsonschema:"IDs of revision-bound agent reports"`
}

type sourceResumeInput struct {
	ProjectID      string `json:"projectId" jsonschema:"The unique project identifier"`
	IncludeReports *bool  `json:"includeReports,omitempty" jsonschema:"Include AGENT_REPORTED reports for the current revision (default true)"`
}

type sourceResumeOutput struct {
	Project               projectSummary                           `json:"project"`
	Revision              int64                                    `json:"revision"`
	TreeDigest            string                                   `json:"treeDigest"`
	FileCount             int                                      `json:"fileCount"`
	TotalBytes            int64                                    `json:"totalBytes"`
	HandoffStatus         string                                   `json:"handoffStatus"`
	HandoffStale          bool                                     `json:"handoffStale"`
	Handoff               *sourcefiles.HandoffState                `json:"handoff,omitempty"`
	Reports               []sourcefiles.AgentReport                `json:"reports,omitempty"`
	DevelopmentAcceptance *sourcefiles.DevelopmentAcceptanceStatus `json:"developmentAcceptance,omitempty"`
	Capabilities          map[string]string                        `json:"capabilities"`
	Workspace             *workspace.Project                       `json:"workspace,omitempty"`
	Instructions          *workspace.Instructions                  `json:"instructions,omitempty"`
}

type sourceWorkspaceDiscoverInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	Revision  int64  `json:"revision,omitempty" jsonschema:"Optional committed revision (defaults to current)"`
	Target    string `json:"target,omitempty" jsonschema:"Optional repository-relative target file or directory for scoped instructions"`
	Component string `json:"component,omitempty" jsonschema:"Optional component ID or repo-relative root to select"`
}

type sourceReportSubmitInput struct {
	ProjectID         string                               `json:"projectId" jsonschema:"The unique project identifier"`
	Revision          int64                                `json:"revision" jsonschema:"Committed revision this report was executed against"`
	TreeDigest        string                               `json:"treeDigest" jsonschema:"Exact tree digest of the committed revision"`
	SessionID         string                               `json:"sessionId,omitempty" jsonschema:"External agent session identifier"`
	Environment       string                               `json:"environment,omitempty" jsonschema:"Actual external execution environment (OS/arch/toolchain)"`
	ExecutionLocation string                               `json:"executionLocation,omitempty" jsonschema:"Where checks ran (e.g. external_cloud_agent, local_agent)"`
	ToolchainVersions map[string]string                    `json:"toolchainVersions,omitempty" jsonschema:"Measured toolchain versions"`
	GitSHA            string                               `json:"gitSha,omitempty" jsonschema:"Pushed Git commit SHA bound to this report"`
	CheckKind         string                               `json:"checkKind,omitempty" jsonschema:"Check category (unit_tests, lint, typecheck, build, audit, full_gate)"`
	TaskName          string                               `json:"taskName" jsonschema:"Task name (e.g. unit-tests, lint, build)"`
	Command           string                               `json:"command,omitempty" jsonschema:"Exact command executed"`
	Status            string                               `json:"status" jsonschema:"passed, failed, skipped, or blocked"`
	ExitCode          int                                  `json:"exitCode,omitempty" jsonschema:"Process exit code"`
	TestsTotal        int                                  `json:"testsTotal,omitempty" jsonschema:"Total tests executed"`
	TestsPassed       int                                  `json:"testsPassed,omitempty" jsonschema:"Tests passed"`
	TestsFailed       int                                  `json:"testsFailed,omitempty" jsonschema:"Tests failed"`
	TestsSkipped      int                                  `json:"testsSkipped,omitempty" jsonschema:"Tests skipped"`
	WarningsCount     int                                  `json:"warningsCount,omitempty" jsonschema:"Warning count"`
	ErrorsCount       int                                  `json:"errorsCount,omitempty" jsonschema:"Error count"`
	CoverageMetrics   []sourcefiles.ReportCoverageMetric   `json:"coverageMetrics,omitempty" jsonschema:"Measured coverage per scope and metric"`
	Summary           string                               `json:"summary" jsonschema:"Concise outcome summary"`
	LogExcerpt        string                               `json:"logExcerpt,omitempty" jsonschema:"Bounded log excerpt (max 16 KiB)"`
	Artifacts         []sourcefiles.QuarantinedArtifactRef `json:"artifacts,omitempty" jsonschema:"Optional untrusted artifact metadata references (always quarantined)"`
}

type sourceReportsListInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	Revision  int64  `json:"revision,omitempty" jsonschema:"Optional revision filter"`
	Limit     int    `json:"limit,omitempty" jsonschema:"Optional max reports to return"`
}

func scopeAuthor(ctx context.Context) string {
	if scope, ok := AuthScopeFromContext(ctx); ok && scope.UserID != "" {
		return scope.UserID
	}
	return "mcp"
}

func registerHandoffTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_checkout",
		Title:       "Checkout High-Code Source Revision",
		Description: "Bounded, paginated bulk checkout of an immutable High-Code revision with verified SHA-256 digests, excluding secrets and dependency/build caches.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceCheckoutInput) (*mcp.CallToolResult, sourcefiles.CheckoutResponse, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, sourcefiles.CheckoutResponse{}, err
		}
		resp, err := deps.SourceFiles.Checkout(ctx, p.ID, sourcefiles.CheckoutRequest{
			Revision: in.Revision,
			Cursor:   in.Cursor,
			MaxFiles: in.MaxFiles,
			MaxBytes: in.MaxBytes,
		})
		if err != nil {
			return nil, sourcefiles.CheckoutResponse{}, sourceToolErr(err)
		}
		return nil, resp, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_checkpoint",
		Title:       "Apply Idempotent High-Code Checkpoint",
		Description: "Atomically commit incremental file ops with OCC, base file digest validation, idempotency key replay/conflict protection, and optional persistent handoff update.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceCheckpointInput) (*mcp.CallToolResult, sourcefiles.CheckpointAck, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, sourcefiles.CheckpointAck{}, err
		}
		curRev := fmt.Sprintf("%d", in.ExpectedRevision)
		if tree, tErr := deps.SourceFiles.Tree(ctx, p.ID); tErr == nil {
			curRev = fmt.Sprintf("%d", tree.Revision)
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, curRev); err != nil {
			return nil, sourcefiles.CheckpointAck{}, err
		}
		ack, err := deps.SourceFiles.ApplyCheckpoint(ctx, p.ID, sourcefiles.CheckpointRequest{
			IdempotencyKey:      in.IdempotencyKey,
			ExpectedRevision:    in.ExpectedRevision,
			ExpectedBaseDigests: in.ExpectedBaseDigests,
			Message:             in.Message,
			Author:              scopeAuthor(ctx),
			Source:              "mcp",
			Ops:                 in.Ops,
			Handoff:             in.Handoff,
		})
		if err != nil {
			return nil, sourcefiles.CheckpointAck{}, sourceToolErr(err)
		}
		rebindGovernanceRevision(ctx, deps, p.ID, fmt.Sprintf("%d", in.ExpectedRevision), fmt.Sprintf("%d", ack.CommittedRevision))
		return nil, ack, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_handoff_update",
		Title:       "Update Persistent Agent Handoff",
		Description: "Persist project goals, progress, tasks, blockers, next steps, and report references bound to the current committed revision.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceHandoffUpdateInput) (*mcp.CallToolResult, sourcefiles.HandoffState, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, sourcefiles.HandoffState{}, err
		}
		state, err := deps.SourceFiles.UpdateHandoff(ctx, p.ID, scopeAuthor(ctx), sourcefiles.HandoffUpdate{
			ExpectedRevision:   in.ExpectedRevision,
			ExpectedTreeDigest: in.ExpectedTreeDigest,
			SessionID:          in.SessionID,
			Goals:              in.Goals,
			Progress:           in.Progress,
			Tasks:              in.Tasks,
			Blockers:           in.Blockers,
			NextSteps:          in.NextSteps,
			ReportRefs:         in.ReportRefs,
		})
		if err != nil {
			return nil, sourcefiles.HandoffState{}, sourceToolErr(err)
		}
		return nil, state, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_resume",
		Title:       "Resume High-Code Project & Handoff",
		Description: "Resume an authorized High-Code project: returns current revision/digest, file counts, persistent handoff, current AGENT_REPORTED reports, and truthful capability availability.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceResumeInput) (*mcp.CallToolResult, sourceResumeOutput, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, sourceResumeOutput{}, err
		}
		tree, err := deps.SourceFiles.Tree(ctx, p.ID)
		if err != nil {
			return nil, sourceResumeOutput{}, sourceToolErr(err)
		}
		hs, ok, hErr := deps.SourceFiles.GetHandoff(ctx, p.ID)
		if hErr != nil {
			return nil, sourceResumeOutput{}, sourceToolErr(hErr)
		}
		var handoffPtr *sourcefiles.HandoffState
		handoffStatus := "none"
		handoffStale := false
		if ok {
			handoffPtr = &hs
			if hs.Revision == tree.Revision && hs.TreeDigest == tree.TreeDigest {
				handoffStatus = "current"
			} else {
				handoffStatus = "stale"
				handoffStale = true
			}
		}
		includeReports := in.IncludeReports == nil || *in.IncludeReports
		var reports []sourcefiles.AgentReport
		if includeReports {
			list, rErr := deps.SourceFiles.ListReports(ctx, p.ID, tree.Revision, 20)
			if rErr != nil {
				return nil, sourceResumeOutput{}, sourceToolErr(rErr)
			}
			reports = list
		}
		caps := execbroker.DiscoverCapabilities()
		sbStatus := "unavailable (" + caps.Sandbox.BlockedReason + ")"
		if caps.StrictReady {
			sbStatus = "available (" + string(caps.Sandbox.ActiveDriver) + ", explicit opt-in workspace_sandbox)"
		}
		lspAvail := "unavailable (no supported LSP binary found)"
		var supportedLSPs []string
		for name, probe := range caps.LSPs {
			if probe.Status == execbroker.StatusSupported {
				supportedLSPs = append(supportedLSPs, name)
			}
		}
		if len(supportedLSPs) > 0 && caps.StrictReady {
			sort.Strings(supportedLSPs)
			lspAvail = "available (" + strings.Join(supportedLSPs, ", ") + ")"
		}
		_, _, files, _ := checkoutAllHighCodeFiles(ctx, deps.SourceFiles, p.ID)
		manifest := sourcefiles.BuildAcceptanceManifest(p.AuthoringMode, files, 0)
		devStatus := sourcefiles.EvaluateDevelopmentAcceptance(p.ID, p.AuthoringMode, reports, tree.Revision, tree.TreeDigest, manifest, resolveTrustedGitLinkage(ctx, deps, p.ID, tree.Revision))
		var wsProj *workspace.Project
		var wsInst *workspace.Instructions
		if snap, wsErr := deps.SourceFiles.DiscoverWorkspace(ctx, p.ID, sourcefiles.WorkspaceDiscoverRequest{}); wsErr == nil {
			projCopy := snap.Project
			instCopy := snap.Instructions
			wsProj = &projCopy
			wsInst = &instCopy
		}
		return nil, sourceResumeOutput{
			Project:               summarizeProject(*p),
			Revision:              tree.Revision,
			TreeDigest:            tree.TreeDigest,
			FileCount:             tree.FileCount,
			TotalBytes:            tree.TotalBytes,
			HandoffStatus:         handoffStatus,
			HandoffStale:          handoffStale,
			Handoff:               handoffPtr,
			Reports:               reports,
			DevelopmentAcceptance: &devStatus,
			Capabilities: map[string]string{
				"developmentCompute":   "agent_owned (no Workspace sandbox required)",
				"sourceEditing":        "available",
				"bulkCheckout":         "available",
				"idempotentCheckpoint": "available",
				"handoffResume":        "available",
				"agentReports":         "available (untrusted AGENT_REPORTED only)",
				"sandboxExecution":     sbStatus,
				"lsp":                  lspAvail,
				"runtimePreview":       "explicit opt-in",
				"trustedVerification":  "separate explicit TRUSTED_VERIFIED operation",
				"workspaceDiscovery":   "available (static, revision-bound)",
			},
			Workspace:    wsProj,
			Instructions: wsInst,
		}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_workspace_discover",
		Title:       "Discover Revision-Bound Workspace & Repository Instructions",
		Description: "Statically discover project components/workspace membership and root-to-target repository-owned instructions (AGENTS.md, AGENTS.override.md, repo-local skills) for an exact revision. Repository instructions are untrusted task-scope guidance and cannot weaken security/platform constraints.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceWorkspaceDiscoverInput) (*mcp.CallToolResult, sourcefiles.WorkspaceSnapshot, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, sourcefiles.WorkspaceSnapshot{}, err
		}
		snap, err := deps.SourceFiles.DiscoverWorkspace(ctx, p.ID, sourcefiles.WorkspaceDiscoverRequest{
			Revision:  in.Revision,
			Target:    in.Target,
			Component: in.Component,
		})
		if err != nil {
			return nil, sourcefiles.WorkspaceSnapshot{}, sourceToolErr(err)
		}
		return nil, snap, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_report_submit",
		Title:       "Submit Revision-Bound Agent Report",
		Description: "Submit an untrusted external execution report bound to the current committed revision. Always stamped AGENT_REPORTED (trustedForPublish=false); stale revisions are rejected.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceReportSubmitInput) (*mcp.CallToolResult, sourcefiles.AgentReport, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, sourcefiles.AgentReport{}, err
		}
		rep, err := deps.SourceFiles.SubmitReport(ctx, p.ID, scopeAuthor(ctx), sourcefiles.AgentReportInput{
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
		if err != nil {
			return nil, sourcefiles.AgentReport{}, sourceToolErr(err)
		}
		return nil, rep, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_reports_list",
		Title:       "List Agent Reports",
		Description: "List persisted AGENT_REPORTED execution reports for a High-Code project.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceReportsListInput) (*mcp.CallToolResult, map[string]any, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, nil, err
		}
		reports, err := deps.SourceFiles.ListReports(ctx, p.ID, in.Revision, in.Limit)
		if err != nil {
			return nil, nil, sourceToolErr(err)
		}
		if reports == nil {
			reports = []sourcefiles.AgentReport{}
		}
		return nil, map[string]any{"projectId": p.ID, "reports": reports}, nil
	})

	registerDevAcceptanceTools(s, deps)
}
