package mcpserver

import (
	"context"
	"errors"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
)

type sourceJobStartInput struct {
	ProjectID      string `json:"projectId" jsonschema:"The unique project identifier"`
	TaskID         string `json:"taskId" jsonschema:"Allowlisted task profile ID (e.g. go_test, go_vet, cargo_test, node_test)"`
	ExecutionMode  string `json:"executionMode" jsonschema:"Must be workspace_sandbox (explicit opt-in)"`
	GrantID        string `json:"grantId,omitempty" jsonschema:"Optional explicit scoped grant ID (if omitted, requires an active reusable dev_session)"`
	TimeoutSeconds int    `json:"timeoutSeconds,omitempty" jsonschema:"Optional timeout in seconds (max 120)"`
	Component      string `json:"component,omitempty" jsonschema:"Optional component ID from source_workspace_discover when multiple components match the task language"`
}

type sourceJobGetInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	JobID     string `json:"jobId" jsonschema:"Sandbox job identifier"`
	Offset    int    `json:"offset,omitempty" jsonschema:"Optional output byte offset"`
}

type sourceJobCancelInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	JobID     string `json:"jobId" jsonschema:"Sandbox job identifier"`
}

type sourceMakefileTargetsInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	Revision  int64  `json:"revision,omitempty" jsonschema:"Optional committed revision number"`
	Component string `json:"component,omitempty" jsonschema:"Optional component ID for nested Makefiles; omit for root orchestration or single eligible Makefile"`
}

type sourceLSPDiagnosticsInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	Language  string `json:"language" jsonschema:"Language identifier: go, rust, or typescript"`
	Path      string `json:"path" jsonschema:"Project-relative source file path"`
	Content   string `json:"content" jsonschema:"Current file buffer contents"`
	Component string `json:"component,omitempty" jsonschema:"Optional component ID when multiple components match the language"`
	GrantID   string `json:"grantId,omitempty" jsonschema:"Optional explicit scoped grant ID (if omitted, requires an active reusable dev_session)"`
}

func scopeIdentity(ctx context.Context) (actorID, credID string, isOwner bool) {
	if scope, ok := AuthScopeFromContext(ctx); ok && scope.UserID != "" {
		return scope.UserID, scope.CredentialID, scope.IsOwnerSession
	}
	return "mcp", "", false
}

func registerExecTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_capabilities",
		Title:       "Discover Toolchain & Sandbox Capabilities",
		Description: "Discover real host OS sandbox, Go/Rust/Node.js toolchains, LSP availability, and active execution policy for a High-Code project.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDInput) (*mcp.CallToolResult, execbroker.CapabilityReport, error) {
		if _, err := loadHighCodeProject(ctx, deps, in.ProjectID); err != nil {
			return nil, execbroker.CapabilityReport{}, err
		}
		return nil, execbroker.DiscoverCapabilities(), nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_job_start",
		Title:       "Start Scoped Sandbox Job (Explicit Opt-In)",
		Description: "Explicit opt-in: run an allowlisted, non-shell task profile inside the project's strict OS sandbox when explicitly requested by the user/owner. Routine development checks run in agent-owned compute without Workspace sandbox.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceJobStartInput) (*mcp.CallToolResult, execbroker.JobRecord, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, execbroker.JobRecord{}, err
		}
		if deps.ExecBroker == nil || deps.SourceFiles == nil {
			return nil, execbroker.JobRecord{}, errors.New("execution broker or canonical source is not configured")
		}
		tree, tErr := deps.SourceFiles.Tree(ctx, p.ID)
		if tErr != nil {
			return nil, execbroker.JobRecord{}, tErr
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, strconv.FormatInt(tree.Revision, 10)); err != nil {
			return nil, execbroker.JobRecord{}, err
		}
		actorID, credID, isOwner := scopeIdentity(ctx)
		rec, err := deps.ExecBroker.StartJob(ctx, p.ID, actorID, execbroker.StartJobRequest{
			TaskID:           in.TaskID,
			ExecutionMode:    in.ExecutionMode,
			GrantID:          in.GrantID,
			CredentialID:     credID,
			IsOwnerSession:   isOwner,
			ExpectedRevision: tree.Revision,
			TimeoutSeconds:   in.TimeoutSeconds,
			Component:        in.Component,
		})
		if err != nil {
			return nil, execbroker.JobRecord{}, err
		}
		return nil, rec, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_job_get",
		Title:       "Get Sandbox Job Status & Output",
		Description: "Inspect status, exit code, and bounded sanitized output for a High-Code sandbox job.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceJobGetInput) (*mcp.CallToolResult, execbroker.JobDetail, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, execbroker.JobDetail{}, err
		}
		if deps.ExecBroker == nil {
			return nil, execbroker.JobDetail{}, errors.New("execution broker is not configured")
		}
		detail, err := deps.ExecBroker.GetJob(p.ID, in.JobID, in.Offset)
		if err != nil {
			return nil, execbroker.JobDetail{}, err
		}
		return nil, detail, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_job_cancel",
		Title:       "Cancel Owned Sandbox Job",
		Description: "Cancel an active High-Code sandbox job owned by the caller's identity/credential and terminate its process tree.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceJobCancelInput) (*mcp.CallToolResult, execbroker.JobRecord, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, execbroker.JobRecord{}, err
		}
		if deps.ExecBroker == nil || deps.SourceFiles == nil {
			return nil, execbroker.JobRecord{}, errors.New("execution broker or canonical source is not configured")
		}
		tree, tErr := deps.SourceFiles.Tree(ctx, p.ID)
		if tErr != nil {
			return nil, execbroker.JobRecord{}, tErr
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, strconv.FormatInt(tree.Revision, 10)); err != nil {
			return nil, execbroker.JobRecord{}, err
		}
		actorID, credID, isOwner := scopeIdentity(ctx)
		rec, err := deps.ExecBroker.CancelJob(p.ID, in.JobID, actorID, credID, isOwner)
		if err != nil {
			return nil, execbroker.JobRecord{}, err
		}
		return nil, rec, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_makefile_targets",
		Title:       "Discover Revision- and Component-Aware Makefile Targets",
		Description: "List parsed Makefile targets for the project root orchestration or a selected component Makefile at an immutable revision. Multiple nested-only component Makefiles require explicit component selection.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceMakefileTargetsInput) (*mcp.CallToolResult, execbroker.ProjectMakefileTargets, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, execbroker.ProjectMakefileTargets{}, err
		}
		if deps.SourceFiles == nil {
			return nil, execbroker.ProjectMakefileTargets{}, errors.New("canonical source is not configured")
		}
		res, err := execbroker.DiscoverProjectMakefileForComponent(ctx, deps.SourceFiles, p.ID, in.Component, in.Revision)
		if err != nil {
			return nil, execbroker.ProjectMakefileTargets{}, err
		}
		return nil, res, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_lsp_diagnostics",
		Title:       "Get Sandboxed LSP Diagnostics",
		Description: "Query a supervised sandboxed language server for sanitized diagnostics when authorized by a scoped grant or reusable dev_session.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceLSPDiagnosticsInput) (*mcp.CallToolResult, map[string]any, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, nil, err
		}
		if deps.LSPManager == nil {
			return nil, nil, errors.New("LSP manager is not configured")
		}
		actorID, credID, isOwner := scopeIdentity(ctx)
		diags, err := deps.LSPManager.DiagnosticsForComponent(ctx, actorID, credID, p.ID, in.Language, in.Path, in.Content, in.Component, isOwner, in.GrantID)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"projectId": p.ID, "path": in.Path, "diagnostics": diags}, nil
	})
}
