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
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

var (
	ErrMediaInputNotFound = errors.New("media input asset not found")
	ErrMediaInputInvalid  = errors.New("media input failed audio validation")
)

// MediaInputAsset is a validated, project-scoped voice-over or audio input asset.
type MediaInputAsset struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"projectId"`
	Filename    string    `json:"filename"`
	MediaType   string    `json:"mediaType"`
	SizeBytes   int64     `json:"sizeBytes"`
	SHA256      string    `json:"sha256"`
	DurationSec float64   `json:"durationSec"`
	SampleRate  int       `json:"sampleRate,omitempty"`
	Channels    int       `json:"channels,omitempty"`
	Codec       string    `json:"codec,omitempty"`
	Actor       string    `json:"actor"`
	CreatedAt   time.Time `json:"createdAt"`
	ContentURL  string    `json:"contentUrl"`
}

type projectMediaInputIndex struct {
	SchemaVersion int               `json:"schemaVersion"`
	Inputs        []MediaInputAsset `json:"inputs"`
}

// MediaInputStore persists validated creator voice-over/audio inputs separately from generated artifacts.
type MediaInputStore struct {
	rootDir  string
	policy   ArtifactPolicy
	mu       sync.Mutex
	byProjMu map[string]*sync.Mutex
}

// NewMediaInputStore creates a MediaInputStore rooted at <workRoot>/media-inputs.
func NewMediaInputStore(workRoot string, policy ArtifactPolicy) *MediaInputStore {
	rootDir := filepath.Join(workRoot, "media-inputs")
	_ = os.MkdirAll(rootDir, 0o750)
	s := &MediaInputStore{
		rootDir:  rootDir,
		policy:   policy,
		byProjMu: make(map[string]*sync.Mutex),
	}
	s.reconcileAllProjects()
	return s
}

func (s *MediaInputStore) projectLock(projectID string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.byProjMu[projectID]
	if m == nil {
		m = &sync.Mutex{}
		s.byProjMu[projectID] = m
	}
	return m
}

func (s *MediaInputStore) projectDirs(projectID string) (projDir, blobsDir, stageDir, indexPath string) {
	projDir = filepath.Join(s.rootDir, projectID)
	blobsDir = filepath.Join(projDir, "blobs")
	stageDir = filepath.Join(projDir, ".staging")
	indexPath = filepath.Join(projDir, "index.json")
	return
}

func (s *MediaInputStore) reconcileAllProjects() {
	entries, err := os.ReadDir(s.rootDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		_, blobsDir, stageDir, indexPath := s.projectDirs(e.Name())
		_ = os.RemoveAll(stageDir)
		_ = os.Remove(indexPath + ".tmp")
		idx, lErr := s.loadIndexLocked(e.Name())
		if lErr != nil {
			continue
		}
		ref := make(map[string]bool, len(idx.Inputs))
		for _, in := range idx.Inputs {
			ref[in.ID+".bin"] = true
		}
		if bEntries, bErr := os.ReadDir(blobsDir); bErr == nil {
			for _, be := range bEntries {
				if !be.IsDir() && strings.HasSuffix(be.Name(), ".bin") && !ref[be.Name()] {
					_ = os.Remove(filepath.Join(blobsDir, be.Name()))
				}
			}
		}
	}
}

func (s *MediaInputStore) loadIndexLocked(projectID string) (projectMediaInputIndex, error) {
	_, _, _, indexPath := s.projectDirs(projectID)
	raw, err := os.ReadFile(indexPath)
	if err != nil {
		if os.IsNotExist(err) {
			return projectMediaInputIndex{SchemaVersion: 1, Inputs: []MediaInputAsset{}}, nil
		}
		return projectMediaInputIndex{}, err
	}
	var idx projectMediaInputIndex
	if err := json.Unmarshal(raw, &idx); err != nil {
		return projectMediaInputIndex{}, err
	}
	if idx.Inputs == nil {
		idx.Inputs = []MediaInputAsset{}
	}
	return idx, nil
}

func (s *MediaInputStore) saveIndexLocked(projectID string, idx projectMediaInputIndex) error {
	projDir, _, _, indexPath := s.projectDirs(projectID)
	if err := os.MkdirAll(projDir, 0o750); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	tmp := indexPath + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, indexPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return syncArtifactDir(projDir)
}

// SaveAudio streams, validates via sandboxed ffprobe/ffmpeg, and commits an immutable voice-over input asset.
func (s *MediaInputStore) SaveAudio(ctx context.Context, projectID, actor, filename string, r io.Reader) (MediaInputAsset, error) {
	base := filepath.Base(strings.TrimSpace(filename))
	if base == "" || base == "." || base == ".." {
		base = "voiceover.webm"
	}
	projDir, blobsDir, stageRoot, _ := s.projectDirs(projectID)
	if err := os.MkdirAll(blobsDir, 0o750); err != nil {
		return MediaInputAsset{}, err
	}
	if err := os.MkdirAll(stageRoot, 0o750); err != nil {
		return MediaInputAsset{}, err
	}
	id := "mia-" + uuid.NewString()[:12]
	stageDir := filepath.Join(stageRoot, id)
	if err := os.MkdirAll(stageDir, 0o750); err != nil {
		return MediaInputAsset{}, err
	}
	defer func() { _ = os.RemoveAll(stageDir) }()

	stagePath := filepath.Join(stageDir, base)
	f, err := os.OpenFile(stagePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return MediaInputAsset{}, err
	}
	h := sha256.New()
	n, cErr := io.Copy(io.MultiWriter(f, h), io.LimitReader(r, s.policy.MaxArtifactBytes+1))
	_ = f.Sync()
	_ = f.Close()
	if cErr != nil {
		return MediaInputAsset{}, cErr
	}
	if n <= 0 {
		return MediaInputAsset{}, fmt.Errorf("%w: empty audio input", ErrMediaInputInvalid)
	}
	if n > s.policy.MaxArtifactBytes {
		return MediaInputAsset{}, fmt.Errorf("%w: audio exceeds %d byte cap", ErrArtifactQuotaExceeded, s.policy.MaxArtifactBytes)
	}
	shaHex := hex.EncodeToString(h.Sum(nil))

	head, rErr := readHeaderBytes(stagePath, 512)
	if rErr != nil {
		return MediaInputAsset{}, rErr
	}
	kind := detectArtifactFormat(head, strings.ToLower(filepath.Ext(base)))
	if kind != "wav" && kind != "mp3" && kind != "ogg" && kind != "webm" && kind != "mp4" {
		return MediaInputAsset{}, fmt.Errorf("%w: unsupported audio container for %q", ErrMediaInputInvalid, base)
	}
	info, vErr := validateMediaArtifact(ctx, stagePath, kind, s.policy)
	if vErr != nil {
		return MediaInputAsset{}, fmt.Errorf("%w: %v", ErrMediaInputInvalid, vErr)
	}
	if !info.Metadata.HasAudio {
		return MediaInputAsset{}, fmt.Errorf("%w: input contains no audio stream", ErrMediaInputInvalid)
	}
	mt := info.MediaType
	if mt == "video/webm" {
		mt = "audio/webm"
	}
	_ = os.Chmod(stagePath, 0o440)

	asset := MediaInputAsset{
		ID:          id,
		ProjectID:   projectID,
		Filename:    base,
		MediaType:   mt,
		SizeBytes:   n,
		SHA256:      shaHex,
		DurationSec: info.Metadata.DurationSec,
		SampleRate:  info.Metadata.SampleRate,
		Channels:    info.Metadata.Channels,
		Codec:       info.Metadata.AudioCodec,
		Actor:       actor,
		CreatedAt:   time.Now().UTC(),
		ContentURL:  "/api/v1/projects/" + projectID + "/ide/media-inputs/" + id + "/content",
	}

	pLock := s.projectLock(projectID)
	pLock.Lock()
	defer pLock.Unlock()
	if err := os.MkdirAll(projDir, 0o750); err != nil {
		return MediaInputAsset{}, err
	}
	idx, err := s.loadIndexLocked(projectID)
	if err != nil {
		return MediaInputAsset{}, err
	}
	blobPath := filepath.Join(blobsDir, id+".bin")
	if err := os.Rename(stagePath, blobPath); err != nil {
		return MediaInputAsset{}, err
	}
	if err := syncArtifactDir(blobsDir); err != nil {
		_ = os.Remove(blobPath)
		return MediaInputAsset{}, err
	}
	idx.Inputs = append(idx.Inputs, asset)
	if err := s.saveIndexLocked(projectID, idx); err != nil {
		_ = os.Remove(blobPath)
		return MediaInputAsset{}, err
	}
	return asset, nil
}

// List returns all validated media input assets for projectID, newest first.
func (s *MediaInputStore) List(projectID string) ([]MediaInputAsset, error) {
	pLock := s.projectLock(projectID)
	pLock.Lock()
	idx, err := s.loadIndexLocked(projectID)
	pLock.Unlock()
	if err != nil {
		return nil, err
	}
	out := append([]MediaInputAsset(nil), idx.Inputs...)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

// Get returns a single MediaInputAsset.
func (s *MediaInputStore) Get(projectID, inputID string) (MediaInputAsset, error) {
	items, err := s.List(projectID)
	if err != nil {
		return MediaInputAsset{}, err
	}
	for _, it := range items {
		if it.ID == inputID {
			return it, nil
		}
	}
	return MediaInputAsset{}, ErrMediaInputNotFound
}

// OpenContent opens an immutable validated input audio blob for O(1) range/streaming reads.
func (s *MediaInputStore) OpenContent(projectID, inputID string) (*os.File, MediaInputAsset, error) {
	asset, err := s.Get(projectID, inputID)
	if err != nil {
		return nil, MediaInputAsset{}, err
	}
	_, blobsDir, _, _ := s.projectDirs(projectID)
	f, err := os.Open(filepath.Join(blobsDir, asset.ID+".bin"))
	if err != nil {
		return nil, MediaInputAsset{}, ErrMediaInputNotFound
	}
	info, sErr := f.Stat()
	if sErr != nil || !info.Mode().IsRegular() || info.Size() != asset.SizeBytes {
		_ = f.Close()
		return nil, MediaInputAsset{}, ErrMediaInputInvalid
	}
	return f, asset, nil
}

// ResolveForJob verifies digest and returns the blob path for staging into a sandboxed job workDir.
func (s *MediaInputStore) ResolveForJob(projectID, inputID, expectedSHA256 string) (string, MediaInputAsset, error) {
	asset, err := s.Get(projectID, inputID)
	if err != nil {
		return "", MediaInputAsset{}, err
	}
	if expectedSHA256 != "" && !strings.EqualFold(asset.SHA256, strings.TrimSpace(expectedSHA256)) {
		return "", MediaInputAsset{}, fmt.Errorf("%w: voiceover digest mismatch", ErrMediaInputInvalid)
	}
	_, blobsDir, _, _ := s.projectDirs(projectID)
	blobPath := filepath.Join(blobsDir, asset.ID+".bin")
	if _, err := os.Stat(blobPath); err != nil {
		return "", MediaInputAsset{}, ErrMediaInputNotFound
	}
	return blobPath, asset, nil
}

// Delete removes a media input asset's metadata and blob.
func (s *MediaInputStore) Delete(projectID, inputID string) error {
	pLock := s.projectLock(projectID)
	pLock.Lock()
	defer pLock.Unlock()
	_, blobsDir, _, _ := s.projectDirs(projectID)
	idx, err := s.loadIndexLocked(projectID)
	if err != nil {
		return err
	}
	found := false
	next := make([]MediaInputAsset, 0, len(idx.Inputs))
	for _, it := range idx.Inputs {
		if it.ID == inputID {
			found = true
			continue
		}
		next = append(next, it)
	}
	if !found {
		return ErrMediaInputNotFound
	}
	idx.Inputs = next
	if err := s.saveIndexLocked(projectID, idx); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(blobsDir, inputID+".bin"))
	_ = syncArtifactDir(blobsDir)
	return nil
}

func stageTimelineInputsForJob(store *MediaInputStore, projectID, workDir string) ([]string, error) {
	tlPath := filepath.Join(workDir, "media.timeline.json")
	raw, err := os.ReadFile(tlPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var tl MediaTimeline
	if err := json.Unmarshal(raw, &tl); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidTimeline, err)
	}
	if err := ValidateMediaTimeline(tl); err != nil {
		return nil, err
	}
	extra := []string{"MAWAM_TIMELINE_PATH=media.timeline.json"}
	if tl.Voiceover != nil && strings.TrimSpace(tl.Voiceover.InputAssetID) != "" {
		if store == nil {
			return nil, fmt.Errorf("%w: media input store is not configured", ErrMediaInputNotFound)
		}
		srcBlob, asset, rErr := store.ResolveForJob(projectID, tl.Voiceover.InputAssetID, tl.Voiceover.SHA256)
		if rErr != nil {
			return nil, rErr
		}
		inDir := filepath.Join(workDir, ".mawam-inputs")
		if err := os.MkdirAll(inDir, 0o750); err != nil {
			return nil, err
		}
		safeName := filepath.Base(asset.Filename)
		dstPath := filepath.Join(inDir, safeName)
		inF, oErr := os.Open(srcBlob)
		if oErr != nil {
			return nil, oErr
		}
		defer func() { _ = inF.Close() }()
		outF, cErr := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o440)
		if cErr != nil {
			return nil, cErr
		}
		_, cpErr := io.Copy(outF, inF)
		_ = outF.Close()
		if cpErr != nil {
			return nil, cpErr
		}
		extra = append(extra, "MAWAM_VOICEOVER_PATH=.mawam-inputs/"+safeName)
	}
	return extra, nil
}
