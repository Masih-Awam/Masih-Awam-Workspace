// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { IdeArtifactsResponse, IdeArtifactRecord } from "@/features/ide/domain/artifacts";
import type { ProjectSyncHandlers } from "../../../src/lib/project-sync-types";
import { useDependencyStore } from "../../../src/store/dependency-store";
import {
  IDS,
  jsonResponse,
  makeSummary,
  type FetchCall,
} from "./dependency-graph-test-fixtures";

const syncMock = vi.hoisted(() => ({
  handlers: new Map<string, ProjectSyncHandlers>(),
  unsubscribe: vi.fn(),
}));
const artifactsApi = vi.hoisted(() => ({
  listIdeArtifactsApi: vi.fn(),
  deleteIdeArtifactApi: vi.fn(),
}));

vi.mock("@/lib/project-sync", () => ({
  subscribeProjectSync: vi.fn((projectId: string, handlers: ProjectSyncHandlers) => {
    syncMock.handlers.set(projectId, handlers);
    return syncMock.unsubscribe;
  }),
  subscribeCatalogSync: vi.fn(() => () => {}),
  requestProjectSyncReconcile: vi.fn(),
}));
vi.mock("@/features/ide/api/ide-artifacts-api", () => artifactsApi);

import { IdeArtifactsTab } from "../../../src/features/ide/artifacts/IdeArtifactsTab";
import { HighCodeDependenciesSidebar } from "../../../src/features/ide/dependencies/HighCodeDependenciesSidebar";

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { promise, resolve };
}

function artifact(id: string, label: string): IdeArtifactRecord {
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
  };
}

function artifactsResponse(artifacts: IdeArtifactRecord[]): IdeArtifactsResponse {
  return {
    projectId: "p1",
    latestRevision: 1,
    targets: [],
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

const head = {
  projectId: IDS.project,
  version: 4,
  revision: 4,
  treeDigest: "d4",
  cursor: "e1:4",
  epoch: "e1",
};

beforeEach(() => {
  vi.clearAllMocks();
  syncMock.handlers.clear();
  useDependencyStore.getState().reset();
  Object.defineProperty(document, "hidden", { configurable: true, value: false });
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  useDependencyStore.getState().reset();
  Object.defineProperty(document, "hidden", { configurable: true, value: false });
});

describe("visible consumer sync outcomes", () => {
  it("sidebar awaits the applied summary fetch, reports failure, skips duplicate connected handler, and owns dependencies", async () => {
    const initial = makeSummary();
    const updated = makeSummary({ capturedAt: "2026-12-28T00:10:00Z" });
    const delayed = deferred<Response>();
    const calls: FetchCall[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const raw = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
        const url = new URL(raw, "http://localhost");
        const method = (init?.method ?? "GET").toUpperCase();
        calls.push({ method, url: raw, body: null });
        if (method === "GET" && url.pathname.endsWith("/dependencies")) {
          if (calls.filter((c) => c.method === "GET" && new URL(c.url, "http://localhost").pathname.endsWith("/dependencies")).length === 1) {
            return jsonResponse(initial);
          }
          if (calls.filter((c) => c.method === "GET" && new URL(c.url, "http://localhost").pathname.endsWith("/dependencies")).length === 2) {
            return delayed.promise;
          }
          return jsonResponse({ code: "dependency_service_error", detail: "Dependencies unavailable.", error: "Dependencies unavailable." }, 500);
        }
        return jsonResponse({ code: "unexpected", message: "unexpected request" }, 500);
      }),
    );

    render(
      <HighCodeDependenciesSidebar
        projectId={IDS.project}
        revision={4}
        dirty={false}
        sidebarWidth={260}
        onOpenFile={vi.fn()}
      />,
    );
    await screen.findByText("minimist");
    const handlers = syncMock.handlers.get(IDS.project);
    expect(handlers?.onConnected).toBeUndefined();
    expect(handlers?.ownedResources).toEqual(["dependencies"]);

    let settled = false;
    const reconcile = Promise.resolve(handlers!.onReconcile?.(head, "connected")).then((result) => {
      settled = true;
      return result;
    });
    const dependencyGets = () =>
      calls.filter(
        (c) =>
          c.method === "GET" &&
          new URL(c.url, "http://localhost").pathname.endsWith("/dependencies"),
      );
    await waitFor(() => expect(dependencyGets()).toHaveLength(2));
    expect(settled).toBe(false);
    await act(async () => {
      delayed.resolve(jsonResponse(updated));
      await expect(reconcile).resolves.toBe("synced");
    });
    expect(useDependencyStore.getState().summary?.capturedAt).toBe("2026-12-28T00:10:00Z");

    await expect(Promise.resolve(handlers!.onReconcile?.(head, "manual"))).rejects.toThrow();
    expect(useDependencyStore.getState().summaryError).toBeTruthy();
    expect(calls.some((c) => c.method === "POST")).toBe(false);
  });

  it("artifacts tab awaits applied list outcomes, rejects failure, skips hidden refreshes, and owns artifacts", async () => {
    const first = artifactsResponse([artifact("a", "Alpha")]);
    const second = artifactsResponse([artifact("a", "Alpha"), artifact("b", "Beta")]);
    const delayed = deferred<{ ok: true; data: IdeArtifactsResponse }>();
    artifactsApi.listIdeArtifactsApi
      .mockResolvedValueOnce({ ok: true, data: first })
      .mockReturnValueOnce(delayed.promise)
      .mockResolvedValueOnce({ ok: false, message: "Artifacts unavailable." });

    render(<IdeArtifactsTab projectId="p1" />);
    await screen.findByLabelText("Video player for a.mp4");
    const handlers = syncMock.handlers.get("p1");
    expect(handlers?.onConnected).toBeUndefined();
    expect(handlers?.ownedResources).toEqual(["artifacts"]);

    let settled = false;
    const refresh = Promise.resolve(handlers!.onSourceUpdated?.({ projectId: "p1", revision: 2, broad: true })).then((result) => {
      settled = true;
      return result;
    });
    await waitFor(() => expect(artifactsApi.listIdeArtifactsApi).toHaveBeenCalledTimes(2));
    expect(settled).toBe(false);
    await act(async () => {
      delayed.resolve({ ok: true, data: second });
      await expect(refresh).resolves.toBe("synced");
    });
    await screen.findByText(/Beta/i);

    await expect(
      Promise.resolve(handlers!.onResourceUpdated?.({ type: "resource.updated", resource: "artifacts", fingerprint: "fp-2" })),
    ).rejects.toThrow("Artifacts unavailable.");
    const calls = artifactsApi.listIdeArtifactsApi.mock.calls.length;

    Object.defineProperty(document, "hidden", { configurable: true, value: true });
    await expect(
      Promise.resolve(handlers!.onSourceUpdated?.({ projectId: "p1", revision: 3, broad: true })),
    ).resolves.toBe("skipped");
    expect(artifactsApi.listIdeArtifactsApi).toHaveBeenCalledTimes(calls);
  });
});
