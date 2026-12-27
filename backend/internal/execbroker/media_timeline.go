package execbroker

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path"
	"regexp"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

const (
	maxTimelineScenes   = 64
	maxTimelineCues     = 500
	cueOverlapTolerance = 1e-6
)

var (
	ErrInvalidTimeline = errors.New("invalid media.timeline.json")
	timelineIDRe       = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$`)
	inlineHandlerRe    = regexp.MustCompile(`(?i)\bon[a-z]+\s*=`)
)

// TimelineScene defines an optional scene marker in a media project timeline.
type TimelineScene struct {
	ID                    string  `json:"id"`
	Title                 string  `json:"title"`
	StartSec              float64 `json:"startSec"`
	EndSec                float64 `json:"endSec"`
	MinDurationSec        float64 `json:"minDurationSec,omitempty"`
	Transition            string  `json:"transition,omitempty"`
	TransitionDurationSec float64 `json:"transitionDurationSec,omitempty"`
	Locked                bool    `json:"locked,omitempty"`
	AccentColor           string  `json:"accentColor,omitempty"`
}

// TimelineCue defines one manual subtitle cue.
type TimelineCue struct {
	ID       string  `json:"id"`
	SceneID  string  `json:"sceneId,omitempty"`
	StartSec float64 `json:"startSec"`
	EndSec   float64 `json:"endSec"`
	Text     string  `json:"text"`
}

// MediaTimeline is the canonical, revision-bound editable subtitle timeline contract.
type MediaTimeline struct {
	SchemaVersion int             `json:"schemaVersion"`
	Title         string          `json:"title,omitempty"`
	Language      string          `json:"language"`
	FPS           int             `json:"fps,omitempty"`
	Width         int             `json:"width,omitempty"`
	Height        int             `json:"height,omitempty"`
	Scenes        []TimelineScene `json:"scenes,omitempty"`
	Cues          []TimelineCue   `json:"cues"`
}

// ResolveTimelinePath returns the declared manifest timelinePath when valid and relative, else media.timeline.json.
func ResolveTimelinePath(ctx context.Context, store *sourcefiles.Service, projectID string) string {
	const fallback = "media.timeline.json"
	if store == nil {
		return fallback
	}
	desc, err := DescribeWorkload(ctx, store, projectID)
	if err != nil || strings.TrimSpace(desc.TimelinePath) == "" {
		return fallback
	}
	cleaned := path.Clean(strings.TrimSpace(strings.ReplaceAll(desc.TimelinePath, "\\", "/")))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "/") || strings.HasPrefix(cleaned, "../") {
		return fallback
	}
	return cleaned
}

func isFiniteNonNeg(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0
}

func isSafeSubtitleText(s string) bool {
	if strings.Contains(s, "-->") {
		return false
	}
	low := strings.ToLower(s)
	if strings.Contains(low, "<script") || strings.Contains(low, "javascript:") || inlineHandlerRe.MatchString(low) {
		return false
	}
	return true
}

// ValidateMediaTimeline validates timeline structure, intervals, ordering, non-overlap, IDs, and subtitle safety.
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
		if !timelineIDRe.MatchString(sc.ID) {
			return fmt.Errorf("%w: invalid scene id %q", ErrInvalidTimeline, sc.ID)
		}
		if sceneIDs[sc.ID] {
			return fmt.Errorf("%w: duplicate scene id %q", ErrInvalidTimeline, sc.ID)
		}
		sceneIDs[sc.ID] = true
		if !isFiniteNonNeg(sc.StartSec) || !isFiniteNonNeg(sc.EndSec) || sc.EndSec <= sc.StartSec {
			return fmt.Errorf("%w: invalid interval on scene %q", ErrInvalidTimeline, sc.ID)
		}
	}

	cueIDs := make(map[string]bool, len(tl.Cues))
	for i, cue := range tl.Cues {
		if !timelineIDRe.MatchString(cue.ID) {
			return fmt.Errorf("%w: invalid cue id %q", ErrInvalidTimeline, cue.ID)
		}
		if cueIDs[cue.ID] {
			return fmt.Errorf("%w: duplicate cue id %q", ErrInvalidTimeline, cue.ID)
		}
		cueIDs[cue.ID] = true
		if !isFiniteNonNeg(cue.StartSec) || !isFiniteNonNeg(cue.EndSec) || cue.EndSec <= cue.StartSec {
			return fmt.Errorf("%w: invalid interval on cue %q", ErrInvalidTimeline, cue.ID)
		}
		if strings.TrimSpace(cue.Text) == "" {
			return fmt.Errorf("%w: cue %q has empty text", ErrInvalidTimeline, cue.ID)
		}
		if !isSafeSubtitleText(cue.Text) {
			return fmt.Errorf("%w: cue %q contains disallowed script or WebVTT separator", ErrInvalidTimeline, cue.ID)
		}
		if i > 0 {
			prev := tl.Cues[i-1]
			if cue.StartSec+cueOverlapTolerance < prev.StartSec {
				return fmt.Errorf("%w: cue %q (%.3fs) is out of order before %q (%.3fs)", ErrInvalidTimeline, cue.ID, cue.StartSec, prev.ID, prev.StartSec)
			}
			if prev.EndSec > cue.StartSec+cueOverlapTolerance {
				return fmt.Errorf("%w: cue %q (%.3fs–%.3fs) overlaps cue %q (%.3fs–%.3fs)", ErrInvalidTimeline, prev.ID, prev.StartSec, prev.EndSec, cue.ID, cue.StartSec, cue.EndSec)
			}
		}
	}
	return nil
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

func escapeVTTCueText(text string) string {
	s := strings.ReplaceAll(text, "\r\n", "\n")
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "-->", "--&gt;")
	return s
}

// FormatWebVTT serializes cues into a valid UTF-8 WebVTT document.
func FormatWebVTT(tl MediaTimeline) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n")
	if lang := strings.TrimSpace(tl.Language); lang != "" {
		b.WriteString("Language: ")
		b.WriteString(lang)
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	for i, c := range tl.Cues {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, formatVTTTimestamp(c.StartSec), formatVTTTimestamp(c.EndSec), escapeVTTCueText(c.Text))
	}
	return b.String()
}
