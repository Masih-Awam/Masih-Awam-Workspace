package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func registerDependencyTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "project_dependency_graph",
		Title:       "Inspect Project Dependency Graph & Vulnerabilities",
		Description: "Returns the project's full npm dependency graph (direct libraries, lib A -> lib B dependencies, reverse dependents), active package.json overrides, and npm audit vulnerabilities. Use this + project_update_settings(dependencyOverrides) to fix any vulnerability to 0 before 1-Click Publish.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDInput) (*mcp.CallToolResult, toolchain.DependencyAuditReport, error) {
		if deps.AuditDependencies == nil {
			return nil, toolchain.DependencyAuditReport{OK: false, Error: "Dependency audit is not configured."}, nil
		}
		rep, err := deps.AuditDependencies(ctx, in.ProjectID)
		if err != nil {
			return nil, toolchain.DependencyAuditReport{}, actionableErr(err)
		}
		return nil, rep, nil
	})
}
