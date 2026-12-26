package github

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/publish"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

const (
	BundleSchemaVersion = 1
	BundleFormat        = "masih-awam-lowcode-bundle"
	BundleManifestFile  = "mawam-workspace.json"
	BundleModelFile     = "model.yaml"
	BundleLayoutFile    = "layout.json"
	BundleAssetsDir     = "assets"
)

// GeneratedSourceProvenance records unverified derived codegen provenance when included in a Low-Code bundle.
type GeneratedSourceProvenance struct {
	Included       bool   `json:"included"`
	GenerationID   string `json:"generationId,omitempty"`
	SnapshotDigest string `json:"snapshotDigest,omitempty"`
	Verified       bool   `json:"verified"`
}

// BundleManifest is the versioned, portable Low-Code Workspace bundle contract.
type BundleManifest struct {
	SchemaVersion   int                        `json:"schemaVersion"`
	Format          string                     `json:"format"`
	Name            string                     `json:"name"`
	Kind            string                     `json:"kind"`
	StackID         string                     `json:"stackId"`
	FrameworkID     string                     `json:"frameworkId,omitempty"`
	AuthoringMode   string                     `json:"authoringMode"`
	ModelFile       string                     `json:"modelFile"`
	LayoutFile      string                     `json:"layoutFile"`
	AssetsDir       string                     `json:"assetsDir"`
	SourceRev       int64                      `json:"sourceRevision"`
	ModelDigest     string                     `json:"modelDigest"`
	LayoutDigest    string                     `json:"layoutDigest"`
	GeneratedDir    string                     `json:"generatedDir,omitempty"`
	GeneratedSource *GeneratedSourceProvenance `json:"generatedSource,omitempty"`
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ComputeTreeDigest returns a deterministic SHA-256 digest over a map of relative path -> file bytes.
func ComputeTreeDigest(files map[string][]byte) string {
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		_, _ = h.Write([]byte(k))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(sha256Hex(files[k])))
		_, _ = h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ComputeLowCodeCanonicalDigest computes a deterministic digest over semantic model.yaml,
// layout.json, and assets/* (ignoring volatile manifest fields like sourceRevision).
func ComputeLowCodeCanonicalDigest(files map[string][]byte) string {
	canonical := make(map[string][]byte)
	for k, v := range files {
		if k == BundleModelFile || k == BundleLayoutFile || strings.HasPrefix(k, BundleAssetsDir+"/") {
			canonical[k] = v
		}
	}
	return ComputeTreeDigest(canonical)
}

// LoadGeneratedSnapshot loads the latest generated codegen snapshot files for projectID as an unverified derived payload.
func LoadGeneratedSnapshot(ctx context.Context, projectsDir, projectID string, projects ProjectStore) (map[string][]byte, *GeneratedSourceProvenance, error) {
	if strings.TrimSpace(projectsDir) == "" {
		return nil, nil, ErrInvalidInput
	}
	ps := publish.NewStore(projectsDir, projects)
	snaps, err := ps.ListSnapshots(ctx, projectID, nil)
	if err != nil {
		return nil, nil, err
	}
	if len(snaps) == 0 {
		return nil, nil, &ProviderError{
			Sentinel:   ErrInvalidInput,
			StatusCode: 409,
			Code:       "github_no_generated_snapshot",
			Message:    "No generated code snapshot exists yet. Generate a draft or publish snapshot first, or disable Include Generated Source.",
		}
	}
	latest := snaps[0]
	entries, err := ps.ReadSnapshotTree(ctx, projectID, latest.GenerationID)
	if err != nil {
		return nil, nil, err
	}
	files := make(map[string][]byte, len(entries))
	for _, e := range entries {
		fc, fErr := ps.ReadSnapshotFile(ctx, projectID, latest.GenerationID, e.Path)
		if fErr != nil || fc.Binary {
			continue
		}
		files[e.Path] = []byte(fc.Content)
	}
	prov := &GeneratedSourceProvenance{
		Included:       true,
		GenerationID:   latest.GenerationID,
		SnapshotDigest: latest.SnapshotDigest,
		Verified:       false,
	}
	return files, prov, nil
}

// BuildLowCodeBundle exports a Low-Code project into the portable versioned bundle format.
// It strips ownerId and any secret-bearing internal metadata, and never marks derived code as verified.
func BuildLowCodeBundle(project *domain.Project, projectsDir string, rev int64, generated map[string][]byte, prov *GeneratedSourceProvenance) (map[string][]byte, error) {
	if project == nil {
		return nil, domain.ErrInvalidProject
	}
	doc, err := studio.ParseDocument(project.Data)
	if err != nil {
		return nil, err
	}
	delete(doc, "ownerId")
	delete(doc, "id")
	delete(doc, "updatedAt")
	delete(doc, "version")
	sanitizedJSON, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	modelYAML, layoutJSON, err := store.SplitProjectDocument(string(sanitizedJSON))
	if err != nil {
		return nil, err
	}

	frameworkID, _ := doc["frameworkId"].(string)
	manifest := BundleManifest{
		SchemaVersion: BundleSchemaVersion,
		Format:        BundleFormat,
		Name:          project.Name,
		Kind:          project.Kind,
		StackID:       project.StackID,
		FrameworkID:   strings.TrimSpace(frameworkID),
		AuthoringMode: domain.AuthoringModeLowCode,
		ModelFile:     BundleModelFile,
		LayoutFile:    BundleLayoutFile,
		AssetsDir:     BundleAssetsDir,
		SourceRev:     rev,
		ModelDigest:   sha256Hex(modelYAML),
		LayoutDigest:  sha256Hex(layoutJSON),
	}
	if len(generated) > 0 {
		manifest.GeneratedDir = "generated"
		if prov != nil {
			provCopy := *prov
			provCopy.Verified = false
			manifest.GeneratedSource = &provCopy
		}
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	manifestBytes = append(manifestBytes, '\n')

	out := map[string][]byte{
		BundleManifestFile: manifestBytes,
		BundleModelFile:    modelYAML,
		BundleLayoutFile:   layoutJSON,
	}

	// Export referenced project assets from <projectsDir>/<projectID>/assets/<storageKey>.
	if assetsRaw, ok := doc["assets"].([]any); ok && strings.TrimSpace(projectsDir) != "" {
		assetsDir := filepath.Join(projectsDir, project.ID, "assets")
		for _, item := range assetsRaw {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			key, _ := m["storageKey"].(string)
			key = strings.TrimSpace(key)
			if key == "" || strings.Contains(key, "/") || strings.Contains(key, `\`) || strings.Contains(key, "..") {
				continue
			}
			diskPath := filepath.Join(assetsDir, key)
			raw, rErr := os.ReadFile(diskPath)
			if rErr != nil || int64(len(raw)) > MaxFileBytes {
				continue
			}
			out[BundleAssetsDir+"/"+key] = raw
		}
	}

	for relPath, content := range generated {
		clean, reason := ValidateExportPath("generated/" + strings.TrimPrefix(relPath, "/"))
		if reason != "" {
			continue
		}
		out[clean] = content
	}
	return out, nil
}

// ParseLowCodeBundle validates a Low-Code bundle snapshot and reconstructs a domain.Project + asset blobs.
// Arbitrary repositories without a valid mawam-workspace.json, model.yaml, and layout.json are rejected with ErrInvalidBundle.
func ParseLowCodeBundle(files map[string][]byte, targetProjectID, ownerID string) (*domain.Project, map[string][]byte, error) {
	manifestRaw, ok := files[BundleManifestFile]
	if !ok {
		return nil, nil, &ProviderError{
			Sentinel:   ErrInvalidBundle,
			StatusCode: 422,
			Code:       "github_invalid_lowcode_bundle",
			Message:    "Repository does not contain mawam-workspace.json. Use High-Code import for general source repositories.",
		}
	}
	var manifest BundleManifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		return nil, nil, &ProviderError{
			Sentinel:   ErrInvalidBundle,
			StatusCode: 422,
			Code:       "github_invalid_lowcode_bundle",
			Message:    "Invalid mawam-workspace.json manifest.",
		}
	}
	if manifest.Format != BundleFormat || manifest.SchemaVersion != BundleSchemaVersion {
		return nil, nil, &ProviderError{
			Sentinel:   ErrInvalidBundle,
			StatusCode: 422,
			Code:       "github_unsupported_bundle_version",
			Message:    fmt.Sprintf("Unsupported Low-Code bundle format (%q v%d).", manifest.Format, manifest.SchemaVersion),
		}
	}

	modelFile := manifest.ModelFile
	if modelFile == "" {
		modelFile = BundleModelFile
	}
	layoutFile := manifest.LayoutFile
	if layoutFile == "" {
		layoutFile = BundleLayoutFile
	}
	modelYAML, ok := files[modelFile]
	if !ok {
		return nil, nil, &ProviderError{Sentinel: ErrInvalidBundle, StatusCode: 422, Code: "github_missing_model", Message: "Low-Code bundle is missing model.yaml."}
	}
	layoutJSON, hasLayout := files[layoutFile]
	if !hasLayout {
		return nil, nil, &ProviderError{Sentinel: ErrInvalidBundle, StatusCode: 422, Code: "github_missing_layout", Message: "Low-Code bundle is missing layout.json."}
	}
	if manifest.ModelDigest != "" && manifest.ModelDigest != sha256Hex(modelYAML) {
		return nil, nil, &ProviderError{Sentinel: ErrInvalidBundle, StatusCode: 422, Code: "github_bundle_digest_mismatch", Message: "Low-Code bundle modelDigest does not match model.yaml."}
	}
	if manifest.LayoutDigest != "" && manifest.LayoutDigest != sha256Hex(layoutJSON) {
		return nil, nil, &ProviderError{Sentinel: ErrInvalidBundle, StatusCode: 422, Code: "github_bundle_digest_mismatch", Message: "Low-Code bundle layoutDigest does not match layout.json."}
	}

	proj, err := store.MergeProjectDocument(modelYAML, layoutJSON)
	if err != nil {
		return nil, nil, &ProviderError{Sentinel: ErrInvalidBundle, StatusCode: 422, Code: "github_corrupt_bundle_model", Message: "Failed to parse Low-Code model.yaml or layout.json."}
	}

	doc, err := studio.ParseDocument(proj.Data)
	if err != nil {
		return nil, nil, &ProviderError{Sentinel: ErrInvalidBundle, StatusCode: 422, Code: "github_invalid_bundle_document", Message: "Bundle model failed Studio document validation."}
	}
	doc["id"] = targetProjectID
	doc["authoringMode"] = domain.AuthoringModeLowCode
	delete(doc, "ownerId")
	encoded, err := json.Marshal(doc)
	if err != nil {
		return nil, nil, err
	}
	proj.ID = targetProjectID
	proj.OwnerID = ownerID
	proj.AuthoringMode = domain.AuthoringModeLowCode
	proj.Data = string(encoded)

	assetsPrefix := BundleAssetsDir + "/"
	if manifest.AssetsDir != "" {
		assetsPrefix = strings.TrimSuffix(manifest.AssetsDir, "/") + "/"
	}
	assets := make(map[string][]byte)
	for pathKey, content := range files {
		if !strings.HasPrefix(pathKey, assetsPrefix) {
			continue
		}
		name := strings.TrimPrefix(pathKey, assetsPrefix)
		if name == "" || strings.Contains(name, "/") || strings.Contains(name, `\`) || strings.Contains(name, "..") {
			continue
		}
		assets[name] = content
	}
	if assetsRaw, ok := doc["assets"].([]any); ok {
		for _, item := range assetsRaw {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			key, _ := m["storageKey"].(string)
			key = strings.TrimSpace(key)
			if key != "" {
				if _, exists := assets[key]; !exists {
					return nil, nil, &ProviderError{Sentinel: ErrInvalidBundle, StatusCode: 422, Code: "github_missing_bundle_asset", Message: fmt.Sprintf("Low-Code bundle references missing asset %q.", key)}
				}
			}
		}
	}
	return proj, assets, nil
}

// BuildHighCodeTree reads all portable canonical source files for a High-Code project.
func BuildHighCodeTree(ctx context.Context, src *sourcefiles.Service, projectID string) (map[string][]byte, int64, string, []SnapshotWarning, error) {
	if src == nil {
		return nil, 0, "", nil, ErrInvalidInput
	}
	treeResp, err := src.Tree(ctx, projectID)
	if err != nil {
		return nil, 0, "", nil, err
	}
	out := make(map[string][]byte, len(treeResp.Files))
	var warnings []SnapshotWarning
	for _, entry := range treeResp.Files {
		clean, reason := ValidateExportPath(entry.Path)
		if reason != "" {
			warnings = append(warnings, SnapshotWarning{Path: entry.Path, Reason: reason})
			continue
		}
		raw, _, err := src.ReadRawFile(ctx, projectID, clean, treeResp.Revision)
		if err != nil {
			return nil, 0, "", nil, err
		}
		if warn := ScanContentWarnings(clean, raw); warn != "" {
			warnings = append(warnings, SnapshotWarning{Path: clean, Reason: warn})
		}
		out[clean] = raw
	}
	return out, treeResp.Revision, treeResp.TreeDigest, warnings, nil
}
