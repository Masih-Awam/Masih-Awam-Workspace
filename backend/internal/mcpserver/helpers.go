package mcpserver

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func jsonResource(uri string, payload any) (*mcp.ReadResourceResult, error) {
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return nil, err
	}
	return &mcp.ReadResourceResult{
		Contents: []*mcp.ResourceContents{{
			URI:      uri,
			MIMEType: "application/json",
			Text:     string(raw),
		}},
	}, nil
}

func actionableErr(err error) error {
	var vc *store.VersionConflictError
	if errors.As(err, &vc) {
		return fmt.Errorf("version conflict (OCC) on project %q: expected version %d, current version %d — re-read project_get_outline and retry", vc.ProjectID, vc.Expected, vc.Current)
	}
	switch {
	case errors.Is(err, domain.ErrInvalidProject):
		if err != domain.ErrInvalidProject {
			return fmt.Errorf("invalid project input: %w", err)
		}
		return fmt.Errorf("invalid project input: check id format, non-empty name, and valid action/parameters")
	case errors.Is(err, domain.ErrUnsupportedStack):
		return fmt.Errorf("unsupported kind/stack/framework: read workspace://catalogs/stacks for valid combinations")
	case errors.Is(err, domain.ErrConflict):
		return fmt.Errorf("project already exists: choose a different project id")
	case errors.Is(err, domain.ErrNotFound):
		return fmt.Errorf("project not found: call project_list to inspect existing project IDs")
	case errors.Is(err, studio.ErrElementNotFound):
		return fmt.Errorf("element or folder not found: inspect workspace://projects/{id}/outline first")
	case errors.Is(err, studio.ErrVersionConflict):
		return fmt.Errorf("version conflict (OCC): re-read project_get_outline to get the latest version and retry")
	case errors.Is(err, studio.ErrFolderDepthExceeded):
		return fmt.Errorf("folder depth exceeds maximum of 2 levels: choose a top-level folder as parentId")
	case errors.Is(err, studio.ErrConfirmationRequired):
		return fmt.Errorf("destructive operation refused: pass confirm=true after obtaining explicit user confirmation")
	case errors.Is(err, studio.ErrHardcodedColor):
		return err
	default:
		return err
	}
}
