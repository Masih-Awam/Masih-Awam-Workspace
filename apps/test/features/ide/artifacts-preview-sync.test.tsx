// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { IdeArtifactsResponse, IdeArtifactRecord } from "@/features/ide/domain/artifacts";

type Handlers = Record<string, ((...args: unknown[]) => unknown) | undefined>;

const sync = vi.hoisted(() => ({
  handlers: new Map<string, Handlers>(),
  unsubscribe: vi.fn(),
}));
const artifactsApi = vi.hoisted(() => ({
  listIdeArtifactsApi: vi.fn(),
  deleteIdeArtifactApi: vi.fn(),
}));

vi.mock("@/lib/project-sync", () => ({
  subscribeProjectSync: vi.fn((projectId: string, handlers: Handlers) => {
    sync.handlers.set(projectId, handlers);
    return sync.unsubscribe;
  }),
  subscribeCatalogSync: vi.fn(() => () => {}),
  requestProjectSyncReconcile: vi.fn(),
}));
vi.mock("@/features/ide/api/ide-artifacts-api", () => artifactsApi);

import { IdeArtifactsTab } from "@/features/ide/artifacts/IdeArtifactsTab";

function artifact(id: string, label: string, extra: Partial<IdeArtifactRecord> = {}): IdeArtifactRecord {
  return {
    id,
    projectId: "p1",
    revision: 1,
    treeDigest: "digest",
    jobId: `job-${id}`,
    taskId: "make:render",
    declaredPath: `dist/${id}.mp4`,
    label,
    filename: `${id}.mp4`,
    category: "video",
    viewerKind: "video",
    mediaType: "video/mp4",
    sizeBytes: 1024,
    sha256: "a".repeat(64),
    status: "ready",
    provenance: "WORKSPACE_SANDBOX_DEV",
    trustedForPublish: false,
    quarantined: false,
    stale: false,
    latestRevision: 1,
    metadata: { videoCodec: "h264", hasVideo: true, durationSec: 1 },
    actor: "owner",
    createdAt: "2026-12-27T01:00:00Z",
    contentUrl: `/api/v1/projects/p1/ide/artifacts/${id}/content`,
    ...extra,
  };
}

function response(artifacts: IdeArtifactRecord[], latestRevision = 1): IdeArtifactsResponse {
  return {
    projectId: "p1",
    latestRevision,
    targets: [{ name: "render", title: "Render Motion", outputs: [{ path: "dist/a.mp4" }] }],
    policy: {
      maxArtifactBytes: 1024,
      maxProjectQuotaBytes: 4096,
      maxArtifactsPerProject: 10,
      maxOutputsPerTarget: 4,
      maxMediaDurationSec: 10,
      maxMediaWidth: 1920,
      maxMediaHeight: 1080,
      maxMediaFps: 60,
    },
    recentJobs: [],
    artifacts,
  };
}

describe("IdeArtifactsTab centralized sync", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    sync.handlers.clear();
    Object.defineProperty(document, "hidden", { configurable: true, value: false });
  });
  afterEach(() => {
    cleanup();
    Object.defineProperty(document, "hidden", { configurable: true, value: false });
  });

  it("refreshes on source and artifact resource events while preserving selected media and refresh metadata", async () => {
    const first = response([artifact("a", "Alpha"), artifact("b", "Beta")]);
    const refreshed = response([artifact("a", "Alpha"), artifact("b", "Beta")], 2);
    artifactsApi.listIdeArtifactsApi
      .mockResolvedValueOnce({ ok: true, data: first })
      .mockResolvedValueOnce({ ok: true, data: refreshed })
      .mockResolvedValueOnce({ ok: true, data: refreshed });

    render(<IdeArtifactsTab projectId="p1" />);
    expect(await screen.findByLabelText("Video player for a.mp4")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("option", { name: /Beta/i }));
    const player = await screen.findByLabelText("Video player for b.mp4");
    expect(player).toBeInTheDocument();

    const handlers = sync.handlers.get("p1");
    await act(async () => {
      await handlers?.onSourceUpdated?.({ revision: 2 });
    });
    await waitFor(() => expect(artifactsApi.listIdeArtifactsApi).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(screen.getByText("Stale (rev 1 vs 2)")).toBeInTheDocument());
    expect(screen.getByRole("option", { name: /Beta/i })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByLabelText("Video player for b.mp4")).toBe(player);

    await act(async () => {
      await handlers?.onResourceUpdated?.({ resource: "other" });
    });
    expect(artifactsApi.listIdeArtifactsApi).toHaveBeenCalledTimes(2);

    await act(async () => {
      await handlers?.onResourceUpdated?.({ resource: "artifacts" });
    });
    await waitFor(() => expect(artifactsApi.listIdeArtifactsApi).toHaveBeenCalledTimes(3));
  });

  it("skips hidden refreshes and reconciles when visible again", async () => {
    artifactsApi.listIdeArtifactsApi.mockResolvedValue({ ok: true, data: response([artifact("a", "Alpha")]) });
    render(<IdeArtifactsTab projectId="p1" />);
    await screen.findByRole("option", { name: /Alpha/i });
    expect(artifactsApi.listIdeArtifactsApi).toHaveBeenCalledTimes(1);

    Object.defineProperty(document, "hidden", { configurable: true, value: true });
    const handlers = sync.handlers.get("p1");
    await act(async () => {
      await handlers?.onSourceUpdated?.({ revision: 2 });
      document.dispatchEvent(new Event("visibilitychange"));
    });
    expect(artifactsApi.listIdeArtifactsApi).toHaveBeenCalledTimes(1);

    Object.defineProperty(document, "hidden", { configurable: true, value: false });
    await act(async () => {
      document.dispatchEvent(new Event("visibilitychange"));
    });
    await waitFor(() => expect(artifactsApi.listIdeArtifactsApi).toHaveBeenCalledTimes(2));
  });
});
