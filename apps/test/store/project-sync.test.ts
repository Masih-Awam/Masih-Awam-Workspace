import { afterEach, describe, expect, it, vi } from "vitest";
import { projectSyncPresentation } from "../../src/domain/sync";
import type { ProjectSyncHead } from "../../src/domain/sync";
import { subscribeCatalogSync, requestProjectSyncReconcile, subscribeProjectSync } from "../../src/lib/project-sync";
import { resetSyncStore, setProjectSyncResource, useSyncStore } from "../../src/store/sync-store";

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

  emit(type: string, data?: unknown, lastEventId?: string) {
    const event = {
      data: typeof data === "string" ? data : JSON.stringify(data ?? {}),
      lastEventId: lastEventId ?? "",
    } as MessageEvent<string>;
    for (const listener of [...(this.listeners.get(type) ?? [])]) listener(event as unknown as Event);
  }
}

function installEventSource() {
  FakeEventSource.instances = [];
  vi.stubGlobal("EventSource", FakeEventSource);
}

function head(projectId: string, revision: number, overrides: Partial<ProjectSyncHead> = {}): ProjectSyncHead {
  return {
    projectId,
    version: revision,
    revision,
    treeDigest: `d${revision}`,
    cursor: `c${revision}`,
    epoch: "e1",
    ...overrides,
  };
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

function stubHeadFetch(handler: (projectId: string, call: number) => Response | Promise<Response>) {
  let call = 0;
  const mock = vi.fn(async (input: RequestInfo | URL) => {
    const url = String(input);
    const match = /\/api\/v1\/projects\/([^/]+)\/head$/.exec(url);
    if (!match) return jsonResponse({ error: "not_found" }, 404);
    call += 1;
    return handler(decodeURIComponent(match[1]), call);
  });
  vi.stubGlobal("fetch", mock);
  return mock;
}

async function flush(times = 20): Promise<void> {
  for (let i = 0; i < times; i += 1) await Promise.resolve();
}

function fakeDocument(initialHidden = false) {
  const listeners = new Map<string, Set<() => void>>();
  const doc = {
    hidden: initialHidden,
    addEventListener: (type: string, fn: () => void) => {
      const set = listeners.get(type) ?? new Set();
      set.add(fn);
      listeners.set(type, set);
    },
    removeEventListener: (type: string, fn: () => void) => {
      listeners.get(type)?.delete(fn);
    },
    dispatch: (type: string) => {
      for (const fn of [...(listeners.get(type) ?? [])]) fn();
    },
  };
  return doc;
}

function fakeWindow() {
  const listeners = new Map<string, Set<() => void>>();
  return {
    addEventListener: (type: string, fn: () => void) => {
      const set = listeners.get(type) ?? new Set();
      set.add(fn);
      listeners.set(type, set);
    },
    removeEventListener: (type: string, fn: () => void) => {
      listeners.get(type)?.delete(fn);
    },
    dispatch: (type: string) => {
      for (const fn of [...(listeners.get(type) ?? [])]) fn();
    },
  };
}

const cleanups: Array<() => void> = [];

afterEach(() => {
  for (const cleanup of cleanups.splice(0)) cleanup();
  vi.clearAllTimers();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  resetSyncStore();
  FakeEventSource.instances = [];
});

describe("sync presentation", () => {
  it("reports truthful labels and only Up to date when connected and synced", () => {
    expect(projectSyncPresentation(undefined, "p").label).toBe("Syncing...");
    expect(
      projectSyncPresentation({ projects: { p: { transport: "connecting", resources: {} } } }, "p").label,
    ).toBe("Syncing...");
    expect(
      projectSyncPresentation({ p: { transport: "reconnecting", resources: { base: { state: "synced" } } } }, "p").label,
    ).toBe("Reconnecting...");
    expect(
      projectSyncPresentation({ p: { transport: "unauthorized", resources: {} } }, "p").label,
    ).toBe("Signed out");
    expect(
      projectSyncPresentation({ p: { transport: "connected", resources: { base: { state: "error", error: "boom" } } } }, "p", ["base", "source"]),
    ).toMatchObject({ label: "Sync failed", detail: "boom", tone: "destructive" });
    expect(
      projectSyncPresentation({ p: { transport: "connected", resources: { base: { state: "synced" }, source: { state: "conflict" } } } }, "p", ["base", "source"]),
    ).toMatchObject({ label: "Conflict", tone: "destructive" });
    expect(
      projectSyncPresentation({ p: { transport: "connected", resources: { base: { state: "synced" }, source: { state: "pending" } } } }, "p", ["base", "source"]),
    ).toMatchObject({ label: "Syncing...", tone: "warning" });
    expect(
      projectSyncPresentation({ p: { transport: "connected", resources: { base: { state: "synced" } } } }, "p"),
    ).toMatchObject({ label: "Up to date", tone: "success" });
    expect(
      projectSyncPresentation({ p: { transport: "connected", resources: {} } }, "p", ["base"]),
    ).toMatchObject({ label: "Up to date" });
  });

  it("stores resource states independently without clobbering transport", () => {
    useSyncStore.setState({
      projects: { p: { transport: "connected", resources: {} } },
      catalog: { transport: "idle" },
    });
    setProjectSyncResource("p", "source", "pending");
    expect(useSyncStore.getState().projects.p).toMatchObject({
      transport: "connected",
      resources: { source: { state: "pending" } },
    });
    setProjectSyncResource("p", "source", "error", "fetch failed");
    expect(useSyncStore.getState().projects.p.resources.source).toEqual({
      state: "error",
      error: "fetch failed",
    });
  });
});

describe("project sync coordinator", () => {
  it("shares one EventSource per project by refcount and cleans up on the last unsubscribe", async () => {
    installEventSource();
    const firstConnected = vi.fn(() => "synced" as const);
    const firstReconcile = vi.fn(() => "synced" as const);
    const secondReconcile = vi.fn(() => "synced" as const);
    const u1 = subscribeProjectSync("proj 1", { onConnected: firstConnected, onReconcile: firstReconcile });
    const u2 = subscribeProjectSync("proj 1", { onReconcile: secondReconcile });
    cleanups.push(u1, u2);

    expect(FakeEventSource.instances).toHaveLength(1);
    const source = FakeEventSource.instances[0];
    expect(source.url).toBe("/api/v1/projects/proj%201/events");
    expect(useSyncStore.getState().projects["proj 1"].transport).toBe("connecting");

    source.emit("connected", head("proj 1", 2));
    expect(useSyncStore.getState().projects["proj 1"].transport).toBe("connected");
    await flush();

    expect(firstConnected).toHaveBeenCalledTimes(1);
    expect(firstConnected).toHaveBeenCalledWith(head("proj 1", 2), { reset: false, reconnected: false });
    expect(firstReconcile).toHaveBeenCalledWith(head("proj 1", 2), "connected");
    expect(secondReconcile).toHaveBeenCalledWith(head("proj 1", 2), "connected");
    expect(useSyncStore.getState().projects["proj 1"].resources.base).toEqual({ state: "synced" });
    expect(useSyncStore.getState().projects["proj 1"]).toMatchObject({
      observedVersion: 2,
      observedRevision: 2,
      observedTreeDigest: "d2",
    });

    u1();
    expect(source.closed).toBe(false);
    u2();
    expect(source.closed).toBe(true);
    expect(useSyncStore.getState().projects["proj 1"].transport).toBe("idle");
  });

  it("never marks synced just from open/transport and honors reset epochs", async () => {
    installEventSource();
    const onConnected = vi.fn(() => "synced" as const);
    const onReconcile = vi.fn(() => "synced" as const);
    const unsub = subscribeProjectSync("p", { onConnected, onReconcile });
    cleanups.push(unsub);
    const source = FakeEventSource.instances[0];
    source.emit("open");
    expect(useSyncStore.getState().projects.p.transport).toBe("connecting");
    expect(useSyncStore.getState().projects.p.resources.base).toBeUndefined();

    source.emit("connected", head("p", 1, { epoch: "e1" }));
    await flush();
    source.emit("connected", { ...head("p", 2, { epoch: "e2" }), reset: true });
    await flush();
    expect(onConnected).toHaveBeenLastCalledWith(head("p", 2, { epoch: "e2" }), {
      reset: true,
      reconnected: true,
    });
    expect(onReconcile).toHaveBeenLastCalledWith(head("p", 2, { epoch: "e2" }), "reset");
  });

  it("maps conflict and thrown handler errors onto resource state", async () => {
    installEventSource();
    const unsub = subscribeProjectSync("p", {
      onReconcile: () => "conflict",
    });
    cleanups.push(unsub);
    FakeEventSource.instances[0].emit("connected", head("p", 1));
    await flush();
    expect(useSyncStore.getState().projects.p.resources.base).toEqual({ state: "conflict" });

    const unsub2 = subscribeProjectSync("e", {
      onReconcile: () => {
        throw new Error("disk offline");
      },
    });
    cleanups.push(unsub2);
    FakeEventSource.instances[1].emit("connected", head("e", 1));
    await flush();
    expect(useSyncStore.getState().projects.e.resources.base).toEqual({ state: "error", error: "disk offline" });
    expect(
      projectSyncPresentation(useSyncStore.getState().projects, "e"),
    ).toMatchObject({ label: "Sync failed", detail: "disk offline" });
  });

  it("on error sets reconnecting, probes /head, reconnects, and stops on 401", async () => {
    vi.useFakeTimers();
    installEventSource();
    stubHeadFetch(() => jsonResponse({ code: "unauthorized", error: "unauthorized" }, 401));
    const onConnected = vi.fn(() => "synced" as const);
    const onReconcile = vi.fn(() => "synced" as const);
    const unsub = subscribeProjectSync("p", { onConnected, onReconcile });
    cleanups.push(unsub);
    const first = FakeEventSource.instances[0];
    first.emit("error");
    await flush();
    expect(useSyncStore.getState().projects.p.transport).toBe("unauthorized");
    expect(first.closed).toBe(true);
    await vi.advanceTimersByTimeAsync(60000);
    expect(fetch).toHaveBeenCalledTimes(1);
    expect(FakeEventSource.instances).toHaveLength(1);
    expect(onConnected).not.toHaveBeenCalled();
  });

  it("reconnects after transient error and flags reconnected reconcile", async () => {
    vi.useFakeTimers();
    installEventSource();
    const fetchMock = stubHeadFetch(() => jsonResponse(head("p", 3)));
    const onConnected = vi.fn(() => "synced" as const);
    const onReconcile = vi.fn(() => "synced" as const);
    const unsub = subscribeProjectSync("p", { onConnected, onReconcile });
    cleanups.push(unsub);
    const first = FakeEventSource.instances[0];
    first.emit("error");
    await flush();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(first.closed).toBe(true);
    expect(useSyncStore.getState().projects.p.transport).toBe("reconnecting");
    expect(FakeEventSource.instances).toHaveLength(2);
    const second = FakeEventSource.instances[1];
    second.emit("connected", head("p", 3));
    await flush();
    expect(useSyncStore.getState().projects.p.transport).toBe("connected");
    expect(onConnected).toHaveBeenCalledWith(head("p", 3), { reset: false, reconnected: true });
    expect(onReconcile).toHaveBeenCalledWith(head("p", 3), "reconnected");
  });

  it("backs off failed head probes and reconnects once the probe succeeds", async () => {
    vi.useFakeTimers();
    installEventSource();
    const fetchMock = stubHeadFetch((_id, call) => {
      if (call === 1) return jsonResponse({ error: "down" }, 503);
      return jsonResponse(head("p", 2));
    });
    const onReconcile = vi.fn(() => "synced" as const);
    const unsub = subscribeProjectSync("p", { onReconcile });
    cleanups.push(unsub);
    FakeEventSource.instances[0].emit("error");
    await flush();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(FakeEventSource.instances).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(2000);
    await flush();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(FakeEventSource.instances).toHaveLength(2);
    FakeEventSource.instances[1].emit("connected", head("p", 2));
    await flush();
    expect(onReconcile).toHaveBeenCalledWith(head("p", 2), "reconnected");
  });

  it("runs a head check on visibility/online, reconciles even for the same revision, and pauses safety polling hidden", async () => {
    vi.useFakeTimers();
    installEventSource();
    const doc = fakeDocument(false);
    const win = fakeWindow();
    vi.stubGlobal("document", doc);
    vi.stubGlobal("window", win);
    const fetchMock = stubHeadFetch(() => jsonResponse(head("p", 2)));
    const onReconcile = vi.fn(() => "synced" as const);
    const unsub = subscribeProjectSync("p", { onReconcile });
    cleanups.push(unsub);
    const source = FakeEventSource.instances[0];
    source.emit("connected", head("p", 2));
    await flush();
    fetchMock.mockClear();
    onReconcile.mockClear();

    doc.hidden = true;
    doc.dispatch("visibilitychange");
    await vi.advanceTimersByTimeAsync(40000);
    expect(fetchMock).not.toHaveBeenCalled();

    doc.hidden = false;
    doc.dispatch("visibilitychange");
    await flush();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(onReconcile).toHaveBeenCalledWith(head("p", 2), "visibility");

    onReconcile.mockClear();
    win.dispatch("online");
    await flush();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(onReconcile).toHaveBeenCalledWith(head("p", 2), "online");

    fetchMock.mockClear();
    await vi.advanceTimersByTimeAsync(12000);
    await flush();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("uses heads heartbeats to extend the watchdog and reconnects after 45s silence", async () => {
    vi.useFakeTimers();
    installEventSource();
    stubHeadFetch(() => jsonResponse(head("p", 1)));
    const unsub = subscribeProjectSync("p", {});
    cleanups.push(unsub);
    const source = FakeEventSource.instances[0];
    source.emit("connected", head("p", 1));
    await flush();
    await vi.advanceTimersByTimeAsync(20000);
    source.emit("heads", head("p", 1));
    await flush();
    await vi.advanceTimersByTimeAsync(26000);
    expect(useSyncStore.getState().projects.p.transport).toBe("connected");
    expect(FakeEventSource.instances).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(20000);
    await flush();
    expect(useSyncStore.getState().projects.p.transport).toBe("reconnecting");
    expect(source.closed).toBe(true);
    expect(FakeEventSource.instances).toHaveLength(2);
  });

  it("coalesces source.updated bursts, unions changedPaths, and marks gaps/missing paths broad", async () => {
    vi.useFakeTimers();
    installEventSource();
    const batches: Array<{ revision: number; changedPaths?: string[]; broad: boolean }> = [];
    const onSourceUpdated = vi.fn((batch) => {
      batches.push({ revision: batch.revision, changedPaths: batch.changedPaths, broad: batch.broad });
      return "synced" as const;
    });
    const unsub = subscribeProjectSync("p", { onSourceUpdated });
    cleanups.push(unsub);
    const source = FakeEventSource.instances[0];
    source.emit("connected", head("p", 1));
    await flush();

    source.emit("source.updated", { revision: 2, changedPaths: ["a.ts", "b.ts"], treeDigest: "d2" });
    await vi.advanceTimersByTimeAsync(60);
    source.emit("source.updated", { revision: 3, changedPaths: ["b.ts", "c.ts"], treeDigest: "d3" });
    await vi.advanceTimersByTimeAsync(60);
    expect(onSourceUpdated).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(60);
    await flush();
    expect(batches).toEqual([{ revision: 3, changedPaths: ["a.ts", "b.ts", "c.ts"], broad: false }]);

    source.emit("source.updated", { revision: 5, changedPaths: ["gap.ts"] });
    await vi.advanceTimersByTimeAsync(120);
    await flush();
    expect(batches[1]).toMatchObject({ revision: 5, broad: true, changedPaths: ["gap.ts"] });

    source.emit("source.updated", { revision: 6 });
    await vi.advanceTimersByTimeAsync(120);
    await flush();
    expect(batches[2]).toMatchObject({ revision: 6, broad: true });

    source.emit("source.updated", { revision: 7, changedPaths: [] });
    await vi.advanceTimersByTimeAsync(120);
    await flush();
    expect(batches[3]).toMatchObject({ revision: 7, broad: true });
    expect(useSyncStore.getState().projects.p.resources.source).toEqual({ state: "synced" });
  });

  it("bounds source debounce to 500ms and dispatches a trailing reconcile when a new head arrives during a handler", async () => {
    vi.useFakeTimers();
    installEventSource();
    let releaseHandler: (() => void) | null = null;
    const events: string[] = [];
    const onSourceUpdated = vi.fn((batch) => {
      events.push(`source:${batch.revision}`);
      if (batch.revision === 2) {
        return new Promise<"synced">((resolve) => {
          releaseHandler = () => resolve("synced");
        });
      }
      return "synced" as const;
    });
    const onReconcile = vi.fn((_head: ProjectSyncHead | null, reason: string) => {
      events.push(`reconcile:${reason}`);
      return "synced" as const;
    });
    const fetchMock = stubHeadFetch(() => jsonResponse(head("p", 3)));
    const unsub = subscribeProjectSync("p", { onSourceUpdated, onReconcile });
    cleanups.push(unsub);
    const source = FakeEventSource.instances[0];
    source.emit("connected", head("p", 1));
    await flush();
    onReconcile.mockClear();
    events.length = 0;

    source.emit("source.updated", { revision: 2, changedPaths: ["a.ts"] });
    await vi.advanceTimersByTimeAsync(120);
    await flush();
    expect(events).toEqual(["source:2"]);
    expect(releaseHandler).not.toBeNull();

    source.emit("resync_required", {});
    await flush();
    expect(fetchMock).toHaveBeenCalled();
    expect(events).toEqual(["source:2"]);

    releaseHandler!();
    await flush();
    expect(events).toEqual(["source:2", "reconcile:resync_required"]);
    expect(onReconcile).toHaveBeenCalledWith(head("p", 3), "resync_required");

    // Continuous burst cannot postpone dispatch past 500ms from the first event.
    onSourceUpdated.mockClear();
    for (let elapsed = 0; elapsed <= 420; elapsed += 60) {
      source.emit("source.updated", { revision: 3 + elapsed / 60, changedPaths: [`p${elapsed}.ts`] });
      await vi.advanceTimersByTimeAsync(60);
    }
    await vi.advanceTimersByTimeAsync(60);
    await flush();
    expect(onSourceUpdated).toHaveBeenCalledTimes(1);
  });

  it("coalesces latest project.updated and debounces resource.updated", async () => {
    vi.useFakeTimers();
    installEventSource();
    const projectEvents: number[] = [];
    const resourceEvents: string[] = [];
    const unsub = subscribeProjectSync("p", {
      onProjectUpdated: (event) => {
        projectEvents.push(event.version ?? 0);
        return "synced";
      },
      onResourceUpdated: (event) => {
        resourceEvents.push(event.resource ?? "");
        return "synced";
      },
    });
    cleanups.push(unsub);
    const source = FakeEventSource.instances[0];
    source.emit("connected", head("p", 1));
    await flush();
    source.emit("project.updated", { version: 2 });
    await vi.advanceTimersByTimeAsync(50);
    source.emit("project.updated", { version: 3 });
    await vi.advanceTimersByTimeAsync(120);
    await flush();
    expect(projectEvents).toEqual([3]);
    expect(useSyncStore.getState().projects.p.resources.model).toEqual({ state: "synced" });
    expect(useSyncStore.getState().projects.p.observedVersion).toBe(3);

    source.emit("resource.updated", { resource: "notes", version: 1 });
    source.emit("resource.updated", { resource: "docs", version: 1 });
    await vi.advanceTimersByTimeAsync(120);
    await flush();
    expect(resourceEvents.sort()).toEqual(["docs", "notes"]);
    expect(useSyncStore.getState().projects.p.resources.notes).toEqual({ state: "synced" });
    expect(useSyncStore.getState().projects.p.resources.docs).toEqual({ state: "synced" });
  });

  it("handles project.deleted, manual retry, and clears all timers on unmount", async () => {
    vi.useFakeTimers();
    installEventSource();
    let status = 200;
    const fetchMock = stubHeadFetch((projectId) => (status === 200 ? jsonResponse(head(projectId, 1)) : jsonResponse({ error: "no" }, 401)));
    const onDeleted = vi.fn();
    const onReconcile = vi.fn(() => "synced" as const);
    const unsub = subscribeProjectSync("p", { onDeleted, onReconcile });
    cleanups.push(unsub);
    const source = FakeEventSource.instances[0];
    source.emit("connected", head("p", 1));
    await flush();
    source.emit("project.deleted", {});
    await flush();
    expect(onDeleted).toHaveBeenCalledTimes(1);
    expect(source.closed).toBe(true);
    expect(useSyncStore.getState().projects.p.transport).toBe("idle");

    const unsub2 = subscribeProjectSync("retry", { onReconcile });
    cleanups.push(unsub2);
    const retrySource = FakeEventSource.instances[1];
    status = 401;
    retrySource.emit("error");
    await flush();
    expect(useSyncStore.getState().projects.retry.transport).toBe("unauthorized");
    status = 200;
    requestProjectSyncReconcile("retry", "manual");
    await flush();
    expect(useSyncStore.getState().projects.retry.transport).toBe("connecting");
    expect(onReconcile).toHaveBeenLastCalledWith(head("retry", 1), "manual");

    unsub2();
    fetchMock.mockClear();
    await vi.advanceTimersByTimeAsync(120000);
    expect(fetchMock).not.toHaveBeenCalled();
    expect(vi.getTimerCount()).toBe(0);
  });
});

describe("catalog sync coordinator", () => {
  it("shares one catalog EventSource, dispatches events, and cleans up", async () => {
    vi.useFakeTimers();
    installEventSource();
    const onConnected = vi.fn(() => "synced" as const);
    const onReconcile = vi.fn(() => "synced" as const);
    const onUpdated = vi.fn(() => "synced" as const);
    const u1 = subscribeCatalogSync({ onConnected, onReconcile, onUpdated });
    const u2 = subscribeCatalogSync({ onUpdated });
    cleanups.push(u1, u2);
    expect(FakeEventSource.instances).toHaveLength(1);
    const source = FakeEventSource.instances[0];
    expect(source.url).toBe("/api/v1/catalog/events");

    source.emit("connected", {});
    await flush();
    expect(useSyncStore.getState().catalog.transport).toBe("connected");
    expect(onConnected).toHaveBeenCalledTimes(1);
    expect(onReconcile).toHaveBeenCalledWith("connected", expect.objectContaining({ type: "connected" }));

    source.emit("catalog.updated", { version: 4 });
    await flush();
    expect(onUpdated).toHaveBeenCalledTimes(2);
    expect(useSyncStore.getState().catalog.lastUpdatedAt).toEqual(expect.any(Number));

    source.emit("resync_required", {});
    await flush();
    expect(onReconcile).toHaveBeenLastCalledWith("resync_required", expect.objectContaining({ type: "resync_required" }));

    source.emit("error");
    await flush();
    expect(source.closed).toBe(true);
    expect(useSyncStore.getState().catalog.transport).toBe("reconnecting");
    await vi.advanceTimersByTimeAsync(1000);
    await flush();
    expect(FakeEventSource.instances).toHaveLength(2);

    u1();
    expect(FakeEventSource.instances[0].closed).toBe(true);
    u2();
    expect(FakeEventSource.instances[1].closed).toBe(true);
    expect(useSyncStore.getState().catalog.transport).toBe("idle");
  });
});
