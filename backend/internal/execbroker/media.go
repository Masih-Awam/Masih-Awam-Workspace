package execbroker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

const (
	maxMediaDurationSec       = 15
	maxMediaWidth             = 1280
	maxMediaHeight            = 720
	maxMediaFPS               = 30
	maxMediaArtifactB         = 16 * 1024 * 1024
	maxConcurrentMediaRenders = 2
	maxMediaRendersPerProject = 10
)

var (
	ErrMediaNotFound      = errors.New("media render artifact not found")
	ErrMediaEngineBlocked = errors.New("media render engine is BLOCKED or unsupported on this host")
)

// MediaSpec declares an engine-neutral media render specification from committed media.spec.json.
type MediaSpec struct {
	Engine          string   `json:"engine"` // "ffmpeg" | "threejs" | "svg" | "remotion" | "native_cpp"
	Title           string   `json:"title"`
	Width           int      `json:"width"`
	Height          int      `json:"height"`
	FPS             int      `json:"fps"`
	DurationSec     int      `json:"durationSec"`
	Pattern         string   `json:"pattern,omitempty"`
	OptionalEngines []string `json:"optionalEngines,omitempty"`
}

// MediaRenderRecord captures bounded sandboxed media render output, ffprobe metadata, decode verification, and provenance.
type MediaRenderRecord struct {
	ID             string     `json:"id"`
	ProjectID      string     `json:"projectId"`
	Revision       int64      `json:"revision"`
	TreeDigest     string     `json:"treeDigest"`
	Engine         string     `json:"engine"`
	SourceType     string     `json:"sourceType"` // "synthetic_fixture"
	Status         string     `json:"status"`     // "running" | "succeeded" | "failed" | "canceled" | "quarantined"
	Provenance     string     `json:"provenance"`
	Quarantined    bool       `json:"quarantined"`
	DecodeVerified bool       `json:"decodeVerified"`
	SHA256         string     `json:"sha256,omitempty"`
	SizeBytes      int64      `json:"sizeBytes,omitempty"`
	Codec          string     `json:"codec,omitempty"`
	Width          int        `json:"width,omitempty"`
	Height         int        `json:"height,omitempty"`
	FPS            string     `json:"fps,omitempty"`
	DurationSec    string     `json:"durationSec,omitempty"`
	ArtifactURL    string     `json:"artifactUrl,omitempty"`
	Error          string     `json:"error,omitempty"`
	StartedAt      time.Time  `json:"startedAt"`
	FinishedAt     *time.Time `json:"finishedAt,omitempty"`
}

type activeMediaRender struct {
	rec      MediaRenderRecord
	actorID  string
	credID   string
	runDir   string
	outPath  string
	grantID  string
	cancel   context.CancelFunc
	leaseRel func()
}

// MediaManager supervises bounded sandboxed media rendering and metadata probing.
type MediaManager struct {
	src      *sourcefiles.Service
	workRoot string
	caches   *CacheCoordinator
	grants   *GrantStore

	mu          sync.Mutex
	renders     map[string]*activeMediaRender
	byProj      map[string][]string
	activeCount int
}

// NewMediaManager constructs a MediaManager rooted at workRoot.
func NewMediaManager(src *sourcefiles.Service, workRoot string, caches *CacheCoordinator) *MediaManager {
	if caches == nil {
		caches = NewCacheCoordinator(workRoot)
	}
	return &MediaManager{
		src:      src,
		workRoot: workRoot,
		caches:   caches,
		renders:  make(map[string]*activeMediaRender),
		byProj:   make(map[string][]string),
	}
}

// SetGrants attaches the GrantStore for non-owner media render authorization.
func (m *MediaManager) SetGrants(gs *GrantStore) {
	m.mu.Lock()
	m.grants = gs
	m.mu.Unlock()
}

// Describe parses media.spec.json and returns engine-neutral spec + current render history.
func (m *MediaManager) Describe(ctx context.Context, projectID string) (*MediaSpec, []MediaRenderRecord, error) {
	var spec *MediaSpec
	if f, err := m.src.ReadFile(ctx, projectID, "media.spec.json", 0); err == nil {
		var parsed MediaSpec
		if json.Unmarshal([]byte(f.Content), &parsed) == nil {
			spec = &parsed
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := m.byProj[projectID]
	out := make([]MediaRenderRecord, 0, len(ids))
	for i := len(ids) - 1; i >= 0; i-- {
		if r, ok := m.renders[ids[i]]; ok {
			out = append(out, r.rec)
		}
	}
	return spec, out, nil
}

// Render executes a bounded sandboxed FFmpeg render from the checked-out media.spec.json and verifies decode + ffprobe metadata.
func (m *MediaManager) Render(ctx context.Context, projectID, actorID, credID, grantID string, isOwner bool) (MediaRenderRecord, error) {
	caps := DiscoverCapabilities()
	if strict, reason := StrictExecutionReady(caps.Sandbox); !strict {
		return MediaRenderRecord{}, fmt.Errorf("%w: %s", ErrSandboxBlocked, reason)
	}
	ffProbe, err := VerifyTrustedAdmission(caps, "ffmpeg", false)
	if err != nil {
		return MediaRenderRecord{}, err
	}
	fpProbe, err := VerifyTrustedAdmission(caps, "ffprobe", false)
	if err != nil {
		return MediaRenderRecord{}, err
	}
	if err := m.caches.CheckQuota(projectID); err != nil {
		return MediaRenderRecord{}, err
	}

	m.mu.Lock()
	if m.activeCount >= maxConcurrentMediaRenders {
		m.mu.Unlock()
		return MediaRenderRecord{}, ErrConcurrencyLimit
	}
	m.activeCount++
	gs := m.grants
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		if m.activeCount > 0 {
			m.activeCount--
		}
		m.mu.Unlock()
	}()

	cacheRel := m.caches.Acquire(projectID)
	defer cacheRel()

	renderID := "rnd-" + uuid.NewString()[:10]
	runDir := filepath.Join(m.workRoot, "media", projectID, renderID)
	workDir := filepath.Join(runDir, "work")
	outDir := filepath.Join(runDir, "out")
	if err := os.MkdirAll(workDir, 0o750); err != nil {
		return MediaRenderRecord{}, err
	}
	if err := os.MkdirAll(outDir, 0o750); err != nil {
		_ = os.RemoveAll(runDir)
		return MediaRenderRecord{}, err
	}
	cleanRunDir := func() { _ = os.RemoveAll(runDir) }

	rev, digest, err := checkoutToWorkDir(ctx, m.src, projectID, workDir)
	if err != nil {
		cleanRunDir()
		return MediaRenderRecord{}, err
	}
	rawSpec, err := os.ReadFile(filepath.Join(workDir, "media.spec.json"))
	if err != nil {
		cleanRunDir()
		return MediaRenderRecord{}, errors.New("media.spec.json is required in committed source")
	}
	var spec MediaSpec
	if err := json.Unmarshal(rawSpec, &spec); err != nil {
		cleanRunDir()
		return MediaRenderRecord{}, fmt.Errorf("invalid media.spec.json: %w", err)
	}
	engine := strings.ToLower(strings.TrimSpace(spec.Engine))
	if engine != "ffmpeg" {
		cleanRunDir()
		return MediaRenderRecord{}, fmt.Errorf("%w: engine %q is not supported for sandboxed Workspace rendering", ErrMediaEngineBlocked, spec.Engine)
	}

	w := clampInt(spec.Width, 64, maxMediaWidth, 640)
	h := clampInt(spec.Height, 64, maxMediaHeight, 360)
	fps := clampInt(spec.FPS, 1, maxMediaFPS, 24)
	dur := clampInt(spec.DurationSec, 1, maxMediaDurationSec, 2)
	pattern := "testsrc2"
	if spec.Pattern == "smptebars" || spec.Pattern == "color" {
		pattern = spec.Pattern
	}

	var lease *AdmissionLease
	gid := strings.TrimSpace(grantID)
	if !isOwner || gid != "" {
		if gs == nil {
			cleanRunDir()
			return MediaRenderRecord{}, fmt.Errorf("%w: grant store is not configured", ErrPolicyDenied)
		}
		lease, err = gs.AcquireAdmission(ctx, AuthorizeGrantRequest{
			GrantID:           gid,
			ActorID:           actorID,
			CredentialID:      credID,
			ProjectID:         projectID,
			Capability:        CapabilitySandboxDev,
			TaskID:            "media_render",
			ExecutionLocation: ExecutionModeWorkspaceSandbox,
			Revision:          rev,
			TreeDigest:        digest,
		})
		if err != nil {
			cleanRunDir()
			return MediaRenderRecord{}, err
		}
		gid = lease.Grant.ID
	}

	deadline := time.Now().Add(30 * time.Second)
	if lease != nil && lease.Deadline.Before(deadline) {
		deadline = lease.Deadline
	}
	runCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	var leaseRel func()
	if lease != nil {
		var bErr error
		leaseRel, bErr = lease.BindCancel(cancel)
		if bErr != nil {
			cleanRunDir()
			return MediaRenderRecord{}, bErr
		}
		defer leaseRel()
	}

	outFile := filepath.Join(outDir, "render.mp4")
	rec := MediaRenderRecord{
		ID:         renderID,
		ProjectID:  projectID,
		Revision:   rev,
		TreeDigest: digest,
		Engine:     "ffmpeg",
		SourceType: "synthetic_fixture",
		Status:     "running",
		Provenance: ProvenanceWorkspaceSandboxDev,
		StartedAt:  time.Now().UTC(),
	}
	active := &activeMediaRender{rec: rec, actorID: actorID, credID: credID, runDir: runDir, outPath: outFile, grantID: gid, cancel: cancel, leaseRel: leaseRel}
	m.recordAndPruneLocked(projectID, active)

	srcExpr := fmt.Sprintf("%s=size=%dx%d:rate=%d:duration=%d", pattern, w, h, fps, dur)
	cmd := exec.CommandContext(runCtx, ffProbe.BinaryPath,
		"-y", "-f", "lavfi", "-i", srcExpr,
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-movflags", "+faststart",
		sandboxd.SandboxOutputPath(outDir, "render.mp4"),
	)
	cmd.Dir = workDir
	limits := sandboxd.DefaultRuntimeLimits()
	cmd.Env = buildSanitizedToolEnv(ffProbe, sandboxd.SandboxHomeDir(outDir), sandboxd.SandboxTmpDir(outDir), sandboxd.SandboxScratchRoot(outDir), limits.MemoryMB)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	cleanup, err := sandboxd.PrepareIsolatedWorkload("media-"+renderID, workDir, cmd, sandboxd.SandboxOptions{
		ToolchainDir:     filepath.Dir(ffProbe.BinaryPath),
		ExtraReadPaths:   ffProbe.ReadOnlyPaths,
		TmpDir:           sandboxd.SandboxTmpDir(outDir),
		OutputBindDir:    outDir,
		ReadOnlyWorkDir:  true,
		TmpfsSizeBytes:   defaultActiveQuotaBytes,
		QuotaScratchDirs: sandboxQuotaDirs,
		IsolateNet:       true,
		Limits:           limits,
	})
	if cleanup != nil {
		defer cleanup()
	}
	if err == nil {
		err = cmd.Run()
	}
	fin := time.Now().UTC()
	rec.FinishedAt = &fin
	if err != nil {
		if errors.Is(runCtx.Err(), context.Canceled) {
			rec.Status = "canceled"
		} else {
			rec.Status = "failed"
		}
		rec.Error = sanitizeWorkDirText(err.Error()+": "+errBuf.String(), workDir)
		active.outPath = ""
		m.saveRecord(active, rec)
		cleanRunDir()
		return rec, err
	}

	info, sErr := os.Stat(outFile)
	if sErr != nil {
		rec.Status = "failed"
		rec.Error = sErr.Error()
		active.outPath = ""
		m.saveRecord(active, rec)
		cleanRunDir()
		return rec, sErr
	}
	if info.Size() > maxMediaArtifactB {
		rec.Status = "failed"
		rec.Error = "rendered artifact exceeded 16 MiB cap"
		active.outPath = ""
		m.saveRecord(active, rec)
		cleanRunDir()
		return rec, errors.New(rec.Error)
	}
	raw, rErr := os.ReadFile(outFile)
	if rErr != nil {
		rec.Status = "failed"
		rec.Error = rErr.Error()
		active.outPath = ""
		m.saveRecord(active, rec)
		cleanRunDir()
		return rec, rErr
	}
	if err := verifyMediaMetadataAndDecode(runCtx, ffProbe, fpProbe, outDir, w, h, &rec); err != nil {
		rec.Status = "failed"
		rec.Error = err.Error()
		active.outPath = ""
		m.saveRecord(active, rec)
		cleanRunDir()
		return rec, err
	}

	sum := sha256.Sum256(raw)
	rec.SHA256 = hex.EncodeToString(sum[:])
	rec.SizeBytes = info.Size()
	rec.ArtifactURL = "/api/v1/projects/" + projectID + "/ide/media/artifact/" + renderID
	rec.DecodeVerified = true
	rec.Status = "succeeded"
	m.saveRecord(active, rec)
	return rec, nil
}

func (m *MediaManager) recordAndPruneLocked(projectID string, active *activeMediaRender) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.renders[active.rec.ID] = active
	m.byProj[projectID] = append(m.byProj[projectID], active.rec.ID)
	for i := 0; i < len(m.byProj[projectID]) && len(m.byProj[projectID]) > maxMediaRendersPerProject; {
		oldID := m.byProj[projectID][i]
		old := m.renders[oldID]
		if old != nil && old.rec.Status == "running" {
			i++
			continue
		}
		m.byProj[projectID] = append(m.byProj[projectID][:i], m.byProj[projectID][i+1:]...)
		if old != nil {
			if old.runDir != "" {
				_ = os.RemoveAll(old.runDir)
			}
			delete(m.renders, oldID)
		}
	}
}

func (m *MediaManager) saveRecord(active *activeMediaRender, rec MediaRenderRecord) {
	m.mu.Lock()
	active.rec = rec
	m.mu.Unlock()
}

// QuarantineExternalArtifact records an untrusted external media artifact without executing or promoting it.
func (m *MediaManager) QuarantineExternalArtifact(projectID string, revision int64, treeDigest, name string, data []byte) MediaRenderRecord {
	sum := sha256.Sum256(data)
	now := time.Now().UTC()
	rec := MediaRenderRecord{
		ID:          "qnt-" + uuid.NewString()[:10],
		ProjectID:   projectID,
		Revision:    revision,
		TreeDigest:  treeDigest,
		Engine:      "external_untrusted",
		SourceType:  "untrusted_external",
		Status:      "quarantined",
		Provenance:  "UNTRUSTED_QUARANTINED",
		Quarantined: true,
		SHA256:      hex.EncodeToString(sum[:]),
		SizeBytes:   int64(len(data)),
		Error:       fmt.Sprintf("external artifact %q quarantined; upload ingestion is not enabled and untrusted media is never executed/promoted", filepath.Base(name)),
		StartedAt:   now,
		FinishedAt:  &now,
	}
	m.recordAndPruneLocked(projectID, &activeMediaRender{rec: rec})
	return rec
}

// Cancel authorizes the caller and cancels an in-flight render for projectID.
func (m *MediaManager) Cancel(projectID, renderID, callerActorID, callerCredID string, isOwner bool) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.renders[renderID]
	if !ok || r.rec.ProjectID != projectID {
		return false, ErrMediaNotFound
	}
	if !isOwner && (r.actorID != callerActorID || r.credID != callerCredID) {
		return false, fmt.Errorf("%w: cross-credential media cancel denied", ErrPolicyDenied)
	}
	if r.cancel != nil {
		r.cancel()
		return true, nil
	}
	return false, nil
}

// CloseByGrant cancels any active media render bound to grantID.
func (m *MediaManager) CloseByGrant(grantID string) {
	if grantID == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.renders {
		if r.grantID == grantID && r.cancel != nil {
			r.cancel()
		}
	}
}

// ArtifactPath returns the finalized, decode- and digest-verified artifact path if not quarantined.
func (m *MediaManager) ArtifactPath(projectID, renderID string) (string, MediaRenderRecord, error) {
	m.mu.Lock()
	r, ok := m.renders[renderID]
	var outPath string
	var rec MediaRenderRecord
	if ok {
		outPath = r.outPath
		rec = r.rec
	}
	m.mu.Unlock()
	if !ok || rec.ProjectID != projectID || rec.Quarantined || rec.Status != "succeeded" || !rec.DecodeVerified || outPath == "" || rec.SHA256 == "" {
		return "", MediaRenderRecord{}, ErrMediaNotFound
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		return "", MediaRenderRecord{}, ErrMediaNotFound
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != rec.SHA256 {
		return "", MediaRenderRecord{}, ErrMediaNotFound
	}
	return outPath, rec, nil
}

func verifyMediaMetadataAndDecode(ctx context.Context, ffProbe, fpProbe ToolProbe, outDir string, wantW, wantH int, rec *MediaRenderRecord) error {
	pCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(pCtx, fpProbe.BinaryPath,
		"-v", "error", "-show_entries", "stream=codec_name,width,height,r_frame_rate:format=duration",
		"-of", "json", sandboxd.SandboxOutputPath(outDir, "render.mp4"),
	)
	limits := sandboxd.DefaultRuntimeLimits()
	cmd.Env = buildSanitizedToolEnv(fpProbe, sandboxd.SandboxHomeDir(outDir), sandboxd.SandboxTmpDir(outDir), sandboxd.SandboxScratchRoot(outDir), limits.MemoryMB)
	var out bytes.Buffer
	cmd.Stdout = &out
	cleanup, err := sandboxd.PrepareIsolatedWorkload("ffprobe-"+rec.ID, outDir, cmd, sandboxd.SandboxOptions{
		ToolchainDir:     filepath.Dir(fpProbe.BinaryPath),
		ExtraReadPaths:   fpProbe.ReadOnlyPaths,
		TmpDir:           sandboxd.SandboxTmpDir(outDir),
		OutputBindDir:    outDir,
		ReadOnlyWorkDir:  true,
		TmpfsSizeBytes:   defaultActiveQuotaBytes,
		QuotaScratchDirs: sandboxQuotaDirs,
		IsolateNet:       true,
		Limits:           limits,
	})
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil || cmd.Run() != nil {
		return errors.New("ffprobe metadata verification failed")
	}
	var parsed struct {
		Streams []struct {
			CodecName string `json:"codec_name"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
			FPS       string `json:"r_frame_rate"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out.Bytes(), &parsed); err != nil || len(parsed.Streams) == 0 {
		return errors.New("ffprobe returned no valid video stream")
	}
	st := parsed.Streams[0]
	if st.CodecName == "" || st.Width != wantW || st.Height != wantH {
		return fmt.Errorf("ffprobe stream mismatch: got %s %dx%d, want %dx%d", st.CodecName, st.Width, st.Height, wantW, wantH)
	}
	rec.Codec = st.CodecName
	rec.Width = st.Width
	rec.Height = st.Height
	rec.FPS = st.FPS
	if d, dErr := strconv.ParseFloat(strings.TrimSpace(parsed.Format.Duration), 64); dErr == nil {
		rec.DurationSec = fmt.Sprintf("%.2fs", d)
	}

	dCmd := exec.CommandContext(pCtx, ffProbe.BinaryPath, "-v", "error", "-i", sandboxd.SandboxOutputPath(outDir, "render.mp4"), "-f", "null", "-")
	dCmd.Env = buildSanitizedToolEnv(ffProbe, sandboxd.SandboxHomeDir(outDir), sandboxd.SandboxTmpDir(outDir), sandboxd.SandboxScratchRoot(outDir), limits.MemoryMB)
	dClean, dErr := sandboxd.PrepareIsolatedWorkload("ffdec-"+rec.ID, outDir, dCmd, sandboxd.SandboxOptions{
		ToolchainDir:     filepath.Dir(ffProbe.BinaryPath),
		ExtraReadPaths:   ffProbe.ReadOnlyPaths,
		TmpDir:           sandboxd.SandboxTmpDir(outDir),
		OutputBindDir:    outDir,
		ReadOnlyWorkDir:  true,
		TmpfsSizeBytes:   defaultActiveQuotaBytes,
		QuotaScratchDirs: sandboxQuotaDirs,
		IsolateNet:       true,
		Limits:           limits,
	})
	if dClean != nil {
		defer dClean()
	}
	if dErr != nil || dCmd.Run() != nil {
		return errors.New("ffmpeg decode verification failed")
	}
	return nil
}

func clampInt(val, minV, maxV, def int) int {
	if val <= 0 {
		return def
	}
	if val < minV {
		return minV
	}
	if val > maxV {
		return maxV
	}
	return val
}
