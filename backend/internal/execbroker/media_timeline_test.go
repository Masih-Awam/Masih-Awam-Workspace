package execbroker

import (
	"context"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
)

func TestMediaTimelineValidationAndWebVTTSafety(t *testing.T) {
	valid := MediaTimeline{
		SchemaVersion: 1,
		Title:         "Demo Subtitles",
		Language:      "id",
		Cues: []TimelineCue{
			{ID: "c1", StartSec: 0, EndSec: 1.5, Text: "Halo dunia & teman"},
			{ID: "c2", StartSec: 1.5, EndSec: 3.25, Text: "Baris kedua"},
		},
	}
	if err := ValidateMediaTimeline(valid); err != nil {
		t.Fatalf("ValidateMediaTimeline valid failed: %v", err)
	}

	vtt := FormatWebVTT(valid)
	if !strings.HasPrefix(vtt, "WEBVTT\nLanguage: id\n\n") {
		t.Fatalf("unexpected WebVTT header: %q", vtt)
	}
	if !strings.Contains(vtt, "Halo dunia &amp; teman") {
		t.Fatalf("expected HTML/entity escaping in WebVTT, got %q", vtt)
	}

	cases := []struct {
		name string
		tl   MediaTimeline
	}{
		{
			name: "overlapping cues",
			tl: MediaTimeline{
				SchemaVersion: 1,
				Language:      "id",
				Cues: []TimelineCue{
					{ID: "c1", StartSec: 0, EndSec: 2.0, Text: "First"},
					{ID: "c2", StartSec: 1.5, EndSec: 3.0, Text: "Overlap"},
				},
			},
		},
		{
			name: "out of order cues",
			tl: MediaTimeline{
				SchemaVersion: 1,
				Language:      "id",
				Cues: []TimelineCue{
					{ID: "c1", StartSec: 2.0, EndSec: 3.0, Text: "Later"},
					{ID: "c2", StartSec: 0.5, EndSec: 1.5, Text: "Earlier"},
				},
			},
		},
		{
			name: "inverted interval",
			tl: MediaTimeline{
				SchemaVersion: 1,
				Language:      "en",
				Cues:          []TimelineCue{{ID: "c1", StartSec: 2.0, EndSec: 1.0, Text: "Bad"}},
			},
		},
		{
			name: "script injection",
			tl: MediaTimeline{
				SchemaVersion: 1,
				Language:      "en",
				Cues:          []TimelineCue{{ID: "c1", StartSec: 0, EndSec: 1.0, Text: "<script>alert(1)</script>"}},
			},
		},
		{
			name: "inline event handler",
			tl: MediaTimeline{
				SchemaVersion: 1,
				Language:      "en",
				Cues:          []TimelineCue{{ID: "c1", StartSec: 0, EndSec: 1.0, Text: "<img onerror=alert(1)>"}},
			},
		},
	}

	for _, tc := range cases {
		if err := ValidateMediaTimeline(tc.tl); err == nil {
			t.Fatalf("%s: expected ValidateMediaTimeline error", tc.name)
		}
	}
}

func TestResolveTimelinePath(t *testing.T) {
	ctx := context.Background()
	src := sourcefiles.NewService(t.TempDir(), nil)
	projID := "tl-path"
	if _, err := src.ApplyChangeset(ctx, projID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 0,
		Message:          "init",
		Author:           "owner",
		Source:           "test",
		Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "README.md", Content: "hi"}},
	}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if got := ResolveTimelinePath(ctx, src, projID); got != "media.timeline.json" {
		t.Fatalf("expected default media.timeline.json, got %q", got)
	}

	_, err := src.ApplyChangeset(ctx, projID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 1,
		Message:          "set custom timelinePath",
		Author:           "owner",
		Source:           "test",
		Ops: []sourcefiles.ChangeOp{
			{
				Op:      "upsert",
				Path:    "mawam.workspace.json",
				Content: `{"schemaVersion":1,"workloadKind":"media","timelinePath":"captions/subtitles.json"}`,
			},
		},
	})
	if err != nil {
		t.Fatalf("ApplyChangeset: %v", err)
	}
	if got := ResolveTimelinePath(ctx, src, projID); got != "captions/subtitles.json" {
		t.Fatalf("expected captions/subtitles.json, got %q", got)
	}
}
