package mcpserver

import (
	"context"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
)

type sourceJobStartInput struct {
	ProjectID      string `json:"projectId" jsonschema:"The unique project identifier"`
	TaskID         string `json:"taskId" jsonschema:"Allowlisted task profile ID (e.g. go_test, go_vet, cargo_test, node_test)"`
	ExecutionMode  string `json:"executionMode" jsonschema:"Must be workspace_sandbox (explicit opt-in)"`
	GrantID        string `json:"grantId,omitempty" jsonschema:"Optional explicit scoped grant ID (if omitted, requires an active reusable dev_session)"`
	TimeoutSeconds int    `json:"timeoutSeconds,omitempty" jsonschema:"Optional timeout in seconds (max 120)"`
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

type sourceLSPDiagnosticsInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	Language  string `json:"language" jsonschema:"Language identifier: go, rust, or typescript"`
	Path      string `json:"path" jsonschema:"Project-relative source file path"`
	Content   string `json:"content" jsonschema:"Current file buffer contents"`
	GrantID   string `json:"grantId,omitempty" jsonschema:"Optional explicit scoped grant ID (if omitted, requires an active reusable dev_session)"`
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
		Title:       "Start Scoped Sandbox Job",
		Description: "Run an allowlisted, non-shell task profile inside the project's strict OS sandbox when authorized by a scoped grant or reusable dev_session.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceJobStartInput) (*mcp.CallToolResult, execbroker.JobRecord, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, execbroker.JobRecord{}, err
		}
		if deps.ExecBroker == nil || deps.Grants == nil {
			return nil, execbroker.JobRecord{}, errors.New("execution broker or grant store is not configured")
		}
		profile, err := execbroker.LookupTaskProfile(in.TaskID)
		if err != nil {
			return nil, execbroker.JobRecord{}, err
		}
		capability := execbroker.CapabilitySandboxDev
		if profile.Category == "restore" {
			capability = execbroker.CapabilityDependencyRestore
		}
		tree, err := deps.SourceFiles.Tree(ctx, p.ID)
		if err != nil {
			return nil, execbroker.JobRecord{}, err
		}
		actorID := scopeAuthor(ctx)
		grant, err := deps.Grants.Authorize(ctx, execbroker.AuthorizeGrantRequest{
			GrantID:           in.GrantID,
			ActorID:           actorID,
			ProjectID:         p.ID,
			Capability:        capability,
			TaskID:            in.TaskID,
			ExecutionLocation: in.ExecutionMode,
			Revision:          tree.Revision,
			TreeDigest:        tree.TreeDigest,
		})
		if err != nil {
			return nil, execbroker.JobRecord{}, fmt.Errorf("%w", err)
		}
		rec, err := deps.ExecBroker.StartJob(ctx, p.ID, actorID, execbroker.StartJobRequest{
			TaskID:         in.TaskID,
			ExecutionMode:  in.ExecutionMode,
			GrantID:        grant.ID,
			TimeoutSeconds: in.TimeoutSeconds,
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
		Description: "Cancel an active High-Code sandbox job owned by the caller and terminate its process tree.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceJobCancelInput) (*mcp.CallToolResult, execbroker.JobRecord, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, execbroker.JobRecord{}, err
		}
		if deps.ExecBroker == nil {
			return nil, execbroker.JobRecord{}, errors.New("execution broker is not configured")
		}
		rec, err := deps.ExecBroker.CancelJob(p.ID, in.JobID, scopeAuthor(ctx), false)
		if err != nil {
			return nil, execbroker.JobRecord{}, err
		}
		return nil, rec, nil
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
		if deps.LSPManager == nil || deps.Grants == nil {
			return nil, nil, errors.New("LSP manager or grant store is not configured")
		}
		tree, err := deps.SourceFiles.Tree(ctx, p.ID)
		if err != nil {
			return nil, nil, err
		}
		actorID := scopeAuthor(ctx)
		grant, err := deps.Grants.Authorize(ctx, execbroker.AuthorizeGrantRequest{
			GrantID:           in.GrantID,
			ActorID:           actorID,
			ProjectID:         p.ID,
			Capability:        execbroker.CapabilitySandboxDev,
			TaskID:            "lsp",
			ExecutionLocation: execbroker.ExecutionModeWorkspaceSandbox,
			Revision:          tree.Revision,
			TreeDigest:        tree.TreeDigest,
		})
		if err != nil {
			return nil, nil, err
		}
		diags, err := deps.LSPManager.Diagnostics(ctx, actorID, p.ID, in.Language, in.Path, in.Content, grant.ID)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"projectId": p.ID, "path": in.Path, "diagnostics": diags}, nil
	})
}
