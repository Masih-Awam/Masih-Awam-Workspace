// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  mergeCues,
  parseSubtitlesText,
  serializeSRT,
  serializeWebVTT,
  splitCue,
} from "@/domain/timeline";
import { TimelineStudioPanel } from "@/features/ide/artifacts/TimelineStudioPanel";
import * as timelineApi from "@/adapters/ide-timeline-api";

vi.mock("@/adapters/ide-timeline-api");

describe("Phase 2 Subtitle & Timeline Domain + UI", () => {
  afterEach(() => cleanup());
  beforeEach(() => vi.clearAllMocks());

  it("round-trips SRT and WebVTT with Indonesian UTF-8 and safe escaping", () => {
    const cues = [
      { id: "c1", sceneId: "s1", startSec: 0, endSec: 2.5, text: "Halo dunia <aman> & Indonesia" },
      { id: "c2", sceneId: "s1", startSec: 2.5, endSec: 5.0, text: "Narasi kedua." },
    ];
    const vtt = serializeWebVTT(cues, "id");
    expect(vtt).toContain("WEBVTT");
    expect(vtt).toContain("&lt;aman&gt; &amp; Indonesia");

    const srt = serializeSRT(cues);
    const parsed = parseSubtitlesText(srt, "s1");
    expect(parsed).toHaveLength(2);
    expect(parsed[0].text).toBe("Halo dunia <aman> & Indonesia");

    const [a, b] = splitCue(cues[0], "c1b");
    expect(a.endSec).toBe(1.25);
    expect(b.startSec).toBe(1.25);
    const merged = mergeCues(a, b);
    expect(merged.startSec).toBe(0);
    expect(merged.endSec).toBe(2.5);
  });

  it("loads timeline, supports undo/redo, audio-driven retiming, and save", async () => {
    const initialTimeline = {
      schemaVersion: 1,
      title: "Demo Timeline",
      language: "id",
      fps: 24,
      width: 320,
      height: 180,
      timingAuthority: "narration_audio" as const,
      scenes: [{ id: "s1", title: "Scene 1", startSec: 0, endSec: 2, locked: false }],
      cues: [{ id: "c1", sceneId: "s1", startSec: 0, endSec: 2, text: "Teks awal" }],
    };

    vi.mocked(timelineApi.getIdeTimelineApi).mockResolvedValue({
      ok: true,
      data: {
        projectId: "p1",
        revision: 4,
        treeDigest: "abc",
        timelinePath: "media.timeline.json",
        timeline: initialTimeline,
        inputs: [],
        capabilities: {
          recording: { supported: true, status: "supported", engine: "browser_mediarecorder" },
          manualTiming: { supported: true, status: "supported", engine: "studio_timeline" },
          forcedAlignment: { supported: false, status: "unavailable", reason: "No whisper installed" },
          tts: { supported: false, status: "unavailable", reason: "No piper installed" },
          maxInputBytes: 64 * 1024 * 1024,
          maxDurationSec: 300,
        },
      },
    });
    vi.mocked(timelineApi.retimeIdeTimelineApi).mockResolvedValue({
      ok: true,
      data: {
        projectId: "p1",
        revision: 4,
        applied: false,
        timeline: {
          ...initialTimeline,
          scenes: [{ id: "s1", title: "Scene 1", startSec: 0, endSec: 4, locked: false }],
        },
        conflicts: [],
      },
    });
    vi.mocked(timelineApi.saveIdeTimelineApi).mockResolvedValue({
      ok: true,
      data: { projectId: "p1", revision: 5, timeline: initialTimeline },
    });

    const onRender = vi.fn();
    render(<TimelineStudioPanel projectId="p1" onTriggerRender={onRender} rendering={false} />);

    await waitFor(() => expect(screen.getByText("Demo Timeline")).toBeInTheDocument());
    expect(screen.getByText(/No whisper installed/i)).toBeInTheDocument();
    expect(screen.getByText(/No piper installed/i)).toBeInTheDocument();

    const cueInput = screen.getByLabelText("Cue 1 text") as HTMLInputElement;
    fireEvent.change(cueInput, { target: { value: "Teks baru Bahasa Indonesia" } });
    expect(cueInput.value).toBe("Teks baru Bahasa Indonesia");

    fireEvent.click(screen.getByRole("button", { name: "Undo timeline edit" }));
    expect((screen.getByLabelText("Cue 1 text") as HTMLInputElement).value).toBe("Teks awal");

    fireEvent.click(screen.getByRole("button", { name: "Redo timeline edit" }));
    expect((screen.getByLabelText("Cue 1 text") as HTMLInputElement).value).toBe("Teks baru Bahasa Indonesia");

    fireEvent.click(screen.getByRole("button", { name: /Apply Audio-Driven Retiming/i }));
    await waitFor(() => expect(timelineApi.retimeIdeTimelineApi).toHaveBeenCalled());

    fireEvent.click(screen.getByRole("button", { name: /Save Timeline/i }));
    await waitFor(() => expect(timelineApi.saveIdeTimelineApi).toHaveBeenCalled());
  });
});
