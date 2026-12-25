package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

const committedFileName = "committed.json"

var commitFailHook func(stage string) error

type committedManifest struct {
	ProjectID    string `json:"projectId"`
	Version      int64  `json:"version"`
	ModelDigest  string `json:"modelDigest"`
	LayoutDigest string `json:"layoutDigest"`
	CommittedAt  string `json:"committedAt"`
}

func sha256HexBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func isSafeRevisionDir(name string) bool {
	return name != "" && strings.HasPrefix(name, "v") && !strings.Contains(name, "/") && !strings.Contains(name, `\`) && !strings.Contains(name, "..")
}

func readRevisionMarker(projDir string) (revisionMarker, error) {
	var m revisionMarker
	raw, err := os.ReadFile(filepath.Join(projDir, revisionFileName))
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(raw, &m)
}

func commitRevision(projDir, projectID string, version int64, modelYAML, layoutJSON []byte) error {
	revsDir := filepath.Join(projDir, revisionsDirName)
	if err := os.MkdirAll(revsDir, 0o750); err != nil {
		return err
	}
	cleanupTempRevisionDirs(revsDir)

	revName := "v" + strconv.FormatInt(version, 10)
	tmpRevDir := filepath.Join(revsDir, ".tmp-"+revName)
	finalRevDir := filepath.Join(revsDir, revName)
	_ = os.RemoveAll(tmpRevDir)
	if err := os.MkdirAll(tmpRevDir, 0o750); err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(tmpRevDir, layoutFileName), layoutJSON); err != nil {
		_ = os.RemoveAll(tmpRevDir)
		return err
	}
	if err := writeAtomic(filepath.Join(tmpRevDir, modelFileName), modelYAML); err != nil {
		_ = os.RemoveAll(tmpRevDir)
		return err
	}
	_ = os.RemoveAll(finalRevDir)
	if err := os.Rename(tmpRevDir, finalRevDir); err != nil {
		_ = os.RemoveAll(tmpRevDir)
		return err
	}
	if err := syncDir(revsDir); err != nil {
		_ = os.RemoveAll(finalRevDir)
		return err
	}

	// Update top-level compatibility files BEFORE advancing .revision.json so .revision.json is the single atomic commit point.
	if err := writeAtomic(filepath.Join(projDir, layoutFileName), layoutJSON); err != nil {
		_ = os.RemoveAll(finalRevDir)
		return err
	}
	if commitFailHook != nil {
		if err := commitFailHook("before_top_model"); err != nil {
			_ = os.RemoveAll(finalRevDir)
			return err
		}
	}
	if err := writeAtomic(filepath.Join(projDir, modelFileName), modelYAML); err != nil {
		_ = os.RemoveAll(finalRevDir)
		return err
	}

	modelDigest := sha256HexBytes(modelYAML)
	layoutDigest := sha256HexBytes(layoutJSON)
	committedAt := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")

	// Write committed.json into finalRevDir BEFORE advancing .revision.json so every acknowledged commit
	// is self-describing and recoverable even if .revision.json is later damaged.
	committed := committedManifest{
		ProjectID:    projectID,
		Version:      version,
		ModelDigest:  modelDigest,
		LayoutDigest: layoutDigest,
		CommittedAt:  committedAt,
	}
	committedBytes, err := json.Marshal(committed)
	if err != nil {
		_ = os.RemoveAll(finalRevDir)
		return err
	}
	committedBytes = append(committedBytes, '\n')
	if err := writeAtomic(filepath.Join(finalRevDir, committedFileName), committedBytes); err != nil {
		_ = os.RemoveAll(finalRevDir)
		return err
	}

	marker := revisionMarker{
		Type:         "project.updated",
		ProjectID:    projectID,
		Version:      version,
		RevisionDir:  revName,
		ModelDigest:  modelDigest,
		LayoutDigest: layoutDigest,
		Timestamp:    committedAt,
	}
	data, err := json.Marshal(marker)
	if err != nil {
		_ = os.RemoveAll(finalRevDir)
		return err
	}
	data = append(data, '\n')
	if commitFailHook != nil {
		if err := commitFailHook("before_revision_marker"); err != nil {
			_ = os.RemoveAll(finalRevDir)
			return err
		}
	}
	renamed, err := writeAtomicWithRenameState(filepath.Join(projDir, revisionFileName), data, "after_revision_rename_sync")
	if err != nil {
		if !renamed {
			_ = os.RemoveAll(finalRevDir)
		}
		return err
	}

	pruneOldRevisionDirs(revsDir, maxRetainedRevs)
	return nil
}

func cleanupTempRevisionDirs(revsDir string) {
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

func pruneOldRevisionDirs(revsDir string, keep int) {
	entries, err := os.ReadDir(revsDir)
	if err != nil {
		return
	}
	type revEntry struct {
		name string
		ver  int64
	}
	var revs []revEntry
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "v") {
			continue
		}
		if v, err := strconv.ParseInt(strings.TrimPrefix(entry.Name(), "v"), 10, 64); err == nil {
			revs = append(revs, revEntry{name: entry.Name(), ver: v})
		}
	}
	if len(revs) <= keep {
		return
	}
	sort.Slice(revs, func(i, j int) bool { return revs[i].ver > revs[j].ver })
	for _, old := range revs[keep:] {
		_ = os.RemoveAll(filepath.Join(revsDir, old.name))
	}
}

func writeAtomic(path string, data []byte) error {
	_, err := writeAtomicWithRenameState(path, data, "")
	return err
}

func writeAtomicWithRenameState(path string, data []byte, postRenameHook string) (bool, error) {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return false, err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return false, err
	}
	if err := tmp.Chmod(0o640); err != nil {
		cleanup()
		return false, err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return false, err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return false, err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return false, err
	}
	if postRenameHook != "" && commitFailHook != nil {
		if err := commitFailHook(postRenameHook); err != nil {
			return true, err
		}
	}
	return true, syncDir(dir)
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	return d.Sync()
}

func recoverLatestCoherentRevision(projDir string) (*domain.Project, error) {
	revsDir := filepath.Join(projDir, revisionsDirName)
	entries, err := os.ReadDir(revsDir)
	if err != nil {
		return nil, err
	}
	type revEntry struct {
		name string
		ver  int64
	}
	var revs []revEntry
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "v") {
			continue
		}
		if v, err := strconv.ParseInt(strings.TrimPrefix(entry.Name(), "v"), 10, 64); err == nil {
			revs = append(revs, revEntry{name: entry.Name(), ver: v})
		}
	}
	sort.Slice(revs, func(i, j int) bool { return revs[i].ver > revs[j].ver })
	for _, rev := range revs {
		revDir := filepath.Join(revsDir, rev.name)
		rawCommitted, cErr := os.ReadFile(filepath.Join(revDir, committedFileName))
		if cErr != nil {
			continue
		}
		var cm committedManifest
		if json.Unmarshal(rawCommitted, &cm) != nil || cm.Version != rev.ver {
			continue
		}
		modelBytes, mErr := os.ReadFile(filepath.Join(revDir, modelFileName))
		layoutBytes, lErr := os.ReadFile(filepath.Join(revDir, layoutFileName))
		if mErr != nil || lErr != nil {
			continue
		}
		if cm.ModelDigest != sha256HexBytes(modelBytes) || cm.LayoutDigest != sha256HexBytes(layoutBytes) {
			continue
		}
		if p, pErr := mergeProjectDocument(modelBytes, layoutBytes); pErr == nil {
			return p, nil
		}
	}
	return nil, errors.New("no coherent committed revision found")
}
