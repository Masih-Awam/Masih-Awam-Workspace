package publish

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

// CurrentPointer records the active verified generation for a project.
type CurrentPointer struct {
	GenerationID   string    `json:"generationId"`
	SnapshotDigest string    `json:"snapshotDigest"`
	ModelDigest    string    `json:"modelDigest"`
	ArtifactDigest string    `json:"artifactDigest"`
	PromotedAt     time.Time `json:"promotedAt"`
}

// Store manages crash-consistent staged artifact persistence and optimistic promotion.
type Store struct {
	projectsDir string
	projects    ProjectStore
	mu          sync.Mutex
	locks       map[string]*sync.Mutex
}

var (
	promoteRevalidateHook func()
	promoteAfterCheckHook func()
)

// NewStore creates an artifact store rooted at projectsDir.
func NewStore(projectsDir string, projects ProjectStore) *Store {
	return &Store{
		projectsDir: projectsDir,
		projects:    projects,
		locks:       make(map[string]*sync.Mutex),
	}
}

func (s *Store) lockProject(projectID string) func() {
	s.mu.Lock()
	mu := s.locks[projectID]
	if mu == nil {
		mu = &sync.Mutex{}
		s.locks[projectID] = mu
	}
	s.mu.Unlock()
	mu.Lock()
	return mu.Unlock
}

// BaseDir returns the published directory for a project, or "" if unconfigured.
func (s *Store) BaseDir(projectID string) string {
	if s.projectsDir == "" || projectID == "" {
		return ""
	}
	return filepath.Join(s.projectsDir, projectID, "published")
}

// CurrentSourcePaths returns the active manifest.json and source/ directory for test execution.
func (s *Store) CurrentSourcePaths(projectID string) (manifestPath, sourceDir string) {
	base := s.BaseDir(projectID)
	if base == "" {
		return "", ""
	}
	if ptr, err := s.readPointer(base); err == nil && ptr.GenerationID != "" {
		genDir := filepath.Join(base, "generations", ptr.GenerationID)
		mPath := filepath.Join(genDir, "manifest.json")
		if _, statErr := os.Stat(mPath); statErr == nil {
			return mPath, filepath.Join(genDir, "source")
		}
	}
	return filepath.Join(base, "manifest.json"), filepath.Join(base, "source")
}

// PersistAndPromote stages the build artifact and promotes it atomically only if verified
// and the current full project+dependency snapshot digest still matches the build's snapshot.
func (s *Store) PersistAndPromote(
	ctx context.Context,
	projectID string,
	snap Snapshot,
	art Artifact,
	files []toolchain.File,
	zipBytes []byte,
	runtimeEnv RuntimeEnvSnapshot,
	revalidateLocked func(context.Context, map[string]*domain.Project) (string, error),
) (Artifact, error) {
	base := s.BaseDir(projectID)
	if base == "" {
		return art, nil
	}
	unlock := s.lockProject(projectID)
	defer unlock()

	if err := os.MkdirAll(base, 0o755); err != nil {
		return art, err
	}
	cleanupStaleTemps(filepath.Join(base, "generations"))

	genID := art.GenerationID
	if genID == "" {
		genID = time.Now().UTC().Format("20060102T150405.000000000Z")
		art.GenerationID = genID
	}

	if !art.Verified || !art.PublishReady {
		draftsDir := filepath.Join(base, "drafts", genID)
		if err := os.MkdirAll(draftsDir, 0o755); err != nil {
			return art, err
		}
		if art.VerificationReceipt != nil {
			art.VerificationReceipt.Applied = false
		}
		rawMeta, err := json.MarshalIndent(art, "", "  ")
		if err != nil {
			return art, err
		}
		if err := writeFileAtomic(filepath.Join(draftsDir, "artifact.json"), rawMeta, 0o600); err != nil {
			return art, err
		}
		return art, nil
	}

	// Stage complete verified generation in generations/.tmp-<genID> before atomic rename.
	gensDir := filepath.Join(base, "generations")
	if err := os.MkdirAll(gensDir, 0o755); err != nil {
		return art, err
	}
	tmpDir := filepath.Join(gensDir, ".tmp-"+genID)
	finalGenDir := filepath.Join(gensDir, genID)
	_ = os.RemoveAll(tmpDir)
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		return art, err
	}

	srcDir := filepath.Join(tmpDir, "source")
	manifestPath := filepath.Join(tmpDir, "manifest.json")
	if sr, syncErr := codegen.SyncDirectory(srcDir, manifestPath, files); syncErr == nil {
		art.Sync = &sr
	} else {
		_ = os.RemoveAll(tmpDir)
		return art, syncErr
	}

	if err := writeFileAtomic(filepath.Join(tmpDir, "source.zip"), zipBytes, 0o600); err != nil {
		_ = os.RemoveAll(tmpDir)
		return art, err
	}
	if rawEnv, envErr := json.Marshal(runtimeEnv); envErr == nil {
		if err := writeFileAtomic(filepath.Join(tmpDir, "runtime-env.json"), rawEnv, 0o600); err != nil {
			_ = os.RemoveAll(tmpDir)
			return art, err
		}
	}

	if art.VerificationReceipt != nil {
		art.VerificationReceipt.Applied = true
	}
	rawMeta, err := json.MarshalIndent(art, "", "  ")
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return art, err
	}
	if err := writeFileAtomic(filepath.Join(tmpDir, "artifact.json"), rawMeta, 0o600); err != nil {
		_ = os.RemoveAll(tmpDir)
		return art, err
	}
	if err := os.Rename(tmpDir, finalGenDir); err != nil {
		_ = os.RemoveAll(tmpDir)
		return art, err
	}
	if err := syncDir(gensDir); err != nil {
		return art, err
	}

	// Authoritative compare-and-promote right before advancing current.json.
	// When the project store implements ProjectLockCoordinator, hold exclusive mutation locks
	// across the primary project and all imported/design dependencies while re-validating
	// the full snapshot (models, migrations, external assets) and writing current.json.
	if promoteRevalidateHook != nil {
		promoteRevalidateHook()
	}
	stale := false

	ptr := CurrentPointer{
		GenerationID:   genID,
		SnapshotDigest: snap.SnapshotDigest,
		ModelDigest:    snap.ModelDigest,
		ArtifactDigest: art.ArtifactDigest,
		PromotedAt:     time.Now().UTC(),
	}
	rawPtr, err := json.MarshalIndent(ptr, "", "  ")
	if err != nil {
		return art, err
	}

	if coord, ok := s.projects.(ProjectLockCoordinator); ok {
		lockIDs := collectSnapshotLockIDs(projectID, snap)
		if lockErr := coord.WithProjectsCommitLock(ctx, lockIDs, func(locked map[string]*domain.Project) error {
			if revalidateLocked != nil && snap.SnapshotDigest != "" {
				curDigest, rErr := revalidateLocked(ctx, locked)
				if rErr != nil {
					return rErr
				}
				if curDigest == "" || curDigest != snap.SnapshotDigest {
					stale = true
					return nil
				}
			} else if cur := locked[projectID]; cur == nil || (snap.ModelDigest != "" && sha256Hex([]byte(cur.Data)) != snap.ModelDigest) {
				stale = true
				return nil
			}
			if promoteAfterCheckHook != nil {
				promoteAfterCheckHook()
			}
			return writeFileAtomic(filepath.Join(base, "current.json"), rawPtr, 0o600)
		}); lockErr != nil {
			return art, lockErr
		}
	} else {
		if revalidateLocked != nil && snap.SnapshotDigest != "" {
			curDigest, rErr := revalidateLocked(ctx, nil)
			if rErr != nil {
				return art, rErr
			}
			if curDigest == "" || curDigest != snap.SnapshotDigest {
				stale = true
			}
		} else if s.projects != nil && snap.ModelDigest != "" {
			curProj, pErr := s.projects.ProjectByID(ctx, projectID)
			if pErr != nil {
				return art, pErr
			}
			if curProj == nil || sha256Hex([]byte(curProj.Data)) != snap.ModelDigest {
				stale = true
			}
		}
		if !stale {
			if promoteAfterCheckHook != nil {
				promoteAfterCheckHook()
			}
			if err := writeFileAtomic(filepath.Join(base, "current.json"), rawPtr, 0o600); err != nil {
				return art, err
			}
		}
	}

	if stale {
		art.Stale = true
		art.PublishReady = false
		art.VerificationStatus = string(StateStale)
		art.ArtifactState = StateStale
		if art.VerificationReceipt != nil {
			art.VerificationReceipt.Applied = false
		}
		if staleMeta, mErr := json.MarshalIndent(art, "", "  "); mErr == nil {
			_ = writeFileAtomic(filepath.Join(finalGenDir, "artifact.json"), staleMeta, 0o600)
		}
		return art, nil
	}

	// Best-effort sync of top-level compatibility files after current.json is committed.
	_ = writeFileAtomic(filepath.Join(base, "artifact.json"), rawMeta, 0o600)
	_ = writeFileAtomic(filepath.Join(base, "source.zip"), zipBytes, 0o600)
	_, _ = codegen.SyncDirectory(filepath.Join(base, "source"), filepath.Join(base, "manifest.json"), files)

	return art, nil
}

// LoadLatest returns the latest promoted verified artifact (or legacy artifact, without upgrading unverified ones).
func (s *Store) LoadLatest(ctx context.Context, projectID string, revalidate func(context.Context) (string, error)) (Artifact, []byte, error) {
	base := s.BaseDir(projectID)
	if base == "" {
		return Artifact{}, nil, os.ErrNotExist
	}
	var raw []byte
	fromPointer := false
	if ptr, err := s.readPointer(base); err == nil && ptr.GenerationID != "" {
		raw, err = os.ReadFile(filepath.Join(base, "generations", ptr.GenerationID, "artifact.json"))
		if err != nil {
			return Artifact{}, nil, err
		}
		fromPointer = true
	} else {
		raw, err = os.ReadFile(filepath.Join(base, "artifact.json"))
		if err != nil {
			return Artifact{}, nil, err
		}
	}
	var art Artifact
	if err := json.Unmarshal(raw, &art); err != nil {
		return Artifact{}, nil, err
	}
	if !fromPointer && art.Snapshot == nil {
		// Never upgrade unvalidated legacy artifacts to verified/publishReady.
		art.Verified = false
		art.PublishReady = false
	}
	if revalidate != nil && art.Snapshot != nil && art.Snapshot.SnapshotDigest != "" {
		curDigest, rErr := revalidate(ctx)
		if rErr != nil || curDigest == "" || curDigest != art.Snapshot.SnapshotDigest {
			art.Stale = true
			art.PublishReady = false
			art.VerificationStatus = string(StateStale)
			art.ArtifactState = StateStale
		}
	} else if s.projects != nil && art.Snapshot != nil && art.Snapshot.ModelDigest != "" {
		curProj, pErr := s.projects.ProjectByID(ctx, projectID)
		if pErr != nil || curProj == nil || sha256Hex([]byte(curProj.Data)) != art.Snapshot.ModelDigest {
			art.Stale = true
			art.PublishReady = false
			art.VerificationStatus = string(StateStale)
			art.ArtifactState = StateStale
		}
	}
	return art, raw, nil
}

// LoadLatestForRuntime atomically loads the active generation's artifact and its bound runtime-env.json under the project lock.
func (s *Store) LoadLatestForRuntime(ctx context.Context, projectID string, revalidate func(context.Context) (string, error)) (Artifact, RuntimeEnvSnapshot, bool, error) {
	base := s.BaseDir(projectID)
	if base == "" {
		return Artifact{}, RuntimeEnvSnapshot{}, false, os.ErrNotExist
	}
	unlock := s.lockProject(projectID)
	defer unlock()

	ptr, err := s.readPointer(base)
	if err != nil || ptr.GenerationID == "" {
		art, _, lErr := s.LoadLatest(ctx, projectID, revalidate)
		return art, RuntimeEnvSnapshot{}, false, lErr
	}
	genDir := filepath.Join(base, "generations", ptr.GenerationID)
	rawArt, err := os.ReadFile(filepath.Join(genDir, "artifact.json"))
	if err != nil {
		return Artifact{}, RuntimeEnvSnapshot{}, false, err
	}
	var art Artifact
	if err := json.Unmarshal(rawArt, &art); err != nil {
		return Artifact{}, RuntimeEnvSnapshot{}, false, err
	}
	if revalidate != nil && art.Snapshot != nil && art.Snapshot.SnapshotDigest != "" {
		curDigest, rErr := revalidate(ctx)
		if rErr != nil || curDigest == "" || curDigest != art.Snapshot.SnapshotDigest {
			art.Stale = true
			art.PublishReady = false
			art.VerificationStatus = string(StateStale)
			art.ArtifactState = StateStale
		}
	} else if s.projects != nil && art.Snapshot != nil && art.Snapshot.ModelDigest != "" {
		curProj, pErr := s.projects.ProjectByID(ctx, projectID)
		if pErr != nil || curProj == nil || sha256Hex([]byte(curProj.Data)) != art.Snapshot.ModelDigest {
			art.Stale = true
			art.PublishReady = false
			art.VerificationStatus = string(StateStale)
			art.ArtifactState = StateStale
		}
	}

	rawEnv, envErr := os.ReadFile(filepath.Join(genDir, "runtime-env.json"))
	if envErr != nil {
		return art, RuntimeEnvSnapshot{}, false, nil
	}
	var envSnap RuntimeEnvSnapshot
	if err := json.Unmarshal(rawEnv, &envSnap); err != nil {
		return art, RuntimeEnvSnapshot{}, false, nil
	}
	if envSnap.AllEnv == nil {
		envSnap.AllEnv = map[string]string{}
	}
	if envSnap.PublicEnv == nil {
		envSnap.PublicEnv = map[string]string{}
	}
	return art, envSnap, true, nil
}

// LoadZip returns the current promoted source.zip bytes.
func (s *Store) LoadZip(projectID string) ([]byte, error) {
	base := s.BaseDir(projectID)
	if base == "" {
		return nil, os.ErrNotExist
	}
	if ptr, err := s.readPointer(base); err == nil && ptr.GenerationID != "" {
		if b, rErr := os.ReadFile(filepath.Join(base, "generations", ptr.GenerationID, "source.zip")); rErr == nil {
			return b, nil
		}
	}
	return os.ReadFile(filepath.Join(base, "source.zip"))
}

// LoadRuntimeEnv returns the environment variables bound to the active verified generation.
func (s *Store) LoadRuntimeEnv(projectID string) (allEnv, publicEnv map[string]string, ok bool) {
	base := s.BaseDir(projectID)
	if base == "" {
		return nil, nil, false
	}
	ptr, err := s.readPointer(base)
	if err != nil || ptr.GenerationID == "" {
		return nil, nil, false
	}
	raw, err := os.ReadFile(filepath.Join(base, "generations", ptr.GenerationID, "runtime-env.json"))
	if err != nil {
		return nil, nil, false
	}
	var envSnap RuntimeEnvSnapshot
	if err := json.Unmarshal(raw, &envSnap); err != nil {
		return nil, nil, false
	}
	if envSnap.AllEnv == nil {
		envSnap.AllEnv = map[string]string{}
	}
	if envSnap.PublicEnv == nil {
		envSnap.PublicEnv = map[string]string{}
	}
	return envSnap.AllEnv, envSnap.PublicEnv, true
}

func (s *Store) readPointer(base string) (CurrentPointer, error) {
	var ptr CurrentPointer
	raw, err := os.ReadFile(filepath.Join(base, "current.json"))
	if err != nil {
		return ptr, err
	}
	if err := json.Unmarshal(raw, &ptr); err != nil {
		return ptr, err
	}
	if ptr.GenerationID == "" || strings.Contains(ptr.GenerationID, "/") || strings.Contains(ptr.GenerationID, "..") {
		return ptr, errors.New("invalid current generation pointer")
	}
	return ptr, nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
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
	if err := os.Rename(tmpName, path); err != nil {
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

func collectSnapshotLockIDs(projectID string, snap Snapshot) []string {
	seen := map[string]bool{projectID: true}
	ids := []string{projectID}
	for k := range snap.DependencyDigests {
		var depID string
		switch {
		case strings.HasPrefix(k, "import:"):
			depID = strings.TrimPrefix(k, "import:")
		case strings.HasPrefix(k, "design:"):
			depID = strings.TrimPrefix(k, "design:")
		}
		if depID != "" && !seen[depID] {
			seen[depID] = true
			ids = append(ids, depID)
		}
	}
	return ids
}

func cleanupStaleTemps(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".tmp-") {
			_ = os.RemoveAll(filepath.Join(dir, entry.Name()))
		}
	}
}
