package execbroker

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	defaultMaxArtifactBytes       int64 = 64 * 1024 * 1024
	hardCapArtifactBytes          int64 = 256 * 1024 * 1024
	defaultMaxProjectQuotaBytes   int64 = 256 * 1024 * 1024
	defaultMaxArtifactsPerProject       = 50
	defaultMaxOutputsPerTarget          = 16
	defaultMaxMediaDurationSec          = 300
	defaultMaxMediaWidth                = 3840
	defaultMaxMediaHeight               = 2160
	defaultMaxMediaFPS                  = 60
)

var (
	ErrArtifactNotFound      = errors.New("artifact not found")
	ErrArtifactInvalid       = errors.New("artifact failed format or decode validation")
	ErrArtifactQuotaExceeded = errors.New("artifact storage quota exceeded")
	ErrArtifactPathRejected  = errors.New("artifact output path is invalid or unsafe")
	ErrArtifactOutputMissing = errors.New("declared Makefile artifact output was not produced")
)

// ArtifactPolicy defines bounded, operator-configurable limits for artifact collection and media validation.
type ArtifactPolicy struct {
	MaxArtifactBytes       int64 `json:"maxArtifactBytes"`
	MaxProjectQuotaBytes   int64 `json:"maxProjectQuotaBytes"`
	MaxArtifactsPerProject int   `json:"maxArtifactsPerProject"`
	MaxOutputsPerTarget    int   `json:"maxOutputsPerTarget"`
	MaxMediaDurationSec    int   `json:"maxMediaDurationSec"`
	MaxMediaWidth          int   `json:"maxMediaWidth"`
	MaxMediaHeight         int   `json:"maxMediaHeight"`
	MaxMediaFPS            int   `json:"maxMediaFps"`
}

// DefaultArtifactPolicy returns the active operator artifact policy, honoring bounded env overrides.
func DefaultArtifactPolicy() ArtifactPolicy {
	maxArtifact := envBoundedInt64("MAWAM_ARTIFACT_MAX_BYTES", defaultMaxArtifactBytes, 1024*1024, hardCapArtifactBytes)
	maxQuota := envBoundedInt64("MAWAM_ARTIFACT_PROJECT_QUOTA_BYTES", defaultMaxProjectQuotaBytes, maxArtifact, 2*1024*1024*1024)
	maxDuration := int(envBoundedInt64("MAWAM_ARTIFACT_MAX_DURATION_SEC", defaultMaxMediaDurationSec, 1, 1800))
	return ArtifactPolicy{
		MaxArtifactBytes:       maxArtifact,
		MaxProjectQuotaBytes:   maxQuota,
		MaxArtifactsPerProject: defaultMaxArtifactsPerProject,
		MaxOutputsPerTarget:    defaultMaxOutputsPerTarget,
		MaxMediaDurationSec:    maxDuration,
		MaxMediaWidth:          defaultMaxMediaWidth,
		MaxMediaHeight:         defaultMaxMediaHeight,
		MaxMediaFPS:            defaultMaxMediaFPS,
	}
}

func envBoundedInt64(key string, def, minV, maxV int64) int64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return def
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return def
	}
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

// DeclaredArtifactOutput declares one bounded relative file produced by a Makefile target.
type DeclaredArtifactOutput struct {
	Path     string `json:"path"`
	Label    string `json:"label,omitempty"`
	Optional bool   `json:"optional,omitempty"`
}

// DeclaredArtifactTarget describes a Makefile target and its declared artifact outputs.
type DeclaredArtifactTarget struct {
	Name        string                   `json:"name"`
	Title       string                   `json:"title,omitempty"`
	Description string                   `json:"description,omitempty"`
	Outputs     []DeclaredArtifactOutput `json:"outputs"`
}

// ArtifactWorkloadSpec summarizes declared artifact targets and active policy for a project.
type ArtifactWorkloadSpec struct {
	Targets []DeclaredArtifactTarget `json:"targets"`
	Policy  ArtifactPolicy           `json:"policy"`
}

// ArtifactMetadata holds validated, type-specific metadata extracted from the artifact file.
type ArtifactMetadata struct {
	VideoCodec     string  `json:"videoCodec,omitempty"`
	AudioCodec     string  `json:"audioCodec,omitempty"`
	HasVideo       bool    `json:"hasVideo,omitempty"`
	HasAudio       bool    `json:"hasAudio,omitempty"`
	Width          int     `json:"width,omitempty"`
	Height         int     `json:"height,omitempty"`
	FPS            string  `json:"fps,omitempty"`
	DurationSec    float64 `json:"durationSec,omitempty"`
	SampleRate     int     `json:"sampleRate,omitempty"`
	Channels       int     `json:"channels,omitempty"`
	BitRate        int64   `json:"bitRate,omitempty"`
	DecodeVerified bool    `json:"decodeVerified,omitempty"`
	PageCount      int     `json:"pageCount,omitempty"`
	MeshCount      int     `json:"meshCount,omitempty"`
	NodeCount      int     `json:"nodeCount,omitempty"`
	Warning        string  `json:"warning,omitempty"`
}

// ArtifactRecord is a durable, revision-pinned, server-validated artifact entry.
type ArtifactRecord struct {
	ID                string           `json:"id"`
	ProjectID         string           `json:"projectId"`
	Revision          int64            `json:"revision"`
	TreeDigest        string           `json:"treeDigest"`
	JobID             string           `json:"jobId"`
	TaskID            string           `json:"taskId"`
	DeclaredPath      string           `json:"declaredPath"`
	Label             string           `json:"label,omitempty"`
	Filename          string           `json:"filename"`
	Category          string           `json:"category"`   // "video" | "audio" | "image" | "model3d" | "document" | "binary"
	ViewerKind        string           `json:"viewerKind"` // "video" | "audio" | "image" | "svg" | "model3d" | "pdf" | "download"
	MediaType         string           `json:"mediaType"`
	SizeBytes         int64            `json:"sizeBytes"`
	SHA256            string           `json:"sha256"`
	Status            string           `json:"status"`     // "ready" | "invalid" | "quarantined"
	Provenance        string           `json:"provenance"` // "WORKSPACE_SANDBOX_DEV" | "UNTRUSTED_QUARANTINED"
	TrustedForPublish bool             `json:"trustedForPublish"`
	Quarantined       bool             `json:"quarantined"`
	Stale             bool             `json:"stale"`
	LatestRevision    int64            `json:"latestRevision,omitempty"`
	Metadata          ArtifactMetadata `json:"metadata"`
	Actor             string           `json:"actor"`
	CreatedAt         time.Time        `json:"createdAt"`
	ContentURL        string           `json:"contentUrl,omitempty"`
	DownloadURL       string           `json:"downloadUrl,omitempty"`
	Error             string           `json:"error,omitempty"`
}

// ValidateDeclaredOutputPath normalizes and validates a declared relative artifact output path.
func ValidateDeclaredOutputPath(p string) (string, error) {
	if strings.ContainsRune(p, '\x00') || strings.ContainsRune(p, '\\') {
		return "", ErrArtifactPathRejected
	}
	trimmed := strings.TrimSpace(p)
	if trimmed == "" || strings.HasPrefix(trimmed, "/") || filepath.IsAbs(trimmed) {
		return "", ErrArtifactPathRejected
	}
	if strings.ContainsAny(trimmed, "*?[") {
		return "", ErrArtifactPathRejected
	}
	clean := filepath.ToSlash(filepath.Clean(trimmed))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", ErrArtifactPathRejected
	}
	for _, seg := range strings.Split(clean, "/") {
		if seg == "" || seg == "." || seg == ".." || seg == ".git" || seg == "node_modules" {
			return "", ErrArtifactPathRejected
		}
	}
	return clean, nil
}
