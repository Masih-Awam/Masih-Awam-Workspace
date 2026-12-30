// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

type Handlers = Record<string, ((...args: unknown[]) => unknown) | undefined>;

const sync = vi.hoisted(() => ({
  handlers: new Map<string, Handlers>(),
  unsubscribe: vi.fn(),
}));
const workloads = vi.hoisted(() => ({
  getIdePreviewStatusApi: vi.fn(),
  startIdePreviewApi: vi.fn(),
  stopIdePreviewApi: vi.fn(),
}));

vi.mock("@/lib/project-sync", () => ({
  subscribeProjectSync: vi.fn((projectId: string, handlers: Handlers) => {
    sync.handlers.set(projectId, handlers);
    return sync.unsubscribe;
  }),
  subscribeCatalogSync: vi.fn(() => () => {}),
  requestProjectSyncReconcile: vi.fn(),
}));
vi.mock("@/features/ide/api/ide-workloads-api", () => workloads);

import { IdePreviewPanel } from "@/features/ide/IdePreviewPanel";

describe("IdePreviewPanel centralized sync", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    sync.handlers.clear();
    Object.defineProperty(document, "hidden", { configurable: true, value: false });
  });
  afterEach(() => {
    cleanup();
    Object.defineProperty(document, "hidden", { configurable: true, value: false });
  });

  it("refreshes read-only status on source events and reports stale without auto restarting", async () => {
    workloads.getIdePreviewStatusApi
      .mockResolvedValueOnce({
        ok: true,
        data: {
          projectId: "p1",
          running: true,
          stale: false,
          revision: 2,
          latestRevision: 2,
          proxyBaseUrl: "/api/v1/projects/p1/ide/preview/proxy/",
        },
      })
      .mockResolvedValueOnce({
        ok: true,
        data: {
          projectId: "p1",
          running: true,
          stale: true,
          revision: 2,
          latestRevision: 3,
          proxyBaseUrl: "/api/v1/projects/p1/ide/preview/proxy/",
        },
      });

    render(<IdePreviewPanel projectId="p1" revision={2} previewSupported />);
    expect(await screen.findByText("running · r2")).toBeInTheDocument();
    expect(screen.getByTitle("Isolated project preview")).toBeInTheDocument();
    expect(workloads.getIdePreviewStatusApi).toHaveBeenCalledTimes(1);

    await act(async () => {
      await sync.handlers.get("p1")?.onSourceUpdated?.({ revision: 3 });
    });
    await waitFor(() =>
      expect(screen.getByText("stale (running r2, latest r3)")).toBeInTheDocument(),
    );
    expect(workloads.getIdePreviewStatusApi).toHaveBeenCalledTimes(2);
    expect(workloads.startIdePreviewApi).not.toHaveBeenCalled();
    expect(workloads.stopIdePreviewApi).not.toHaveBeenCalled();
    expect(screen.getByTitle("Isolated project preview")).toBeInTheDocument();
  });
});
