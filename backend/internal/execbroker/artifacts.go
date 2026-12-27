package execbroker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

type projectArtifactIndex struct {
	SchemaVersion int              `json:"schemaVersion"`
	Artifacts     []ArtifactRecord `json:"artifacts"`
}

// ArtifactRegistry persists validated, revision-pinned job artifacts outside canonical source.
type ArtifactRegistry struct {
	src      *sourcefiles.Service
	rootDir  string
	policy   ArtifactPolicy
	mu       sync.Mutex
	byProjMu map[string]*sync.Mutex
}

// NewArtifactRegistry creates a durable artifact registry rooted at <workRoot>/artifacts.
func NewArtifactRegistry(src *sourcefiles.Service, workRoot string, policy ArtifactPolicy) *ArtifactRegistry {
	rootDir := filepath.Join(workRoot, "artifacts")
	_ = os.MkdirAll(rootDir, 0o750)
	reg := &ArtifactRegistry{
		src:      src,
		rootDir:  rootDir,
		policy:   policy,
		byProjMu: make(map[string]*sync.Mutex),
	}
	reg.cleanupAbandonedStaging()
	return reg
}

// Policy returns the active ArtifactPolicy.
func (r *ArtifactRegistry) Policy() ArtifactPolicy {
	return r.policy
}

func (r *ArtifactRegistry) projectLock(projectID string) *sync.Mutex {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := r.byProjMu[projectID]
	if m == nil {
		m = &sync.Mutex{}
		r.byProjMu[projectID] = m
	}
	return m
}

func (r *ArtifactRegistry) projectDirs(projectID string) (projDir, blobsDir, stageDir, indexPath string) {
	projDir = filepath.Join(r.rootDir, projectID)
	blobsDir = filepath.Join(projDir, "blobs")
	stageDir = filepath.Join(projDir, ".staging")
	indexPath = filepath.Join(projDir, "registry.json")
	return
}

func (r *ArtifactRegistry) cleanupAbandonedStaging() {
	entries, err := os.ReadDir(r.rootDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			_ = os.RemoveAll(filepath.Join(r.rootDir, e.Name(), ".staging"))
		}
	}
}

func (r *ArtifactRegistry) loadIndexLocked(projectID string) (projectArtifactIndex, error) {
	_, _, _, indexPath := r.projectDirs(projectID)
	raw, err := os.ReadFile(indexPath)
	if err != nil {
		if os.IsNotExist(err) {
			return projectArtifactIndex{SchemaVersion: 1, Artifacts: []ArtifactRecord{}}, nil
		}
		return projectArtifactIndex{}, err
	}
	var idx projectArtifactIndex
	if err := json.Unmarshal(raw, &idx); err != nil {
		return projectArtifactIndex{}, err
	}
	if idx.Artifacts == nil {
		idx.Artifacts = []ArtifactRecord{}
	}
	return idx, nil
}

func (r *ArtifactRegistry) saveIndexLocked(projectID string, idx projectArtifactIndex) error {
	projDir, _, _, indexPath := r.projectDirs(projectID)
	if err := os.MkdirAll(projDir, 0o750); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := indexPath + ".tmp"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return os.Rename(tmpPath, indexPath)
}

type stagedCandidate struct {
	rec       ArtifactRecord
	stagePath string
	blobPath  string
}

// CollectFromJob validates, hashes, and atomically registers all declared outputs from workDir before sandbox cleanup.
func (r *ArtifactRegistry) CollectFromJob(ctx context.Context, job JobRecord, workDir string, target DeclaredArtifactTarget) ([]ArtifactRecord, error) {
	if len(target.Outputs) == 0 {
		return nil, nil
	}
	if len(target.Outputs) > r.policy.MaxOutputsPerTarget {
		return nil, fmt.Errorf("%w: target %q exceeds max %d outputs", ErrArtifactQuotaExceeded, target.Name, r.policy.MaxOutputsPerTarget)
	}

	projDir, blobsDir, stageRoot, _ := r.projectDirs(job.ProjectID)
	if err := os.MkdirAll(blobsDir, 0o750); err != nil {
		return nil, err
	}
	jobStageDir := filepath.Join(stageRoot, job.ID)
	if err := os.MkdirAll(jobStageDir, 0o750); err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(jobStageDir) }()

	var staged []stagedCandidate
	var batchBytes int64

	for i, decl := range target.Outputs {
		srcPath, _, rErr := safeResolveWorkDirOutput(workDir, decl.Path, r.policy.MaxArtifactBytes)
		if rErr != nil {
			if decl.Optional && errors.Is(rErr, ErrArtifactOutputMissing) {
				continue
			}
			return nil, rErr
		}
		artID := "art-" + uuid.NewString()[:12]
		filename := filepath.Base(decl.Path)
		stagePath := filepath.Join(jobStageDir, fmt.Sprintf("%02d-%s-%s", i, artID, filename))
		shaHex, size, sErr := stageAndHashFile(srcPath, stagePath, r.policy.MaxArtifactBytes)
		if sErr != nil {
			return nil, sErr
		}
		batchBytes += size
		if batchBytes > r.policy.MaxProjectQuotaBytes {
			return nil, fmt.Errorf("%w: batch size %d exceeds project quota %d", ErrArtifactQuotaExceeded, batchBytes, r.policy.MaxProjectQuotaBytes)
		}

		info, vErr := validateStagedArtifact(ctx, stagePath, filename, size, r.policy)
		if vErr != nil {
			return nil, vErr
		}

		baseURL := "/api/v1/projects/" + job.ProjectID + "/ide/artifacts/" + artID + "/content"
		rec := ArtifactRecord{
			ID:                artID,
			ProjectID:         job.ProjectID,
			Revision:          job.Revision,
			TreeDigest:        job.TreeDigest,
			JobID:             job.ID,
			TaskID:            job.TaskID,
			DeclaredPath:      decl.Path,
			Label:             decl.Label,
			Filename:          filename,
			Category:          info.Category,
			ViewerKind:        info.ViewerKind,
			MediaType:         info.MediaType,
			SizeBytes:         size,
			SHA256:            shaHex,
			Status:            "ready",
			Provenance:        ProvenanceWorkspaceSandboxDev,
			TrustedForPublish: false,
			Quarantined:       false,
			Metadata:          info.Metadata,
			Actor:             job.Actor,
			CreatedAt:         time.Now().UTC(),
			ContentURL:        baseURL,
			DownloadURL:       baseURL + "?download=1",
		}
		staged = append(staged, stagedCandidate{
			rec:       rec,
			stagePath: stagePath,
			blobPath:  filepath.Join(blobsDir, artID+".bin"),
		})
	}
	if len(staged) == 0 {
		return nil, nil
	}

	pLock := r.projectLock(job.ProjectID)
	pLock.Lock()
	defer pLock.Unlock()

	if err := os.MkdirAll(projDir, 0o750); err != nil {
		return nil, err
	}
	idx, err := r.loadIndexLocked(job.ProjectID)
	if err != nil {
		return nil, err
	}

	for _, c := range staged {
		if err := os.Rename(c.stagePath, c.blobPath); err != nil {
			return nil, err
		}
	}

	newRecords := make([]ArtifactRecord, 0, len(staged))
	for _, c := range staged {
		idx.Artifacts = append(idx.Artifacts, c.rec)
		newRecords = append(newRecords, c.rec)
	}

	r.enforceQuotaLocked(blobsDir, &idx, batchBytes, len(newRecords))
	if err := r.saveIndexLocked(job.ProjectID, idx); err != nil {
		return nil, err
	}
	return newRecords, nil
}

func (r *ArtifactRegistry) enforceQuotaLocked(blobsDir string, idx *projectArtifactIndex, _ int64, keepTail int) {
	var totalBytes int64
	for _, a := range idx.Artifacts {
		if !a.Quarantined {
			totalBytes += a.SizeBytes
		}
	}
	protectedStart := len(idx.Artifacts) - keepTail
	if protectedStart < 0 {
		protectedStart = 0
	}
	for (len(idx.Artifacts) > r.policy.MaxArtifactsPerProject || totalBytes > r.policy.MaxProjectQuotaBytes) && protectedStart > 0 {
		victim := idx.Artifacts[0]
		idx.Artifacts = idx.Artifacts[1:]
		protectedStart--
		if !victim.Quarantined {
			totalBytes -= victim.SizeBytes
			_ = os.Remove(filepath.Join(blobsDir, victim.ID+".bin"))
		}
	}
}

// List returns all registered artifacts for projectID (newest first) with live staleness computed against canonical source.
func (r *ArtifactRegistry) List(ctx context.Context, projectID string) ([]ArtifactRecord, int64, error) {
	var latestRev int64
	var latestDigest string
	if r.src != nil {
		if tree, err := r.src.Tree(ctx, projectID); err == nil {
			latestRev = tree.Revision
			latestDigest = tree.TreeDigest
		}
	}

	pLock := r.projectLock(projectID)
	pLock.Lock()
	idx, err := r.loadIndexLocked(projectID)
	pLock.Unlock()
	if err != nil {
		return nil, latestRev, err
	}

	out := make([]ArtifactRecord, 0, len(idx.Artifacts))
	for i := len(idx.Artifacts) - 1; i >= 0; i-- {
		rec := idx.Artifacts[i]
		rec.LatestRevision = latestRev
		if latestRev > 0 && (rec.Revision != latestRev || (latestDigest != "" && rec.TreeDigest != "" && rec.TreeDigest != latestDigest)) {
			rec.Stale = true
		}
		out = append(out, rec)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, latestRev, nil
}

// Get returns a single artifact record for projectID with current staleness evaluated.
func (r *ArtifactRegistry) Get(ctx context.Context, projectID, artifactID string) (ArtifactRecord, error) {
	items, _, err := r.List(ctx, projectID)
	if err != nil {
		return ArtifactRecord{}, err
	}
	for _, item := range items {
		if item.ID == artifactID {
			return item, nil
		}
	}
	return ArtifactRecord{}, ErrArtifactNotFound
}

// OpenContent verifies integrity/quarantine status and opens the artifact blob for streaming/range serving.
func (r *ArtifactRegistry) OpenContent(ctx context.Context, projectID, artifactID string) (*os.File, ArtifactRecord, error) {
	rec, err := r.Get(ctx, projectID, artifactID)
	if err != nil {
		return nil, ArtifactRecord{}, err
	}
	if rec.Quarantined || rec.Status != "ready" || rec.SHA256 == "" {
		return nil, ArtifactRecord{}, ErrArtifactNotFound
	}
	_, blobsDir, _, _ := r.projectDirs(projectID)
	blobPath := filepath.Join(blobsDir, rec.ID+".bin")
	f, err := os.Open(blobPath)
	if err != nil {
		return nil, ArtifactRecord{}, ErrArtifactNotFound
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		_ = f.Close()
		return nil, ArtifactRecord{}, ErrArtifactNotFound
	}
	if hex.EncodeToString(h.Sum(nil)) != rec.SHA256 {
		_ = f.Close()
		return nil, ArtifactRecord{}, ErrArtifactInvalid
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		_ = f.Close()
		return nil, ArtifactRecord{}, err
	}
	return f, rec, nil
}

// Delete removes an artifact's metadata and stored blob from projectID.
func (r *ArtifactRegistry) Delete(_ context.Context, projectID, artifactID string) error {
	pLock := r.projectLock(projectID)
	pLock.Lock()
	defer pLock.Unlock()

	_, blobsDir, _, _ := r.projectDirs(projectID)
	idx, err := r.loadIndexLocked(projectID)
	if err != nil {
		return err
	}
	found := false
	next := make([]ArtifactRecord, 0, len(idx.Artifacts))
	for _, a := range idx.Artifacts {
		if a.ID == artifactID {
			found = true
			continue
		}
		next = append(next, a)
	}
	if !found {
		return ErrArtifactNotFound
	}
	idx.Artifacts = next
	if err := r.saveIndexLocked(projectID, idx); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(blobsDir, artifactID+".bin"))
	return nil
}

// QuarantineExternal records an untrusted external artifact without storing a playable blob or promoting it.
func (r *ArtifactRegistry) QuarantineExternal(projectID string, revision int64, treeDigest, name string, data []byte) (ArtifactRecord, error) {
	sum := sha256.Sum256(data)
	rec := ArtifactRecord{
		ID:                "qnt-" + uuid.NewString()[:12],
		ProjectID:         projectID,
		Revision:          revision,
		TreeDigest:        treeDigest,
		DeclaredPath:      filepath.Base(name),
		Filename:          filepath.Base(name),
		Category:          "binary",
		ViewerKind:        "download",
		MediaType:         "application/octet-stream",
		SizeBytes:         int64(len(data)),
		SHA256:            hex.EncodeToString(sum[:]),
		Status:            "quarantined",
		Provenance:        "UNTRUSTED_QUARANTINED",
		TrustedForPublish: false,
		Quarantined:       true,
		CreatedAt:         time.Now().UTC(),
		Error:             fmt.Sprintf("external artifact %q quarantined; untrusted uploads are never executed or served", filepath.Base(name)),
	}
	pLock := r.projectLock(projectID)
	pLock.Lock()
	defer pLock.Unlock()
	idx, err := r.loadIndexLocked(projectID)
	if err != nil {
		return ArtifactRecord{}, err
	}
	idx.Artifacts = append(idx.Artifacts, rec)
	if err := r.saveIndexLocked(projectID, idx); err != nil {
		return ArtifactRecord{}, err
	}
	return rec, nil
}
