package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
)

type sourcePreviewStartInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	GrantID   string `json:"grantId,omitempty" jsonschema:"Optional explicit scoped grant ID (if omitted, requires an active reusable dev_session)"`
}

type sourceAnnotationsListInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	Status    string `json:"status,omitempty" jsonschema:"Optional status filter: open or resolved"`
}

type sourceAnnotationUpdateInput struct {
	ProjectID        string `json:"projectId" jsonschema:"The unique project identifier"`
	AnnotationID     string `json:"annotationId" jsonschema:"Annotation identifier"`
	Status           string `json:"status" jsonschema:"New status: open or resolved"`
	ResolvedRevision int64  `json:"resolvedRevision,omitempty" jsonschema:"Revision at which the annotation was resolved"`
	ResolutionNote   string `json:"resolutionNote,omitempty" jsonschema:"Short summary of the resolution"`
}

type sourceMediaRenderInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	GrantID   string `json:"grantId,omitempty" jsonschema:"Optional explicit scoped grant ID (if omitted, requires an active reusable dev_session)"`
}

func registerPreviewTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_workload_describe",
		Title:       "Describe High-Code Workload Profile",
		Description: "Inspect the committed source tree and return applicable Milestone 5 workload tabs, preview/CLI support, and blocked capabilities.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDInput) (*mcp.CallToolResult, execbroker.WorkloadDescriptor, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, execbroker.WorkloadDescriptor{}, err
		}
		desc, err := execbroker.DescribeWorkload(ctx, deps.SourceFiles, p.ID)
		if err != nil {
			return nil, execbroker.WorkloadDescriptor{}, err
		}
		return nil, desc, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_preview_start",
		Title:       "Start Isolated High-Code Preview",
		Description: "Start a revision-bound, grant-authorized isolated Unix-socket preview server inside the OS sandbox.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourcePreviewStartInput) (*mcp.CallToolResult, execbroker.PreviewStatus, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, execbroker.PreviewStatus{}, err
		}
		if deps.PreviewManager == nil {
			return nil, execbroker.PreviewStatus{}, errors.New("preview manager is not configured")
		}
		actorID, credID, isOwner := scopeIdentity(ctx)
		st, err := deps.PreviewManager.Start(ctx, p.ID, actorID, credID, in.GrantID, isOwner)
		if err != nil {
			return nil, execbroker.PreviewStatus{}, err
		}
		return nil, st, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_preview_stop",
		Title:       "Stop Isolated High-Code Preview",
		Description: "Stop the running preview server for a High-Code project.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDInput) (*mcp.CallToolResult, map[string]any, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, nil, err
		}
		if deps.PreviewManager == nil {
			return nil, nil, errors.New("preview manager is not configured")
		}
		actorID, credID, isOwner := scopeIdentity(ctx)
		if err := deps.PreviewManager.Stop(p.ID, actorID, credID, isOwner); err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"projectId": p.ID, "stopped": true}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_preview_status",
		Title:       "Get Isolated High-Code Preview Status",
		Description: "Inspect preview running/stale status and bound revision.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDInput) (*mcp.CallToolResult, execbroker.PreviewStatus, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, execbroker.PreviewStatus{}, err
		}
		if deps.PreviewManager == nil {
			return nil, execbroker.PreviewStatus{}, errors.New("preview manager is not configured")
		}
		st, err := deps.PreviewManager.Status(ctx, p.ID)
		if err != nil {
			return nil, execbroker.PreviewStatus{}, err
		}
		return nil, st, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_annotations_list",
		Title:       "List Dev-Only Agentation Annotations",
		Description: "List revision-linked Agentation UI/media feedback annotations for a High-Code project.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceAnnotationsListInput) (*mcp.CallToolResult, map[string]any, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, nil, err
		}
		if deps.Annotations == nil {
			return nil, nil, errors.New("annotation store is not configured")
		}
		items, err := deps.Annotations.List(ctx, p.ID, in.Status)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"projectId": p.ID, "annotations": items}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_annotation_update",
		Title:       "Update or Resolve Agentation Annotation",
		Description: "Mark a revision-linked Agentation annotation as resolved or open with resolution revision and note.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceAnnotationUpdateInput) (*mcp.CallToolResult, execbroker.PreviewAnnotation, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, execbroker.PreviewAnnotation{}, err
		}
		if deps.Annotations == nil {
			return nil, execbroker.PreviewAnnotation{}, errors.New("annotation store is not configured")
		}
		if strings.EqualFold(strings.TrimSpace(in.Status), "resolved") && deps.SourceFiles != nil {
			tree, tErr := deps.SourceFiles.Tree(ctx, p.ID)
			if tErr != nil {
				return nil, execbroker.PreviewAnnotation{}, tErr
			}
			if in.ResolvedRevision > tree.Revision {
				return nil, execbroker.PreviewAnnotation{}, fmt.Errorf("resolvedRevision (%d) exceeds latest committed revision (%d)", in.ResolvedRevision, tree.Revision)
			}
		}
		actorID, _, _ := scopeIdentity(ctx)
		item, err := deps.Annotations.Update(ctx, p.ID, in.AnnotationID, actorID, execbroker.UpdateAnnotationRequest{
			Status:           in.Status,
			ResolvedRevision: in.ResolvedRevision,
			ResolutionNote:   in.ResolutionNote,
		})
		if err != nil {
			return nil, execbroker.PreviewAnnotation{}, err
		}
		return nil, item, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_media_render",
		Title:       "Run Bounded Sandboxed Media Render",
		Description: "Execute an allowlisted, bounded sandboxed FFmpeg render from media.spec.json when authorized by a scoped grant or dev_session.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceMediaRenderInput) (*mcp.CallToolResult, execbroker.MediaRenderRecord, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, execbroker.MediaRenderRecord{}, err
		}
		if deps.MediaManager == nil {
			return nil, execbroker.MediaRenderRecord{}, errors.New("media manager is not configured")
		}
		actorID, credID, isOwner := scopeIdentity(ctx)
		rec, err := deps.MediaManager.Render(ctx, p.ID, actorID, credID, in.GrantID, isOwner)
		if err != nil {
			return nil, execbroker.MediaRenderRecord{}, err
		}
		return nil, rec, nil
	})
	registerArtifactTools(s, deps)
	registerTimelineTools(s, deps)
}
