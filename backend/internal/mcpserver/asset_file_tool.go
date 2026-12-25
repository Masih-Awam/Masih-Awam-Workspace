package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

const maxMCPTextAssetBytes = 512 << 10 // 512 KiB

var textAssetMimeByExt = map[string]string{
	".js":   "text/javascript; charset=utf-8",
	".mjs":  "text/javascript; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".svg":  "image/svg+xml",
	".json": "application/json",
}

type upsertFileAssetInput struct {
	ProjectID       string `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion *int64 `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	AssetID         string `json:"assetId,omitempty" jsonschema:"Optional existing asset ID to replace; auto-generated when omitted"`
	Name            string `json:"name" jsonschema:"Display name for the file asset in Studio"`
	FolderID        string `json:"folderId,omitempty" jsonschema:"Optional folder ID inside Assets (e.g. Scripts, Styles, Vectors)"`
	FileName        string `json:"fileName,omitempty" jsonschema:"File name with supported extension (.js, .mjs, .css, .svg, .json) — required when creating a new file"`
	Content         string `json:"content,omitempty" jsonschema:"UTF-8 source content of the JS/GSAP/Three.js module, CSS stylesheet, SVG, or JSON — omit for metadata-only rename with assetId"`
}

type upsertFileAssetOutput struct {
	ProjectID  string `json:"projectId"`
	Version    int64  `json:"version"`
	AssetID    string `json:"assetId"`
	Name       string `json:"name"`
	FileName   string `json:"fileName"`
	MimeType   string `json:"mimeType"`
	FolderID   string `json:"folderId,omitempty"`
	StorageKey string `json:"storageKey"`
	Size       int64  `json:"size"`
	PreviewURL string `json:"previewUrl"`
}

func registerAssetFileTool(s *mcp.Server, deps Dependencies) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "asset_upsert_file",
		Title:       "Upload JS / CSS / SVG / JSON Asset",
		Description: "Store a modular .js/.mjs (Three.js/GSAP), .css, .svg, or .json file directly in the project's Assets tree (with optional folderId) so Studio Preview and 1-Click Publish bundle it and motionScript/logic can load it via libs.loadAsset(url).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in upsertFileAssetInput) (*mcp.CallToolResult, upsertFileAssetOutput, error) {
		if strings.TrimSpace(in.ProjectID) == "" {
			return nil, upsertFileAssetOutput{}, errors.New("projectId is required")
		}
		if strings.TrimSpace(deps.ProjectsDir) == "" {
			return nil, upsertFileAssetOutput{}, errors.New("asset storage directory is not configured on this server")
		}
		name := strings.TrimSpace(in.Name)
		if name == "" {
			return nil, upsertFileAssetOutput{}, errors.New("name is required")
		}
		name = studio.SanitizeIdentifierName(name)
		if strings.TrimSpace(in.Content) == "" && strings.TrimSpace(in.AssetID) != "" {
			assetID := strings.TrimSpace(in.AssetID)
			var existing map[string]any
			_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
				rawEls, _ := doc["elements"].([]any)
				for _, raw := range rawEls {
					el, ok := raw.(map[string]any)
					if ok && stringProp(el, "kind") == "asset" && stringProp(el, "id") == assetID {
						el["name"] = name
						if fid := strings.TrimSpace(in.FolderID); fid != "" {
							el["folderId"] = fid
						}
						existing = el
						return nil
					}
				}
				return fmt.Errorf("asset %q not found; provide content and fileName to create a new file asset", assetID)
			})
			if err != nil {
				return nil, upsertFileAssetOutput{}, err
			}
			storageKey := stringProp(existing, "storageKey")
			var sizeBytes int64
			switch v := existing["size"].(type) {
			case float64:
				sizeBytes = int64(v)
			case int64:
				sizeBytes = v
			}
			return nil, upsertFileAssetOutput{
				ProjectID:  res.ProjectID,
				Version:    res.Version,
				AssetID:    assetID,
				Name:       name,
				FileName:   stringProp(existing, "fileName"),
				MimeType:   stringProp(existing, "mimeType"),
				StorageKey: storageKey,
				Size:       sizeBytes,
				PreviewURL: fmt.Sprintf("/api/v1/projects/%s/assets/%s", url.PathEscape(in.ProjectID), url.PathEscape(storageKey)),
			}, nil
		}
		fileName := filepath.Base(strings.TrimSpace(in.FileName))
		ext := strings.ToLower(filepath.Ext(fileName))
		mimeType, ok := textAssetMimeByExt[ext]
		if !ok {
			return nil, upsertFileAssetOutput{}, fmt.Errorf("unsupported file extension %q: allowed .js, .mjs, .css, .svg, .json", ext)
		}
		raw := []byte(in.Content)
		if len(raw) == 0 {
			return nil, upsertFileAssetOutput{}, errors.New("content is required")
		}
		if len(raw) > maxMCPTextAssetBytes {
			return nil, upsertFileAssetOutput{}, fmt.Errorf("content exceeds %d bytes limit", maxMCPTextAssetBytes)
		}
		if ext == ".css" {
			if err := studio.ValidateCSSNoHardcodedColors(in.Content); err != nil {
				return nil, upsertFileAssetOutput{}, actionableErr(err)
			}
			if err := studio.ValidateCSSNoHardcodedFonts(in.Content); err != nil {
				return nil, upsertFileAssetOutput{}, actionableErr(err)
			}
		}

		assetID := strings.TrimSpace(in.AssetID)
		if assetID == "" {
			assetID = uuid.NewString()
		}
		// Stage under a unique storageKey per write so an update to an existing assetID
		// never overwrites or deletes the committed asset file if revision/OCC validation fails.
		storageKey := uuid.NewString() + ext
		assetsDir := filepath.Join(deps.ProjectsDir, in.ProjectID, "assets")
		dstPath := filepath.Join(assetsDir, storageKey)

		el := map[string]any{
			"id":         assetID,
			"name":       name,
			"kind":       "asset",
			"assetKind":  "file",
			"mimeType":   mimeType,
			"fileName":   fileName,
			"storageKey": storageKey,
			"size":       int64(len(raw)),
		}
		if fid := strings.TrimSpace(in.FolderID); fid != "" {
			el["folderId"] = fid
		}

		wroteFile := false
		_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			if err := os.MkdirAll(assetsDir, 0o750); err != nil {
				return err
			}
			if err := os.WriteFile(dstPath, raw, 0o640); err != nil {
				_ = os.Remove(dstPath)
				return err
			}
			wroteFile = true
			upsertAssetElement(doc, el)
			return nil
		})
		if err != nil {
			if wroteFile {
				cleanupUnreferencedAssetFile(ctx, deps, in.ProjectID, storageKey)
			}
			return nil, upsertFileAssetOutput{}, err
		}

		previewURL := fmt.Sprintf("/api/v1/projects/%s/assets/%s", url.PathEscape(in.ProjectID), url.PathEscape(storageKey))
		return nil, upsertFileAssetOutput{
			ProjectID:  res.ProjectID,
			Version:    res.Version,
			AssetID:    assetID,
			Name:       name,
			FileName:   fileName,
			MimeType:   mimeType,
			FolderID:   strings.TrimSpace(in.FolderID),
			StorageKey: storageKey,
			Size:       int64(len(raw)),
			PreviewURL: previewURL,
		}, nil
	})
}
