// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  mergeCues,
  parseSubtitlesText,
  serializeSRT,
  serializeWebVTT,
  splitCue,
  validateSubtitleCues,
  type IdeTimelineCue,
} from "../src/domain/timeline";
import { TimelineStudioPanel } from "../src/features/ide/artifacts/TimelineStudioPanel";

const mockGetTimeline = vi.fn();
const mockSaveTimeline = vi.fn();

vi.mock("@/features/ide/api/ide-timeline-api", () => ({
  getIdeTimelineApi: (...args: unknown[]) => mockGetTimeline(...args),
  saveIdeTimelineApi: (...args: unknown[]) => mockSaveTimeline(...args),
}));

describe("manual subtitle domain helpers", () => {
  it("supports Indonesian UTF-8 WebVTT/SRT round-trip, split/merge, and overlap/script validation", () => {
    const cues: IdeTimelineCue[] = [
      { id: "c1", startSec: 0, endSec: 2, text: "Halo dari Studio — uji aksara & simbol" },
      { id: "c2", startSec: 2, endSec: 4.5, text: "Baris kedua untuk penyuntingan manual" },
    ];
    const vtt = serializeWebVTT(cues, "id");
    expect(vtt).toContain("WEBVTT");
    expect(vtt).toContain("Language: id");
    expect(vtt).toContain("Halo dari Studio — uji aksara &amp; simbol");

    const srt = serializeSRT(cues);
    expect(srt).toContain("00:00:00,000 --> 00:00:02,000");

    const parsed = parseSubtitlesText(srt);
    expect(parsed).toHaveLength(2);
    expect(parsed[1].text).toBe("Baris kedua untuk penyuntingan manual");

    const [left, right] = splitCue(cues[0], "c1-b", 0.9);
    expect(left.endSec).toBe(0.9);
    expect(right.startSec).toBe(0.9);
    const merged = mergeCues(left, right);
    expect(merged.startSec).toBe(0);
    expect(merged.endSec).toBe(2);

    expect(
      validateSubtitleCues([
        { id: "a", startSec: 0, endSec: 2, text: "Satu" },
        { id: "b", startSec: 1.5, endSec: 3, text: "Tumpang tindih" },
      ])[0],
    ).toContain("overlaps");

    expect(() => parseSubtitlesText("1\n00:00:00,000 --> 00:00:01,000\n<script>alert(1)</script>")).toThrow();
  });
});

describe("TimelineStudioPanel", () => {
  beforeEach(() => {
    cleanup();
    vi.clearAllMocks();
    mockGetTimeline.mockResolvedValue({
      ok: true,
      data: {
        projectId: "demo-media",
        revision: 4,
        treeDigest: "sha256:abc",
        timelinePath: "media.timeline.json",
        timeline: {
          schemaVersion: 1,
          title: "Narasi Demo",
          language: "id",
          cues: [
            { id: "c1", startSec: 0, endSec: 2, text: "Halo pertama" },
            { id: "c2", startSec: 2, endSec: 4, text: "Kalimat kedua" },
          ],
        },
      },
    });
  });

  it("supports manual edit, undo/redo, discard, and preserves unsaved draft on OCC 409 conflict", async () => {
    mockSaveTimeline.mockResolvedValue({
      ok: false,
      status: 409,
      message: "revision conflict",
    });

    render(
      <TimelineStudioPanel
        projectId="demo-media"
        latestRevision={4}
        videos={[
          {
            id: "art-v1",
            projectId: "demo-media",
            revision: 4,
            treeDigest: "sha256:abc",
            jobId: "job-1",
            stale: false,
            taskId: "make:render",
            declaredPath: "dist/motion.mp4",
            label: "Motion MP4",
            filename: "motion.mp4",
            category: "video",
            viewerKind: "video",
            mediaType: "video/mp4",
            sizeBytes: 1024,
            sha256: "deadbeef",
            status: "ready",
            provenance: "WORKSPACE_SANDBOX_DEV",
            trustedForPublish: false,
            quarantined: false,
            metadata: { durationSec: 4 },
            actor: "owner",
            createdAt: "2026-12-27T00:00:00Z",
            contentUrl: "/api/v1/projects/demo-media/ide/artifacts/art-v1/content",
          },
        ]}
      />,
    );

    const cueInput = await screen.findByLabelText("Subtitle text for c1");
    fireEvent.change(cueInput, { target: { value: "Teks subtitel revisi manual" } });
    expect((screen.getByLabelText("Subtitle text for c1") as HTMLTextAreaElement).value).toBe(
      "Teks subtitel revisi manual",
    );

    // Undo and Redo restore states cleanly.
    fireEvent.click(screen.getByRole("button", { name: "Undo" }));
    expect((screen.getByLabelText("Subtitle text for c1") as HTMLTextAreaElement).value).toBe("Halo pertama");
    fireEvent.click(screen.getByRole("button", { name: "Redo" }));
    expect((screen.getByLabelText("Subtitle text for c1") as HTMLTextAreaElement).value).toBe(
      "Teks subtitel revisi manual",
    );

    // OCC 409 preserves unsaved draft and shows Reload Latest button.
    fireEvent.click(screen.getByRole("button", { name: /Save Subtitles/i }));
    await waitFor(() => expect(screen.getByText(/Revision conflict \(409\)/i)).toBeTruthy());
    expect((screen.getByLabelText("Subtitle text for c1") as HTMLTextAreaElement).value).toBe(
      "Teks subtitel revisi manual",
    );
    expect(screen.getByRole("button", { name: /Reload Latest/i })).toBeTruthy();

    // Discard reverts back to saved snapshot.
    fireEvent.click(screen.getByRole("button", { name: /Discard/i }));
    expect((screen.getByLabelText("Subtitle text for c1") as HTMLTextAreaElement).value).toBe("Halo pertama");
  });

  it("restores pre-drag timing on Undo, reverts on pointerCancel, and rebinds addTextTrack when switching videos", async () => {
    const addTextTrackCalls: string[] = [];
    const origAddTextTrack = HTMLMediaElement.prototype.addTextTrack;
    HTMLMediaElement.prototype.addTextTrack = function (_kind: TextTrackKind, label?: string) {
      addTextTrackCalls.push(this.getAttribute("aria-label") || label || "unknown");
      return {
        mode: "showing",
        cues: [],
        addCue() {},
        removeCue() {},
      } as unknown as TextTrack;
    };

    try {
      const makeVideo = (id: string, filename: string, rev: number) => ({
        id,
        projectId: "demo-media",
        revision: rev,
        treeDigest: "sha256:abc",
        jobId: `job-${id}`,
        stale: false,
        taskId: "make:render",
        declaredPath: `dist/${filename}`,
        label: filename,
        filename,
        category: "video" as const,
        viewerKind: "video" as const,
        mediaType: "video/mp4",
        sizeBytes: 1024,
        sha256: id,
        status: "ready" as const,
        provenance: "WORKSPACE_SANDBOX_DEV",
        trustedForPublish: false,
        quarantined: false,
        metadata: { durationSec: 4 },
        actor: "owner",
        createdAt: "2026-12-27T00:00:00Z",
        contentUrl: `/api/v1/projects/demo-media/ide/artifacts/${id}/content`,
      });

      render(
        <TimelineStudioPanel
          projectId="demo-media"
          latestRevision={4}
          videos={[makeVideo("v1", "first.mp4", 4), makeVideo("v2", "second.mp4", 4)]}
        />,
      );

      await screen.findByLabelText("Subtitle text for c1");
      await waitFor(() => expect(addTextTrackCalls).toContain("Subtitle preview video first.mp4"));

      const slider = screen.getByRole("slider", { name: "Subtitle track timeline" });
      vi.spyOn(slider, "getBoundingClientRect").mockReturnValue({
        left: 0,
        right: 400,
        width: 400,
        top: 0,
        bottom: 56,
        height: 56,
        x: 0,
        y: 0,
        toJSON: () => ({}),
      });

      const trimEnd = screen.getByLabelText("Trim end of c1");
      fireEvent.pointerDown(trimEnd, { clientX: 200 });
      fireEvent.pointerMove(trimEnd, { clientX: 150 });
      fireEvent.pointerUp(trimEnd);

      expect((screen.getByLabelText("End time for c1") as HTMLInputElement).value).toBe("1.5");
      fireEvent.click(screen.getByRole("button", { name: "Undo" }));
      expect((screen.getByLabelText("End time for c1") as HTMLInputElement).value).toBe("2");

      // pointerCancel restores pre-drag state without pushing to Undo stack.
      fireEvent.pointerDown(trimEnd, { clientX: 200 });
      fireEvent.pointerMove(trimEnd, { clientX: 120 });
      fireEvent.pointerCancel(trimEnd);
      expect((screen.getByLabelText("End time for c1") as HTMLInputElement).value).toBe("2");

      // Switching video rebinds addTextTrack to the new video element.
      fireEvent.change(screen.getByLabelText("Preview video"), { target: { value: "v2" } });
      await waitFor(() => expect(addTextTrackCalls).toContain("Subtitle preview video second.mp4"));
    } finally {
      HTMLMediaElement.prototype.addTextTrack = origAddTextTrack;
    }
  });
});
