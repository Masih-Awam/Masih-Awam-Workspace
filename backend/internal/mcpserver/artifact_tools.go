package mcpserver

import (
	"context"
	"errors"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/syncstate"
)

type sourceArtifactIDInput struct {
	ProjectID  string `json:"projectId" jsonschema:"The unique project identifier"`
	ArtifactID string `json:"artifactId" jsonschema:"Artifact identifier"`
}

func registerArtifactTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_artifacts_list",
		Title:       "List High-Code Job Artifacts",
		Description: "List durable, revision-bound artifacts produced by declared Makefile targets, along with declared targets and policy limits.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDInput) (*mcp.CallToolResult, map[string]any, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, nil, err
		}
		if deps.ArtifactRegistry == nil {
			return nil, nil, errors.New("artifact registry is not configured")
		}
		items, latestRev, err := deps.ArtifactRegistry.List(ctx, p.ID)
		if err != nil {
			return nil, nil, err
		}
		var targets []execbroker.DeclaredArtifactTarget
		if desc, dErr := execbroker.DescribeWorkload(ctx, deps.SourceFiles, p.ID); dErr == nil && desc.Artifacts != nil {
			targets = desc.Artifacts.Targets
		}
		if targets == nil {
			targets = []execbroker.DeclaredArtifactTarget{}
		}
		return nil, map[string]any{
			"projectId":      p.ID,
			"latestRevision": latestRev,
			"artifacts":      items,
			"targets":        targets,
			"policy":         deps.ArtifactRegistry.Policy(),
		}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_artifact_get",
		Title:       "Get High-Code Artifact Metadata",
		Description: "Inspect metadata, digest, provenance, staleness, and content/download URLs for a single High-Code artifact.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceArtifactIDInput) (*mcp.CallToolResult, execbroker.ArtifactRecord, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, execbroker.ArtifactRecord{}, err
		}
		if deps.ArtifactRegistry == nil {
			return nil, execbroker.ArtifactRecord{}, errors.New("artifact registry is not configured")
		}
		rec, err := deps.ArtifactRegistry.Get(ctx, p.ID, in.ArtifactID)
		if err != nil {
			return nil, execbroker.ArtifactRecord{}, err
		}
		return nil, rec, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_artifact_delete",
		Title:       "Delete High-Code Artifact",
		Description: "Delete a collected High-Code artifact from the project artifact registry.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceArtifactIDInput) (*mcp.CallToolResult, map[string]any, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, nil, err
		}
		if deps.ArtifactRegistry == nil {
			return nil, nil, errors.New("artifact registry is not configured")
		}
		curRev := ""
		if deps.SourceFiles != nil {
			if tree, tErr := deps.SourceFiles.Tree(ctx, p.ID); tErr == nil {
				curRev = strconv.FormatInt(tree.Revision, 10)
			}
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, curRev); err != nil {
			return nil, nil, err
		}
		if err := deps.ArtifactRegistry.Delete(ctx, p.ID, in.ArtifactID); err != nil {
			return nil, nil, err
		}
		if deps.Events != nil {
			deps.Events.Publish(studio.ProjectEvent{
				Type:        "resource.updated",
				ProjectID:   p.ID,
				Resource:    syncstate.ResourceArtifacts,
				Fingerprint: syncstate.Fingerprint(deps.ProjectsDir, p.ID, syncstate.ResourceArtifacts),
				Source:      "mcp",
			})
		}
		return nil, map[string]any{"projectId": p.ID, "artifactId": in.ArtifactID, "deleted": true}, nil
	})
}
