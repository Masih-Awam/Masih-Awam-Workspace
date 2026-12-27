package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/execbroker"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

type sourceTimelineUpdateInput struct {
	ProjectID        string                   `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedRevision int64                    `json:"expectedRevision" jsonschema:"Expected canonical source revision for OCC"`
	Message          string                   `json:"message,omitempty" jsonschema:"Commit message"`
	Timeline         execbroker.MediaTimeline `json:"timeline" jsonschema:"Validated manual subtitle timeline payload"`
}

func registerTimelineTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_timeline_get",
		Title:       "Get High-Code Subtitle Timeline",
		Description: "Inspect the canonical subtitle timeline source (media.timeline.json or manifest timelinePath) and current revision.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDInput) (*mcp.CallToolResult, map[string]any, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, nil, err
		}
		if deps.SourceFiles == nil {
			return nil, nil, errors.New("canonical source is not configured")
		}
		tree, err := deps.SourceFiles.Tree(ctx, p.ID)
		if err != nil {
			return nil, nil, err
		}
		tlPath := execbroker.ResolveTimelinePath(ctx, deps.SourceFiles, p.ID)
		var tl *execbroker.MediaTimeline
		if fc, rErr := deps.SourceFiles.ReadFile(ctx, p.ID, tlPath, 0); rErr == nil {
			var parsed execbroker.MediaTimeline
			if json.Unmarshal([]byte(fc.Content), &parsed) == nil {
				tl = &parsed
			}
		}
		return nil, map[string]any{
			"projectId":    p.ID,
			"revision":     tree.Revision,
			"treeDigest":   tree.TreeDigest,
			"timelinePath": tlPath,
			"timeline":     tl,
		}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_timeline_update",
		Title:       "Update High-Code Subtitle Timeline",
		Description: "Validate and commit canonical subtitle cues in media.timeline.json (or manifest timelinePath) with OCC and governance admission.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceTimelineUpdateInput) (*mcp.CallToolResult, map[string]any, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, nil, err
		}
		if deps.SourceFiles == nil {
			return nil, nil, errors.New("canonical source is not configured")
		}
		if err := execbroker.ValidateMediaTimeline(in.Timeline); err != nil {
			return nil, nil, err
		}
		tree, err := deps.SourceFiles.Tree(ctx, p.ID)
		if err != nil {
			return nil, nil, err
		}
		curRev := strconv.FormatInt(tree.Revision, 10)
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, curRev); err != nil {
			return nil, nil, err
		}
		if in.Timeline.SchemaVersion == 0 {
			in.Timeline.SchemaVersion = 1
		}
		tlPath := execbroker.ResolveTimelinePath(ctx, deps.SourceFiles, p.ID)
		raw, _ := json.MarshalIndent(in.Timeline, "", "  ")
		msg := strings.TrimSpace(in.Message)
		if msg == "" {
			msg = "Update " + tlPath
		}
		actorID, _, _ := scopeIdentity(ctx)
		meta, err := deps.SourceFiles.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
			ExpectedRevision: in.ExpectedRevision,
			Message:          msg,
			Author:           actorID,
			Source:           "mcp",
			Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: tlPath, Content: string(raw) + "\n"}},
		})
		if err != nil {
			return nil, nil, err
		}
		rebindGovernanceRevision(ctx, deps, p.ID, curRev, strconv.FormatInt(meta.Revision, 10))
		return nil, map[string]any{"projectId": p.ID, "revision": meta.Revision, "timelinePath": tlPath, "timeline": in.Timeline}, nil
	})
}
