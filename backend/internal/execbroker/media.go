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
	maxMediaDurationSec = 15
	maxMediaWidth       = 1280
	maxMediaHeight      = 720
	maxMediaFPS         = 30
	maxMediaArtifactB   = 16 * 1024 * 1024
)

var ErrMediaNotFound = errors.New("media render artifact not found")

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

// MediaRenderRecord captures bounded sandboxed media render output, ffprobe metadata, and provenance.
type MediaRenderRecord struct {
	ID          string     `json:"id"`
	ProjectID   string     `json:"projectId"`
	Revision    int64      `json:"revision"`
	TreeDigest  string     `json:"treeDigest"`
	Engine      string     `json:"engine"`
	Status      string     `json:"status"` // "running" | "succeeded" | "failed" | "canceled" | "quarantined"
	Provenance  string     `json:"provenance"`
	Quarantined bool       `json:"quarantined"`
	SHA256      string     `json:"sha256,omitempty"`
	SizeBytes   int64      `json:"sizeBytes,omitempty"`
	Codec       string     `json:"codec,omitempty"`
	Width       int        `json:"width,omitempty"`
	Height      int        `json:"height,omitempty"`
	FPS         string     `json:"fps,omitempty"`
	DurationSec string     `json:"durationSec,omitempty"`
	ArtifactURL string     `json:"artifactUrl,omitempty"`
	Error       string     `json:"error,omitempty"`
	StartedAt   time.Time  `json:"startedAt"`
	FinishedAt  *time.Time `json:"finishedAt,omitempty"`
}

type activeMediaRender struct {
	rec      MediaRenderRecord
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

	mu      sync.Mutex
	renders map[string]*activeMediaRender // keyed by renderID
	byProj  map[string][]string           // projectID -> renderIDs newest-last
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

// Render executes a bounded sandboxed FFmpeg render from media.spec.json and inspects the resulting MP4 with ffprobe.
func (m *MediaManager) Render(ctx context.Context, projectID, actorID, credID, grantID string, isOwner bool) (MediaRenderRecord, error) {
	spec, _, err := m.Describe(ctx, projectID)
	if err != nil {
		return MediaRenderRecord{}, err
	}
	if spec == nil {
		return MediaRenderRecord{}, errors.New("media.spec.json is required for media rendering")
	}
	if strings.ToLower(strings.TrimSpace(spec.Engine)) == "native_cpp" {
		return MediaRenderRecord{}, fmt.Errorf("%w: native_cpp media SDK rendering is BLOCKED pending host SDK provisioning and license sign-off", ErrPolicyDenied)
	}
	w := clampInt(spec.Width, 64, maxMediaWidth, 640)
	h := clampInt(spec.Height, 64, maxMediaHeight, 360)
	fps := clampInt(spec.FPS, 1, maxMediaFPS, 24)
	dur := clampInt(spec.DurationSec, 1, maxMediaDurationSec, 2)
	pattern := "testsrc2"
	if spec.Pattern == "smptebars" || spec.Pattern == "color" {
		pattern = spec.Pattern
	}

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
		return MediaRenderRecord{}, err
	}
	rev, digest, err := checkoutToWorkDir(ctx, m.src, projectID, workDir)
	if err != nil {
		return MediaRenderRecord{}, err
	}

	m.mu.Lock()
	gs := m.grants
	m.mu.Unlock()
	var lease *AdmissionLease
	gid := strings.TrimSpace(grantID)
	if !isOwner || gid != "" {
		if gs == nil {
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
			return MediaRenderRecord{}, err
		}
		gid = lease.Grant.ID
	}

	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var leaseRel func()
	if lease != nil {
		var bErr error
		leaseRel, bErr = lease.BindCancel(cancel)
		if bErr != nil {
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
		Status:     "running",
		Provenance: ProvenanceWorkspaceSandboxDev,
		StartedAt:  time.Now().UTC(),
	}
	active := &activeMediaRender{rec: rec, outPath: outFile, grantID: gid, cancel: cancel, leaseRel: leaseRel}
	m.mu.Lock()
	m.renders[renderID] = active
	m.byProj[projectID] = append(m.byProj[projectID], renderID)
	m.mu.Unlock()

	srcExpr := fmt.Sprintf("%s=size=%dx%d:rate=%d:duration=%d", pattern, w, h, fps, dur)
	cmd := exec.CommandContext(runCtx, ffProbe.BinaryPath,
		"-y", "-f", "lavfi", "-i", srcExpr,
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-movflags", "+faststart",
		"/sandbox-out/render.mp4",
	)
	cmd.Dir = workDir
	limits := sandboxd.DefaultRuntimeLimits()
	cmd.Env = buildSanitizedToolEnv(ffProbe, "/sandbox-rw/home", "/sandbox-rw/tmp", "/sandbox-rw", limits.MemoryMB)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	cleanup, err := sandboxd.PrepareIsolatedWorkload("media-"+renderID, workDir, cmd, sandboxd.SandboxOptions{
		ToolchainDir:     filepath.Dir(ffProbe.BinaryPath),
		ExtraReadPaths:   ffProbe.ReadOnlyPaths,
		TmpDir:           "/sandbox-rw/tmp",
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
		m.saveRecord(active, rec)
		return rec, err
	}

	raw, rErr := os.ReadFile(outFile)
	if rErr != nil {
		rec.Status = "failed"
		rec.Error = rErr.Error()
		m.saveRecord(active, rec)
		return rec, rErr
	}
	if int64(len(raw)) > maxMediaArtifactB {
		rec.Status = "failed"
		rec.Error = "rendered artifact exceeded 16 MiB cap"
		m.saveRecord(active, rec)
		return rec, errors.New(rec.Error)
	}
	sum := sha256.Sum256(raw)
	rec.SHA256 = hex.EncodeToString(sum[:])
	rec.SizeBytes = int64(len(raw))
	rec.ArtifactURL = "/api/v1/projects/" + projectID + "/ide/media/artifact/" + renderID
	probeMediaFile(ctx, fpProbe, outDir, outFile, &rec)
	rec.Status = "succeeded"
	m.saveRecord(active, rec)
	return rec, nil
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
		Status:      "quarantined",
		Provenance:  "UNTRUSTED_QUARANTINED",
		Quarantined: true,
		SHA256:      hex.EncodeToString(sum[:]),
		SizeBytes:   int64(len(data)),
		Error:       fmt.Sprintf("external artifact %q quarantined; never executed or promoted", filepath.Base(name)),
		StartedAt:   now,
		FinishedAt:  &now,
	}
	m.mu.Lock()
	m.renders[rec.ID] = &activeMediaRender{rec: rec}
	m.byProj[projectID] = append(m.byProj[projectID], rec.ID)
	m.mu.Unlock()
	return rec
}

// Cancel cancels an in-flight render for projectID.
func (m *MediaManager) Cancel(projectID, renderID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.renders[renderID]; ok && r.rec.ProjectID == projectID && r.cancel != nil {
		r.cancel()
		return true
	}
	return false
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

// ArtifactPath returns the rendered file path if it belongs to projectID and is not quarantined.
func (m *MediaManager) ArtifactPath(projectID, renderID string) (string, MediaRenderRecord, error) {
	m.mu.Lock()
	r, ok := m.renders[renderID]
	m.mu.Unlock()
	if !ok || r.rec.ProjectID != projectID || r.rec.Quarantined || r.outPath == "" {
		return "", MediaRenderRecord{}, ErrMediaNotFound
	}
	return r.outPath, r.rec, nil
}

func probeMediaFile(ctx context.Context, fpProbe ToolProbe, outDir, _ string, rec *MediaRenderRecord) {
	pCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(pCtx, fpProbe.BinaryPath,
		"-v", "error", "-show_entries", "stream=codec_name,width,height,r_frame_rate:format=duration",
		"-of", "json", "/sandbox-out/render.mp4",
	)
	limits := sandboxd.DefaultRuntimeLimits()
	cmd.Env = buildSanitizedToolEnv(fpProbe, "/sandbox-rw/home", "/sandbox-rw/tmp", "/sandbox-rw", limits.MemoryMB)
	var out bytes.Buffer
	cmd.Stdout = &out
	cleanup, err := sandboxd.PrepareIsolatedWorkload("ffprobe-"+rec.ID, outDir, cmd, sandboxd.SandboxOptions{
		ToolchainDir:     filepath.Dir(fpProbe.BinaryPath),
		ExtraReadPaths:   fpProbe.ReadOnlyPaths,
		TmpDir:           "/sandbox-rw/tmp",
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
		return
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
	if json.Unmarshal(out.Bytes(), &parsed) == nil {
		if len(parsed.Streams) > 0 {
			rec.Codec = parsed.Streams[0].CodecName
			rec.Width = parsed.Streams[0].Width
			rec.Height = parsed.Streams[0].Height
			rec.FPS = parsed.Streams[0].FPS
		}
		if d, dErr := strconv.ParseFloat(strings.TrimSpace(parsed.Format.Duration), 64); dErr == nil {
			rec.DurationSec = fmt.Sprintf("%.2fs", d)
		}
	}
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
