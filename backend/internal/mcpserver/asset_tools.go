package mcpserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

const maxMCPImageBytes = 15 << 20 // 15 MiB, matching HTTP asset upload limit.

var imageExtByMime = map[string]string{
	"image/png":     ".png",
	"image/jpeg":    ".jpg",
	"image/webp":    ".webp",
	"image/gif":     ".gif",
	"image/avif":    ".avif",
	"image/svg+xml": ".svg",
	"image/x-icon":  ".ico",
}

type assetSummary struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	AssetKind  string `json:"assetKind"`
	MimeType   string `json:"mimeType"`
	FileName   string `json:"fileName"`
	StorageKey string `json:"storageKey,omitempty"`
	Size       int64  `json:"size,omitempty"`
	URL        string `json:"url,omitempty"`
	PreviewURL string `json:"previewUrl,omitempty"`
	FolderID   string `json:"folderId,omitempty"`
}

type listAssetsOutput struct {
	ProjectID string         `json:"projectId"`
	Assets    []assetSummary `json:"assets"`
}

type upsertImageAssetInput struct {
	ProjectID       string `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion *int64 `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	AssetID         string `json:"assetId,omitempty" jsonschema:"Optional existing asset ID to replace; auto-generated when omitted"`
	Name            string `json:"name" jsonschema:"Display name for the image asset in Studio"`
	FolderID        string `json:"folderId,omitempty" jsonschema:"Optional folder ID inside Assets"`
	FileName        string `json:"fileName,omitempty" jsonschema:"Optional file name (e.g. hero.png)"`
	FilePath        string `json:"filePath,omitempty" jsonschema:"Recommended for local agents: absolute path to a generated/local image file"`
	Base64Data      string `json:"base64Data,omitempty" jsonschema:"For remote agents: raw base64 or data:image/...;base64,... payload"`
	MimeType        string `json:"mimeType,omitempty" jsonschema:"Optional MIME type hint when using base64Data or sourceUrl"`
	SHA256          string `json:"sha256,omitempty" jsonschema:"Optional hex SHA-256 checksum to verify base64Data integrity"`
	SourceURL       string `json:"sourceUrl,omitempty" jsonschema:"External http(s) image URL when not uploading binary bytes"`
}

type upsertImageAssetOutput struct {
	ProjectID   string            `json:"projectId"`
	Version     int64             `json:"version"`
	AssetID     string            `json:"assetId"`
	Name        string            `json:"name"`
	FileName    string            `json:"fileName"`
	MimeType    string            `json:"mimeType"`
	StorageKey  string            `json:"storageKey,omitempty"`
	Size        int64             `json:"size,omitempty"`
	URL         string            `json:"url,omitempty"`
	PreviewURL  string            `json:"previewUrl"`
	WidgetProps map[string]string `json:"widgetProps"`
}

func registerAssetTools(s *mcp.Server, deps Dependencies) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "asset_list",
		Description: "List all project assets (images, fonts, videos, models, files) with their IDs, filenames, and preview URLs.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in projectIDInput) (*mcp.CallToolResult, listAssetsOutput, error) {
		p, err := loadValidProject(ctx, deps.Projects, in.ProjectID)
		if err != nil {
			return nil, listAssetsOutput{}, actionableErr(err)
		}
		doc, err := studio.ParseDocument(p.Data)
		if err != nil {
			return nil, listAssetsOutput{}, actionableErr(err)
		}
		assets := extractProjectAssets(p.ID, doc)
		return nil, listAssetsOutput{ProjectID: p.ID, Assets: assets}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "asset_upsert_image",
		Description: "Upload a generated/local image (filePath or base64Data) or register an http(s) image URL as a project Asset, returning its assetId and widgetProps ready for image/Hero/Avatar widgets.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in upsertImageAssetInput) (*mcp.CallToolResult, upsertImageAssetOutput, error) {
		out, err := upsertImageAsset(ctx, deps, in)
		if err != nil {
			return nil, upsertImageAssetOutput{}, actionableErr(err)
		}
		return nil, out, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "asset_upsert_model",
		Description: "Upload a 3D model (.glb or .gltf via filePath or base64Data) or register an http(s) model URL as a project Asset for Three.js motionScript scenes.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in upsertImageAssetInput) (*mcp.CallToolResult, upsertImageAssetOutput, error) {
		out, err := upsertModelAsset(ctx, deps, in)
		if err != nil {
			return nil, upsertImageAssetOutput{}, actionableErr(err)
		}
		return nil, out, nil
	})
}

func extractProjectAssets(projectID string, doc map[string]any) []assetSummary {
	rawEls, _ := doc["elements"].([]any)
	out := make([]assetSummary, 0)
	for _, raw := range rawEls {
		el, ok := raw.(map[string]any)
		if !ok || stringProp(el, "kind") != "asset" {
			continue
		}
		storageKey := stringProp(el, "storageKey")
		rawURL := stringProp(el, "url")
		preview := rawURL
		if storageKey != "" {
			preview = fmt.Sprintf("/api/v1/projects/%s/assets/%s", url.PathEscape(projectID), url.PathEscape(storageKey))
		}
		var sizeVal int64
		if n, ok := el["size"].(float64); ok {
			sizeVal = int64(n)
		} else if n, ok := el["size"].(int64); ok {
			sizeVal = n
		}
		out = append(out, assetSummary{
			ID:         stringProp(el, "id"),
			Name:       stringProp(el, "name"),
			AssetKind:  stringProp(el, "assetKind"),
			MimeType:   stringProp(el, "mimeType"),
			FileName:   stringProp(el, "fileName"),
			StorageKey: storageKey,
			Size:       sizeVal,
			URL:        rawURL,
			PreviewURL: preview,
			FolderID:   stringProp(el, "folderId"),
		})
	}
	return out
}

func upsertImageAsset(ctx context.Context, deps Dependencies, in upsertImageAssetInput) (upsertImageAssetOutput, error) {
	if !domain.ValidProjectID(in.ProjectID) {
		return upsertImageAssetOutput{}, errors.New("invalid projectId")
	}
	rawName := strings.TrimSpace(in.Name)
	if rawName == "" {
		return upsertImageAssetOutput{}, errors.New("name is required")
	}
	name := studio.SanitizeIdentifierName(rawName)
	if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
		return upsertImageAssetOutput{}, err
	}
	hasPath := strings.TrimSpace(in.FilePath) != ""
	hasBase64 := strings.TrimSpace(in.Base64Data) != ""
	hasURL := strings.TrimSpace(in.SourceURL) != ""
	sourceCount := 0
	for _, flag := range []bool{hasPath, hasBase64, hasURL} {
		if flag {
			sourceCount++
		}
	}
	if sourceCount == 0 && strings.TrimSpace(in.AssetID) != "" {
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
			return fmt.Errorf("asset %q not found; provide filePath, base64Data, or sourceUrl to create a new image asset", assetID)
		})
		if err != nil {
			return upsertImageAssetOutput{}, err
		}
		storageKey := stringProp(existing, "storageKey")
		assetURL := stringProp(existing, "url")
		previewURL := assetURL
		if storageKey != "" {
			previewURL = fmt.Sprintf("/api/v1/projects/%s/assets/%s", url.PathEscape(in.ProjectID), url.PathEscape(storageKey))
		}
		var sizeBytes int64
		switch v := existing["size"].(type) {
		case float64:
			sizeBytes = int64(v)
		case int64:
			sizeBytes = v
		}
		return upsertImageAssetOutput{
			ProjectID:   res.ProjectID,
			Version:     res.Version,
			AssetID:     assetID,
			Name:        name,
			FileName:    stringProp(existing, "fileName"),
			MimeType:    stringProp(existing, "mimeType"),
			StorageKey:  storageKey,
			Size:        sizeBytes,
			URL:         assetURL,
			PreviewURL:  previewURL,
			WidgetProps: map[string]string{"asset": assetID, "alt": rawName},
		}, nil
	}
	if sourceCount != 1 {
		return upsertImageAssetOutput{}, errors.New("provide exactly one of filePath, base64Data, or sourceUrl")
	}

	assetID := strings.TrimSpace(in.AssetID)
	if assetID == "" {
		assetID = uuid.NewString()
	}

	var (
		mimeType   string
		fileName   string
		storageKey string
		sizeBytes  int64
		assetURL   string
		previewURL string
		data       []byte
	)

	if hasURL {
		parsed, err := url.ParseRequestURI(strings.TrimSpace(in.SourceURL))
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return upsertImageAssetOutput{}, errors.New("sourceUrl must be a valid http or https URL")
		}
		assetURL = parsed.String()
		previewURL = assetURL
		mimeType = strings.TrimSpace(in.MimeType)
		if mimeType == "" {
			mimeType = "image/png"
		}
		fileName = strings.TrimSpace(in.FileName)
		if fileName == "" {
			fileName = filepath.Base(parsed.Path)
			if fileName == "" || fileName == "/" || fileName == "." {
				fileName = safeDisplayFileName(name, ".png")
			}
		}
	} else {
		if strings.TrimSpace(deps.ProjectsDir) == "" {
			return upsertImageAssetOutput{}, errors.New("asset storage (ProjectsDir) is not configured on this server")
		}
		var hintExt string
		var err error
		data, hintExt, err = readImageSourceBytes(in)
		if err != nil {
			return upsertImageAssetOutput{}, err
		}
		detectedMime, ok := detectSafeImageMime(data, in.MimeType, hintExt)
		if !ok {
			return upsertImageAssetOutput{}, errors.New("payload is not a supported image (png, jpeg, webp, gif, avif, svg, ico)")
		}
		mimeType = detectedMime
		ext := imageExtByMime[mimeType]
		if ext == "" {
			ext = ".png"
		}
		storageKey = uuid.NewString() + ext
		sizeBytes = int64(len(data))
		fileName = strings.TrimSpace(in.FileName)
		if fileName == "" {
			if hasPath {
				fileName = filepath.Base(strings.TrimSpace(in.FilePath))
			} else {
				fileName = safeDisplayFileName(name, ext)
			}
		}

		// Write under mutateProject's exclusive lock to the exact same directory HTTP uploads use.
		previewURL = fmt.Sprintf("/api/v1/projects/%s/assets/%s", url.PathEscape(in.ProjectID), url.PathEscape(storageKey))
	}

	el := map[string]any{
		"id":        assetID,
		"name":      name,
		"kind":      "asset",
		"assetKind": "image",
		"mimeType":  mimeType,
		"fileName":  fileName,
	}
	if storageKey != "" {
		el["storageKey"] = storageKey
		el["size"] = sizeBytes
	}
	if assetURL != "" {
		el["url"] = assetURL
	}
	if fid := strings.TrimSpace(in.FolderID); fid != "" {
		el["folderId"] = fid
	}

	wroteFile := false
	_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
		if storageKey != "" {
			assetsDir := filepath.Join(deps.ProjectsDir, in.ProjectID, "assets")
			if err := os.MkdirAll(assetsDir, 0o750); err != nil {
				return err
			}
			dstPath := filepath.Join(assetsDir, storageKey)
			if err := os.WriteFile(dstPath, data, 0o640); err != nil {
				_ = os.Remove(dstPath)
				return err
			}
			wroteFile = true
		}
		upsertAssetElement(doc, el)
		return nil
	})
	if err != nil {
		if wroteFile && storageKey != "" {
			cleanupUnreferencedAssetFile(ctx, deps, in.ProjectID, storageKey)
		}
		return upsertImageAssetOutput{}, err
	}

	return upsertImageAssetOutput{
		ProjectID:   res.ProjectID,
		Version:     res.Version,
		AssetID:     assetID,
		Name:        name,
		FileName:    fileName,
		MimeType:    mimeType,
		StorageKey:  storageKey,
		Size:        sizeBytes,
		URL:         assetURL,
		PreviewURL:  previewURL,
		WidgetProps: map[string]string{"asset": assetID, "alt": rawName},
	}, nil
}

func readImageSourceBytes(in upsertImageAssetInput) ([]byte, string, error) {
	if path := strings.TrimSpace(in.FilePath); path != "" {
		info, err := os.Stat(path)
		if err != nil {
			return nil, "", fmt.Errorf("cannot read filePath: %w", err)
		}
		if !info.Mode().IsRegular() {
			return nil, "", errors.New("filePath must point to a regular image file")
		}
		if info.Size() <= 0 {
			return nil, "", errors.New("image file is empty")
		}
		if info.Size() > maxMCPImageBytes {
			return nil, "", fmt.Errorf("image exceeds 15 MiB limit (%d bytes)", info.Size())
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, "", fmt.Errorf("failed to read filePath: %w", err)
		}
		return data, strings.ToLower(filepath.Ext(path)), nil
	}

	raw := strings.TrimSpace(in.Base64Data)
	hintExt := ""
	if strings.HasPrefix(raw, "data:") {
		comma := strings.IndexByte(raw, ',')
		if comma < 0 {
			return nil, "", errors.New("malformed data URI in base64Data")
		}
		header := strings.ToLower(raw[:comma])
		if strings.Contains(header, "image/svg+xml") {
			hintExt = ".svg"
		}
		raw = raw[comma+1:]
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		data, err = base64.RawStdEncoding.DecodeString(raw)
		if err != nil {
			return nil, "", errors.New("invalid base64Data payload")
		}
	}
	if len(data) == 0 {
		return nil, "", errors.New("decoded image is empty")
	}
	if len(data) > maxMCPImageBytes {
		return nil, "", fmt.Errorf("image exceeds 15 MiB limit (%d bytes)", len(data))
	}
	if expected := strings.ToLower(strings.TrimSpace(in.SHA256)); expected != "" {
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != expected {
			return nil, "", errors.New("sha256 mismatch: decoded bytes do not match checksum")
		}
	}
	return data, hintExt, nil
}

func detectSafeImageMime(data []byte, hintMime, hintExt string) (string, bool) {
	head := data
	if len(head) > 512 {
		head = head[:512]
	}
	sniffed := strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(head), ";")[0]))
	if strings.HasPrefix(sniffed, "text/html") ||
		bytes.HasPrefix(head, []byte("\x7fELF")) ||
		bytes.HasPrefix(head, []byte("#!")) ||
		(len(head) >= 2 && head[0] == 'M' && head[1] == 'Z') {
		return "", false
	}
	if _, ok := imageExtByMime[sniffed]; ok {
		return sniffed, true
	}
	if len(head) >= 12 && string(head[4:8]) == "ftyp" {
		brand := string(head[8:12])
		if brand == "avif" || brand == "avis" {
			return "image/avif", true
		}
	}
	if len(head) >= 4 && bytes.HasPrefix(head, []byte{0x00, 0x00, 0x01, 0x00}) {
		return "image/x-icon", true
	}
	trimmed := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(string(head), "\ufeff")))
	if (strings.EqualFold(strings.TrimSpace(hintMime), "image/svg+xml") || hintExt == ".svg") && strings.Contains(trimmed, "<svg") {
		return "image/svg+xml", true
	}
	return "", false
}

func safeDisplayFileName(name, ext string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if b.Len() > 0 {
			b.WriteByte('-')
		}
	}
	base := strings.Trim(b.String(), "-")
	if base == "" {
		base = "image"
	}
	return base + ext
}

func upsertAssetElement(doc map[string]any, asset map[string]any) {
	id, _ := asset["id"].(string)
	els, _ := doc["elements"].([]any)
	for i, raw := range els {
		if cur, ok := raw.(map[string]any); ok && stringProp(cur, "id") == id {
			els[i] = asset
			doc["elements"] = els
			return
		}
	}
	doc["elements"] = append(els, asset)
}

func upsertModelAsset(ctx context.Context, deps Dependencies, in upsertImageAssetInput) (upsertImageAssetOutput, error) {
	const maxModelBytes = 50 << 20
	if !domain.ValidProjectID(in.ProjectID) {
		return upsertImageAssetOutput{}, errors.New("invalid projectId")
	}
	rawName := strings.TrimSpace(in.Name)
	if rawName == "" {
		return upsertImageAssetOutput{}, errors.New("name is required")
	}
	name := studio.SanitizeIdentifierName(rawName)
	hasPath := strings.TrimSpace(in.FilePath) != ""
	hasB64 := strings.TrimSpace(in.Base64Data) != ""
	hasURL := strings.TrimSpace(in.SourceURL) != ""
	sourceCount := 0
	for _, flag := range []bool{hasPath, hasB64, hasURL} {
		if flag {
			sourceCount++
		}
	}
	if sourceCount == 0 && strings.TrimSpace(in.AssetID) != "" {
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
			return fmt.Errorf("asset %q not found; provide filePath, base64Data, or sourceUrl to create a new image asset", assetID)
		})
		if err != nil {
			return upsertImageAssetOutput{}, err
		}
		storageKey := stringProp(existing, "storageKey")
		assetURL := stringProp(existing, "url")
		previewURL := assetURL
		if storageKey != "" {
			previewURL = fmt.Sprintf("/api/v1/projects/%s/assets/%s", url.PathEscape(in.ProjectID), url.PathEscape(storageKey))
		}
		var sizeBytes int64
		switch v := existing["size"].(type) {
		case float64:
			sizeBytes = int64(v)
		case int64:
			sizeBytes = v
		}
		return upsertImageAssetOutput{
			ProjectID:   res.ProjectID,
			Version:     res.Version,
			AssetID:     assetID,
			Name:        name,
			FileName:    stringProp(existing, "fileName"),
			MimeType:    stringProp(existing, "mimeType"),
			StorageKey:  storageKey,
			Size:        sizeBytes,
			URL:         assetURL,
			PreviewURL:  previewURL,
			WidgetProps: map[string]string{"asset": assetID, "alt": rawName},
		}, nil
	}
	if sourceCount != 1 {
		return upsertImageAssetOutput{}, errors.New("provide exactly one of filePath, base64Data, or sourceUrl")
	}
	if _, err := loadValidProject(ctx, deps.Projects, in.ProjectID); err != nil {
		return upsertImageAssetOutput{}, err
	}
	assetID := strings.TrimSpace(in.AssetID)
	if assetID == "" {
		assetID = uuid.NewString()
	}

	var mimeType, fileName, storageKey, assetURL, previewURL string
	var sizeBytes int64
	var data []byte
	if hasURL {
		parsed, err := url.ParseRequestURI(strings.TrimSpace(in.SourceURL))
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return upsertImageAssetOutput{}, errors.New("sourceUrl must be a valid http or https URL")
		}
		assetURL = parsed.String()
		previewURL = assetURL
		mimeType = "model/gltf-binary"
		fileName = strings.TrimSpace(in.FileName)
		if fileName == "" {
			fileName = filepath.Base(parsed.Path)
			if fileName == "" || fileName == "/" || fileName == "." {
				fileName = safeDisplayFileName(name, ".glb")
			}
		}
	} else {
		if strings.TrimSpace(deps.ProjectsDir) == "" {
			return upsertImageAssetOutput{}, errors.New("asset storage (ProjectsDir) is not configured on this server")
		}
		var ext string
		var err error
		data, ext, err = readModelSourceBytes(in, maxModelBytes)
		if err != nil {
			return upsertImageAssetOutput{}, err
		}
		detectedMime, detectedExt, ok := detectSafeModelMime(data, ext)
		if !ok {
			return upsertImageAssetOutput{}, errors.New("payload is not a valid .glb or .gltf model")
		}
		mimeType, ext = detectedMime, detectedExt
		storageKey = uuid.NewString() + ext
		sizeBytes = int64(len(data))
		fileName = strings.TrimSpace(in.FileName)
		if fileName == "" {
			if hasPath {
				fileName = filepath.Base(strings.TrimSpace(in.FilePath))
			} else {
				fileName = safeDisplayFileName(name, ext)
			}
		} else {
			fileName = filepath.Base(fileName)
		}
		previewURL = fmt.Sprintf("/api/v1/projects/%s/assets/%s", url.PathEscape(in.ProjectID), url.PathEscape(storageKey))
	}

	el := map[string]any{
		"id": assetID, "name": name, "kind": "asset", "assetKind": "file", "mimeType": mimeType, "fileName": fileName,
	}
	if storageKey != "" {
		el["storageKey"] = storageKey
		el["size"] = sizeBytes
	}
	if assetURL != "" {
		el["url"] = assetURL
	}
	if fid := strings.TrimSpace(in.FolderID); fid != "" {
		el["folderId"] = fid
	}
	wroteFile := false
	_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
		if storageKey != "" {
			assetsDir := filepath.Join(deps.ProjectsDir, in.ProjectID, "assets")
			if err := os.MkdirAll(assetsDir, 0o750); err != nil {
				return err
			}
			dstPath := filepath.Join(assetsDir, storageKey)
			if err := os.WriteFile(dstPath, data, 0o640); err != nil {
				_ = os.Remove(dstPath)
				return err
			}
			wroteFile = true
		}
		upsertAssetElement(doc, el)
		return nil
	})
	if err != nil {
		if wroteFile && storageKey != "" {
			cleanupUnreferencedAssetFile(ctx, deps, in.ProjectID, storageKey)
		}
		return upsertImageAssetOutput{}, err
	}
	return upsertImageAssetOutput{
		ProjectID: res.ProjectID, AssetID: assetID, Name: name, MimeType: mimeType,
		FileName: fileName, StorageKey: storageKey, Size: sizeBytes, URL: assetURL,
		PreviewURL: previewURL, Version: res.Version,
		WidgetProps: map[string]string{"asset": assetID, "name": name},
	}, nil
}

func readModelSourceBytes(in upsertImageAssetInput, maxBytes int64) ([]byte, string, error) {
	if path := strings.TrimSpace(in.FilePath); path != "" {
		info, err := os.Stat(path)
		if err != nil {
			return nil, "", fmt.Errorf("cannot read filePath: %w", err)
		}
		if !info.Mode().IsRegular() {
			return nil, "", errors.New("filePath must point to a regular model file")
		}
		if info.Size() <= 0 || info.Size() > maxBytes {
			return nil, "", errors.New("model payload is empty or exceeds 50 MiB")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, "", fmt.Errorf("read filePath: %w", err)
		}
		return data, strings.ToLower(filepath.Ext(path)), nil
	}
	raw := strings.TrimSpace(in.Base64Data)
	if strings.HasPrefix(raw, "data:") {
		comma := strings.IndexByte(raw, ',')
		if comma < 0 {
			return nil, "", errors.New("malformed data URI in base64Data")
		}
		raw = raw[comma+1:]
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		data, err = base64.RawStdEncoding.DecodeString(raw)
		if err != nil {
			return nil, "", fmt.Errorf("decode base64Data: %w", err)
		}
	}
	if len(data) == 0 || int64(len(data)) > maxBytes {
		return nil, "", errors.New("model payload is empty or exceeds 50 MiB")
	}
	if expected := strings.ToLower(strings.TrimSpace(in.SHA256)); expected != "" {
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != expected {
			return nil, "", errors.New("sha256 mismatch: decoded bytes do not match checksum")
		}
	}
	return data, strings.ToLower(filepath.Ext(strings.TrimSpace(in.FileName))), nil
}

func detectSafeModelMime(data []byte, hintExt string) (string, string, bool) {
	if len(data) >= 4 && bytes.HasPrefix(data, []byte("glTF")) {
		return "model/gltf-binary", ".glb", true
	}
	trimmed := strings.TrimSpace(string(data))
	if strings.HasPrefix(trimmed, "{") && strings.Contains(trimmed, `"asset"`) && (hintExt == ".gltf" || hintExt == "") {
		return "model/gltf+json", ".gltf", true
	}
	return "", "", false
}

func stringProp(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

func cleanupUnreferencedAssetFile(ctx context.Context, deps Dependencies, projectID, storageKey string) {
	if storageKey == "" || strings.TrimSpace(deps.ProjectsDir) == "" || deps.Projects == nil {
		return
	}
	removeIfUnreferenced := func(proj *domain.Project, err error) {
		// Conservative retention: if the project cannot be read or already references
		// storageKey (e.g., ambiguous post-commit sync error), never unlink the asset file.
		if err != nil || proj == nil || strings.Contains(proj.Data, storageKey) {
			return
		}
		_ = os.Remove(filepath.Join(deps.ProjectsDir, projectID, "assets", storageKey))
	}
	if locker, ok := deps.Projects.(interface {
		WithProjectsCommitLock(context.Context, []string, func(map[string]*domain.Project) error) error
	}); ok {
		_ = locker.WithProjectsCommitLock(ctx, []string{projectID}, func(locked map[string]*domain.Project) error {
			p := locked[projectID]
			if p == nil {
				return nil
			}
			removeIfUnreferenced(p, nil)
			return nil
		})
		return
	}
	p, err := deps.Projects.ProjectByID(ctx, projectID)
	removeIfUnreferenced(p, err)
}
