package mcpserver

import (
	"context"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

type sourceReadInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	Path      string `json:"path" jsonschema:"Project-relative file path"`
	Revision  int64  `json:"revision,omitempty" jsonschema:"Optional historical revision number (defaults to current)"`
}

type sourceSearchInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	Query     string `json:"query" jsonschema:"Case-insensitive text query"`
	Limit     int    `json:"limit,omitempty" jsonschema:"Optional maximum matches (default 200)"`
}

type sourceChangesetInput struct {
	ProjectID        string                 `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedRevision int64                  `json:"expectedRevision" jsonschema:"Expected current source revision for OCC"`
	Message          string                 `json:"message" jsonschema:"Short commit/changeset summary"`
	Ops              []sourcefiles.ChangeOp `json:"ops" jsonschema:"Atomic file operations (upsert, delete, rename)"`
}

type sourceHistoryInput struct {
	ProjectID string `json:"projectId" jsonschema:"The unique project identifier"`
	Limit     int    `json:"limit,omitempty" jsonschema:"Optional maximum revisions to return"`
}

type sourceRevertInput struct {
	ProjectID        string `json:"projectId" jsonschema:"The unique project identifier"`
	TargetRevision   int64  `json:"targetRevision" jsonschema:"Revision number to restore"`
	ExpectedRevision int64  `json:"expectedRevision" jsonschema:"Expected current source revision for OCC"`
	Message          string `json:"message,omitempty" jsonschema:"Optional revert commit message"`
}

func loadHighCodeProject(ctx context.Context, deps Dependencies, projectID string) (*domain.Project, error) {
	if deps.SourceFiles == nil {
		return nil, errors.New("canonical source service is not configured")
	}
	p, err := loadValidProject(ctx, deps.Projects, projectID)
	if err != nil {
		return nil, actionableErr(err)
	}
	if err := AuthorizeProject(ctx, p); err != nil {
		return nil, err
	}
	if domain.NormalizeAuthoringMode(p.AuthoringMode) != domain.AuthoringModeHighCode {
		return nil, errors.New("lowcode_read_only: canonical source operations are only allowed on High-Code projects; Low-Code projects are model-driven")
	}
	return p, nil
}

func sourceToolErr(err error) error {
	var rc *sourcefiles.RevisionConflictError
	if errors.As(err, &rc) {
		return fmt.Errorf("revision_conflict: expected revision %d, current revision is %d (treeDigest=%s); refresh and retry", rc.Expected, rc.Current, rc.CurrentTreeDigest)
	}
	switch {
	case errors.Is(err, sourcefiles.ErrInvalidCursor):
		return fmt.Errorf("invalid_cursor: %w", err)
	case errors.Is(err, sourcefiles.ErrCheckoutBudgetExceeded):
		return fmt.Errorf("checkout_budget_exceeded: %w", err)
	case errors.Is(err, sourcefiles.ErrIdempotencyConflict):
		return fmt.Errorf("idempotency_conflict: %w", err)
	case errors.Is(err, sourcefiles.ErrDigestMismatch):
		return fmt.Errorf("digest_mismatch: %w", err)
	case errors.Is(err, sourcefiles.ErrStaleReport):
		return fmt.Errorf("stale_report: %w", err)
	case errors.Is(err, sourcefiles.ErrStaleHandoff):
		return fmt.Errorf("stale_handoff: %w", err)
	}
	return err
}

func registerSourceTools(s *mcp.Server, deps Dependencies) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_list",
		Title:       "List High-Code Source Files",
		Description: "List canonical source files and current revision metadata for a High-Code project.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDInput) (*mcp.CallToolResult, sourcefiles.TreeResponse, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, sourcefiles.TreeResponse{}, err
		}
		tree, err := deps.SourceFiles.Tree(ctx, p.ID)
		if err != nil {
			return nil, sourcefiles.TreeResponse{}, sourceToolErr(err)
		}
		return nil, tree, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_read",
		Title:       "Read High-Code Source File",
		Description: "Read a bounded canonical source file (or historical revision) from a High-Code project.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceReadInput) (*mcp.CallToolResult, sourcefiles.FileContent, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, sourcefiles.FileContent{}, err
		}
		fc, err := deps.SourceFiles.ReadFile(ctx, p.ID, in.Path, in.Revision)
		if err != nil {
			return nil, sourcefiles.FileContent{}, sourceToolErr(err)
		}
		return nil, fc, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_search",
		Title:       "Search High-Code Source",
		Description: "Bounded case-insensitive text search across a High-Code project's canonical source tree.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceSearchInput) (*mcp.CallToolResult, map[string]any, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, nil, err
		}
		matches, err := deps.SourceFiles.Search(ctx, p.ID, in.Query, in.Limit)
		if err != nil {
			return nil, nil, sourceToolErr(err)
		}
		if matches == nil {
			matches = []sourcefiles.SearchMatch{}
		}
		return nil, map[string]any{"projectId": p.ID, "matches": matches}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_apply_changeset",
		Title:       "Apply High-Code Source Changeset",
		Description: "Atomically upsert, delete, or rename files in a High-Code project with optimistic concurrency control (expectedRevision).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceChangesetInput) (*mcp.CallToolResult, sourcefiles.RevisionMeta, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, sourcefiles.RevisionMeta{}, err
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, fmt.Sprintf("%d", in.ExpectedRevision)); err != nil {
			return nil, sourcefiles.RevisionMeta{}, err
		}
		meta, err := deps.SourceFiles.ApplyChangeset(ctx, p.ID, sourcefiles.ChangesetRequest{
			ExpectedRevision: in.ExpectedRevision,
			Message:          in.Message,
			Author:           "mcp",
			Source:           "mcp",
			Ops:              in.Ops,
		})
		if err != nil {
			return nil, sourcefiles.RevisionMeta{}, sourceToolErr(err)
		}
		rebindGovernanceRevision(ctx, deps, p.ID, fmt.Sprintf("%d", in.ExpectedRevision), fmt.Sprintf("%d", meta.Revision))
		return nil, meta, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_history",
		Title:       "List High-Code Source History",
		Description: "List committed revision metadata for a High-Code project.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceHistoryInput) (*mcp.CallToolResult, map[string]any, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, nil, err
		}
		revs, err := deps.SourceFiles.History(ctx, p.ID, in.Limit)
		if err != nil {
			return nil, nil, sourceToolErr(err)
		}
		if revs == nil {
			revs = []sourcefiles.RevisionMeta{}
		}
		return nil, map[string]any{"projectId": p.ID, "revisions": revs}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "source_revert",
		Title:       "Revert High-Code Source Revision",
		Description: "Restore a High-Code project's canonical source tree to a prior revision as a new OCC-checked commit.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sourceRevertInput) (*mcp.CallToolResult, sourcefiles.RevisionMeta, error) {
		p, err := loadHighCodeProject(ctx, deps, in.ProjectID)
		if err != nil {
			return nil, sourcefiles.RevisionMeta{}, err
		}
		if err := admitGovernanceMutation(ctx, deps, p.ID, "", p.AuthoringMode, fmt.Sprintf("%d", in.ExpectedRevision)); err != nil {
			return nil, sourcefiles.RevisionMeta{}, err
		}
		meta, err := deps.SourceFiles.Revert(ctx, p.ID, in.TargetRevision, in.ExpectedRevision, "mcp", "mcp", in.Message)
		if err != nil {
			return nil, sourcefiles.RevisionMeta{}, sourceToolErr(err)
		}
		rebindGovernanceRevision(ctx, deps, p.ID, fmt.Sprintf("%d", in.ExpectedRevision), fmt.Sprintf("%d", meta.Revision))
		return nil, meta, nil
	})
}
