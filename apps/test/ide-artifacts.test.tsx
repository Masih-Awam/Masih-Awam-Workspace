// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, waitFor, fireEvent } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { IdeArtifactsTab } from "@/features/ide/artifacts/IdeArtifactsTab";
import * as artifactsApi from "@/features/ide/api/ide-artifacts-api";
import * as ideApi from "@/features/ide/api/ide-api";
import type { IdeArtifactsResponse } from "@/features/ide/domain/artifacts";

vi.mock("@/features/ide/api/ide-artifacts-api");
vi.mock("@/features/ide/api/ide-api", async (orig) => {
  const actual = await orig<typeof import("@/features/ide/api/ide-api")>();
  return {
    ...actual,
    startIdeJobApi: vi.fn(),
    getIdeJobApi: vi.fn(),
    cancelIdeJobApi: vi.fn(),
  };
});

const sampleResponse: IdeArtifactsResponse = {
  projectId: "proj-1",
  latestRevision: 3,
  targets: [
    {
      name: "render",
      title: "Render Motion",
      outputs: [{ path: "dist/motion.mp4" }, { path: "dist/soundtrack.mp3" }],
    },
  ],
  policy: {
    maxArtifactBytes: 64 * 1024 * 1024,
    maxProjectQuotaBytes: 256 * 1024 * 1024,
    maxArtifactsPerProject: 50,
    maxOutputsPerTarget: 16,
    maxMediaDurationSec: 300,
    maxMediaWidth: 3840,
    maxMediaHeight: 2160,
    maxMediaFps: 60,
  },
  recentJobs: [],
  artifacts: [
    {
      id: "art-mp4",
      projectId: "proj-1",
      revision: 3,
      treeDigest: "abc",
      jobId: "job-1",
      taskId: "make:render",
      declaredPath: "dist/motion.mp4",
      label: "Motion MP4",
      filename: "motion.mp4",
      category: "video",
      viewerKind: "video",
      mediaType: "video/mp4",
      sizeBytes: 102400,
      sha256: "a".repeat(64),
      status: "ready",
      provenance: "WORKSPACE_SANDBOX_DEV",
      trustedForPublish: false,
      quarantined: false,
      stale: false,
      latestRevision: 3,
      metadata: {
        videoCodec: "h264",
        audioCodec: "aac",
        hasVideo: true,
        hasAudio: true,
        width: 640,
        height: 360,
        durationSec: 2.5,
        decodeVerified: true,
      },
      actor: "owner",
      createdAt: "2026-12-27T01:00:00Z",
      contentUrl: "/api/v1/projects/proj-1/ide/artifacts/art-mp4/content",
      downloadUrl: "/api/v1/projects/proj-1/ide/artifacts/art-mp4/content?download=1",
    },
    {
      id: "art-mp3",
      projectId: "proj-1",
      revision: 2,
      treeDigest: "def",
      jobId: "job-0",
      taskId: "make:render",
      declaredPath: "dist/soundtrack.mp3",
      label: "Soundtrack MP3",
      filename: "soundtrack.mp3",
      category: "audio",
      viewerKind: "audio",
      mediaType: "audio/mpeg",
      sizeBytes: 32000,
      sha256: "b".repeat(64),
      status: "ready",
      provenance: "WORKSPACE_SANDBOX_DEV",
      trustedForPublish: false,
      quarantined: false,
      stale: true,
      latestRevision: 3,
      metadata: {
        audioCodec: "mp3",
        hasAudio: true,
        durationSec: 2.5,
        decodeVerified: true,
      },
      actor: "owner",
      createdAt: "2026-12-27T00:50:00Z",
      contentUrl: "/api/v1/projects/proj-1/ide/artifacts/art-mp3/content",
      downloadUrl: "/api/v1/projects/proj-1/ide/artifacts/art-mp3/content?download=1",
    },
  ],
};

describe("IdeArtifactsTab", () => {
  afterEach(() => {
    cleanup();
  });

  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("shows skeleton, loads artifacts, switches between video and stale audio, and deletes", async () => {
    vi.mocked(artifactsApi.listIdeArtifactsApi).mockResolvedValue({ ok: true, data: sampleResponse });
    vi.mocked(artifactsApi.deleteIdeArtifactApi).mockResolvedValue({
      ok: true,
      data: { projectId: "proj-1", artifactId: "art-mp4", deleted: true },
    });

    render(<IdeArtifactsTab projectId="proj-1" />);

    expect(screen.getByText(/Loading project artifacts/i)).toBeInTheDocument();

    await waitFor(() => {
      expect(screen.getByText("Render Motion")).toBeInTheDocument();
    });

    expect(screen.getByText("Render Motion")).toBeInTheDocument();
    expect(await screen.findByLabelText("Video player for motion.mp4")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("option", { name: /Soundtrack MP3/i }));
    expect(await screen.findByLabelText("Audio player for soundtrack.mp3")).toBeInTheDocument();
    expect(screen.getByText(/Stale \(rev 2 vs 3\)/i)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Delete soundtrack.mp3" }));
    await waitFor(() => {
      expect(artifactsApi.deleteIdeArtifactApi).toHaveBeenCalledWith("proj-1", "art-mp3");
    });
  });

  it("handles error + retry and triggers Makefile target execution", async () => {
    vi.mocked(artifactsApi.listIdeArtifactsApi)
      .mockResolvedValueOnce({ ok: false, status: 500, message: "Backend unavailable" })
      .mockResolvedValueOnce({ ok: true, data: { ...sampleResponse, artifacts: [] } });
    vi.mocked(ideApi.startIdeJobApi).mockResolvedValue({
      ok: true,
      data: {
        id: "job-2",
        projectId: "proj-1",
        revision: 3,
        treeDigest: "abc",
        taskId: "make:render",
        language: "make",
        tool: "make",
        args: ["--", "render"],
        executionMode: "workspace_sandbox",
        executionLocation: "workspace_sandbox",
        provenance: "WORKSPACE_SANDBOX_DEV",
        trustedForPublish: false,
        sandboxDriver: "bwrap",
        actor: "owner",
        status: "running",
        exitCode: 0,
        startedAt: "2026-12-27T01:05:00Z",
        durationMs: 0,
        outputBytes: 0,
        outputTruncated: false,
      },
    });
    vi.mocked(ideApi.getIdeJobApi).mockResolvedValue({
      ok: true,
      data: {
        job: {
          id: "job-2",
          projectId: "proj-1",
          revision: 3,
          treeDigest: "abc",
          taskId: "make:render",
          language: "make",
          tool: "make",
          args: ["--", "render"],
          executionMode: "workspace_sandbox",
          executionLocation: "workspace_sandbox",
          provenance: "WORKSPACE_SANDBOX_DEV",
          trustedForPublish: false,
          sandboxDriver: "bwrap",
          actor: "owner",
          status: "succeeded",
          exitCode: 0,
          startedAt: "2026-12-27T01:05:00Z",
          durationMs: 500,
          outputBytes: 0,
          outputTruncated: false,
        },
        output: "",
        nextOffset: 0,
        done: true,
      },
    });

    render(<IdeArtifactsTab projectId="proj-1" />);
    await waitFor(() => {
      expect(screen.getByText("Backend unavailable")).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await waitFor(() => {
      expect(screen.getByText("Render Motion")).toBeInTheDocument();
    });

    fireEvent.click(screen.getByRole("button", { name: /Render Motion/i }));
    await waitFor(() => {
      expect(ideApi.startIdeJobApi).toHaveBeenCalledWith("proj-1", "make:render");
    });
  });

  it("surfaces polling error and refreshes on canceled job", async () => {
    vi.mocked(artifactsApi.listIdeArtifactsApi)
      .mockResolvedValueOnce({
        ok: true,
        data: {
          ...sampleResponse,
          artifacts: [],
          recentJobs: [
            {
              id: "job-run",
              projectId: "proj-1",
              revision: 3,
              treeDigest: "abc",
              taskId: "make:render",
              language: "make",
              tool: "make",
              args: ["--", "render"],
              executionMode: "workspace_sandbox",
              executionLocation: "workspace_sandbox",
              provenance: "WORKSPACE_SANDBOX_DEV",
              trustedForPublish: false,
              sandboxDriver: "bwrap",
              actor: "owner",
              status: "running",
              exitCode: 0,
              startedAt: "2026-12-27T01:05:00Z",
              durationMs: 0,
              outputBytes: 0,
              outputTruncated: false,
            },
          ],
        },
      })
      .mockResolvedValueOnce({
        ok: true,
        data: { ...sampleResponse, artifacts: [], recentJobs: [] },
      });
    vi.mocked(ideApi.getIdeJobApi).mockResolvedValueOnce({
      ok: true,
      data: {
        job: {
          id: "job-run",
          projectId: "proj-1",
          revision: 3,
          treeDigest: "abc",
          taskId: "make:render",
          language: "make",
          tool: "make",
          args: ["--", "render"],
          executionMode: "workspace_sandbox",
          executionLocation: "workspace_sandbox",
          provenance: "WORKSPACE_SANDBOX_DEV",
          trustedForPublish: false,
          sandboxDriver: "bwrap",
          actor: "owner",
          status: "canceled",
          exitCode: -1,
          startedAt: "2026-12-27T01:05:00Z",
          durationMs: 100,
          outputBytes: 0,
          outputTruncated: false,
        },
        output: "",
        nextOffset: 0,
        done: true,
      },
    });

    render(<IdeArtifactsTab projectId="proj-1" />);
    await waitFor(() => {
      expect(screen.getByText("Artifact job was canceled.")).toBeInTheDocument();
    });
    expect(artifactsApi.listIdeArtifactsApi).toHaveBeenCalledTimes(2);
  });
});
