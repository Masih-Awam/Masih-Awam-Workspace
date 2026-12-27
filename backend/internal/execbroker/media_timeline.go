package execbroker

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

const (
	maxTimelineScenes = 64
	maxTimelineCues   = 500
)

var (
	ErrInvalidTimeline = errors.New("invalid media.timeline.json")
	timelineIDRe       = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$`)
)

// TimelineVoiceoverRef binds a committed media.timeline.json to an immutable validated MediaInputAsset.
type TimelineVoiceoverRef struct {
	InputAssetID string  `json:"inputAssetId"`
	SHA256       string  `json:"sha256"`
	Filename     string  `json:"filename,omitempty"`
	DurationSec  float64 `json:"durationSec"`
	AcceptedAt   string  `json:"acceptedAt,omitempty"`
}

// TimelineScene defines one visual scene in an editable motion project.
type TimelineScene struct {
	ID                    string  `json:"id"`
	Title                 string  `json:"title"`
	StartSec              float64 `json:"startSec"`
	EndSec                float64 `json:"endSec"`
	MinDurationSec        float64 `json:"minDurationSec,omitempty"`
	Transition            string  `json:"transition,omitempty"` // "cut" | "crossfade" | "slide"
	TransitionDurationSec float64 `json:"transitionDurationSec,omitempty"`
	Locked                bool    `json:"locked,omitempty"`
	AccentColor           string  `json:"accentColor,omitempty"`
}

// TimelineCue defines one subtitle/narration cue mapped to a scene.
type TimelineCue struct {
	ID       string  `json:"id"`
	SceneID  string  `json:"sceneId"`
	StartSec float64 `json:"startSec"`
	EndSec   float64 `json:"endSec"`
	Text     string  `json:"text"`
}

// TimelineConflict reports a non-silent constraint conflict during audio-driven retiming.
type TimelineConflict struct {
	Code    string `json:"code"`
	SceneID string `json:"sceneId,omitempty"`
	CueID   string `json:"cueId,omitempty"`
	Message string `json:"message"`
}

// MediaTimeline is the canonical, revision-bound editable narration/subtitle/scene contract.
type MediaTimeline struct {
	SchemaVersion   int                   `json:"schemaVersion"`
	Title           string                `json:"title,omitempty"`
	Language        string                `json:"language"`
	FPS             int                   `json:"fps"`
	Width           int                   `json:"width"`
	Height          int                   `json:"height"`
	TimingAuthority string                `json:"timingAuthority"` // "narration_audio" | "manual"
	BurnSubtitles   bool                  `json:"burnSubtitles,omitempty"`
	Voiceover       *TimelineVoiceoverRef `json:"voiceover,omitempty"`
	Scenes          []TimelineScene       `json:"scenes"`
	Cues            []TimelineCue         `json:"cues"`
}

// MediaInputCapabilityStatus reports truthful host availability of optional alignment/TTS engines.
type MediaInputCapabilityStatus struct {
	Supported bool   `json:"supported"`
	Status    string `json:"status"` // "supported" | "unavailable" | "blocked"
	Engine    string `json:"engine,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// MediaInputCapabilities describes available Phase 2 recording, alignment, and TTS capabilities.
type MediaInputCapabilities struct {
	Recording      MediaInputCapabilityStatus `json:"recording"`
	ManualTiming   MediaInputCapabilityStatus `json:"manualTiming"`
	ForcedAlign    MediaInputCapabilityStatus `json:"forcedAlignment"`
	TTS            MediaInputCapabilityStatus `json:"tts"`
	MaxInputBytes  int64                      `json:"maxInputBytes"`
	MaxDurationSec int                        `json:"maxDurationSec"`
}

// DiscoverMediaInputCapabilities probes host binaries for optional alignment and TTS engines without fabricating availability.
func DiscoverMediaInputCapabilities() MediaInputCapabilities {
	caps := MediaInputCapabilities{
		Recording: MediaInputCapabilityStatus{
			Supported: true,
			Status:    StatusSupported,
			Engine:    "browser_mediarecorder",
		},
		ManualTiming: MediaInputCapabilityStatus{
			Supported: true,
			Status:    StatusSupported,
			Engine:    "studio_timeline",
		},
		ForcedAlign: MediaInputCapabilityStatus{
			Supported: false,
			Status:    StatusUnavailable,
			Reason:    "No authorized forced-alignment engine (whisper/whisper-cli/vosk) is installed on this host; use manual cue timing.",
		},
		TTS: MediaInputCapabilityStatus{
			Supported: false,
			Status:    StatusUnavailable,
			Reason:    "No authorized local TTS engine (piper/espeak-ng/espeak) is installed on this host; record or import audio instead.",
		},
		MaxInputBytes:  defaultMaxArtifactBytes,
		MaxDurationSec: defaultMaxMediaDurationSec,
	}

	for _, name := range []string{"whisper", "whisper-cli", "vosk"} {
		if p := probeBinary(name, "audio", "toolchain", nil, "", "--version"); p.Status == StatusSupported {
			caps.ForcedAlign = MediaInputCapabilityStatus{
				Supported: true,
				Status:    StatusSupported,
				Engine:    name,
			}
			break
		}
	}
	for _, name := range []string{"piper", "espeak-ng", "espeak"} {
		if p := probeBinary(name, "audio", "toolchain", nil, "", "--version"); p.Status == StatusSupported {
			caps.TTS = MediaInputCapabilityStatus{
				Supported: true,
				Status:    StatusSupported,
				Engine:    name,
			}
			break
		}
	}
	return caps
}

func isFiniteNonNeg(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0
}

func isSafeSubtitleText(s string) bool {
	if strings.Contains(s, "-->") {
		return false
	}
	low := strings.ToLower(s)
	if strings.Contains(low, "<script") || strings.Contains(low, "javascript:") {
		return false
	}
	return true
}

// ValidateMediaTimeline validates timeline structure, intervals, IDs, and subtitle safety.
func ValidateMediaTimeline(tl MediaTimeline) error {
	if tl.SchemaVersion != 0 && tl.SchemaVersion != 1 {
		return fmt.Errorf("%w: unsupported schemaVersion %d", ErrInvalidTimeline, tl.SchemaVersion)
	}
	if len(tl.Scenes) > maxTimelineScenes {
		return fmt.Errorf("%w: too many scenes (%d > %d)", ErrInvalidTimeline, len(tl.Scenes), maxTimelineScenes)
	}
	if len(tl.Cues) > maxTimelineCues {
		return fmt.Errorf("%w: too many cues (%d > %d)", ErrInvalidTimeline, len(tl.Cues), maxTimelineCues)
	}
	sceneIDs := make(map[string]bool, len(tl.Scenes))
	for _, sc := range tl.Scenes {
		if !timelineIDRe.MatchString(sc.ID) || sceneIDs[sc.ID] {
			return fmt.Errorf("%w: invalid or duplicate scene id %q", ErrInvalidTimeline, sc.ID)
		}
		sceneIDs[sc.ID] = true
		if !isFiniteNonNeg(sc.StartSec) || !isFiniteNonNeg(sc.EndSec) || sc.EndSec <= sc.StartSec {
			return fmt.Errorf("%w: invalid interval on scene %q", ErrInvalidTimeline, sc.ID)
		}
		if sc.MinDurationSec < 0 || math.IsNaN(sc.MinDurationSec) || sc.TransitionDurationSec < 0 || math.IsNaN(sc.TransitionDurationSec) {
			return fmt.Errorf("%w: invalid duration constraint on scene %q", ErrInvalidTimeline, sc.ID)
		}
	}
	cueIDs := make(map[string]bool, len(tl.Cues))
	for _, c := range tl.Cues {
		if !timelineIDRe.MatchString(c.ID) || cueIDs[c.ID] {
			return fmt.Errorf("%w: invalid or duplicate cue id %q", ErrInvalidTimeline, c.ID)
		}
		cueIDs[c.ID] = true
		if c.SceneID != "" && len(sceneIDs) > 0 && !sceneIDs[c.SceneID] {
			return fmt.Errorf("%w: cue %q references unknown scene %q", ErrInvalidTimeline, c.ID, c.SceneID)
		}
		if !isFiniteNonNeg(c.StartSec) || !isFiniteNonNeg(c.EndSec) || c.EndSec <= c.StartSec {
			return fmt.Errorf("%w: invalid interval on cue %q", ErrInvalidTimeline, c.ID)
		}
		if !isSafeSubtitleText(c.Text) {
			return fmt.Errorf("%w: unsafe subtitle text in cue %q", ErrInvalidTimeline, c.ID)
		}
	}
	return nil
}

func roundToFrame(sec float64, fps int) float64 {
	if fps <= 0 {
		fps = 24
	}
	return math.Round(sec*float64(fps)) / float64(fps)
}

// RetimeScenesFromCues recomputes contiguous scene boundaries from cue timings and accepted voiceover duration,
// preserving locked scenes, MinDurationSec, and transition constraints while reporting conflicts.
func RetimeScenesFromCues(tl MediaTimeline) (MediaTimeline, []TimelineConflict) {
	out := tl
	out.Scenes = append([]TimelineScene(nil), tl.Scenes...)
	out.Cues = append([]TimelineCue(nil), tl.Cues...)
	fps := out.FPS
	if fps <= 0 {
		fps = 24
		out.FPS = fps
	}

	var conflicts []TimelineConflict
	if len(out.Scenes) == 0 {
		return out, conflicts
	}

	cueMaxEnd := 0.0
	sceneEndByCue := make(map[string]float64, len(out.Scenes))
	for _, c := range out.Cues {
		if c.EndSec > cueMaxEnd {
			cueMaxEnd = c.EndSec
		}
		if c.SceneID != "" && c.EndSec > sceneEndByCue[c.SceneID] {
			sceneEndByCue[c.SceneID] = c.EndSec
		}
	}

	targetTotal := cueMaxEnd
	if out.Voiceover != nil && out.Voiceover.DurationSec > targetTotal {
		targetTotal = out.Voiceover.DurationSec
	}
	targetTotal = roundToFrame(targetTotal, fps)

	cursor := 0.0
	for i := range out.Scenes {
		sc := &out.Scenes[i]
		origDur := sc.EndSec - sc.StartSec
		if origDur <= 0 {
			origDur = 1.0
		}
		desiredDur := origDur
		if sc.Locked {
			if cueEnd, ok := sceneEndByCue[sc.ID]; ok && cueEnd > cursor+origDur {
				conflicts = append(conflicts, TimelineConflict{
					Code:    "locked_scene_overflow",
					SceneID: sc.ID,
					Message: fmt.Sprintf("Locked scene %q (%.2fs) is shorter than mapped cue end (%.2fs).", sc.Title, origDur, cueEnd),
				})
			}
		} else {
			if i == len(out.Scenes)-1 && targetTotal > cursor {
				desiredDur = targetTotal - cursor
			} else if cueEnd, ok := sceneEndByCue[sc.ID]; ok && cueEnd > cursor {
				desiredDur = cueEnd - cursor
			}
			minDur := math.Max(sc.MinDurationSec, sc.TransitionDurationSec)
			if minDur > 0 && desiredDur < minDur {
				conflicts = append(conflicts, TimelineConflict{
					Code:    "min_duration_clamped",
					SceneID: sc.ID,
					Message: fmt.Sprintf("Scene %q clamped to minimum %.2fs (requested %.2fs).", sc.Title, minDur, desiredDur),
				})
				desiredDur = minDur
			}
		}
		sc.StartSec = roundToFrame(cursor, fps)
		cursor = roundToFrame(cursor+desiredDur, fps)
		sc.EndSec = cursor
	}

	if out.Voiceover != nil && out.Voiceover.DurationSec > cursor+1.0/float64(fps) {
		conflicts = append(conflicts, TimelineConflict{
			Code:    "audio_exceeds_locked_timeline",
			Message: fmt.Sprintf("Accepted voiceover (%.2fs) exceeds timeline end (%.2fs) due to locked scenes.", out.Voiceover.DurationSec, cursor),
		})
	}
	return out, conflicts
}

// FormatWebVTT formats cues into a safe, UTF-8 W3C WebVTT document.
func FormatWebVTT(cues []TimelineCue, lang string) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n")
	if strings.TrimSpace(lang) != "" {
		b.WriteString("Language: ")
		b.WriteString(strings.TrimSpace(lang))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	for i, c := range cues {
		b.WriteString(fmt.Sprintf("%d\n", i+1))
		b.WriteString(formatVTTTimestamp(c.StartSec))
		b.WriteString(" --> ")
		b.WriteString(formatVTTTimestamp(c.EndSec))
		b.WriteString("\n")
		b.WriteString(escapeWebVTTText(c.Text))
		b.WriteString("\n\n")
	}
	return b.String()
}

func formatVTTTimestamp(sec float64) string {
	if sec < 0 || math.IsNaN(sec) || math.IsInf(sec, 0) {
		sec = 0
	}
	totalMs := int64(math.Round(sec * 1000))
	ms := totalMs % 1000
	totalSec := totalMs / 1000
	s := totalSec % 60
	totalMin := totalSec / 60
	m := totalMin % 60
	h := totalMin / 60
	return fmt.Sprintf("%02d:%02d:%02d.%03d", h, m, s, ms)
}

func escapeWebVTTText(raw string) string {
	s := strings.ReplaceAll(raw, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "-->", "--&gt;")
	return s
}

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}
