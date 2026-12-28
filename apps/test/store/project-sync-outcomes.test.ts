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
    // The unrelated/other active consumer's error remains until that consumer succeeds or unmounts.
    expect(useSyncStore.getState().projects.owned.resources.dependencies).toEqual({
      state: "error",
      error: "second dependencies failure",
    });
    unsub();
    await flush();
    expect(useSyncStore.getState().projects.owned.resources.dependencies).toEqual({ state: "synced" });
  });

  it("retains newer pending across two deferred source/resource updates and ignores stale failures", async () => {
    vi.useFakeTimers();
    installEventSource();
    const sourceDeferred: Array<{ resolve: (value: "synced") => void; reject: (error: Error) => void }> = [];
    const sourceBatches: number[] = [];
    const onSourceUpdated = vi.fn((batch: { revision: number }) => {
      sourceBatches.push(batch.revision);
      return new Promise<"synced">((resolve, reject) => {
        sourceDeferred.push({ resolve, reject });
      });
    });
    const resourceDeferred: Array<{ resolve: (value: "synced") => void }> = [];
    const onResourceUpdated = vi.fn((_event: { resource?: string }) =>
      new Promise<"synced">((resolve) => {
        resourceDeferred.push({ resolve });
      }),
    );
    const unsub = subscribeProjectSync("updates", {
      onReconcile: () => "synced",
      onSourceUpdated,
      ownedResources: ["dependencies"],
      onResourceUpdated,
    });
    cleanups.push(unsub);
    const source = FakeEventSource.instances[0];
    source.emit("connected", head("updates"));
    await flush();

    source.emit("source.updated", { revision: 2, changedPaths: ["a.ts"], treeDigest: "d2" });
    await vi.advanceTimersByTimeAsync(120);
    await flush();
    expect(sourceBatches).toEqual([2]);
    source.emit("source.updated", { revision: 3, changedPaths: ["b.ts"], treeDigest: "d3" });
    await vi.advanceTimersByTimeAsync(120);
    await flush();
    expect(sourceDeferred).toHaveLength(1);
    expect(useSyncStore.getState().projects.updates.resources.source).toEqual({ state: "pending" });
    sourceDeferred[0].reject(new Error("stale source failure"));
    await flush(60);
    expect(sourceBatches).toEqual([2, 3]);
    expect(useSyncStore.getState().projects.updates.resources.source).toEqual({ state: "pending" });
    sourceDeferred[1].resolve("synced");
    await flush(60);
    expect(useSyncStore.getState().projects.updates.resources.source).toEqual({ state: "synced" });

    source.emit("resource.updated", { resource: "dependencies", fingerprint: "fp-1" });
    await vi.advanceTimersByTimeAsync(120);
    await flush();
    source.emit("resource.updated", { resource: "dependencies", fingerprint: "fp-2" });
    await vi.advanceTimersByTimeAsync(120);
    await flush();
    expect(resourceDeferred).toHaveLength(1);
    expect(useSyncStore.getState().projects.updates.resources.dependencies).toEqual({ state: "pending" });
    resourceDeferred[0].resolve("synced");
    await flush(60);
    expect(resourceDeferred).toHaveLength(2);
    expect(useSyncStore.getState().projects.updates.resources.dependencies).toEqual({ state: "pending" });
    resourceDeferred[1].resolve("synced");
    await flush(60);
    expect(useSyncStore.getState().projects.updates.resources.dependencies).toEqual({ state: "synced" });
  });

  it("does not let an unrelated late subscriber clear base/source failures", async () => {
    vi.useFakeTimers();
    installEventSource();
    const failed = subscribeProjectSync("late-fail", {
      onReconcile: () => Promise.reject(new Error("base failed")),
      onSourceUpdated: () => Promise.reject(new Error("source failed")),
    });
    cleanups.push(failed);
    const source = FakeEventSource.instances[0];
    source.emit("connected", head("late-fail"));
    await flush();
    source.emit("source.updated", { revision: 2, changedPaths: ["x.ts"] });
    await vi.advanceTimersByTimeAsync(120);
    await flush();
    expect(useSyncStore.getState().projects["late-fail"].resources.base).toEqual({
      state: "error",
      error: "base failed",
    });
    expect(useSyncStore.getState().projects["late-fail"].resources.source).toEqual({
      state: "error",
      error: "source failed",
    });

    const late = subscribeProjectSync("late-fail", { onReconcile: () => "synced" });
    cleanups.push(late);
    await flush(60);
    expect(useSyncStore.getState().projects["late-fail"].resources.base).toEqual({
      state: "error",
      error: "base failed",
    });
    expect(useSyncStore.getState().projects["late-fail"].resources.source).toEqual({
      state: "error",
      error: "source failed",
    });
  });

  it("clears source and model errors only through a successful scoped same-head reconcile retry", async () => {
    vi.useFakeTimers();
    installEventSource();
    vi.stubGlobal("fetch", vi.fn(async () => jsonResponse(head("same-head"))));
    let failSource = true;
    let failModel = true;
    const unsub = subscribeProjectSync("same-head", {
      ownedResources: ["source", "model"],
      resourcesByCallback: {
        reconcile: ["source", "model"],
        sourceUpdated: ["source"],
        projectUpdated: ["model"],
      },
      onReconcile: () => "synced",
      onSourceUpdated: () => {
        if (failSource) return Promise.reject(new Error("source read failed"));
        return "synced";
      },
      onProjectUpdated: () => {
        if (failModel) return Promise.reject(new Error("model read failed"));
        return "synced";
      },
    });
    cleanups.push(unsub);
    const source = FakeEventSource.instances[0];
    source.emit("connected", head("same-head"));
    await flush();
    source.emit("source.updated", { revision: 2, changedPaths: ["README.md"] });
    await vi.advanceTimersByTimeAsync(120);
    await flush();
    source.emit("project.updated", { version: 2 });
    await vi.advanceTimersByTimeAsync(120);
    await flush();
    expect(useSyncStore.getState().projects["same-head"].resources.source).toEqual({
      state: "error",
      error: "source read failed",
    });
    expect(useSyncStore.getState().projects["same-head"].resources.model).toEqual({
      state: "error",
      error: "model read failed",
    });

    failSource = false;
    failModel = false;
    requestProjectSyncReconcile("same-head", "manual");
    await flush(80);
    expect(useSyncStore.getState().projects["same-head"].resources).toMatchObject({
      base: { state: "synced" },
      source: { state: "synced" },
      model: { state: "synced" },
    });
    expect(projectSyncPresentation(useSyncStore.getState().projects, "same-head").label).toBe("Up to date");
  });

  it("drops a failed optional consumer's contribution on unmount and clears on remount", async () => {
    vi.useFakeTimers();
    installEventSource();
    const required = subscribeProjectSync("optional", { onReconcile: () => "synced" });
    cleanups.push(required);
    let failOptional = true;
    const optional = subscribeProjectSync("optional", {
      ownedResources: ["dependencies"],
      onReconcile: () => "synced",
      onResourceUpdated: () => {
        if (failOptional) return Promise.reject(new Error("optional panel failed"));
        return "synced";
      },
    });
    cleanups.push(optional);
    const source = FakeEventSource.instances[0];
    source.emit("connected", head("optional"));
    await flush();
    source.emit("resource.updated", { resource: "dependencies", fingerprint: "fp-1" });
    await vi.advanceTimersByTimeAsync(120);
    await flush();
    expect(useSyncStore.getState().projects.optional.resources.dependencies).toEqual({
      state: "error",
      error: "optional panel failed",
    });

    optional();
    await flush();
    expect(useSyncStore.getState().projects.optional.resources.dependencies).toBeUndefined();
    expect(projectSyncPresentation(useSyncStore.getState().projects, "optional").label).toBe("Up to date");

    failOptional = false;
    const remounted = subscribeProjectSync("optional", {
      ownedResources: ["dependencies"],
      onReconcile: () => "synced",
      onResourceUpdated: () => "synced",
    });
    cleanups.push(remounted);
    await flush(60);
    expect(useSyncStore.getState().projects.optional.resources.dependencies).toEqual({ state: "synced" });
  });

  it("keeps a deferred late remount pending, drops it on unmount, and ignores late completion", async () => {
    vi.useFakeTimers();
    installEventSource();
    const required = subscribeProjectSync("deferred-remount", { onReconcile: () => "synced" });
    cleanups.push(required);
    const source = FakeEventSource.instances[0];
    source.emit("connected", head("deferred-remount"));
    await flush();
    expect(projectSyncPresentation(useSyncStore.getState().projects, "deferred-remount").label).toBe("Up to date");

    let resolveLate: ((value: "synced") => void) | null = null;
    const late = subscribeProjectSync("deferred-remount", {
      ownedResources: ["dependencies"],
      onReconcile: () =>
        new Promise<"synced">((resolve) => {
          resolveLate = resolve;
        }),
    });
    expect(useSyncStore.getState().projects["deferred-remount"].resources.base).toEqual({ state: "pending" });
    expect(useSyncStore.getState().projects["deferred-remount"].resources.dependencies).toEqual({ state: "pending" });
    expect(projectSyncPresentation(useSyncStore.getState().projects, "deferred-remount").label).toBe("Syncing...");
    await flush();
    expect(resolveLate).not.toBeNull();
    expect(useSyncStore.getState().projects["deferred-remount"].resources.dependencies).toEqual({ state: "pending" });

    late();
    await flush();
    expect(useSyncStore.getState().projects["deferred-remount"].resources.base).toEqual({ state: "synced" });
    expect(useSyncStore.getState().projects["deferred-remount"].resources.dependencies).toBeUndefined();
    expect(projectSyncPresentation(useSyncStore.getState().projects, "deferred-remount").label).toBe("Up to date");
    resolveLate!("synced");
    await flush();
    expect(useSyncStore.getState().projects["deferred-remount"].resources.dependencies).toBeUndefined();
    expect(projectSyncPresentation(useSyncStore.getState().projects, "deferred-remount").label).toBe("Up to date");
  });

  it("preserves another consumer's error while a deferred late remount is pending", async () => {
    vi.useFakeTimers();
    installEventSource();
    const failing = subscribeProjectSync("deferred-error", {
      ownedResources: ["dependencies"],
      onReconcile: (_head, reason) => (reason === "subscribed" ? "synced" : Promise.reject(new Error("dependencies failed"))),
    });
    cleanups.push(failing);
    const source = FakeEventSource.instances[0];
    source.emit("connected", head("deferred-error"));
    await flush();
    expect(useSyncStore.getState().projects["deferred-error"].resources.dependencies).toEqual({
      state: "error",
      error: "dependencies failed",
    });

    let resolveLate: ((value: "synced") => void) | null = null;
    const late = subscribeProjectSync("deferred-error", {
      ownedResources: ["dependencies"],
      onReconcile: () =>
        new Promise<"synced">((resolve) => {
          resolveLate = resolve;
        }),
    });
    await flush();
    expect(useSyncStore.getState().projects["deferred-error"].resources.dependencies).toEqual({
      state: "error",
      error: "dependencies failed",
    });
    resolveLate!("synced");
    await flush();
    expect(useSyncStore.getState().projects["deferred-error"].resources.dependencies).toEqual({
      state: "error",
      error: "dependencies failed",
    });

    failing();
    await flush();
    expect(useSyncStore.getState().projects["deferred-error"].resources.dependencies).toEqual({ state: "synced" });
    late();
  });

  it("records per-resource outcomes without copying source success to a skipped model", async () => {
    vi.useFakeTimers();
    installEventSource();
    const unsub = subscribeProjectSync("resource-map", {
      ownedResources: ["source", "model"],
      resourcesByCallback: { reconcile: ["source", "model"] },
      onReconcile: async () => ({
        base: "skipped" as const,
        source: "synced" as const,
        model: "skipped" as const,
      }),
    });
    cleanups.push(unsub);
    const source = FakeEventSource.instances[0];
    source.emit("connected", head("resource-map"));
    await flush();
    expect(useSyncStore.getState().projects["resource-map"].resources.source).toEqual({ state: "synced" });
    expect(useSyncStore.getState().projects["resource-map"].resources.model).not.toEqual({ state: "synced" });
    expect(projectSyncPresentation(useSyncStore.getState().projects, "resource-map").label).not.toBe("Up to date");
  });
});
