package execbroker

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func buildTestWAV(durationSec float64, sampleRate int) []byte {
	numSamples := int(durationSec * float64(sampleRate))
	dataLen := numSamples * 2
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+dataLen))
	b.WriteString("WAVEfmt ")
	_ = binary.Write(&b, binary.LittleEndian, uint32(16))
	_ = binary.Write(&b, binary.LittleEndian, uint16(1))
	_ = binary.Write(&b, binary.LittleEndian, uint16(1))
	_ = binary.Write(&b, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(&b, binary.LittleEndian, uint32(sampleRate*2))
	_ = binary.Write(&b, binary.LittleEndian, uint16(2))
	_ = binary.Write(&b, binary.LittleEndian, uint16(16))
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(dataLen))
	b.Write(make([]byte, dataLen))
	return b.Bytes()
}

func TestMediaTimelineRetimingAndWebVTTSafety(t *testing.T) {
	tl := MediaTimeline{
		SchemaVersion:   1,
		Title:           "Narasi Indonesia",
		Language:        "id",
		FPS:             24,
		Width:           320,
		Height:          180,
		TimingAuthority: "narration_audio",
		Voiceover:       &TimelineVoiceoverRef{InputAssetID: "mia-1", SHA256: "abc", DurationSec: 17.0},
		Scenes: []TimelineScene{
			{ID: "s1", Title: "Scene 1", StartSec: 0, EndSec: 4, MinDurationSec: 1},
			{ID: "s2", Title: "Scene 2", StartSec: 4, EndSec: 9, MinDurationSec: 1},
			{ID: "s3", Title: "Scene 3", StartSec: 9, EndSec: 15, MinDurationSec: 1},
		},
		Cues: []TimelineCue{
			{ID: "c1", SceneID: "s1", StartSec: 0, EndSec: 6.0, Text: "Selamat datang di studio <script> & aman"},
			{ID: "c2", SceneID: "s2", StartSec: 6.0, EndSec: 13.0, Text: "Adegan kedua mengikuti suara."},
			{ID: "c3", SceneID: "s3", StartSec: 13.0, EndSec: 17.0, Text: "Penutup narasi."},
		},
	}

	if err := ValidateMediaTimeline(tl); err == nil {
		t.Fatal("expected <script> in cue text rejected by ValidateMediaTimeline")
	}
	tl.Cues[0].Text = "Selamat datang di studio & aman > semua"
	if err := ValidateMediaTimeline(tl); err != nil {
		t.Fatalf("expected valid timeline, got %v", err)
	}

	retimed, conflicts := RetimeScenesFromCues(tl)
	if len(conflicts) != 0 {
		t.Fatalf("expected zero conflicts, got %+v", conflicts)
	}
	if retimed.Scenes[0].EndSec != 6 || retimed.Scenes[1].EndSec != 13 || retimed.Scenes[2].EndSec != 17 {
		t.Fatalf("expected 0/6/13/17s boundaries, got %+v", retimed.Scenes)
	}

	// Locked scene shorter than mapped cue surfaces conflict without overriding locked duration.
	tl.Scenes[0].Locked = true
	_, lockedConflicts := RetimeScenesFromCues(tl)
	if len(lockedConflicts) == 0 || lockedConflicts[0].Code != "locked_scene_overflow" {
		t.Fatalf("expected locked_scene_overflow conflict, got %+v", lockedConflicts)
	}

	vtt := FormatWebVTT(tl.Cues, "id")
	if !strings.HasPrefix(vtt, "WEBVTT\nLanguage: id\n") || !strings.Contains(vtt, "&amp; aman &gt; semua") {
		t.Fatalf("unexpected WebVTT output:\n%s", vtt)
	}
}

func TestPhase2AudioDrivenMotionRegenerationEndToEnd(t *testing.T) {
	caps := DiscoverCapabilities()
	if !caps.StrictReady {
		t.Skipf("strict OS sandbox unavailable: %s", caps.Sandbox.BlockedReason)
	}
	for _, tool := range []string{"make", "python3", "ffmpeg", "ffprobe"} {
		if caps.Toolchains[tool].Status != StatusSupported {
			t.Skipf("required tool %s unavailable", tool)
		}
	}
	if pinsJSON, err := BuildHostTrustedPinsJSON("make", "python3", "ffmpeg", "ffprobe"); err == nil && pinsJSON != "" {
		t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	}

	root := t.TempDir()
	src := sourcefiles.NewService(root, studio.NewEventBus())
	execRoot := filepath.Join(root, ".execbroker")
	broker := NewBroker(src, execRoot)
	reg := NewArtifactRegistry(src, execRoot, DefaultArtifactPolicy())
	mi := NewMediaInputStore(execRoot, DefaultArtifactPolicy())
	broker.SetArtifacts(reg)
	broker.SetMediaInputs(mi)

	ctx := context.Background()
	projID := "phase2-dub"

	// Upload a 4.0-second revised WAV voiceover.
	wavBytes := buildTestWAV(4.0, 16000)
	asset, err := mi.SaveAudio(ctx, projID, "owner", "revised-id.wav", bytes.NewReader(wavBytes))
	if err != nil {
		t.Fatalf("SaveAudio: %v", err)
	}
	if asset.DurationSec < 3.9 || asset.DurationSec > 4.1 {
		t.Fatalf("unexpected WAV duration: %.2f", asset.DurationSec)
	}

	// Verify restart persistence of MediaInputStore.
	miRestarted := NewMediaInputStore(execRoot, DefaultArtifactPolicy())
	if _, gErr := miRestarted.Get(projID, asset.ID); gErr != nil {
		t.Fatalf("restarted MediaInputStore missing asset: %v", gErr)
	}

	tl := MediaTimeline{
		SchemaVersion:   1,
		Title:           "Audio Driven Demo",
		Language:        "id",
		FPS:             12,
		Width:           160,
		Height:          90,
		TimingAuthority: "narration_audio",
		Voiceover: &TimelineVoiceoverRef{
			InputAssetID: asset.ID,
			SHA256:       asset.SHA256,
			Filename:     asset.Filename,
			DurationSec:  asset.DurationSec,
		},
		Scenes: []TimelineScene{
			{ID: "s1", Title: "Pembuka", StartSec: 0, EndSec: 2.0, AccentColor: "#f59e0b"},
			{ID: "s2", Title: "Penutup", StartSec: 2.0, EndSec: 4.0, AccentColor: "#38bdf8"},
		},
		Cues: []TimelineCue{
			{ID: "c1", SceneID: "s1", StartSec: 0, EndSec: 2.0, Text: "Halo dunia dari studio."},
			{ID: "c2", SceneID: "s2", StartSec: 2.0, EndSec: 4.0, Text: "Animasi mengikuti suara."},
		},
	}
	tlBytes, _ := json.MarshalIndent(tl, "", "  ")

	manifest := `{
  "schemaVersion": 1,
  "workloadKind": "media",
  "language": "python",
  "timelinePath": "media.timeline.json",
  "artifacts": {
    "targets": {
      "render": {
        "title": "Render Audio-Driven Video",
        "outputs": [
          { "path": "dist/motion.mp4", "label": "Motion MP4" },
          { "path": "dist/captions.vtt", "label": "Indonesian WebVTT" }
        ]
      }
    }
  }
}`
	makefile := `.PHONY: render
render:
	mkdir -p dist
	python3 render_from_timeline.py
	ffmpeg -y -framerate 12 -i /sandbox-rw/tmp/frame_%03d.ppm -i "$(MAWAM_VOICEOVER_PATH)" -c:v libx264 -pix_fmt yuv420p -c:a aac -shortest -movflags +faststart dist/motion.mp4
`
	pySrc := `import json, os
tl = json.load(open(os.environ["MAWAM_TIMELINE_PATH"], "r", encoding="utf-8"))
fps = int(tl.get("fps", 12))
w, h = int(tl.get("width", 160)), int(tl.get("height", 90))
total = max(s["endSec"] for s in tl["scenes"])
frames = int(round(total * fps))
os.makedirs("/sandbox-rw/tmp", exist_ok=True)
header = f"P6\n{w} {h}\n255\n".encode("ascii")
for f in range(frames):
    t = f / fps
    active = next((s for s in tl["scenes"] if s["startSec"] <= t < s["endSec"]), tl["scenes"][-1])
    rgb = (245, 158, 11) if active["id"] == "s1" else (56, 189, 248)
    with open(f"/sandbox-rw/tmp/frame_{f:03d}.ppm", "wb") as fp:
        fp.write(header)
        fp.write(bytes(rgb) * (w * h))

def fmt(sec):
    ms = int(round(sec * 1000))
    return f"{ms//3600000:02d}:{(ms//60000)%60:02d}:{(ms//1000)%60:02d}.{ms%1000:03d}"

with open("dist/captions.vtt", "w", encoding="utf-8") as vf:
    vf.write("WEBVTT\nLanguage: " + tl.get("language", "id") + "\n\n")
    for i, c in enumerate(tl["cues"], 1):
        vf.write(f"{i}\n{fmt(c['startSec'])} --> {fmt(c['endSec'])}\n{c['text']}\n\n")
`

	_, err = src.ApplyChangeset(ctx, projID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 0,
		Message:          "seed phase 2 project",
		Author:           "owner",
		Source:           "test",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "mawam.workspace.json", Content: manifest},
			{Op: "upsert", Path: "media.timeline.json", Content: string(tlBytes)},
			{Op: "upsert", Path: "Makefile", Content: makefile},
			{Op: "upsert", Path: "render_from_timeline.py", Content: pySrc},
		},
	})
	if err != nil {
		t.Fatalf("ApplyChangeset: %v", err)
	}

	job, err := broker.StartJob(ctx, projID, "owner", StartJobRequest{
		TaskID:         "make:render",
		ExecutionMode:  ExecutionModeWorkspaceSandbox,
		IsOwnerSession: true,
	})
	if err != nil {
		t.Fatalf("StartJob: %v", err)
	}
	detail := waitForJobCompletion(t, broker, projID, job.ID)
	if detail.Job.Status != "succeeded" || len(detail.Job.ArtifactIDs) != 2 {
		t.Fatalf("expected 2 collected artifacts, status=%s err=%s out=%s", detail.Job.Status, detail.Job.Error, detail.Output)
	}

	items, _, err := reg.List(ctx, projID)
	if err != nil || len(items) != 2 {
		t.Fatalf("List: %v len=%d", err, len(items))
	}
	var mp4, vtt *ArtifactRecord
	for i := range items {
		if items[i].MediaType == "video/mp4" {
			mp4 = &items[i]
		} else if strings.Contains(items[i].MediaType, "text/vtt") {
			vtt = &items[i]
		}
	}
	if mp4 == nil || vtt == nil {
		t.Fatalf("expected MP4 + WebVTT artifacts, got %+v", items)
	}
	if mp4.Metadata.DurationSec < 3.8 || mp4.Metadata.DurationSec > 4.2 {
		t.Fatalf("expected MP4 duration ~4.0s matching voiceover, got %.2fs", mp4.Metadata.DurationSec)
	}
	if vtt.ViewerKind != "subtitle" {
		t.Fatalf("expected subtitle viewerKind for WebVTT, got %q", vtt.ViewerKind)
	}
	_ = os.RemoveAll(root)
}
