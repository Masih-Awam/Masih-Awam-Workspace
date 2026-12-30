package mcpserver

import (
	"context"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
)

type sourceVerifyInput struct {
	ProjectID        string `json:"projectId" jsonschema:"The unique project identifier"`
	GrantID          string `json:"grantId,omitempty" jsonschema:"Optional explicit scoped grant ID (if omitted, requires an active reusable dev_session)"`
	ExpectedRevision int64  `json:"expectedRevision,omitempty" jsonschema:"Optional expected source revision"`
	ExpectedDigest   string `json:"expectedDigest,omitempty" jsonschema:"Optional expected source tree digest"`
	Component        string `json:"component,omitempty" jsonschema:"Optional component ID; project-wide verification requires a project-wide grant (component omitted)"`
}

type sourcePublishStatusOutput struct {
	ProjectID string                                 `json:"projectId"`
	Published *execbroker.PublishedSourceArtifact    `json:"published,omitempty"`
	Receipts  []execbroker.SourceVerificationReceipt `json:"receipts"`
}

func registerSourceVerifyTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_verify",
		Title:       "Run Explicit Trusted Source-First Verification",
		Description: "Separate explicit publication operation: run server-side trusted source verification (critical tests, static/security checks, SBOM inventory where provisioned; numerical coverage optional diagnostic metadata) against the committed revision and issue a TRUSTED_VERIFIED receipt. Not required for normal agent-owned development handoff.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceVerifyInput) (*mcp.CallToolResult, execbroker.SourceVerificationReceipt, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, execbroker.SourceVerificationReceipt{}, err
		}
		expRev := ""
		if in.ExpectedRevision > 0 {
			expRev = fmt.Sprintf("%d", in.ExpectedRevision)
		} else if deps.SourceFiles != nil {
			if tree, tErr := deps.SourceFiles.Tree(ctx, p.ID); tErr == nil {
				expRev = fmt.Sprintf("%d", tree.Revision)
			}
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, expRev); err != nil {
			return nil, execbroker.SourceVerificationReceipt{}, err
		}
		if deps.VerifyService == nil {
			return nil, execbroker.SourceVerificationReceipt{}, errors.New("verification service is not configured")
		}
		actorID, credID, isOwner := scopeIdentity(ctx)
		receipt, err := deps.VerifyService.Verify(ctx, execbroker.VerifyRequest{
			ProjectID:        p.ID,
			ActorID:          actorID,
			CredentialID:     credID,
			GrantID:          in.GrantID,
			IsOwner:          isOwner,
			ExpectedRevision: in.ExpectedRevision,
			ExpectedDigest:   in.ExpectedDigest,
			Component:        in.Component,
		})
		if err != nil {
			return nil, execbroker.SourceVerificationReceipt{}, err
		}
		return nil, receipt, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_publish_status",
		Title:       "Inspect Source Verification & Published Artifact Status",
		Description: "Return the current verified published source artifact (if any) and recent trusted verification receipts.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDInput) (*mcp.CallToolResult, sourcePublishStatusOutput, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, sourcePublishStatusOutput{}, err
		}
		if deps.VerifyService == nil {
			return nil, sourcePublishStatusOutput{}, errors.New("verification service is not configured")
		}
		pub, err := deps.VerifyService.CurrentPublished(p.ID)
		if err != nil {
			return nil, sourcePublishStatusOutput{}, err
		}
		receipts, err := deps.VerifyService.ListReceipts(p.ID)
		if err != nil {
			return nil, sourcePublishStatusOutput{}, err
		}
		return nil, sourcePublishStatusOutput{
			ProjectID: p.ID,
			Published: pub,
			Receipts:  receipts,
		}, nil
	})
}
