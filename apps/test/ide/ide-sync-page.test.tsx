// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { ProjectIdePage } from "../../src/features/ide/ProjectIdePage";
import { requestProjectSyncReconcile } from "../../src/lib/project-sync";
import { useIdeStore } from "@/features/ide/state/ide-store";
import { useProjectsStore } from "@/shared/state/projects-store";
import { resetSyncStore, useSyncStore } from "../../src/store/sync-store";

class FakeEventSource {
  static instances: FakeEventSource[] = [];
  url: string;
  listeners = new Map<string, Set<(event: Event) => void>>();
  closed = false;

  constructor(url: string) {
    this.url = url;
    FakeEventSource.instances.push(this);
  }

  addEventListener(type: string, listener: (event: Event) => void) {
    const set = this.listeners.get(type) ?? new Set();
    set.add(listener);
    this.listeners.set(type, set);
  }

  removeEventListener(type: string, listener: (event: Event) => void) {
    this.listeners.get(type)?.delete(listener);
  }

  close() {
    this.closed = true;
  }

  emit(type: string, data?: unknown) {
    const event = {
      data: JSON.stringify(data ?? {}),
      lastEventId: "",
    } as MessageEvent<string>;
    for (const listener of [...(this.listeners.get(type) ?? [])]) listener(event as unknown as Event);
  }
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

const project = {
  id: "hc-1",
  name: "High Code",
  description: "",
  kind: "general" as const,
  stackId: "blank",
  authoringMode: "highcode" as const,
  colorId: "blue",
  updatedAt: 1000,
  version: 1,
  elements: [],
};

beforeEach(() => {
  FakeEventSource.instances = [];
  vi.stubGlobal("EventSource", FakeEventSource);
  resetSyncStore();
  useIdeStore.getState().disposeProject();
  useProjectsStore.setState({ status: "ready", projects: [project], error: null });
});

afterEach(() => {
  cleanup();
  useIdeStore.getState().disposeProject();
  resetSyncStore();
  vi.unstubAllGlobals();
  FakeEventSource.instances = [];
});

describe("ProjectIdePage project sync wiring", () => {
  it("uses one shared coordinator EventSource, reconciles authoritative heads, and reports truthful footer status", async () => {
    let revision = 1;
    const contentRevisions: number[] = [];
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/projects/hc-1/files/tree") {
        return jsonResponse({
          projectId: "hc-1",
          revision,
          treeDigest: `d${revision}`,
          fileCount: 1,
          totalBytes: 10,
          files: [{ path: "README.md", size: 10, sha256: `sha-${revision}` }],
        });
      }
      if (url.pathname === "/api/v1/projects/hc-1/files/content") {
        const requested = Number(url.searchParams.get("revision") ?? revision);
        contentRevisions.push(requested);
        return jsonResponse({
          path: "README.md",
          content: `# Remote r${revision}`,
          binary: false,
          truncated: false,
          size: 10,
          sha256: `sha-${revision}`,
          revision: requested,
        });
      }
      if (url.pathname === "/api/v1/projects/hc-1/files/history") {
        return jsonResponse({ projectId: "hc-1", revisions: [] });
      }
      if (url.pathname === "/api/v1/projects/hc-1/files/changeset") {
        return jsonResponse({ detail: "not in test" }, init?.method === "POST" ? 409 : 404);
      }
      if (url.pathname === "/api/v1/projects/hc-1") {
        return jsonResponse({ ...project, version: 2, updatedAt: 2000 });
      }
      return jsonResponse({});
    });
    vi.stubGlobal("fetch", fetchMock);

    const { unmount } = render(
      <MemoryRouter initialEntries={["/projects/hc-1/code"]}>
        <Routes>
          <Route path="/projects/:projectId/code" element={<ProjectIdePage />} />
        </Routes>
      </MemoryRouter>,
    );

    expect(FakeEventSource.instances).toHaveLength(1);
    expect(FakeEventSource.instances[0].url).toBe("/api/v1/projects/hc-1/events");
    expect(screen.getByTestId("ide-sync-status")).toHaveTextContent("Sync: Syncing...");

    await waitFor(() => {
      expect(useIdeStore.getState().openTabs[0]?.content).toBe("# Remote r1");
    });
    expect(useSyncStore.getState().projects["hc-1"].transport).toBe("connecting");
    expect(screen.getByTestId("ide-sync-status")).toHaveTextContent("Sync: Syncing...");

    revision = 2;
    FakeEventSource.instances[0].emit("connected", {
      projectId: "hc-1",
      version: 2,
      revision: 2,
      treeDigest: "d2",
      cursor: "c2",
      epoch: "e1",
    });

    await waitFor(() => {
      expect(useIdeStore.getState().revision).toBe(2);
      expect(useIdeStore.getState().openTabs[0]?.content).toBe("# Remote r2");
    });
    await waitFor(() => {
      expect(screen.getByTestId("ide-sync-status")).toHaveTextContent("Sync: Up to date");
    });
    expect(useSyncStore.getState().projects["hc-1"].transport).toBe("connected");
    expect(useSyncStore.getState().projects["hc-1"].resources.base).toEqual({ state: "synced" });
    // Connected onReconcile drove one consistent snapshot fetch, not a duplicate onConnected sync.
    expect(contentRevisions.filter((value) => value === 2)).toHaveLength(1);

    unmount();
    expect(FakeEventSource.instances[0].closed).toBe(true);
  });

  it("awaits the IDE model callback, preserves pending/error while delayed or failed, and clears on retry without a revision bump", async () => {
    let projectMode: "delay" | "ok" = "delay";
    let projectFetches = 0;
    let resolveProject: ((response: Response) => void) | null = null;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = new URL(String(input), "http://localhost");
        if (url.pathname === "/api/v1/projects/hc-1/files/tree") {
          return jsonResponse({
            projectId: "hc-1",
            revision: 1,
            treeDigest: "d1",
            fileCount: 1,
            totalBytes: 10,
            files: [{ path: "README.md", size: 10, sha256: "sha-1" }],
          });
        }
        if (url.pathname === "/api/v1/projects/hc-1/files/content") {
          return jsonResponse({
            path: "README.md",
            content: "# Remote r1",
            binary: false,
            truncated: false,
            size: 10,
            sha256: "sha-1",
            revision: 1,
          });
        }
        if (url.pathname === "/api/v1/projects/hc-1/files/history") {
          return jsonResponse({ projectId: "hc-1", revisions: [] });
        }
        if (url.pathname === "/api/v1/projects/hc-1") {
          projectFetches += 1;
          if (projectMode === "delay") {
            return new Promise<Response>((resolve) => {
              resolveProject = resolve;
            });
          }
          return jsonResponse({
            ...project,
            name: "Remote Model",
            version: 2,
            updatedAt: 2000,
            elements: [],
          });
        }
        return jsonResponse({ code: "not_found", message: "not found" }, 404);
      }),
    );

    render(
      <MemoryRouter initialEntries={["/projects/hc-1/code"]}>
        <Routes>
          <Route path="/projects/:projectId/code" element={<ProjectIdePage />} />
        </Routes>
      </MemoryRouter>,
    );
    await waitFor(() => {
      expect(useIdeStore.getState().openTabs[0]?.content).toBe("# Remote r1");
    });
    FakeEventSource.instances[0].emit("connected", {
      projectId: "hc-1",
      version: 1,
      revision: 1,
      treeDigest: "d1",
      cursor: "e1:1",
      epoch: "e1",
    });
    await waitFor(() => expect(useSyncStore.getState().projects["hc-1"].transport).toBe("connected"));

    FakeEventSource.instances[0].emit("project.updated", { version: 2 });
    await waitFor(() => expect(projectFetches).toBe(1));
    expect(useSyncStore.getState().projects["hc-1"].resources.model).toEqual({ state: "pending" });
    resolveProject!(
      jsonResponse(
        { code: "unavailable", title: "Unavailable", detail: "Project read failed." },
        503,
      ),
    );
    await waitFor(() =>
      expect(useSyncStore.getState().projects["hc-1"].resources.model?.state).toBe("error"),
    );
    expect(useSyncStore.getState().projects["hc-1"].resources.model?.error).toBeTruthy();

    projectMode = "ok";
    FakeEventSource.instances[0].emit("project.updated", { version: 2 });
    await waitFor(() => expect(projectFetches).toBe(2));
    await waitFor(() => {
      expect(useSyncStore.getState().projects["hc-1"].resources.model).toEqual({ state: "synced" });
    });
    expect(useProjectsStore.getState().projects.find((item) => item.id === "hc-1")?.version).toBe(2);
  });

  it("clears source and model errors through a broad same-head retry", async () => {
    let serverRevision = 1;
    let treeFails = false;
    let modelFails = false;
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = new URL(String(input), "http://localhost");
      if (url.pathname === "/api/v1/projects/hc-1/head") {
        return jsonResponse({
          projectId: "hc-1",
          version: 2,
          revision: 2,
          treeDigest: "d2",
          cursor: "e1:2",
          epoch: "e1",
        });
      }
      if (url.pathname === "/api/v1/projects/hc-1/files/tree") {
        if (treeFails) return jsonResponse({ code: "unavailable", detail: "tree failed" }, 503);
        return jsonResponse({
          projectId: "hc-1",
          revision: serverRevision,
          treeDigest: `d${serverRevision}`,
          fileCount: 1,
          totalBytes: 10,
          files: [{ path: "README.md", size: 10, sha256: `sha-${serverRevision}` }],
        });
      }
      if (url.pathname === "/api/v1/projects/hc-1/files/content") {
        return jsonResponse({
          path: "README.md",
          content: `# Remote r${serverRevision}`,
          binary: false,
          truncated: false,
          size: 10,
          sha256: `sha-${serverRevision}`,
          revision: serverRevision,
        });
      }
      if (url.pathname === "/api/v1/projects/hc-1/files/history") {
        return jsonResponse({ projectId: "hc-1", revisions: [] });
      }
      if (url.pathname === "/api/v1/projects/hc-1") {
        if (modelFails) return jsonResponse({ code: "unavailable", detail: "model failed" }, 503);
        return jsonResponse({ ...project, name: "Remote Model", version: 2, updatedAt: 2000, elements: [] });
      }
      return jsonResponse({ code: "not_found", message: "not found" }, 404);
    });
    vi.stubGlobal("fetch", fetchMock);

    render(
      <MemoryRouter initialEntries={["/projects/hc-1/code"]}>
        <Routes>
          <Route path="/projects/:projectId/code" element={<ProjectIdePage />} />
        </Routes>
      </MemoryRouter>,
    );
    await waitFor(() => expect(useIdeStore.getState().openTabs[0]?.content).toBe("# Remote r1"));
    FakeEventSource.instances[0].emit("connected", {
      projectId: "hc-1",
      version: 1,
      revision: 1,
      treeDigest: "d1",
      cursor: "e1:1",
      epoch: "e1",
    });
    await waitFor(() => expect(useSyncStore.getState().projects["hc-1"].transport).toBe("connected"));

    treeFails = true;
    FakeEventSource.instances[0].emit("source.updated", { revision: 2, treeDigest: "d2", changedPaths: ["README.md"] });
    await waitFor(() => expect(useSyncStore.getState().projects["hc-1"].resources.source?.state).toBe("error"));

    treeFails = false;
    serverRevision = 2;
    modelFails = true;
    FakeEventSource.instances[0].emit("project.updated", { version: 2 });
    await waitFor(() => expect(useSyncStore.getState().projects["hc-1"].resources.model?.state).toBe("error"));
    expect(useSyncStore.getState().projects["hc-1"].resources.source?.state).toBe("error");

    modelFails = false;
    await act(async () => {
      requestProjectSyncReconcile("hc-1", "manual");
      await Promise.resolve();
    });
    await waitFor(() => {
      expect(useSyncStore.getState().projects["hc-1"].resources).toMatchObject({
        base: { state: "synced" },
        source: { state: "synced" },
        model: { state: "synced" },
      });
    });
    expect(useIdeStore.getState().revision).toBe(2);
    expect(useProjectsStore.getState().projects.find((item) => item.id === "hc-1")?.version).toBe(2);
  });

  it("recovers a missed model update from an unchanged-source head and retries the same head after failure", async () => {
    let projectMode: "delay" | "fail" | "ok" = "delay";
    let projectFetches = 0;
    let resolveProject: ((response: Response) => void) | null = null;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = new URL(String(input), "http://localhost");
        if (url.pathname === "/api/v1/projects/hc-1/head") {
          return jsonResponse({
            projectId: "hc-1",
            version: 2,
            revision: 1,
            treeDigest: "d1",
            cursor: "e1:2",
            epoch: "e1",
          });
        }
        if (url.pathname === "/api/v1/projects/hc-1/files/tree") {
          return jsonResponse({
            projectId: "hc-1",
            revision: 1,
            treeDigest: "d1",
            fileCount: 1,
            totalBytes: 10,
            files: [{ path: "README.md", size: 10, sha256: "sha-1" }],
          });
        }
        if (url.pathname === "/api/v1/projects/hc-1/files/content") {
          return jsonResponse({
            path: "README.md",
            content: "# Remote r1",
            binary: false,
            truncated: false,
            size: 10,
            sha256: "sha-1",
            revision: 1,
          });
        }
        if (url.pathname === "/api/v1/projects/hc-1/files/history") {
          return jsonResponse({ projectId: "hc-1", revisions: [] });
        }
        if (url.pathname === "/api/v1/projects/hc-1") {
          projectFetches += 1;
          if (projectMode === "delay") {
            return new Promise<Response>((resolve) => {
              resolveProject = resolve;
            });
          }
          if (projectMode === "fail") {
            return jsonResponse({ code: "unavailable", detail: "model failed" }, 503);
          }
          return jsonResponse({ ...project, name: "Remote Model", version: 2, updatedAt: 2000 });
        }
        return jsonResponse({ code: "not_found", message: "not found" }, 404);
      }),
    );

    render(
      <MemoryRouter initialEntries={["/projects/hc-1/code"]}>
        <Routes>
          <Route path="/projects/:projectId/code" element={<ProjectIdePage />} />
        </Routes>
      </MemoryRouter>,
    );
    await waitFor(() => expect(useIdeStore.getState().openTabs[0]?.content).toBe("# Remote r1"));
    FakeEventSource.instances[0].emit("connected", {
      projectId: "hc-1",
      version: 1,
      revision: 1,
      treeDigest: "d1",
      cursor: "e1:1",
      epoch: "e1",
    });
    await waitFor(() => {
      expect(useSyncStore.getState().projects["hc-1"].resources).toMatchObject({
        base: { state: "synced" },
        source: { state: "synced" },
        model: { state: "synced" },
      });
      expect(screen.getByTestId("ide-sync-status")).toHaveTextContent("Sync: Up to date");
    });

    requestProjectSyncReconcile("hc-1", "manual");
    await waitFor(() => expect(projectFetches).toBe(1));
    expect(screen.getByTestId("ide-sync-status")).not.toHaveTextContent("Sync: Up to date");

    resolveProject!(jsonResponse({ code: "unavailable", detail: "model failed" }, 503));
    await waitFor(() => {
      expect(useSyncStore.getState().projects["hc-1"].resources.model?.state).toBe("error");
    });
    expect(screen.getByTestId("ide-sync-status")).toHaveTextContent("Sync: Sync failed");

    projectMode = "ok";
    requestProjectSyncReconcile("hc-1", "manual");
    await waitFor(() => expect(projectFetches).toBe(2));
    await waitFor(() => {
      expect(useSyncStore.getState().projects["hc-1"].resources).toMatchObject({
        base: { state: "synced" },
        source: { state: "synced" },
        model: { state: "synced" },
      });
      expect(useProjectsStore.getState().projects.find((item) => item.id === "hc-1")?.version).toBe(2);
      expect(screen.getByTestId("ide-sync-status")).toHaveTextContent("Sync: Up to date");
    });
    expect(useIdeStore.getState().revision).toBe(1);
  });
});
