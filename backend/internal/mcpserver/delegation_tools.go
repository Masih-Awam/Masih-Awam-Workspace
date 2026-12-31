package mcpserver

import (
	"context"
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
)

type delegateStartInput struct {
	TaskID          string   `json:"taskId,omitempty" jsonschema:"Task identifier (cannot override caller X-Mawam-Task-Id when set)"`
	ParentAgentID   string   `json:"parentAgentId,omitempty" jsonschema:"Identifier of the parent execution agent"`
	Purpose         string   `json:"purpose" jsonschema:"Scoped purpose for the direct leaf sub-agent"`
	AllowedProjects []string `json:"allowedProjects,omitempty" jsonschema:"Optional project IDs to narrow leaf access (must be subset of parent scope)"`
	AllowedPaths    []string `json:"allowedPaths,omitempty" jsonschema:"Advisory file/directory scopes for external harness orchestration (not enforced by Workspace runtime)"`
}

type delegateStatusInput struct {
	TaskID string `json:"taskId,omitempty" jsonschema:"Optional taskId filter"`
}

type delegateStatusOutput struct {
	MaxDelegationDepth int                           `json:"maxDelegationDepth"`
	CallerDepth        int                           `json:"callerDepth"`
	CallerDelegationID string                        `json:"callerDelegationId,omitempty"`
	EnforcementMode    string                        `json:"enforcementMode"`
	Delegations        []governance.DelegationRecord `json:"delegations"`
}

type delegateCompleteInput struct {
	DelegationID string `json:"delegationId" jsonschema:"Delegation ID returned by governance_delegate_start"`
}

func registerDelegationTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "governance_delegate_start",
		Title:       "Start Single-Depth Leaf Sub-Agent Delegation",
		Description: "Register a direct leaf sub-agent delegation (depth 1). Fails closed if called from an already-delegated leaf sub-agent (nested delegation forbidden).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in delegateStartInput) (*mcp.CallToolResult, governance.DelegationRecord, error) {
		if deps.Governance == nil {
			return nil, governance.DelegationRecord{}, errors.New("governance_unavailable: delegation service is not configured")
		}
		actorID, credID, _ := scopeIdentity(ctx)
		if strings.TrimSpace(actorID) == "" {
			actorID = "local-stdio"
		}
		var taskID, parentDelID string
		var parentDepth int
		var parentRestricted bool
		var parentProjects []string
		var parentExp = (*governance.DelegationRecord)(nil)
		_ = parentExp
		scope, hasScope := AuthScopeFromContext(ctx)
		if hasScope {
			taskID = scope.TaskID
			parentDelID = scope.DelegationID
			parentDepth = scope.DelegationDepth
			parentRestricted = scope.Restricted
			parentProjects = scope.AllowedProjects
		}
		if t := strings.TrimSpace(in.TaskID); t != "" {
			if hasScope && strings.TrimSpace(scope.TaskID) != "" && t != strings.TrimSpace(scope.TaskID) {
				return nil, governance.DelegationRecord{}, governance.ErrDelegationScopeViolation
			}
			taskID = t
		}
		var parentExpiresAt = scope.TokenExpiresAt
		rec, err := deps.Governance.StartDelegation(ctx, governance.StartDelegationInput{
			ActorID:                  actorID,
			CredentialID:             credID,
			TaskID:                   taskID,
			ParentAgentID:            in.ParentAgentID,
			ParentDelegationID:       parentDelID,
			ParentDepth:              parentDepth,
			ParentRestricted:         parentRestricted,
			ParentAllowedProjects:    parentProjects,
			RequestedAllowedProjects: in.AllowedProjects,
			ParentExpiresAt:          parentExpiresAt,
			Purpose:                  in.Purpose,
			AllowedPaths:             in.AllowedPaths,
		})
		if err != nil {
			return nil, governance.DelegationRecord{}, err
		}
		return nil, rec, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "governance_delegate_status",
		Title:       "Inspect Delegation Depth & Active Leaf Sub-Agents",
		Description: "Return caller delegation depth, max allowed depth (1), runtime enforcement mode, and tracked leaf delegations.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in delegateStatusInput) (*mcp.CallToolResult, delegateStatusOutput, error) {
		if deps.Governance == nil {
			return nil, delegateStatusOutput{}, errors.New("governance_unavailable: delegation service is not configured")
		}
		actorID, _, _ := scopeIdentity(ctx)
		if strings.TrimSpace(actorID) == "" {
			actorID = "local-stdio"
		}
		var callerDelID string
		var callerDepth int
		taskFilter := strings.TrimSpace(in.TaskID)
		if scope, ok := AuthScopeFromContext(ctx); ok {
			callerDelID = scope.DelegationID
			callerDepth = scope.DelegationDepth
			if scopeTask := strings.TrimSpace(scope.TaskID); scopeTask != "" {
				if taskFilter != "" && taskFilter != scopeTask {
					return nil, delegateStatusOutput{}, governance.ErrDelegationScopeViolation
				}
				taskFilter = scopeTask
			}
		}
		list := deps.Governance.ListDelegations(actorID, taskFilter)
		return nil, delegateStatusOutput{
			MaxDelegationDepth: governance.MaxDelegationDepth,
			CallerDepth:        callerDepth,
			CallerDelegationID: callerDelID,
			EnforcementMode:    "workspace_runtime_fail_closed_external_harness_advisory",
			Delegations:        list,
		}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "governance_delegate_complete",
		Title:       "Complete Leaf Sub-Agent Delegation",
		Description: "Mark a leaf sub-agent delegation as completed before parent integration.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in delegateCompleteInput) (*mcp.CallToolResult, governance.DelegationRecord, error) {
		if deps.Governance == nil {
			return nil, governance.DelegationRecord{}, errors.New("governance_unavailable: delegation service is not configured")
		}
		actorID, credID, _ := scopeIdentity(ctx)
		if strings.TrimSpace(actorID) == "" {
			actorID = "local-stdio"
		}
		rec, err := deps.Governance.CompleteDelegation(in.DelegationID, actorID, credID)
		if err != nil {
			return nil, governance.DelegationRecord{}, err
		}
		return nil, rec, nil
	})
}
