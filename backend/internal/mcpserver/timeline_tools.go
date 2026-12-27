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
	Timeline         execbroker.MediaTimeline `json:"timeline" jsonschema:"Validated media.timeline.json payload"`
}

type sourceTimelineRetimeInput struct {
	ProjectID        string `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedRevision int64  `json:"expectedRevision,omitempty" jsonschema:"Expected revision when apply=true"`
	Apply            bool   `json:"apply,omitempty" jsonschema:"When true, commits the retimed media.timeline.json"`
}

func registerTimelineTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_timeline_get",
		Title:       "Get High-Code Media Timeline & Inputs",
		Description: "Inspect media.timeline.json, validated voice-over input assets, and truthful alignment/TTS capabilities.",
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
		var tl *execbroker.MediaTimeline
		if fc, rErr := deps.SourceFiles.ReadFile(ctx, p.ID, "media.timeline.json", 0); rErr == nil {
			var parsed execbroker.MediaTimeline
			if json.Unmarshal([]byte(fc.Content), &parsed) == nil {
				tl = &parsed
			}
		}
		var inputs []execbroker.MediaInputAsset
		if deps.MediaInputs != nil {
			if items, lErr := deps.MediaInputs.List(p.ID); lErr == nil {
				inputs = items
			}
		}
		if inputs == nil {
			inputs = []execbroker.MediaInputAsset{}
		}
		return nil, map[string]any{
			"projectId":    p.ID,
			"revision":     tree.Revision,
			"timeline":     tl,
			"inputs":       inputs,
			"capabilities": execbroker.DiscoverMediaInputCapabilities(),
		}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_timeline_update",
		Title:       "Update High-Code Media Timeline",
		Description: "Validate and commit media.timeline.json with OCC and governance research admission.",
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
		raw, _ := json.MarshalIndent(in.Timeline, "", "  ")
		msg := strings.TrimSpace(in.Message)
		if msg == "" {
			msg = "Update media.timeline.json"
		}
		actorID, _, _ := scopeIdentity(ctx)
		meta, err := deps.SourceFiles.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
			ExpectedRevision: in.ExpectedRevision,
			Message:          msg,
			Author:           actorID,
			Source:           "mcp",
			Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "media.timeline.json", Content: string(raw) + "\n"}},
		})
		if err != nil {
			return nil, nil, err
		}
		rebindGovernanceRevision(ctx, deps, p.ID, curRev, strconv.FormatInt(meta.Revision, 10))
		return nil, map[string]any{"projectId": p.ID, "revision": meta.Revision, "timeline": in.Timeline}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_timeline_retime",
		Title:       "Retime Scenes From Accepted Audio & Cues",
		Description: "Compute audio-driven scene boundaries from media.timeline.json and optionally commit them with governance admission.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceTimelineRetimeInput) (*mcp.CallToolResult, map[string]any, error) {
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
		fc, err := deps.SourceFiles.ReadFile(ctx, p.ID, "media.timeline.json", 0)
		if err != nil {
			return nil, nil, err
		}
		var tl execbroker.MediaTimeline
		if err := json.Unmarshal([]byte(fc.Content), &tl); err != nil {
			return nil, nil, err
		}
		retimed, conflicts := execbroker.RetimeScenesFromCues(tl)
		if !in.Apply {
			return nil, map[string]any{"projectId": p.ID, "revision": tree.Revision, "applied": false, "timeline": retimed, "conflicts": conflicts}, nil
		}
		curRev := strconv.FormatInt(tree.Revision, 10)
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, curRev); err != nil {
			return nil, nil, err
		}
		expRev := in.ExpectedRevision
		if expRev == 0 {
			expRev = tree.Revision
		}
		raw, _ := json.MarshalIndent(retimed, "", "  ")
		actorID, _, _ := scopeIdentity(ctx)
		meta, err := deps.SourceFiles.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
			ExpectedRevision: expRev,
			Message:          "Apply audio-driven timeline retiming",
			Author:           actorID,
			Source:           "mcp",
			Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "media.timeline.json", Content: string(raw) + "\n"}},
		})
		if err != nil {
			return nil, nil, err
		}
		rebindGovernanceRevision(ctx, deps, p.ID, curRev, strconv.FormatInt(meta.Revision, 10))
		return nil, map[string]any{"projectId": p.ID, "revision": meta.Revision, "applied": true, "timeline": retimed, "conflicts": conflicts}, nil
	})
}
