package codegen

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// SyncMove records a generated file that moved to a new path (for example when moved to another Studio folder).
type SyncMove struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// SyncReport summarizes what changed on disk during incremental 1-Click Publish sync.
type SyncReport struct {
	Added     []string   `json:"added"`
	Modified  []string   `json:"modified"`
	Moved     []SyncMove `json:"moved"`
	Deleted   []string   `json:"deleted"`
	Unchanged int        `json:"unchanged"`
}

// SyncManifestEntry stores the path and SHA-256 digest of a previously synced file.
type SyncManifestEntry struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// SyncManifest tracks all generated files currently materialized in the project's source directory.
type SyncManifest struct {
	Version   int                 `json:"version"`
	UpdatedAt string              `json:"updatedAt"`
	Files     []SyncManifestEntry `json:"files"`
}

// SyncDirectory incrementally synchronizes generated files into rootDir using manifestPath:
//   - unchanged files (same path & SHA-256, present on disk) are left untouched
//   - modified files (same path, different SHA-256) are updated in place
//   - moved files (matching SHA-256 or unique matching basename across folders) are relocated and old empty folders pruned
//   - deleted files (no longer generated) are removed and empty parent directories pruned
//   - added files are created
func SyncDirectory(rootDir, manifestPath string, files []toolchain.File) (SyncReport, error) {
	if err := os.MkdirAll(rootDir, 0o755); err != nil {
		return SyncReport{}, err
	}

	prevByPath := map[string]string{}
	if raw, err := os.ReadFile(manifestPath); err == nil {
		var prev SyncManifest
		if json.Unmarshal(raw, &prev) == nil {
			for _, e := range prev.Files {
				clean := filepath.ToSlash(path.Clean(e.Path))
				if clean != "" && clean != "." {
					prevByPath[clean] = e.SHA256
				}
			}
		}
	}

	// Fallback scan if manifest didn't exist yet but rootDir already has files.
	if len(prevByPath) == 0 {
		_ = filepath.WalkDir(rootDir, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			rel, relErr := filepath.Rel(rootDir, p)
			if relErr != nil {
				return nil
			}
			data, readErr := os.ReadFile(p)
			if readErr != nil {
				return nil
			}
			sum := sha256.Sum256(data)
			prevByPath[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
			return nil
		})
	}

	nextByPath := make(map[string]toolchain.File, len(files))
	nextHashes := make(map[string]string, len(files))
	for _, f := range files {
		clean := filepath.ToSlash(path.Clean(f.Path))
		if clean == "" || clean == "." || strings.HasPrefix(clean, "..") {
			continue
		}
		nextByPath[clean] = f
		sum := sha256.Sum256([]byte(f.Content))
		nextHashes[clean] = hex.EncodeToString(sum[:])
	}

	report := SyncReport{
		Added:    []string{},
		Modified: []string{},
		Moved:    []SyncMove{},
		Deleted:  []string{},
	}

	matchedOld := map[string]bool{}
	matchedNew := map[string]bool{}

	// 1. Exact path matches (Unchanged vs Modified).
	for p, f := range nextByPath {
		oldHash, existed := prevByPath[p]
		if !existed {
			continue
		}
		matchedOld[p] = true
		matchedNew[p] = true
		diskPath := filepath.Join(rootDir, filepath.FromSlash(p))
		_, statErr := os.Stat(diskPath)
		if oldHash == nextHashes[p] && statErr == nil {
			report.Unchanged++
			continue
		}
		if err := writeSyncFile(diskPath, f.Content); err != nil {
			return SyncReport{}, err
		}
		report.Modified = append(report.Modified, p)
	}

	// Collect unmatched old and new paths for move detection.
	var unmatchedOld, unmatchedNew []string
	for p := range prevByPath {
		if !matchedOld[p] {
			unmatchedOld = append(unmatchedOld, p)
		}
	}
	for p := range nextByPath {
		if !matchedNew[p] {
			unmatchedNew = append(unmatchedNew, p)
		}
	}
	sort.Strings(unmatchedOld)
	sort.Strings(unmatchedNew)

	// 2a. Move detection by identical SHA-256.
	oldByHash := map[string][]string{}
	for _, p := range unmatchedOld {
		h := prevByPath[p]
		oldByHash[h] = append(oldByHash[h], p)
	}
	for _, newPath := range unmatchedNew {
		h := nextHashes[newPath]
		candidates := oldByHash[h]
		if len(candidates) == 0 {
			continue
		}
		oldPath := candidates[0]
		oldByHash[h] = candidates[1:]
		if matchedOld[oldPath] {
			continue
		}
		if err := relocateSyncFile(rootDir, oldPath, newPath, nextByPath[newPath].Content); err != nil {
			return SyncReport{}, err
		}
		matchedOld[oldPath] = true
		matchedNew[newPath] = true
		report.Moved = append(report.Moved, SyncMove{From: oldPath, To: newPath})
	}

	// 2b. Move detection by unique matching filename (when moved across folders AND content imports changed).
	oldBaseCount := map[string][]string{}
	for _, p := range unmatchedOld {
		if !matchedOld[p] {
			base := path.Base(p)
			oldBaseCount[base] = append(oldBaseCount[base], p)
		}
	}
	newBaseCount := map[string][]string{}
	for _, p := range unmatchedNew {
		if !matchedNew[p] {
			base := path.Base(p)
			newBaseCount[base] = append(newBaseCount[base], p)
		}
	}
	for _, newPath := range unmatchedNew {
		if matchedNew[newPath] {
			continue
		}
		base := path.Base(newPath)
		olds := oldBaseCount[base]
		news := newBaseCount[base]
		if len(olds) == 1 && len(news) == 1 && !matchedOld[olds[0]] {
			oldPath := olds[0]
			if err := relocateSyncFile(rootDir, oldPath, newPath, nextByPath[newPath].Content); err != nil {
				return SyncReport{}, err
			}
			matchedOld[oldPath] = true
			matchedNew[newPath] = true
			report.Moved = append(report.Moved, SyncMove{From: oldPath, To: newPath})
		}
	}

	// 3. Added files.
	for _, newPath := range unmatchedNew {
		if matchedNew[newPath] {
			continue
		}
		diskPath := filepath.Join(rootDir, filepath.FromSlash(newPath))
		if err := writeSyncFile(diskPath, nextByPath[newPath].Content); err != nil {
			return SyncReport{}, err
		}
		report.Added = append(report.Added, newPath)
	}

	// 4. Deleted files + empty parent folder pruning.
	for _, oldPath := range unmatchedOld {
		if matchedOld[oldPath] {
			continue
		}
		diskPath := filepath.Join(rootDir, filepath.FromSlash(oldPath))
		_ = os.Remove(diskPath)
		pruneEmptyParents(filepath.Dir(diskPath), rootDir)
		report.Deleted = append(report.Deleted, oldPath)
	}

	sort.Strings(report.Added)
	sort.Strings(report.Modified)
	sort.Strings(report.Deleted)
	sort.Slice(report.Moved, func(i, j int) bool { return report.Moved[i].To < report.Moved[j].To })

	// Persist manifest.json.
	manifestEntries := make([]SyncManifestEntry, 0, len(nextByPath))
	for p, h := range nextHashes {
		manifestEntries = append(manifestEntries, SyncManifestEntry{Path: p, SHA256: h})
	}
	sort.Slice(manifestEntries, func(i, j int) bool { return manifestEntries[i].Path < manifestEntries[j].Path })

	if manifestPath != "" {
		if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err == nil {
			manifest := SyncManifest{
				Version:   1,
				UpdatedAt: time.Now().UTC().Format(time.RFC3339),
				Files:     manifestEntries,
			}
			if raw, mErr := json.MarshalIndent(manifest, "", "  "); mErr == nil {
				_ = os.WriteFile(manifestPath, raw, 0o600)
			}
		}
	}

	return report, nil
}

func writeSyncFile(diskPath, content string) error {
	if err := os.MkdirAll(filepath.Dir(diskPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(diskPath, []byte(content), 0o644)
}

func relocateSyncFile(rootDir, oldRel, newRel, content string) error {
	oldDisk := filepath.Join(rootDir, filepath.FromSlash(oldRel))
	newDisk := filepath.Join(rootDir, filepath.FromSlash(newRel))
	if err := writeSyncFile(newDisk, content); err != nil {
		return err
	}
	_ = os.Remove(oldDisk)
	pruneEmptyParents(filepath.Dir(oldDisk), rootDir)
	return nil
}

func pruneEmptyParents(dir, stopAt string) {
	cleanStop := filepath.Clean(stopAt)
	cur := filepath.Clean(dir)
	for cur != cleanStop && strings.HasPrefix(cur, cleanStop+string(filepath.Separator)) {
		entries, err := os.ReadDir(cur)
		if err != nil || len(entries) > 0 {
			break
		}
		if err := os.Remove(cur); err != nil {
			break
		}
		cur = filepath.Dir(cur)
	}
}
