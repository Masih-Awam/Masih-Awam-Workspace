package sourcefiles

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	sourceDirName     = "source"
	treeDirName       = "tree"
	revisionsDirName  = ".revisions"
	revisionFileName  = ".revision.json"
	manifestFileName  = "manifest.json"
	metaFileName      = "meta.json"
	preparedFileName  = "prepared.json"
	committedFileName = "committed.json"
)

type revisionMarker struct {
	ProjectID   string    `json:"projectId"`
	Revision    int64     `json:"revision"`
	TreeDigest  string    `json:"treeDigest"`
	CommittedAt time.Time `json:"committedAt"`
}

type committedManifest struct {
	ProjectID   string    `json:"projectId"`
	Revision    int64     `json:"revision"`
	TreeDigest  string    `json:"treeDigest"`
	CommittedAt time.Time `json:"committedAt"`
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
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

func revDirName(rev int64) string {
	return "r" + strconv.FormatInt(rev, 10)
}

func parseRevDirName(name string) (int64, bool) {
	if !strings.HasPrefix(name, "r") {
		return 0, false
	}
	v, err := strconv.ParseInt(strings.TrimPrefix(name, "r"), 10, 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

func computeTreeDigest(entries []FileEntry) string {
	sorted := make([]FileEntry, len(entries))
	copy(sorted, entries)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Path < sorted[j].Path
	})
	h := sha256.New()
	for _, e := range sorted {
		_, _ = io.WriteString(h, e.Path)
		_, _ = h.Write([]byte{0})
		_, _ = io.WriteString(h, e.SHA256)
		_, _ = h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func writeAtomic(targetPath string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, targetPath); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return syncDir(dir)
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	return d.Sync()
}

func readRevisionMarker(srcRoot string) (revisionMarker, error) {
	var m revisionMarker
	raw, err := os.ReadFile(filepath.Join(srcRoot, revisionFileName))
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, err
	}
	if m.Revision <= 0 {
		return m, errors.New("invalid revision marker")
	}
	return m, nil
}

func readRevisionManifest(revDir, fileName string) (committedManifest, error) {
	var cm committedManifest
	raw, err := os.ReadFile(filepath.Join(revDir, fileName))
	if err != nil {
		return cm, err
	}
	if err := json.Unmarshal(raw, &cm); err != nil {
		return cm, err
	}
	if cm.Revision <= 0 || cm.TreeDigest == "" {
		return cm, errors.New("invalid revision manifest")
	}
	return cm, nil
}

// verifyPreparedOrCommitted verifies rev against expectedDigest (required non-empty) using either
// committed.json or prepared.json. Only valid when .revision.json is intact and authoritative.
func verifyPreparedOrCommitted(srcRoot string, rev int64, expectedDigest string) (committedManifest, bool) {
	if rev <= 0 || expectedDigest == "" {
		return committedManifest{}, false
	}
	revDir := filepath.Join(srcRoot, revisionsDirName, revDirName(rev))
	cm, err := readRevisionManifest(revDir, committedFileName)
	if err != nil {
		cm, err = readRevisionManifest(revDir, preparedFileName)
	}
	if err != nil || cm.Revision != rev || cm.TreeDigest != expectedDigest {
		return committedManifest{}, false
	}
	entries, _, err := scanTreeEntries(filepath.Join(revDir, treeDirName))
	if err != nil || computeTreeDigest(entries) != expectedDigest {
		return committedManifest{}, false
	}
	return cm, true
}

// verifyProvablyCommitted requires committed.json (never prepared.json) and a matching tree digest.
// Used for damaged/missing .revision.json recovery and historical revision checks.
func verifyProvablyCommitted(srcRoot string, rev int64) (committedManifest, bool) {
	if rev <= 0 {
		return committedManifest{}, false
	}
	revDir := filepath.Join(srcRoot, revisionsDirName, revDirName(rev))
	cm, err := readRevisionManifest(revDir, committedFileName)
	if err != nil || cm.Revision != rev {
		return committedManifest{}, false
	}
	entries, _, err := scanTreeEntries(filepath.Join(revDir, treeDirName))
	if err != nil || computeTreeDigest(entries) != cm.TreeDigest {
		return committedManifest{}, false
	}
	return cm, true
}

// resolveCommittedMarker returns the authoritative committed revision marker.
// If .revision.json is missing or damaged, it recovers only provably committed revisions
// (having committed.json) or fails closed with ErrCorruptState.
func resolveCommittedMarker(srcRoot string) (revisionMarker, bool, error) {
	markerPath := filepath.Join(srcRoot, revisionFileName)
	revsDir := filepath.Join(srcRoot, revisionsDirName)

	if m, err := readRevisionMarker(srcRoot); err == nil {
		if cm, ok := verifyPreparedOrCommitted(srcRoot, m.Revision, m.TreeDigest); ok {
			return revisionMarker{
				ProjectID:   cm.ProjectID,
				Revision:    cm.Revision,
				TreeDigest:  cm.TreeDigest,
				CommittedAt: cm.CommittedAt,
			}, true, nil
		}
	}

	_, markerStatErr := os.Stat(markerPath)
	revsEntries, revsErr := os.ReadDir(revsDir)
	if errors.Is(markerStatErr, os.ErrNotExist) && errors.Is(revsErr, os.ErrNotExist) {
		return revisionMarker{}, false, nil
	}

	if revsErr == nil {
		var revs []int64
		for _, entry := range revsEntries {
			if !entry.IsDir() {
				continue
			}
			if v, ok := parseRevDirName(entry.Name()); ok {
				revs = append(revs, v)
			}
		}
		sort.Slice(revs, func(i, j int) bool { return revs[i] > revs[j] })
		var highestCommitted revisionMarker
		var foundCommitted bool
		for _, v := range revs {
			if cm, ok := verifyProvablyCommitted(srcRoot, v); ok {
				highestCommitted = revisionMarker{
					ProjectID:   cm.ProjectID,
					Revision:    cm.Revision,
					TreeDigest:  cm.TreeDigest,
					CommittedAt: cm.CommittedAt,
				}
				foundCommitted = true
				break
			}
		}
		// If any prepared-only revision exists above the highest provably committed revision while the marker
		// is damaged/missing, commit status is uncertain: fail closed rather than promoting or overwriting it.
		for _, v := range revs {
			if foundCommitted && v <= highestCommitted.Revision {
				continue
			}
			revDir := filepath.Join(revsDir, revDirName(v))
			if _, pErr := readRevisionManifest(revDir, preparedFileName); pErr == nil {
				return revisionMarker{}, false, ErrCorruptState
			}
		}
		if foundCommitted {
			return highestCommitted, true, nil
		}
	}

	return revisionMarker{}, false, ErrCorruptState
}

func copyTree(srcDir, dstDir string) error {
	if err := os.MkdirAll(dstDir, 0o750); err != nil {
		return err
	}
	if _, err := os.Stat(srcDir); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return filepath.WalkDir(srcDir, func(p string, d os.DirEntry, wErr error) error {
		if wErr != nil {
			return wErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			return ErrPathEscape
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		target := filepath.Join(dstDir, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return writeAtomic(target, data, 0o600)
	})
}

func scanTreeEntries(treeDir string) ([]FileEntry, int64, error) {
	if _, err := os.Stat(treeDir); errors.Is(err, os.ErrNotExist) {
		return []FileEntry{}, 0, nil
	}
	var entries []FileEntry
	var totalBytes int64
	err := filepath.WalkDir(treeDir, func(p string, d os.DirEntry, wErr error) error {
		if wErr != nil {
			return wErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			return ErrPathEscape
		}
		if d.IsDir() {
			return nil
		}
		rel, rErr := filepath.Rel(treeDir, p)
		if rErr != nil {
			return rErr
		}
		clean, cErr := CleanRelativePath(filepath.ToSlash(rel))
		if cErr != nil {
			return nil
		}
		raw, readErr := os.ReadFile(p)
		if readErr != nil {
			return readErr
		}
		info, iErr := d.Info()
		if iErr != nil {
			return iErr
		}
		size := int64(len(raw))
		totalBytes += size
		entries = append(entries, FileEntry{
			Path:      clean,
			Size:      size,
			SHA256:    sha256Hex(raw),
			Binary:    isBinaryBytes(raw),
			UpdatedAt: info.ModTime().UTC(),
		})
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Path < entries[j].Path
	})
	return entries, totalBytes, nil
}

func pruneEmptyDirs(root, startDir string) {
	cur := startDir
	for cur != root && strings.HasPrefix(cur, root+string(filepath.Separator)) {
		entries, err := os.ReadDir(cur)
		if err != nil || len(entries) > 0 {
			return
		}
		_ = os.Remove(cur)
		cur = filepath.Dir(cur)
	}
}

func cleanupTempRevs(revsDir string) {
	entries, err := os.ReadDir(revsDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".tmp-") {
			_ = os.RemoveAll(filepath.Join(revsDir, entry.Name()))
		}
	}
}

func pruneOldRevisions(revsDir string, keep int) {
	if keep <= 0 {
		return
	}
	entries, err := os.ReadDir(revsDir)
	if err != nil {
		return
	}
	var revs []int64
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if v, ok := parseRevDirName(entry.Name()); ok {
			revs = append(revs, v)
		}
	}
	if len(revs) <= keep {
		return
	}
	sort.Slice(revs, func(i, j int) bool { return revs[i] < revs[j] })
	toDelete := len(revs) - keep
	for i := 0; i < toDelete; i++ {
		_ = os.RemoveAll(filepath.Join(revsDir, revDirName(revs[i])))
	}
}
