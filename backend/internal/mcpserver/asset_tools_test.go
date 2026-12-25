package mcpserver

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

// 1x1 transparent PNG bytes.
var tinyPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
	0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
	0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41,
	0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00,
	0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
	0x42, 0x60, 0x82,
}

func callJSONTool[T any](t *testing.T, session *mcp.ClientSession, name string, args map[string]any) (T, bool) {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      name,
		Arguments: args,
	})
	if err != nil {
		t.Fatalf("%s call failed: %v", name, err)
	}
	var out T
	if res.IsError {
		return out, true
	}
	if len(res.Content) == 0 {
		t.Fatalf("%s returned empty content", name)
	}
	tc, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("%s returned non-text content %T", name, res.Content[0])
	}
	if err := json.Unmarshal([]byte(tc.Text), &out); err != nil {
		t.Fatalf("%s unmarshal failed: %v\nraw=%s", name, err, tc.Text)
	}
	return out, false
}

func TestAssetUpsertImageAndList(t *testing.T) {
	store := newMemStore()
	projectsDir := t.TempDir()
	session := connectTestSession(t, Dependencies{
		Projects:    store,
		Events:      studio.NewEventBus(),
		ProjectsDir: projectsDir,
		Version:     "test",
	})

	projRes, isErr := callJSONTool[createProjectOutput](t, session, "project_create", map[string]any{
		"id":          "landing-app",
		"name":        "Landing App",
		"kind":        "frontend",
		"stackId":     "react",
		"frameworkId": "react",
	})
	if isErr {
		t.Fatal("project_create failed")
	}

	if _, scrErr := callJSONTool[uiMutationOutput](t, session, "ui_upsert_screen", map[string]any{
		"projectId": projRes.Project.ID,
		"id":        "scr-home",
		"name":      "Home",
		"route":     "/",
		"widgets":   []any{map[string]any{"type": "text", "name": "Hi", "props": map[string]any{"text": `"Hello"`}}},
	}); scrErr {
		t.Fatal("ui_upsert_screen failed")
	}
	pid := projRes.Project.ID

	// 1. Upload via filePath (local agent generated image)
	srcFile := filepath.Join(t.TempDir(), "hero-render.png")
	if err := os.WriteFile(srcFile, tinyPNG, 0o644); err != nil {
		t.Fatal(err)
	}
	up1, isErr := callJSONTool[upsertImageAssetOutput](t, session, "asset_upsert_image", map[string]any{
		"projectId": pid,
		"name":      "Hero Render",
		"filePath":  srcFile,
	})
	if isErr {
		t.Fatal("asset_upsert_image via filePath failed")
	}
	if up1.MimeType != "image/png" || up1.FileName != "hero-render.png" || !strings.HasSuffix(up1.StorageKey, ".png") {
		t.Fatalf("unexpected filePath upload output: %+v", up1)
	}
	if up1.WidgetProps["asset"] != up1.AssetID || up1.WidgetProps["alt"] != "Hero Render" {
		t.Fatalf("unexpected widgetProps: %+v", up1.WidgetProps)
	}
	storedBytes, err := os.ReadFile(filepath.Join(projectsDir, pid, "assets", up1.StorageKey))
	if err != nil || len(storedBytes) != len(tinyPNG) {
		t.Fatalf("stored asset missing or corrupt: err=%v len=%d", err, len(storedBytes))
	}

	// 2. Upload via base64Data + valid sha256
	sum := sha256.Sum256(tinyPNG)
	up2, isErr := callJSONTool[upsertImageAssetOutput](t, session, "asset_upsert_image", map[string]any{
		"projectId":  pid,
		"assetId":    "asset-b64",
		"name":       "Badge Icon",
		"base64Data": "data:image/png;base64," + base64.StdEncoding.EncodeToString(tinyPNG),
		"sha256":     hex.EncodeToString(sum[:]),
	})
	if isErr || up2.AssetID != "asset-b64" || up2.Size != int64(len(tinyPNG)) {
		t.Fatalf("base64 upload failed: isErr=%v out=%+v", isErr, up2)
	}

	// 3. Upload via sourceUrl + in-place replacement of same assetId
	up3, isErr := callJSONTool[upsertImageAssetOutput](t, session, "asset_upsert_image", map[string]any{
		"projectId": pid,
		"assetId":   "asset-url",
		"name":      "CDN Banner",
		"sourceUrl": "https://cdn.example.com/banner.webp",
	})
	if isErr || up3.URL != "https://cdn.example.com/banner.webp" || up3.PreviewURL != "https://cdn.example.com/banner.webp" {
		t.Fatalf("sourceUrl upload failed: isErr=%v out=%+v", isErr, up3)
	}
	up3Updated, isErr := callJSONTool[upsertImageAssetOutput](t, session, "asset_upsert_image", map[string]any{
		"projectId": pid,
		"assetId":   "asset-url",
		"name":      "CDN Banner v2",
		"sourceUrl": "https://cdn.example.com/banner-v2.webp",
	})
	if isErr || up3Updated.Name != "CDN_Banner_v2" {
		t.Fatalf("idempotent replace failed: isErr=%v out=%+v", isErr, up3Updated)
	}

	// 3c. Metadata-only rename (assetId + name without re-uploading source)
	renamed, isErr := callJSONTool[upsertImageAssetOutput](t, session, "asset_upsert_image", map[string]any{
		"projectId": pid,
		"assetId":   "asset-url",
		"name":      "CDN_Banner_Renamed",
	})
	if isErr || renamed.Name != "CDN_Banner_Renamed" || renamed.URL != "https://cdn.example.com/banner-v2.webp" {
		t.Fatalf("metadata-only rename failed: isErr=%v out=%+v", isErr, renamed)
	}

	// 4. Verify asset_list returns exactly 3 assets
	listed, isErr := callJSONTool[listAssetsOutput](t, session, "asset_list", map[string]any{"projectId": pid})
	if isErr || len(listed.Assets) != 3 {
		t.Fatalf("expected 3 assets, got %d (isErr=%v)", len(listed.Assets), isErr)
	}

	// 5. Validation & security rejections
	badCases := []map[string]any{
		{"projectId": pid, "name": "Bad", "base64Data": base64.StdEncoding.EncodeToString([]byte("<html><script>alert(1)</script></html>"))},
		{"projectId": pid, "name": "BadHash", "base64Data": base64.StdEncoding.EncodeToString(tinyPNG), "sha256": strings.Repeat("0", 64)},
		{"projectId": pid, "name": "BadURL", "sourceUrl": "javascript:alert(1)"},
		{"projectId": pid, "name": "Both", "filePath": srcFile, "sourceUrl": "https://example.com/a.png"},
		{"projectId": pid, "name": "MissingFile", "filePath": filepath.Join(projectsDir, "does-not-exist.png")},
	}
	for i, bad := range badCases {
		if _, gotErr := callJSONTool[upsertImageAssetOutput](t, session, "asset_upsert_image", bad); !gotErr {
			t.Fatalf("bad case %d (%v) should have returned an error", i, bad["name"])
		}
	}

	// 6. Upload .glb 3D model via asset_upsert_model + .gltf + data URI + sha256
	tinyGLB := append([]byte("glTF"), []byte{0x02, 0x00, 0x00, 0x00, 0x0c, 0x00, 0x00, 0x00}...)
	glbSum := sha256.Sum256(tinyGLB)
	modelOut, isErr := callJSONTool[upsertImageAssetOutput](t, session, "asset_upsert_model", map[string]any{
		"projectId":  pid,
		"name":       "Product 3D",
		"folderId":   "fld-3d",
		"base64Data": "data:model/gltf-binary;base64," + base64.StdEncoding.EncodeToString(tinyGLB),
		"sha256":     hex.EncodeToString(glbSum[:]),
	})
	if isErr || modelOut.MimeType != "model/gltf-binary" || !strings.HasSuffix(modelOut.StorageKey, ".glb") {
		t.Fatalf("asset_upsert_model failed: isErr=%v out=%+v", isErr, modelOut)
	}

	tinyGLTF := []byte(`{"asset":{"version":"2.0"}}`)
	gltfOut, isErr := callJSONTool[upsertImageAssetOutput](t, session, "asset_upsert_model", map[string]any{
		"projectId":  pid,
		"name":       "Scene JSON",
		"fileName":   "scene.gltf",
		"base64Data": base64.StdEncoding.EncodeToString(tinyGLTF),
	})
	if isErr || gltfOut.MimeType != "model/gltf+json" || !strings.HasSuffix(gltfOut.StorageKey, ".gltf") {
		t.Fatalf("asset_upsert_model .gltf failed: isErr=%v out=%+v", isErr, gltfOut)
	}

	// 7. Reject projectId path traversal without creating any files on disk
	for _, toolName := range []string{"asset_upsert_image", "asset_upsert_model"} {
		payload := tinyPNG
		if toolName == "asset_upsert_model" {
			payload = tinyGLB
		}
		if _, gotErr := callJSONTool[upsertImageAssetOutput](t, session, toolName, map[string]any{
			"projectId":  "../../tmp/evil",
			"name":       "Traversal",
			"base64Data": base64.StdEncoding.EncodeToString(payload),
		}); !gotErr {
			t.Fatalf("%s should reject path traversal projectId", toolName)
		}
	}

	// 8. Verify orphan file cleanup on OCC 409 Conflict for both image and model
	assetsDir := filepath.Join(projectsDir, pid, "assets")
	beforeEntries, err := os.ReadDir(assetsDir)
	if err != nil {
		t.Fatalf("ReadDir assets: %v", err)
	}
	if _, gotErr := callJSONTool[upsertImageAssetOutput](t, session, "asset_upsert_image", map[string]any{
		"projectId":       pid,
		"name":            "Conflict Image",
		"expectedVersion": int64(9999),
		"base64Data":      base64.StdEncoding.EncodeToString(tinyPNG),
	}); !gotErr {
		t.Fatal("expected OCC conflict error on asset_upsert_image")
	}
	if _, gotErr := callJSONTool[upsertImageAssetOutput](t, session, "asset_upsert_model", map[string]any{
		"projectId":       pid,
		"name":            "Conflict Model",
		"expectedVersion": int64(9999),
		"base64Data":      base64.StdEncoding.EncodeToString(tinyGLB),
	}); !gotErr {
		t.Fatal("expected OCC conflict error on asset_upsert_model")
	}
	afterEntries, err := os.ReadDir(assetsDir)
	if err != nil {
		t.Fatalf("ReadDir assets after conflict: %v", err)
	}
	if len(afterEntries) != len(beforeEntries) {
		t.Fatalf("orphan asset file leaked on OCC conflict: before=%d after=%d", len(beforeEntries), len(afterEntries))
	}
}

func TestAssetFileUpsertStaleVersionPreservesExistingBytes(t *testing.T) {
	store := newMemStore()
	projectsDir := t.TempDir()
	session := connectTestSession(t, Dependencies{
		Projects:    store,
		ProjectsDir: projectsDir,
		Events:      studio.NewEventBus(),
		Version:     "test",
	})

	const pid = "file-stale-app"
	if _, isErr := callJSONTool[createProjectOutput](t, session, "project_create", map[string]any{
		"id":          pid,
		"name":        "File Stale App",
		"kind":        "frontend",
		"stackId":     "react",
		"frameworkId": "react",
	}); isErr {
		t.Fatal("project_create failed")
	}

	v1Res, isErr := callJSONTool[upsertFileAssetOutput](t, session, "asset_upsert_file", map[string]any{
		"projectId": pid,
		"assetId":   "doc-1",
		"name":      "Spec",
		"fileName":  "spec.json",
		"content":   `{"v":1}`,
	})
	if isErr || v1Res.StorageKey == "" {
		t.Fatalf("initial asset_upsert_file failed: err=%v res=%+v", isErr, v1Res)
	}
	v1Path := filepath.Join(projectsDir, pid, "assets", v1Res.StorageKey)
	gotV1, err := os.ReadFile(v1Path)
	if err != nil || string(gotV1) != `{"v":1}` {
		t.Fatalf("expected {\"v\":1} on disk, got %q err=%v", string(gotV1), err)
	}

	// Attempt to update the existing assetId with a stale expectedVersion -> must fail WITHOUT deleting or overwriting v1Path.
	if _, gotErr := callJSONTool[upsertFileAssetOutput](t, session, "asset_upsert_file", map[string]any{
		"projectId":       pid,
		"assetId":         "doc-1",
		"name":            "Spec",
		"fileName":        "spec.json",
		"expectedVersion": v1Res.Version - 1,
		"content":         `{"v":2}`,
	}); !gotErr {
		t.Fatal("expected OCC conflict error on stale asset_upsert_file update")
	}

	// Committed v1 bytes and model reference must remain completely intact, with no orphan files.
	afterV1, err := os.ReadFile(v1Path)
	if err != nil || string(afterV1) != `{"v":1}` {
		t.Fatalf("stale update modified or deleted existing committed asset: got %q err=%v", string(afterV1), err)
	}
	entries, err := os.ReadDir(filepath.Join(projectsDir, pid, "assets"))
	if err != nil || len(entries) != 1 || entries[0].Name() != v1Res.StorageKey {
		t.Fatalf("expected only %q in assets dir after stale update, got %+v err=%v", v1Res.StorageKey, entries, err)
	}
	elemRes, isErr := callJSONTool[map[string]any](t, session, "project_get_element", map[string]any{
		"projectId": pid,
		"elementId": "doc-1",
	})
	if isErr {
		t.Fatal("project_get_element(doc-1) failed")
	}
	if elemRes["storageKey"] != v1Res.StorageKey {
		t.Fatalf("expected model to still reference %q, got %+v", v1Res.StorageKey, elemRes)
	}
}

type ambiguousCommitStore struct {
	*memProjectStore
	failAfterCommit bool
}

func (a *ambiguousCommitStore) SaveProject(ctx context.Context, p *domain.Project) error {
	if err := a.memProjectStore.SaveProject(ctx, p); err != nil {
		return err
	}
	if a.failAfterCommit {
		return os.ErrPermission
	}
	return nil
}

func (a *ambiguousCommitStore) MutateProject(ctx context.Context, id string, expectedVersion *int64, fn func(current domain.Project) (domain.Project, error)) (domain.Project, int64, error) {
	cur, err := a.ProjectByID(ctx, id)
	if err != nil {
		return domain.Project{}, 0, err
	}
	next, err := fn(*cur)
	if err != nil {
		return domain.Project{}, 0, err
	}
	if err := a.memProjectStore.SaveProject(ctx, &next); err != nil {
		return domain.Project{}, 0, err
	}
	if a.failAfterCommit {
		return domain.Project{}, 0, os.ErrPermission
	}
	return next, 1, nil
}

func TestAssetUpsertRetainsBytesOnAmbiguousPostCommitError(t *testing.T) {
	store := &ambiguousCommitStore{memProjectStore: newMemStore()}
	tinyGLB := append([]byte("glTF"), []byte{0x02, 0x00, 0x00, 0x00, 0x0c, 0x00, 0x00, 0x00}...)
	projectsDir := t.TempDir()
	session := connectTestSession(t, Dependencies{
		Projects:    store,
		ProjectsDir: projectsDir,
		Events:      studio.NewEventBus(),
		Version:     "test",
	})

	const pid = "ambig-asset-app"
	if _, isErr := callJSONTool[createProjectOutput](t, session, "project_create", map[string]any{
		"id":          pid,
		"name":        "Ambiguous Asset App",
		"kind":        "frontend",
		"stackId":     "react",
		"frameworkId": "react",
	}); isErr {
		t.Fatal("project_create failed")
	}

	// Simulate post-rename syncDir failure where the model save commits the new revision
	// before returning an ambiguous error.
	store.failAfterCommit = true

	if _, gotErr := callJSONTool[upsertFileAssetOutput](t, session, "asset_upsert_file", map[string]any{
		"projectId": pid,
		"assetId":   "amb-file",
		"name":      "Spec",
		"fileName":  "spec.json",
		"content":   `{"committed":true}`,
	}); !gotErr {
		t.Fatal("expected ambiguous save error on asset_upsert_file")
	}
	if _, gotErr := callJSONTool[upsertImageAssetOutput](t, session, "asset_upsert_image", map[string]any{
		"projectId":  pid,
		"assetId":    "amb-img",
		"name":       "Logo",
		"base64Data": base64.StdEncoding.EncodeToString(tinyPNG),
	}); !gotErr {
		t.Fatal("expected ambiguous save error on asset_upsert_image")
	}
	if _, gotErr := callJSONTool[upsertImageAssetOutput](t, session, "asset_upsert_model", map[string]any{
		"projectId":  pid,
		"assetId":    "amb-glb",
		"name":       "Model",
		"base64Data": base64.StdEncoding.EncodeToString(tinyGLB),
	}); !gotErr {
		t.Fatal("expected ambiguous save error on asset_upsert_model")
	}

	// Every committed asset referenced by the persisted model must still have its bytes on disk.
	for _, tc := range []struct {
		id   string
		want []byte
	}{
		{id: "amb-file", want: []byte(`{"committed":true}`)},
		{id: "amb-img", want: tinyPNG},
		{id: "amb-glb", want: tinyGLB},
	} {
		elemRes, isErr := callJSONTool[map[string]any](t, session, "project_get_element", map[string]any{
			"projectId": pid,
			"elementId": tc.id,
		})
		if isErr {
			t.Fatalf("project_get_element(%s) failed", tc.id)
		}
		sk, _ := elemRes["storageKey"].(string)
		if sk == "" {
			t.Fatalf("expected committed storageKey for %s, got %+v", tc.id, elemRes)
		}
		gotBytes, rErr := os.ReadFile(filepath.Join(projectsDir, pid, "assets", sk))
		if rErr != nil || string(gotBytes) != string(tc.want) {
			t.Fatalf("committed asset %s (%s) missing or altered after ambiguous error: err=%v len=%d", tc.id, sk, rErr, len(gotBytes))
		}
	}
}

func TestUIPreviewScreenshotTool(t *testing.T) {
	store := newMemStore()
	var capturedReq ScreenshotRequest
	session := connectTestSession(t, Dependencies{
		Projects: store,
		Events:   studio.NewEventBus(),
		Version:  "test",
		Screenshot: func(_ context.Context, req ScreenshotRequest) ([]byte, error) {
			capturedReq = req
			return tinyPNG, nil
		},
	})

	projRes, isErr := callJSONTool[createProjectOutput](t, session, "project_create", map[string]any{
		"id":          "shot-app",
		"name":        "Shot App",
		"kind":        "frontend",
		"stackId":     "react",
		"frameworkId": "react",
	})
	if isErr {
		t.Fatal("project_create failed")
	}

	if _, scrErr := callJSONTool[uiMutationOutput](t, session, "ui_upsert_screen", map[string]any{
		"projectId": projRes.Project.ID,
		"id":        "scr-home",
		"name":      "Home",
		"route":     "/",
		"widgets":   []any{map[string]any{"type": "text", "name": "Hi", "props": map[string]any{"text": `"Hello"`}}},
	}); scrErr {
		t.Fatal("ui_upsert_screen failed")
	}

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "ui_preview_screenshot",
		Arguments: map[string]any{
			"projectId": projRes.Project.ID,
			"viewport":  "mobile",
		},
	})
	if err != nil || res.IsError {
		var msg string
		if len(res.Content) > 0 {
			if tc, ok := res.Content[0].(*mcp.TextContent); ok {
				msg = tc.Text
			}
		}
		t.Fatalf("ui_preview_screenshot failed: msg=%q res=%+v err=%v", msg, res, err)
	}
	if capturedReq.Width != 390 || capturedReq.Height != 844 || capturedReq.ScreenID == "" {
		t.Fatalf("unexpected screenshot request: %+v", capturedReq)
	}
	if len(res.Content) < 2 {
		t.Fatalf("expected ImageContent + TextContent, got %d items", len(res.Content))
	}
	img, ok := res.Content[0].(*mcp.ImageContent)
	if !ok || img.MIMEType != "image/png" || len(img.Data) != len(tinyPNG) {
		t.Fatalf("unexpected ImageContent: %T %+v", res.Content[0], res.Content[0])
	}
}
