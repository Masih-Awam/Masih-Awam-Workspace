package execbroker

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sourcefiles"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func setupArtifactTestBroker(t *testing.T, tools ...string) (*sourcefiles.Service, *Broker, *ArtifactRegistry, string) {
	t.Helper()
	if pinsJSON, err := BuildHostTrustedPinsJSON(tools...); err == nil && pinsJSON != "" {
		t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
	}
	root := t.TempDir()
	src := sourcefiles.NewService(root, studio.NewEventBus())
	execRoot := filepath.Join(root, ".execbroker")
	broker := NewBroker(src, execRoot)
	reg := NewArtifactRegistry(src, execRoot, DefaultArtifactPolicy())
	broker.SetArtifacts(reg)
	return src, broker, reg, execRoot
}

func waitForJobCompletion(t *testing.T, broker *Broker, projectID, jobID string) JobDetail {
	t.Helper()
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		detail, err := broker.GetJob(projectID, jobID, 0)
		if err != nil {
			t.Fatalf("GetJob: %v", err)
		}
		if detail.Done {
			return detail
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("job %s timed out waiting for completion", jobID)
	return JobDetail{}
}

func TestArtifactRealMotionGraphicsMP4AndMP3Lifecycle(t *testing.T) {
	caps := DiscoverCapabilities()
	if !caps.StrictReady {
		t.Skipf("strict OS sandbox unavailable: %s", caps.Sandbox.BlockedReason)
	}
	for _, tool := range []string{"make", "python3", "ffmpeg", "ffprobe"} {
		if caps.Toolchains[tool].Status != StatusSupported {
			t.Skipf("required host tool %s unavailable: %s", tool, caps.Toolchains[tool].Reason)
		}
	}

	src, broker, reg, execRoot := setupArtifactTestBroker(t, "make", "python3", "ffmpeg", "ffprobe")
	ctx := context.Background()
	projID := "motion-proj"

	manifest := `{
  "schemaVersion": 1,
  "workloadKind": "media",
  "language": "python",
  "artifacts": {
    "targets": {
      "render": {
        "title": "Render Motion + Audio",
        "outputs": [
          { "path": "dist/motion.mp4", "label": "Motion Graphics MP4" },
          { "path": "dist/soundtrack.mp3", "label": "Soundtrack MP3" }
        ]
      }
    }
  }
}`

	makefile := `.PHONY: render
render:
	mkdir -p dist
	python3 render_motion.py
	ffmpeg -y -framerate 24 -i /sandbox-rw/tmp/frame_%03d.ppm -i /sandbox-rw/tmp/audio.wav -c:v libx264 -pix_fmt yuv420p -c:a aac -shortest -movflags +faststart dist/motion.mp4
	ffmpeg -y -i /sandbox-rw/tmp/audio.wav -c:a libmp3lame -b:a 128k dist/soundtrack.mp3
`

	pySrc := `import math, os, struct, wave

W, H, FPS, DUR = 320, 180, 24, 2
os.makedirs("/sandbox-rw/tmp", exist_ok=True)
for f in range(FPS * DUR):
    t = f / FPS
    cx = int(W * (0.2 + 0.6 * (0.5 + 0.5 * math.sin(t * 3.14))))
    cy = int(H * (0.5 + 0.25 * math.cos(t * 4.2)))
    rows = bytearray()
    header = f"P6\n{W} {H}\n255\n".encode("ascii")
    for y in range(H):
        for x in range(W):
            dx = x - cx
            dy = y - cy
            if dx*dx + dy*dy < 28*28:
                rows.extend((245, 158, 11))
            else:
                rows.extend((15, 23, (40 + f * 3) % 200))
    with open(f"/sandbox-rw/tmp/frame_{f:03d}.ppm", "wb") as fp:
        fp.write(header)
        fp.write(rows)

sr = 22050
with wave.open("/sandbox-rw/tmp/audio.wav", "wb") as wf:
    wf.setnchannels(1)
    wf.setsampwidth(2)
    wf.setframerate(sr)
    samples = bytearray()
    for i in range(sr * DUR):
        v = int(12000 * math.sin(2 * math.pi * (220 + 110 * (i / (sr * DUR))) * (i / sr)))
        samples.extend(struct.pack("<h", v))
    wf.writeframes(samples)
`

	rev1, err := src.ApplyChangeset(ctx, projID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 0,
		Message:          "init motion project",
		Author:           "owner@example.com",
		Source:           "test",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "mawam.workspace.json", Content: manifest},
			{Op: "upsert", Path: "Makefile", Content: makefile},
			{Op: "upsert", Path: "render_motion.py", Content: pySrc},
		},
	})
	if err != nil {
		t.Fatalf("ApplyChangeset: %v", err)
	}

	desc, err := DescribeWorkload(ctx, src, projID)
	if err != nil {
		t.Fatalf("DescribeWorkload: %v", err)
	}
	if desc.Preview.Supported {
		t.Fatal("non-web motion project should not require web preview")
	}
	if desc.Artifacts == nil || len(desc.Artifacts.Targets) != 1 || desc.Artifacts.Targets[0].Name != "render" {
		t.Fatalf("unexpected artifact targets: %+v", desc.Artifacts)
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
	if detail.Job.Status != "succeeded" {
		t.Fatalf("expected job succeeded, got %s error=%s output=%s", detail.Job.Status, detail.Job.Error, detail.Output)
	}
	if len(detail.Job.ArtifactIDs) != 2 {
		t.Fatalf("expected 2 collected artifact IDs, got %v", detail.Job.ArtifactIDs)
	}

	// Verify job workdir was cleaned up while artifacts survived.
	if _, statErr := os.Stat(filepath.Join(execRoot, "jobs", projID, job.ID)); !os.IsNotExist(statErr) {
		t.Fatalf("expected job workdir cleaned up, statErr=%v", statErr)
	}

	// Simulate service restart with a fresh ArtifactRegistry instance.
	restartedReg := NewArtifactRegistry(src, execRoot, DefaultArtifactPolicy())
	items, latestRev, err := restartedReg.List(ctx, projID)
	if err != nil {
		t.Fatalf("restarted List: %v", err)
	}
	if latestRev != rev1.Revision || len(items) != 2 {
		t.Fatalf("expected 2 persisted artifacts at rev %d, got %d (latestRev=%d)", rev1.Revision, len(items), latestRev)
	}

	var mp4, mp3 *ArtifactRecord
	for i := range items {
		switch items[i].MediaType {
		case "video/mp4":
			mp4 = &items[i]
		case "audio/mpeg":
			mp3 = &items[i]
		}
	}
	if mp4 == nil || mp3 == nil {
		t.Fatalf("expected video/mp4 and audio/mpeg artifacts, got %+v", items)
	}
	if !mp4.Metadata.HasVideo || !mp4.Metadata.HasAudio || mp4.Metadata.Width != 320 || mp4.Metadata.Height != 180 || !mp4.Metadata.DecodeVerified {
		t.Fatalf("unexpected MP4 metadata: %+v", mp4.Metadata)
	}
	if mp3.Metadata.HasVideo || !mp3.Metadata.HasAudio || !mp3.Metadata.DecodeVerified || mp3.Metadata.DurationSec < 1.5 {
		t.Fatalf("unexpected MP3 metadata: %+v", mp3.Metadata)
	}
	if mp4.TrustedForPublish || mp4.Provenance != ProvenanceWorkspaceSandboxDev {
		t.Fatalf("unexpected provenance: %+v", mp4)
	}

	// Mutating canonical source marks existing artifacts stale.
	_, err = src.ApplyChangeset(ctx, projID, sourcefiles.ChangesetRequest{
		ExpectedRevision: rev1.Revision,
		Message:          "bump source",
		Author:           "owner@example.com",
		Source:           "test",
		Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "README.txt", Content: "v2"}},
	})
	if err != nil {
		t.Fatalf("bump changeset: %v", err)
	}
	staleItems, _, err := reg.List(ctx, projID)
	if err != nil {
		t.Fatalf("List after bump: %v", err)
	}
	for _, it := range staleItems {
		if !it.Stale {
			t.Fatalf("expected artifact %s to be marked stale", it.ID)
		}
	}

	// Quarantine external report must never be playable.
	qRec, err := reg.QuarantineExternal(projID, rev1.Revision, rev1.TreeDigest, "external.mp4", []byte("fake"))
	if err != nil {
		t.Fatalf("QuarantineExternal: %v", err)
	}
	if !qRec.Quarantined || qRec.Status != "quarantined" {
		t.Fatalf("expected quarantined record, got %+v", qRec)
	}
	if _, _, oErr := reg.OpenContent(ctx, projID, qRec.ID); !errors.Is(oErr, ErrArtifactNotFound) {
		t.Fatalf("expected quarantined artifact OpenContent denied, got %v", oErr)
	}
}

func TestArtifactEngineIndependenceAndAllTypesValidation(t *testing.T) {
	caps := DiscoverCapabilities()
	if !caps.StrictReady {
		t.Skipf("strict OS sandbox unavailable: %s", caps.Sandbox.BlockedReason)
	}
	if caps.Toolchains["make"].Status != StatusSupported || caps.Toolchains["node"].Status != StatusSupported {
		t.Skip("make or node unavailable")
	}

	src, broker, reg, _ := setupArtifactTestBroker(t, "make", "node")
	ctx := context.Background()
	projID := "multi-engine"

	manifest := `{
  "schemaVersion": 1,
  "workloadKind": "artifacts",
  "language": "node",
  "artifacts": {
    "targets": {
      "assets": {
        "title": "Generate Multi-Format Artifacts",
        "outputs": [
          { "path": "out/icon.svg", "label": "Vector SVG" },
          { "path": "out/badge.png", "label": "Raster PNG" },
          { "path": "out/triangle.glb", "label": "3D Triangle GLB" },
          { "path": "out/report.pdf", "label": "Summary PDF" },
          { "path": "out/data.bin", "label": "Raw Binary" }
        ]
      },
      "missing": {
        "title": "Missing Output Target",
        "outputs": [
          { "path": "out/does-not-exist.bin" }
        ]
      }
    }
  }
}`
	makefile := `.PHONY: assets missing
assets:
	mkdir -p out
	node gen.mjs

missing:
	mkdir -p out
`
	nodeGen := `import fs from "node:fs";
import zlib from "node:zlib";

fs.writeFileSync("out/icon.svg", '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><circle cx="32" cy="32" r="24" fill="#38bdf8"/></svg>');

// Minimal valid 1x1 PNG
function crc32(buf) {
  let c = 0xffffffff;
  for (const b of buf) {
    c ^= b;
    for (let i = 0; i < 8; i++) c = (c >>> 1) ^ (c & 1 ? 0xedb88320 : 0);
  }
  return (c ^ 0xffffffff) >>> 0;
}
function chunk(type, data) {
  const len = Buffer.alloc(4);
  len.writeUInt32BE(data.length, 0);
  const tb = Buffer.from(type, "ascii");
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(Buffer.concat([tb, data])), 0);
  return Buffer.concat([len, tb, data, crc]);
}
const ihdr = Buffer.alloc(13);
ihdr.writeUInt32BE(1, 0); ihdr.writeUInt32BE(1, 4); ihdr[8] = 8; ihdr[9] = 2;
const idat = zlib.deflateSync(Buffer.from([0, 255, 0, 0]));
fs.writeFileSync("out/badge.png", Buffer.concat([
  Buffer.from([137,80,78,71,13,10,26,10]),
  chunk("IHDR", ihdr),
  chunk("IDAT", idat),
  chunk("IEND", Buffer.alloc(0)),
]));

// Minimal valid GLB v2 triangle
const positions = new Float32Array([0, 1, 0, -1, -1, 0, 1, -1, 0]);
const bin = Buffer.from(positions.buffer);
const jsonObj = {
  asset: { version: "2.0" },
  scenes: [{ nodes: [0] }],
  nodes: [{ mesh: 0 }],
  meshes: [{ primitives: [{ attributes: { POSITION: 0 } }] }],
  buffers: [{ byteLength: bin.length }],
  bufferViews: [{ buffer: 0, byteOffset: 0, byteLength: bin.length }],
  accessors: [{ bufferView: 0, componentType: 5126, count: 3, type: "VEC3" }],
};
let jsonBuf = Buffer.from(JSON.stringify(jsonObj), "utf8");
while (jsonBuf.length % 4 !== 0) jsonBuf = Buffer.concat([jsonBuf, Buffer.from(" ")]);
let binBuf = bin;
while (binBuf.length % 4 !== 0) binBuf = Buffer.concat([binBuf, Buffer.from([0])]);
const total = 12 + 8 + jsonBuf.length + 8 + binBuf.length;
const hdr = Buffer.alloc(12);
hdr.write("glTF", 0, 4, "ascii"); hdr.writeUInt32LE(2, 4); hdr.writeUInt32LE(total, 8);
const jHdr = Buffer.alloc(8); jHdr.writeUInt32LE(jsonBuf.length, 0); jHdr.writeUInt32LE(0x4E4F534A, 4);
const bHdr = Buffer.alloc(8); bHdr.writeUInt32LE(binBuf.length, 0); bHdr.writeUInt32LE(0x004E4942, 4);
fs.writeFileSync("out/triangle.glb", Buffer.concat([hdr, jHdr, jsonBuf, bHdr, binBuf]));

const objs = ["1 0 obj<</Type /Catalog /Pages 2 0 R>>endobj\n","2 0 obj<</Type /Pages /Count 1 /Kids [3 0 R]>>endobj\n","3 0 obj<</Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R>>endobj\n","4 0 obj<</Type /Font /Subtype /Type1 /BaseFont /Helvetica>>endobj\n","5 0 obj<</Length 44>>stream\nBT /F1 12 Tf 20 50 Td (Artifact PDF OK) Tj ET\nendstream\nendobj\n"];
let pdf = "%PDF-1.4\n"; const offs = [0];
for (const o of objs) { offs.push(pdf.length); pdf += o; }
const xrefPos = pdf.length;
pdf += "xref\n0 " + (objs.length + 1) + "\n0000000000 65535 f \n";
for (let i = 1; i < offs.length; i++) pdf += String(offs[i]).padStart(10, "0") + " 00000 n \n";
pdf += "trailer<</Size " + (objs.length + 1) + " /Root 1 0 R>>\nstartxref\n" + xrefPos + "\n%%EOF\n";
fs.writeFileSync("out/report.pdf", pdf);
fs.writeFileSync("out/data.bin", Buffer.from([0xde, 0xad, 0xbe, 0xef, 0x01, 0x02]));
`

	_, err := src.ApplyChangeset(ctx, projID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 0,
		Message:          "init multi-format",
		Author:           "owner@example.com",
		Source:           "test",
		Ops: []sourcefiles.ChangeOp{
			{Op: "upsert", Path: "mawam.workspace.json", Content: manifest},
			{Op: "upsert", Path: "Makefile", Content: makefile},
			{Op: "upsert", Path: "gen.mjs", Content: nodeGen},
		},
	})
	if err != nil {
		t.Fatalf("ApplyChangeset: %v", err)
	}

	job, err := broker.StartJob(ctx, projID, "owner", StartJobRequest{
		TaskID:         "make:assets",
		ExecutionMode:  ExecutionModeWorkspaceSandbox,
		IsOwnerSession: true,
	})
	if err != nil {
		t.Fatalf("StartJob: %v", err)
	}
	detail := waitForJobCompletion(t, broker, projID, job.ID)
	if detail.Job.Status != "succeeded" || len(detail.Job.ArtifactIDs) != 5 {
		t.Fatalf("expected 5 collected artifacts, status=%s err=%s ids=%v out=%s", detail.Job.Status, detail.Job.Error, detail.Job.ArtifactIDs, detail.Output)
	}

	items, _, err := reg.List(ctx, projID)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	seenKind := map[string]bool{}
	for _, it := range items {
		seenKind[it.ViewerKind] = true
	}
	for _, want := range []string{"svg", "image", "model3d", "pdf", "download"} {
		if !seenKind[want] {
			t.Fatalf("missing viewerKind %q in %+v", want, items)
		}
	}

	// Missing declared output fails explicitly without wiping prior artifacts.
	missJob, err := broker.StartJob(ctx, projID, "owner", StartJobRequest{
		TaskID:         "make:missing",
		ExecutionMode:  ExecutionModeWorkspaceSandbox,
		IsOwnerSession: true,
	})
	if err != nil {
		t.Fatalf("StartJob missing: %v", err)
	}
	missDetail := waitForJobCompletion(t, broker, projID, missJob.ID)
	if missDetail.Job.Status != "failed" || !strings.Contains(missDetail.Job.Error, "not produced") {
		t.Fatalf("expected missing output failure, got status=%s err=%s", missDetail.Job.Status, missDetail.Job.Error)
	}
	afterMiss, _, _ := reg.List(ctx, projID)
	if len(afterMiss) != 5 {
		t.Fatalf("expected prior 5 artifacts preserved after failed job, got %d", len(afterMiss))
	}
}

func TestArtifactSecurityValidationAndRejection(t *testing.T) {
	if _, err := ValidateDeclaredOutputPath("../etc/passwd"); !errors.Is(err, ErrArtifactPathRejected) {
		t.Fatalf("expected path traversal rejected, got %v", err)
	}
	if _, err := ValidateDeclaredOutputPath("/abs/path.mp4"); !errors.Is(err, ErrArtifactPathRejected) {
		t.Fatalf("expected absolute path rejected, got %v", err)
	}
	if _, err := ValidateDeclaredOutputPath("out/*.mp4"); !errors.Is(err, ErrArtifactPathRejected) {
		t.Fatalf("expected wildcard rejected, got %v", err)
	}

	workDir := t.TempDir()
	realFile := filepath.Join(workDir, "real.bin")
	_ = os.WriteFile(realFile, []byte("hello"), 0o600)
	symPath := filepath.Join(workDir, "sym.bin")
	_ = os.Symlink(realFile, symPath)
	if _, _, err := safeResolveWorkDirOutput(workDir, "sym.bin", 1024); !errors.Is(err, ErrArtifactPathRejected) {
		t.Fatalf("expected symlink rejected, got %v", err)
	}

	stageDir := t.TempDir()
	badSVG := filepath.Join(stageDir, "xss.svg")
	_ = os.WriteFile(badSVG, []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), 0o600)
	if _, err := validateStagedArtifact(context.Background(), badSVG, "xss.svg", 72, DefaultArtifactPolicy()); !errors.Is(err, ErrArtifactInvalid) {
		t.Fatalf("expected XSS SVG rejected, got %v", err)
	}

	badPDF := filepath.Join(stageDir, "js.pdf")
	_ = os.WriteFile(badPDF, []byte("%PDF-1.4\n/JavaScript (app.alert(1))\n%%EOF"), 0o600)
	if _, err := validateStagedArtifact(context.Background(), badPDF, "js.pdf", 40, DefaultArtifactPolicy()); !errors.Is(err, ErrArtifactInvalid) {
		t.Fatalf("expected active JS PDF rejected, got %v", err)
	}

	badGLTF := filepath.Join(stageDir, "ext.gltf")
	gltfJSON, _ := json.Marshal(map[string]any{
		"asset":   map[string]string{"version": "2.0"},
		"buffers": []map[string]any{{"uri": "https://evil.example/buf.bin", "byteLength": 12}},
	})
	_ = os.WriteFile(badGLTF, gltfJSON, 0o600)
	if _, err := validateStagedArtifact(context.Background(), badGLTF, "ext.gltf", int64(len(gltfJSON)), DefaultArtifactPolicy()); !errors.Is(err, ErrArtifactInvalid) {
		t.Fatalf("expected external glTF URI rejected, got %v", err)
	}

	// Truncated MP4 must be rejected.
	badMP4 := filepath.Join(stageDir, "trunc.mp4")
	var mp4Hdr bytes.Buffer
	_ = binary.Write(&mp4Hdr, binary.BigEndian, uint32(20))
	mp4Hdr.WriteString("ftypisom")
	mp4Hdr.WriteString("01234567")
	_ = os.WriteFile(badMP4, mp4Hdr.Bytes(), 0o600)
	if _, err := validateStagedArtifact(context.Background(), badMP4, "trunc.mp4", int64(mp4Hdr.Len()), DefaultArtifactPolicy()); err == nil {
		t.Fatal("expected truncated MP4 rejected")
	}

	// Incomplete PDF (missing xref/startxref) must be rejected.
	incompletePDF := filepath.Join(stageDir, "incomplete.pdf")
	_ = os.WriteFile(incompletePDF, []byte("%PDF-1.4\n1 0 obj<</Type /Catalog>>endobj\n%%EOF\n"), 0o600)
	if _, err := validateStagedArtifact(context.Background(), incompletePDF, "incomplete.pdf", 48, DefaultArtifactPolicy()); !errors.Is(err, ErrArtifactInvalid) {
		t.Fatalf("expected incomplete PDF rejected, got %v", err)
	}

	// Corrupt PNG (valid PNG magic + IHDR, truncated IDAT) must be rejected.
	badPNG := filepath.Join(stageDir, "corrupt.png")
	_ = os.WriteFile(badPNG, []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde"), 0o600)
	if _, err := validateStagedArtifact(context.Background(), badPNG, "corrupt.png", 33, DefaultArtifactPolicy()); !errors.Is(err, ErrArtifactInvalid) {
		t.Fatalf("expected corrupt PNG rejected, got %v", err)
	}
}

func TestArtifactCrashSafetyCancellationAndQuarantineCap(t *testing.T) {
	src, _, reg, execRoot := setupArtifactTestBroker(t)
	ctx := context.Background()
	projID := "crash-safe"
	rev, err := src.ApplyChangeset(ctx, projID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 0,
		Message:          "init",
		Author:           "owner@example.com",
		Source:           "test",
		Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "README.md", Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("ApplyChangeset: %v", err)
	}

	// 1. Seed one valid artifact.
	wd1 := t.TempDir()
	_ = os.WriteFile(filepath.Join(wd1, "good.bin"), []byte("good-payload-1"), 0o600)
	first, err := reg.CollectFromJob(ctx, JobRecord{
		ID: "job-1", ProjectID: projID, Revision: rev.Revision, TreeDigest: rev.TreeDigest, TaskID: "make:build", Actor: "owner",
	}, wd1, DeclaredArtifactTarget{Name: "build", Outputs: []DeclaredArtifactOutput{{Path: "good.bin"}}})
	if err != nil || len(first) != 1 {
		t.Fatalf("CollectFromJob 1 failed: %v", err)
	}

	// 2. Simulate interrupted index save: new blobs must be rolled back and old artifact preserved.
	reg.beforeSaveIndexHook = func(string) error {
		return errors.New("simulated crash before index commit")
	}
	wd2 := t.TempDir()
	_ = os.WriteFile(filepath.Join(wd2, "new.bin"), []byte("new-payload-2"), 0o600)
	if _, err := reg.CollectFromJob(ctx, JobRecord{
		ID: "job-2", ProjectID: projID, Revision: rev.Revision, TreeDigest: rev.TreeDigest, TaskID: "make:build", Actor: "owner",
	}, wd2, DeclaredArtifactTarget{Name: "build", Outputs: []DeclaredArtifactOutput{{Path: "new.bin"}}}); err == nil {
		t.Fatal("expected simulated crash error")
	}
	reg.beforeSaveIndexHook = nil

	items, _, err := reg.List(ctx, projID)
	if err != nil || len(items) != 1 || items[0].ID != first[0].ID {
		t.Fatalf("expected original artifact preserved after failed save, got %+v err=%v", items, err)
	}
	_, blobsDir, _, _ := reg.projectDirs(projID)
	blobs, _ := os.ReadDir(blobsDir)
	if len(blobs) != 1 {
		t.Fatalf("expected zero orphan blobs, got %d", len(blobs))
	}

	// 3. Canceled context aborts collection cleanly without registering.
	cCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := reg.CollectFromJob(cCtx, JobRecord{
		ID: "job-3", ProjectID: projID, Revision: rev.Revision, TreeDigest: rev.TreeDigest, TaskID: "make:build", Actor: "owner",
	}, wd2, DeclaredArtifactTarget{Name: "build", Outputs: []DeclaredArtifactOutput{{Path: "new.bin"}}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	// 4. Restart reconciliation cleans up orphan .bin files.
	orphanPath := filepath.Join(blobsDir, "art-orphan.bin")
	_ = os.WriteFile(orphanPath, []byte("orphan"), 0o600)
	_ = NewArtifactRegistry(src, execRoot, DefaultArtifactPolicy())
	if _, err := os.Stat(orphanPath); !os.IsNotExist(err) {
		t.Fatalf("expected orphan blob cleaned on restart, err=%v", err)
	}

	// 5. Quarantine entries are bounded at maxQuarantinedPerProject.
	for i := 0; i < maxQuarantinedPerProject+5; i++ {
		if _, qErr := reg.QuarantineExternal(projID, rev.Revision, rev.TreeDigest, "ext.bin", []byte("x")); qErr != nil {
			t.Fatalf("QuarantineExternal: %v", qErr)
		}
	}
	allItems, _, _ := reg.List(ctx, projID)
	qCount := 0
	for _, it := range allItems {
		if it.Quarantined {
			qCount++
		}
	}
	if qCount != maxQuarantinedPerProject {
		t.Fatalf("expected %d quarantined entries, got %d", maxQuarantinedPerProject, qCount)
	}
}

func TestArtifactRegistryPostRenameSyncFailurePreservesBlobs(t *testing.T) {
	src, _, reg, execRoot := setupArtifactTestBroker(t)
	ctx := context.Background()
	projID := "post-rename-sync"
	rev, err := src.ApplyChangeset(ctx, projID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 0,
		Message:          "init",
		Author:           "owner@example.com",
		Source:           "test",
		Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "README.md", Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("ApplyChangeset: %v", err)
	}

	// Seed an initial artifact at committed.bin before testing replacement.
	wd1 := t.TempDir()
	_ = os.WriteFile(filepath.Join(wd1, "committed.bin"), []byte("initial-payload"), 0o600)
	prevRecs, pErr := reg.CollectFromJob(ctx, JobRecord{
		ID: "job-init", ProjectID: projID, Revision: rev.Revision, TreeDigest: rev.TreeDigest, TaskID: "make:build", Actor: "owner",
	}, wd1, DeclaredArtifactTarget{Name: "build", Outputs: []DeclaredArtifactOutput{{Path: "committed.bin"}}})
	if pErr != nil || len(prevRecs) != 1 {
		t.Fatalf("seed CollectFromJob: %v", pErr)
	}

	reg.afterRenameSyncHook = func(string) error {
		return errors.New("simulated post-rename dir sync failure")
	}

	wd2 := t.TempDir()
	_ = os.WriteFile(filepath.Join(wd2, "committed.bin"), []byte("committed-payload-v2"), 0o600)
	recs, cErr := reg.CollectFromJob(ctx, JobRecord{
		ID: "job-sync-fail", ProjectID: projID, Revision: rev.Revision, TreeDigest: rev.TreeDigest, TaskID: "make:build", Actor: "owner",
	}, wd2, DeclaredArtifactTarget{Name: "build", Outputs: []DeclaredArtifactOutput{{Path: "committed.bin"}}})
	if cErr == nil || len(recs) != 1 {
		t.Fatalf("expected committed record alongside dir sync error, recs=%d err=%v", len(recs), cErr)
	}
	reg.afterRenameSyncHook = nil

	// Both old superseded blob and new committed blob must remain on disk until reconciliation.
	_, blobsDir, _, _ := reg.projectDirs(projID)
	if _, sErr := os.Stat(filepath.Join(blobsDir, prevRecs[0].ID+".bin")); sErr != nil {
		t.Fatalf("expected superseded blob preserved on uncertain commit: %v", sErr)
	}
	if _, sErr := os.Stat(filepath.Join(blobsDir, recs[0].ID+".bin")); sErr != nil {
		t.Fatalf("expected new blob preserved on uncertain commit: %v", sErr)
	}

	// Restart reconciliation cleans unreferenced old blob while keeping new committed blob readable.
	restarted := NewArtifactRegistry(src, execRoot, DefaultArtifactPolicy())
	if _, sErr := os.Stat(filepath.Join(blobsDir, prevRecs[0].ID+".bin")); !os.IsNotExist(sErr) {
		t.Fatalf("expected reconciliation to remove unreferenced superseded blob, err=%v", sErr)
	}
	items, _, lErr := restarted.List(ctx, projID)
	if lErr != nil || len(items) != 1 || items[0].ID != recs[0].ID {
		t.Fatalf("expected committed artifact to remain in index, got %+v err=%v", items, lErr)
	}
	f, rec, oErr := restarted.OpenContent(ctx, projID, recs[0].ID)
	if oErr != nil {
		t.Fatalf("expected committed blob to remain readable: %v", oErr)
	}
	_ = f.Close()
	if rec.SHA256 == "" {
		t.Fatal("expected SHA256 on committed artifact")
	}
}

func TestArtifactDocxPptxAndPDFPreview(t *testing.T) {
	src, _, reg, _ := setupArtifactTestBroker(t)
	ctx := context.Background()
	projID := "doc-preview"
	rev, err := src.ApplyChangeset(ctx, projID, sourcefiles.ChangesetRequest{
		ExpectedRevision: 0,
		Message:          "init",
		Author:           "owner@example.com",
		Source:           "test",
		Ops:              []sourcefiles.ChangeOp{{Op: "upsert", Path: "README.md", Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("ApplyChangeset: %v", err)
	}

	writeZip := func(p string, files map[string]string) {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for name, body := range files {
			w, _ := zw.Create(name)
			_, _ = w.Write([]byte(body))
		}
		_ = zw.Close()
		_ = os.WriteFile(p, buf.Bytes(), 0o600)
	}

	wd := t.TempDir()
	writeZip(filepath.Join(wd, "brief.docx"), map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8"?>` +
			`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
			`<w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Ringkasan Proyek</w:t></w:r></w:p>` +
			`<w:p><w:r><w:t>Isi dokumen aman tanpa script.</w:t></w:r></w:p>` +
			`</w:body></w:document>`,
	})
	writeZip(filepath.Join(wd, "deck.pptx"), map[string]string{
		"[Content_Types].xml":  `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"ppt/presentation.xml": `<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"/>`,
		"ppt/slides/slide1.xml": `<?xml version="1.0" encoding="UTF-8"?>` +
			`<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">` +
			`<p:cSld><p:spTree>` +
			`<p:sp><p:txBody><a:p><a:r><a:t>Judul Slide Pertama</a:t></a:r></a:p></p:txBody></p:sp>` +
			`<p:sp><p:txBody><a:p><a:r><a:t>Poin utama presentasi</a:t></a:r></a:p></p:txBody></p:sp>` +
			`</p:spTree></p:cSld></p:sld>`,
	})

	recs, cErr := reg.CollectFromJob(ctx, JobRecord{
		ID: "job-docs", ProjectID: projID, Revision: rev.Revision, TreeDigest: rev.TreeDigest, TaskID: "make:assets", Actor: "owner",
	}, wd, DeclaredArtifactTarget{
		Name: "assets",
		Outputs: []DeclaredArtifactOutput{
			{Path: "brief.docx", Label: "Project Brief DOCX"},
			{Path: "deck.pptx", Label: "Deck PPTX"},
		},
	})
	if cErr != nil || len(recs) != 2 {
		t.Fatalf("CollectFromJob docs failed: recs=%d err=%v", len(recs), cErr)
	}
	if recs[0].ViewerKind != "document" || recs[1].ViewerKind != "document" {
		t.Fatalf("expected document viewerKind, got %+v", recs)
	}

	docxPrev, err := reg.BuildDocumentPreview(ctx, projID, recs[0].ID)
	if err != nil || docxPrev.Kind != "docx" || len(docxPrev.Blocks) != 2 || docxPrev.Blocks[0].Type != "heading" {
		t.Fatalf("unexpected docx preview: %+v err=%v", docxPrev, err)
	}
	if recs[0].Metadata.DecodeVerified || recs[1].Metadata.DecodeVerified {
		t.Fatalf("expected DecodeVerified=false for OOXML structured extraction, got %+v %+v", recs[0].Metadata, recs[1].Metadata)
	}
	if !strings.Contains(docxPrev.Warning, "Structured text preview only") {
		t.Fatalf("expected structured text warning on docx, got %q", docxPrev.Warning)
	}
	pptxPrev, err := reg.BuildDocumentPreview(ctx, projID, recs[1].ID)
	if err != nil || pptxPrev.Kind != "pptx" || len(pptxPrev.Slides) != 1 || pptxPrev.Slides[0].Title != "Judul Slide Pertama" {
		t.Fatalf("unexpected pptx preview: %+v err=%v", pptxPrev, err)
	}
	if !strings.Contains(pptxPrev.Warning, "Structured text preview only") {
		t.Fatalf("expected structured text warning on pptx, got %q", pptxPrev.Warning)
	}

	// Valid PDF without trusted pdftoppm pin returns explicit fallback warning.
	pdfBytes := []byte("%PDF-1.4\n1 0 obj<</Type /Catalog /Pages 2 0 R>>endobj\n2 0 obj<</Type /Pages /Count 1 /Kids [3 0 R]>>endobj\n3 0 obj<</Type /Page /Parent 2 0 R /MediaBox [0 0 200 100]>>endobj\nxref\n0 4\n0000000000 65535 f \ntrailer<</Size 4 /Root 1 0 R>>\nstartxref\n140\n%%EOF\n")
	_ = os.WriteFile(filepath.Join(wd, "sample.pdf"), pdfBytes, 0o600)
	pdfRecs, pErr := reg.CollectFromJob(ctx, JobRecord{
		ID: "job-pdf", ProjectID: projID, Revision: rev.Revision, TreeDigest: rev.TreeDigest, TaskID: "make:assets", Actor: "owner",
	}, wd, DeclaredArtifactTarget{Name: "assets", Outputs: []DeclaredArtifactOutput{{Path: "sample.pdf", Label: "Sample PDF"}}})
	if pErr != nil || len(pdfRecs) != 1 {
		t.Fatalf("CollectFromJob pdf: %v", pErr)
	}
	t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", "")
	fbPrev, fbErr := reg.BuildDocumentPreview(ctx, projID, pdfRecs[0].ID)
	if fbErr != nil || len(fbPrev.Pages) != 0 || fbPrev.Warning == "" {
		t.Fatalf("expected fallback warning when pdftoppm is untrusted, got %+v err=%v", fbPrev, fbErr)
	}

	// With trusted pdftoppm pin (when installed), concurrent BuildDocumentPreview coalesces and restart cleans orphan preview dirs.
	if pinsJSON, pinErr := BuildHostTrustedPinsJSON("pdftoppm"); pinErr == nil && strings.Contains(pinsJSON, "pdftoppm") {
		t.Setenv("MAWAM_TRUSTED_TOOLCHAINS_JSON", pinsJSON)
		var wg sync.WaitGroup
		for i := 0; i < 3; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				prev, cErr := reg.BuildDocumentPreview(ctx, projID, pdfRecs[0].ID)
				if cErr != nil || len(prev.Pages) == 0 {
					t.Errorf("concurrent PDF preview failed: %+v err=%v", prev, cErr)
				}
			}()
		}
		wg.Wait()
		orphanPrevDir := reg.previewDir(projID, "art-orphan-prev")
		_ = os.MkdirAll(orphanPrevDir, 0o750)
		_ = os.WriteFile(filepath.Join(orphanPrevDir, "page-001.png"), []byte("stale"), 0o600)
		_ = NewArtifactRegistry(src, filepath.Dir(reg.rootDir), DefaultArtifactPolicy())
		if _, sErr := os.Stat(orphanPrevDir); !os.IsNotExist(sErr) {
			t.Fatalf("expected restart reconciliation to remove orphan preview dir, err=%v", sErr)
		}
	}
}
