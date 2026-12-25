package publish

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

const (
	maxInspectFileBytes     = 1 << 20 // 1 MiB
	maxInspectTreeEntries   = 2000
	maxInspectSearchMatches = 200
)

var (
	ErrSnapshotNotFound = errors.New("snapshot not found")
	ErrSnapshotFile     = errors.New("snapshot file not found")
	ErrInvalidGenPath   = errors.New("invalid snapshot path")
)

// SnapshotSummary describes a retained verified, historical, or draft Low-Code generation.
type SnapshotSummary struct {
	GenerationID   string    `json:"generationId"`
	Kind           string    `json:"kind"` // "verified" | "historical" | "draft"
	Active         bool      `json:"active"`
	Verified       bool      `json:"verified"`
	PublishReady   bool      `json:"publishReady"`
	Stale          bool      `json:"stale"`
	SnapshotDigest string    `json:"snapshotDigest,omitempty"`
	ModelDigest    string    `json:"modelDigest,omitempty"`
	ArtifactDigest string    `json:"artifactDigest,omitempty"`
	ProjectVersion int64     `json:"projectVersion,omitempty"`
	GeneratedAt    time.Time `json:"generatedAt"`
	FileCount      int       `json:"fileCount"`
}

// SnapshotFileEntry represents a single file in a generated snapshot tree.
type SnapshotFileEntry struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256,omitempty"`
	Binary bool   `json:"binary,omitempty"`
}

// SnapshotFileContent holds bounded file contents read from a snapshot.
type SnapshotFileContent struct {
	Path         string `json:"path"`
	Content      string `json:"content"`
	Binary       bool   `json:"binary"`
	Truncated    bool   `json:"truncated"`
	Size         int64  `json:"size"`
	SHA256       string `json:"sha256,omitempty"`
	GenerationID string `json:"generationId"`
}

// SnapshotSearchMatch represents a bounded text match within a snapshot.
type SnapshotSearchMatch struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Preview string `json:"preview"`
}

func isSafeGenerationID(genID string) bool {
	if genID == "" || strings.HasPrefix(genID, ".") {
		return false
	}
	if strings.ContainsAny(genID, `/\`) || strings.Contains(genID, "..") {
		return false
	}
	for i := 0; i < len(genID); i++ {
		if genID[i] < 0x20 || genID[i] == 0x7f {
			return false
		}
	}
	return true
}

func cleanSnapshotRelPath(raw string) (string, error) {
	p := strings.ReplaceAll(strings.TrimSpace(raw), `\`, "/")
	if p == "" || strings.HasPrefix(p, "/") {
		return "", ErrInvalidGenPath
	}
	for i := 0; i < len(p); i++ {
		if p[i] < 0x20 || p[i] == 0x7f {
			return "", ErrInvalidGenPath
		}
	}
	cleaned := path.Clean(p)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", ErrInvalidGenPath
	}
	if isExcludedInspectPath(cleaned) {
		return "", ErrInvalidGenPath
	}
	return cleaned, nil
}

func isExcludedInspectPath(rel string) bool {
	parts := strings.Split(rel, "/")
	for _, seg := range parts {
		switch seg {
		case ".git", ".mawam", "node_modules", "target", ".revisions", ".env":
			return true
		}
		if strings.HasPrefix(seg, ".env.") && seg != ".env.example" {
			return true
		}
	}
	return false
}

func (s *Store) resolveSnapshotDir(projectID, generationID string) (dir string, kind string, err error) {
	if !isSafeGenerationID(generationID) {
		return "", "", ErrSnapshotNotFound
	}
	base := s.BaseDir(projectID)
	if base == "" {
		return "", "", ErrSnapshotNotFound
	}
	genDir := filepath.Join(base, "generations", generationID)
	if info, statErr := os.Stat(filepath.Join(genDir, "artifact.json")); statErr == nil && !info.IsDir() {
		return genDir, "generations", nil
	}
	draftDir := filepath.Join(base, "drafts", generationID)
	if info, statErr := os.Stat(filepath.Join(draftDir, "artifact.json")); statErr == nil && !info.IsDir() {
		return draftDir, "drafts", nil
	}
	return "", "", ErrSnapshotNotFound
}

// ListSnapshots returns all retained verified, historical, and draft snapshots for a project.
func (s *Store) ListSnapshots(ctx context.Context, projectID string, revalidate func(context.Context) (string, error)) ([]SnapshotSummary, error) {
	base := s.BaseDir(projectID)
	if base == "" {
		return []SnapshotSummary{}, nil
	}
	var currentDigest string
	if revalidate != nil {
		if d, err := revalidate(ctx); err == nil {
			currentDigest = d
		}
	}
	var activeGenID string
	if ptr, err := s.readPointer(base); err == nil {
		activeGenID = ptr.GenerationID
	}

	var out []SnapshotSummary
	scanDir := func(sub string, defaultKind string) {
		dir := filepath.Join(base, sub)
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			genID := entry.Name()
			raw, err := os.ReadFile(filepath.Join(dir, genID, "artifact.json"))
			if err != nil {
				continue
			}
			var art Artifact
			if err := json.Unmarshal(raw, &art); err != nil {
				continue
			}
			kind := defaultKind
			active := false
			if sub == "generations" && genID == activeGenID {
				kind = "verified"
				active = true
			}
			stale := art.Stale
			var snapDigest, modelDigest string
			var projVer int64
			if art.Snapshot != nil {
				snapDigest = art.Snapshot.SnapshotDigest
				modelDigest = art.Snapshot.ModelDigest
				projVer = art.Snapshot.ProjectVersion
				if currentDigest != "" && snapDigest != "" && snapDigest != currentDigest {
					stale = true
				}
			}
			fileCount := len(art.Files)
			if rawMan, mErr := os.ReadFile(filepath.Join(dir, genID, "manifest.json")); mErr == nil {
				var m codegen.SyncManifest
				if json.Unmarshal(rawMan, &m) == nil {
					fileCount = len(m.Files)
				}
			}
			out = append(out, SnapshotSummary{
				GenerationID:   genID,
				Kind:           kind,
				Active:         active,
				Verified:       art.Verified && sub == "generations",
				PublishReady:   art.PublishReady && sub == "generations" && !stale,
				Stale:          stale,
				SnapshotDigest: snapDigest,
				ModelDigest:    modelDigest,
				ArtifactDigest: art.ArtifactDigest,
				ProjectVersion: projVer,
				GeneratedAt:    art.GeneratedAt,
				FileCount:      fileCount,
			})
		}
	}

	scanDir("generations", "historical")
	scanDir("drafts", "draft")

	sort.Slice(out, func(i, j int) bool {
		if out[i].Active != out[j].Active {
			return out[i].Active
		}
		if !out[i].GeneratedAt.Equal(out[j].GeneratedAt) {
			return out[i].GeneratedAt.After(out[j].GeneratedAt)
		}
		return out[i].GenerationID > out[j].GenerationID
	})
	return out, nil
}

// ReadSnapshotTree returns the bounded file manifest for a specific snapshot generation.
func (s *Store) ReadSnapshotTree(_ context.Context, projectID, generationID string) ([]SnapshotFileEntry, error) {
	dir, _, err := s.resolveSnapshotDir(projectID, generationID)
	if err != nil {
		return nil, err
	}
	srcDir := filepath.Join(dir, "source")
	manifestPath := filepath.Join(dir, "manifest.json")

	var paths []SnapshotFileEntry
	if rawMan, err := os.ReadFile(manifestPath); err == nil {
		var m codegen.SyncManifest
		if json.Unmarshal(rawMan, &m) == nil {
			for _, f := range m.Files {
				clean, cErr := cleanSnapshotRelPath(f.Path)
				if cErr != nil {
					continue
				}
				diskPath := filepath.Join(srcDir, filepath.FromSlash(clean))
				info, sErr := os.Stat(diskPath)
				if sErr != nil || info.IsDir() {
					continue
				}
				paths = append(paths, SnapshotFileEntry{
					Path:   clean,
					Size:   info.Size(),
					SHA256: f.SHA256,
				})
				if len(paths) >= maxInspectTreeEntries {
					break
				}
			}
		}
	}

	if len(paths) == 0 {
		if _, err := os.Stat(srcDir); err == nil {
			_ = filepath.WalkDir(srcDir, func(p string, d os.DirEntry, wErr error) error {
				if wErr != nil || d.IsDir() || d.Type()&os.ModeSymlink != 0 {
					return nil
				}
				rel, rErr := filepath.Rel(srcDir, p)
				if rErr != nil {
					return nil
				}
				clean, cErr := cleanSnapshotRelPath(filepath.ToSlash(rel))
				if cErr != nil {
					return nil
				}
				info, sErr := d.Info()
				if sErr != nil {
					return nil
				}
				paths = append(paths, SnapshotFileEntry{
					Path: clean,
					Size: info.Size(),
				})
				if len(paths) >= maxInspectTreeEntries {
					return errors.New("tree cap reached")
				}
				return nil
			})
		}
	}

	sort.Slice(paths, func(i, j int) bool {
		return paths[i].Path < paths[j].Path
	})
	return paths, nil
}

// ReadSnapshotFile reads a single bounded file from a snapshot's immutable source/ directory.
func (s *Store) ReadSnapshotFile(_ context.Context, projectID, generationID, relPath string) (SnapshotFileContent, error) {
	dir, _, err := s.resolveSnapshotDir(projectID, generationID)
	if err != nil {
		return SnapshotFileContent{}, err
	}
	clean, err := cleanSnapshotRelPath(relPath)
	if err != nil {
		return SnapshotFileContent{}, err
	}
	srcDir := filepath.Join(dir, "source")
	absSrc, err := filepath.EvalSymlinks(srcDir)
	if err != nil {
		return SnapshotFileContent{}, ErrSnapshotFile
	}
	target := filepath.Join(absSrc, filepath.FromSlash(clean))
	info, err := os.Lstat(target)
	if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return SnapshotFileContent{}, ErrSnapshotFile
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil || (resolved != absSrc && !strings.HasPrefix(resolved, absSrc+string(filepath.Separator))) {
		return SnapshotFileContent{}, ErrInvalidGenPath
	}

	f, err := os.Open(resolved)
	if err != nil {
		return SnapshotFileContent{}, ErrSnapshotFile
	}
	defer func() { _ = f.Close() }()

	limited := io.LimitReader(f, maxInspectFileBytes+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return SnapshotFileContent{}, err
	}
	truncated := int64(len(raw)) > maxInspectFileBytes
	if truncated {
		raw = raw[:maxInspectFileBytes]
	}
	binary := isBinaryBytes(raw)
	content := ""
	if !binary {
		content = string(raw)
	}
	return SnapshotFileContent{
		Path:         clean,
		Content:      content,
		Binary:       binary,
		Truncated:    truncated,
		Size:         info.Size(),
		SHA256:       sha256Hex(raw),
		GenerationID: generationID,
	}, nil
}

// SearchSnapshotFiles performs a bounded case-insensitive text search across a snapshot's text files.
func (s *Store) SearchSnapshotFiles(ctx context.Context, projectID, generationID, query string, limit int) ([]SnapshotSearchMatch, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return []SnapshotSearchMatch{}, nil
	}
	if limit <= 0 || limit > maxInspectSearchMatches {
		limit = maxInspectSearchMatches
	}
	entries, err := s.ReadSnapshotTree(ctx, projectID, generationID)
	if err != nil {
		return nil, err
	}
	qLower := strings.ToLower(q)
	var matches []SnapshotSearchMatch
	for _, entry := range entries {
		if len(matches) >= limit {
			break
		}
		if entry.Size > maxInspectFileBytes {
			continue
		}
		fc, fErr := s.ReadSnapshotFile(ctx, projectID, generationID, entry.Path)
		if fErr != nil || fc.Binary {
			continue
		}
		scanner := bufio.NewScanner(strings.NewReader(fc.Content))
		scanner.Buffer(make([]byte, 0, 64*1024), maxInspectFileBytes)
		lineNo := 0
		for scanner.Scan() {
			lineNo++
			line := scanner.Text()
			idx := strings.Index(strings.ToLower(line), qLower)
			if idx >= 0 {
				preview := strings.TrimSpace(line)
				if len(preview) > 200 {
					preview = preview[:200] + "..."
				}
				matches = append(matches, SnapshotSearchMatch{
					Path:    entry.Path,
					Line:    lineNo,
					Column:  idx + 1,
					Preview: preview,
				})
				if len(matches) >= limit {
					break
				}
			}
		}
	}
	return matches, nil
}

// GenerateDraftSnapshot runs Low-Code code generation only (no dependency install, sandbox execution,
// or current.json promotion) and stores an unverified draft snapshot under published/drafts/.
func (s *Service) GenerateDraftSnapshot(ctx context.Context, projectID string) (SnapshotSummary, error) {
	prep, state, msg, err := CaptureSnapshot(ctx, s.deps, projectID)
	if err != nil {
		return SnapshotSummary{}, err
	}
	if state != "" {
		return SnapshotSummary{}, errors.New(msg)
	}
	files, genErr := GenerateFiles(ctx, s.deps, prep)
	if genErr != nil {
		return SnapshotSummary{}, genErr
	}
	base := s.store.BaseDir(projectID)
	if base == "" {
		return SnapshotSummary{}, errors.New("projects directory is not configured")
	}
	draftsRoot := filepath.Join(base, "drafts")
	if err := os.MkdirAll(draftsRoot, 0o755); err != nil {
		return SnapshotSummary{}, err
	}
	cleanupStaleTemps(draftsRoot)

	genID := time.Now().UTC().Format("20060102T150405.000000000Z") + "-draft-" + uuid.NewString()[:8]
	tmpDir := filepath.Join(draftsRoot, ".tmp-"+genID)
	finalDir := filepath.Join(draftsRoot, genID)
	_ = os.RemoveAll(tmpDir)
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		return SnapshotSummary{}, err
	}

	srcDir := filepath.Join(tmpDir, "source")
	manifestPath := filepath.Join(tmpDir, "manifest.json")
	if _, syncErr := codegen.SyncDirectory(srcDir, manifestPath, files); syncErr != nil {
		_ = os.RemoveAll(tmpDir)
		return SnapshotSummary{}, syncErr
	}

	now := time.Now().UTC()
	art := Artifact{
		OK:                 true,
		Generated:          true,
		Verified:           false,
		PublishReady:       false,
		VerificationStatus: string(StateDraft),
		ArtifactState:      StateDraft,
		GenerationID:       genID,
		Snapshot:           &prep.Snapshot,
		Stack:              prep.IR.StackID,
		Framework:          prep.IR.FrameworkID,
		Files:              []toolchain.File{},
		GeneratedAt:        now,
		Message:            "Unverified draft code generation for read-only inspection.",
	}
	rawMeta, err := json.MarshalIndent(art, "", "  ")
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return SnapshotSummary{}, err
	}
	if err := writeFileAtomic(filepath.Join(tmpDir, "artifact.json"), rawMeta, 0o600); err != nil {
		_ = os.RemoveAll(tmpDir)
		return SnapshotSummary{}, err
	}
	if err := os.Rename(tmpDir, finalDir); err != nil {
		_ = os.RemoveAll(tmpDir)
		return SnapshotSummary{}, err
	}
	_ = syncDir(draftsRoot)

	return SnapshotSummary{
		GenerationID:   genID,
		Kind:           "draft",
		Active:         false,
		Verified:       false,
		PublishReady:   false,
		Stale:          false,
		SnapshotDigest: prep.Snapshot.SnapshotDigest,
		ModelDigest:    prep.Snapshot.ModelDigest,
		ProjectVersion: prep.Snapshot.ProjectVersion,
		GeneratedAt:    now,
		FileCount:      len(files),
	}, nil
}

func isBinaryBytes(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	if bytes.IndexByte(b, 0) >= 0 {
		return true
	}
	return !utf8.Valid(b)
}
