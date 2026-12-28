import { afterEach, describe, expect, it, vi } from "vitest";
import { projectSyncPresentation, type ProjectSyncHead } from "../../src/domain/sync";
import { requestProjectSyncReconcile, subscribeProjectSync } from "../../src/lib/project-sync";
import type { ProjectSyncHandlers } from "../../src/lib/project-sync-types";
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

function head(projectId: string, revision = 1): ProjectSyncHead {
  return {
    projectId,
    version: revision,
    revision,
    treeDigest: `d${revision}`,
    cursor: `e1:${revision}`,
    epoch: "e1",
  };
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

async function flush(times = 30): Promise<void> {
  for (let i = 0; i < times; i += 1) await Promise.resolve();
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

describe("truthful project sync outcomes", () => {
  it("treats skipped/void handler results as unapplied, preserving pending/error/conflict until real success", async () => {
    installEventSource();
    const skipped = vi.fn(() => "skipped" as const);
    const voidResult = vi.fn(() => undefined as unknown as "skipped");
    const unsub = subscribeProjectSync("skip", { onReconcile: skipped, onResourceUpdated: voidResult });
    cleanups.push(unsub);
    const source = FakeEventSource.instances[0];
    source.emit("connected", head("skip"));
    await flush();
    expect(skipped).toHaveBeenCalledTimes(1);
    expect(useSyncStore.getState().projects.skip.resources.base).toEqual({ state: "pending" });
    expect(projectSyncPresentation(useSyncStore.getState().projects, "skip").label).not.toBe("Up to date");
  });

  it("keeps pending then error for a delayed handler failure and clears on same-head retry", async () => {
    vi.useFakeTimers();
    installEventSource();
    let rejectRun: ((error: Error) => void) | null = null;
    let mode: "pending" | "ok" = "pending";
    const reconcile = vi.fn((_head: ProjectSyncHead | null, reason: string) => {
      if (reason === "subscribed") return "synced" as const;
      if (mode === "ok") return Promise.resolve("synced" as const);
      return new Promise<"synced">((_resolve, reject) => {
        rejectRun = reject;
      });
    });
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => jsonResponse(head("failure"))),
    );
    const unsub = subscribeProjectSync("failure", { onReconcile: reconcile });
    cleanups.push(unsub);
    const source = FakeEventSource.instances[0];
    source.emit("connected", head("failure"));
    await flush();
    expect(useSyncStore.getState().projects.failure.resources.base).toEqual({ state: "pending" });
    expect(projectSyncPresentation(useSyncStore.getState().projects, "failure").label).toBe("Syncing...");

    rejectRun!(new Error("dependencies unavailable"));
    await flush();
    expect(useSyncStore.getState().projects.failure.resources.base).toEqual({
      state: "error",
      error: "dependencies unavailable",
    });
    expect(projectSyncPresentation(useSyncStore.getState().projects, "failure")).toMatchObject({
      label: "Sync failed",
      detail: "dependencies unavailable",
    });

    mode = "ok";
    const callsBeforeRetry = reconcile.mock.calls.length;
    requestProjectSyncReconcile("failure", "manual");
    await flush(60);
    expect(fetch).toHaveBeenCalledTimes(1);
    expect(reconcile.mock.calls.length).toBe(callsBeforeRetry + 1);
    expect(useSyncStore.getState().projects.failure.resources.base).toEqual({ state: "synced" });
    expect(projectSyncPresentation(useSyncStore.getState().projects, "failure").label).toBe("Up to date");
  });

  it("detects model version and independent resource generation changes in safety head checks", async () => {
    vi.useFakeTimers();
    installEventSource();
    let payload: ProjectSyncHead & { resources: Record<string, string> } = {
      ...head("safety"),
      resources: { reports: "fp-a" },
    };
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => jsonResponse(payload)),
    );
    const onReconcile = vi.fn(() => "synced" as const);
    const unsub = subscribeProjectSync("safety", { onReconcile });
    cleanups.push(unsub);
    const source = FakeEventSource.instances[0];
    source.emit("connected", payload);
    await flush();
    onReconcile.mockClear();

    payload = { ...payload, resources: { reports: "fp-b" } };
    await vi.advanceTimersByTimeAsync(12000);
    await flush(60);
    expect(onReconcile).toHaveBeenCalledWith(
      expect.objectContaining({ resources: { reports: "fp-b" } }),
      "safety",
    );

    onReconcile.mockClear();
    payload = { ...payload, version: payload.version + 1 };
    await vi.advanceTimersByTimeAsync(12000);
    await flush(60);
    expect(onReconcile).toHaveBeenCalledWith(
      expect.objectContaining({ version: payload.version }),
      "safety",
    );
  });

  it("tracks owned resource errors, clears them on same-head retry, and honors late subscribers only after applied success", async () => {
    vi.useFakeTimers();
    installEventSource();
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => jsonResponse(head("owned"))),
    );
    let rejectResource: ((error: Error) => void) | null = null;
    let resourceMode: "reject" | "pending" = "reject";
    const onResourceUpdated = vi.fn(() => {
      if (resourceMode === "reject") return Promise.reject(new Error("dependencies fetch failed"));
      return new Promise<"synced">((_resolve, reject) => {
        rejectResource = reject;
      });
    });
    const handlers: ProjectSyncHandlers = {
      ownedResources: ["dependencies"],
      onReconcile: () => "synced",
      onResourceUpdated,
    };
    const unsub = subscribeProjectSync("owned", handlers);
    cleanups.push(unsub);
    const source = FakeEventSource.instances[0];
    source.emit("connected", head("owned"));
    await flush();
    expect(useSyncStore.getState().projects.owned.resources).toMatchObject({
      base: { state: "synced" },
      dependencies: { state: "synced" },
    });

    source.emit("resource.updated", { resource: "dependencies", fingerprint: "fp-1" });
    expect(useSyncStore.getState().projects.owned.resources.dependencies).toEqual({ state: "pending" });
    await vi.advanceTimersByTimeAsync(130);
    await flush();
    expect(useSyncStore.getState().projects.owned.resources.dependencies).toEqual({
      state: "error",
      error: "dependencies fetch failed",
    });

    // Same-head retry runs the owning handler's reconcile and clears the resource error.
    requestProjectSyncReconcile("owned", "manual");
    await flush(80);
    expect(useSyncStore.getState().projects.owned.resources.dependencies).toEqual({ state: "synced" });
    expect(useSyncStore.getState().projects.owned.resources.base).toEqual({ state: "synced" });

    // A new failure remains visible until a late subscriber's awaited reconcile actually succeeds.
    resourceMode = "pending";
    source.emit("resource.updated", { resource: "dependencies", fingerprint: "fp-2" });
    await vi.advanceTimersByTimeAsync(130);
    await flush();
    expect(onResourceUpdated).toHaveBeenCalledTimes(2);
    rejectResource!(new Error("second dependencies failure"));
    await flush();
    expect(useSyncStore.getState().projects.owned.resources.dependencies).toEqual({
      state: "error",
      error: "second dependencies failure",
    });

    let resolveLate: (() => void) | null = null;
    const lateReconcile = vi.fn(
      () =>
        new Promise<"synced">((resolve) => {
          resolveLate = () => resolve("synced");
        }),
    );
    const lateUnsub = subscribeProjectSync("owned", {
      ownedResources: ["dependencies"],
      onReconcile: lateReconcile,
    });
    cleanups.push(lateUnsub);
    await flush();
    expect(lateReconcile).toHaveBeenCalledWith(expect.objectContaining({ projectId: "owned" }), "subscribed");
    expect(useSyncStore.getState().projects.owned.resources.dependencies).toEqual({
      state: "error",
      error: "second dependencies failure",
    });
    resolveLate!();
    await flush();
    expect(useSyncStore.getState().projects.owned.resources.dependencies).toEqual({ state: "synced" });
  });
});
