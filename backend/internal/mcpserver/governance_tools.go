package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
)

type researchFetchInput struct {
	TaskID string `json:"taskId" jsonschema:"Task identifier for scoping live research evidence"`
	URL    string `json:"url" jsonschema:"Authoritative public https:// documentation URL to retrieve"`
}

type researchRegisterInput struct {
	TaskID           string   `json:"taskId" jsonschema:"Task identifier matching prior research_fetch calls"`
	ProjectID        string   `json:"projectId,omitempty" jsonschema:"Target project ID (required unless creationIntent is set for project_create)"`
	CreationIntent   string   `json:"creationIntent,omitempty" jsonschema:"Target project creation intent when projectId does not exist yet"`
	AuthoringMode    string   `json:"authoringMode" jsonschema:"Target authoring mode: lowcode or highcode"`
	ScopeFingerprint string   `json:"scopeFingerprint,omitempty" jsonschema:"Material scope fingerprint (defaults to authoringMode:projectId|creationIntent)"`
	BaseRevision     string   `json:"baseRevision,omitempty" jsonschema:"Current project version or source revision being researched"`
	RetrievalIDs     []string `json:"retrievalIds" jsonschema:"Server-issued retrievalIds returned by research_fetch"`
	VersionSection   string   `json:"versionSection" jsonschema:"Exact standard/framework version or section consulted"`
	Relevance        string   `json:"relevance" jsonschema:"Why this source applies to the current task"`
	DecisionSummary  string   `json:"decisionSummary" jsonschema:"Concise engineering decision derived from the research"`
}

func registerGovernanceTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	s.AddResource(&mcp.Resource{
		URI:         "workspace://governance/policy",
		Name:        "Engineering Governance Policy & Constitution",
		Description: "Active engineering constitution, mandatory live research policy, standards matrix, and 800-line file limit.",
		MIMEType:    "application/json",
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return jsonResource(req.Params.URI, governance.Summary())
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "governance_policy",
		Title:       "Get Engineering Governance Policy",
		Description: "Return the active always-on engineering constitution, policy version, 800-line limit, and versioned standards applicability rules.",
		Annotations: readOnly,
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, governance.PolicySummary, error) {
		return nil, governance.Summary(), nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "research_fetch",
		Title:       "Fetch Authoritative Public Documentation",
		Description: "Perform live, SSRF-hardened public HTTPS retrieval outside the sandbox. Returns a server-verified retrievalId and untrusted-data excerpt for research_register_evidence.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in researchFetchInput) (*mcp.CallToolResult, governance.ResearchFetchResult, error) {
		if deps.Governance == nil {
			return nil, governance.ResearchFetchResult{}, errors.New("governance_unavailable: research service is not configured")
		}
		actorID, credID, _ := scopeIdentity(ctx)
		res, err := deps.Governance.Fetch(ctx, actorID, credID, in.TaskID, in.URL)
		if err != nil {
			return nil, governance.ResearchFetchResult{}, err
		}
		return nil, res, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "research_register_evidence",
		Title:       "Register Verified Research Evidence",
		Description: "Bind server-verified research_fetch retrievalIds to a task, project (or creationIntent), authoring mode, and base revision before mutating or publishing.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in researchRegisterInput) (*mcp.CallToolResult, governance.ResearchEvidence, error) {
		if deps.Governance == nil {
			return nil, governance.ResearchEvidence{}, errors.New("governance_unavailable: research service is not configured")
		}
		if pid := strings.TrimSpace(in.ProjectID); pid != "" && deps.Projects != nil {
			if _, err := loadValidProject(ctx, deps.Projects, pid); err != nil {
				return nil, governance.ResearchEvidence{}, actionableErr(err)
			}
		}
		actorID, credID, _ := scopeIdentity(ctx)
		scopeFP := strings.TrimSpace(in.ScopeFingerprint)
		if scopeFP == "" {
			target := strings.TrimSpace(in.ProjectID)
			if target == "" {
				target = strings.TrimSpace(in.CreationIntent)
			}
			scopeFP = domain.NormalizeAuthoringMode(in.AuthoringMode) + ":" + target
		}
		ev, err := deps.Governance.RegisterEvidence(ctx, governance.RegisterEvidenceInput{
			TaskID:           in.TaskID,
			ActorID:          actorID,
			CredentialID:     credID,
			ProjectID:        in.ProjectID,
			CreationIntent:   in.CreationIntent,
			AuthoringMode:    in.AuthoringMode,
			ScopeFingerprint: scopeFP,
			BaseRevision:     in.BaseRevision,
			RetrievalIDs:     in.RetrievalIDs,
			VersionSection:   in.VersionSection,
			Relevance:        in.Relevance,
			DecisionSummary:  in.DecisionSummary,
		})
		if err != nil {
			return nil, governance.ResearchEvidence{}, err
		}
		return nil, ev, nil
	})

	registerDelegationTools(s, deps)
}

func admitGovernanceMutation(ctx context.Context, deps Dependencies, projectID, creationIntent, mode, currentRev string) error {
	if !deps.EnforceGovernance && deps.Governance == nil {
		return nil
	}
	if deps.Governance == nil {
		return errors.New("governance_unavailable: research admission is required but governance service is not configured")
	}
	actorID, credID, _ := scopeIdentity(ctx)
	var taskID, evidenceID string
	if scope, ok := AuthScopeFromContext(ctx); ok {
		taskID = scope.TaskID
		evidenceID = scope.EvidenceID
	}
	normMode := domain.NormalizeAuthoringMode(mode)
	target := strings.TrimSpace(projectID)
	if target == "" {
		target = strings.TrimSpace(creationIntent)
	}
	_, err := deps.Governance.AdmitMutation(ctx, governance.AdmissionRequest{
		TaskID:              taskID,
		EvidenceID:          evidenceID,
		RequireExplicitTask: true,
		ActorID:             actorID,
		CredentialID:        credID,
		ProjectID:           projectID,
		CreationIntent:      creationIntent,
		AuthoringMode:       normMode,
		ScopeFingerprint:    normMode + ":" + target,
		CurrentRevision:     currentRev,
	})
	if err != nil {
		return fmt.Errorf("research_blocked: %w", err)
	}
	return nil
}

func rebindGovernanceRevision(ctx context.Context, deps Dependencies, projectID, oldRev, newRev string) {
	if deps.Governance == nil {
		return
	}
	actorID, credID, _ := scopeIdentity(ctx)
	var taskID string
	if scope, ok := AuthScopeFromContext(ctx); ok {
		taskID = scope.TaskID
	}
	deps.Governance.RebindRevision(actorID, credID, taskID, projectID, oldRev, newRev)
}
