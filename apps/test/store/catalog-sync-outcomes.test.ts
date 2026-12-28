import { afterEach, describe, expect, it, vi } from "vitest";
import { requestCatalogSyncReconcile, subscribeCatalogSync } from "../../src/lib/catalog-sync";
import { catalogPresentation, resetSyncStore, useSyncStore } from "../../src/store/sync-store";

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

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

async function flush(times = 40): Promise<void> {
  for (let i = 0; i < times; i += 1) await Promise.resolve();
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (error: Error) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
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

describe("truthful catalog sync outcomes", () => {
  it("does not report Up to date before deferred connected/update reads are applied", async () => {
    installEventSource();
    const connected = deferred<"synced">();
    const updated = deferred<"synced">();
    const unsub = subscribeCatalogSync({
      onConnected: () => connected.promise,
      onUpdated: () => updated.promise,
    });
    cleanups.push(unsub);
    const source = FakeEventSource.instances[0];
    source.emit("connected", { generation: 1 });
    await flush();
    expect(useSyncStore.getState().catalog.transport).not.toBe("connected");
    expect(useSyncStore.getState().catalog).toMatchObject({
      state: "pending",
      observedGeneration: 1,
    });
    expect(catalogPresentation(useSyncStore.getState().catalog).label).not.toBe("Up to date");

    connected.resolve("synced");
    await flush();
    expect(useSyncStore.getState().catalog).toMatchObject({
      transport: "connected",
      state: "synced",
      observedGeneration: 1,
      appliedGeneration: 1,
    });
    expect(catalogPresentation(useSyncStore.getState().catalog).label).toBe("Up to date");

    source.emit("catalog.updated", { generation: 2 });
    await flush();
    expect(useSyncStore.getState().catalog).toMatchObject({
      state: "pending",
      observedGeneration: 2,
      appliedGeneration: 1,
    });
    expect(catalogPresentation(useSyncStore.getState().catalog).label).toBe("Syncing...");
    updated.resolve("synced");
    await flush();
    expect(useSyncStore.getState().catalog).toMatchObject({
      transport: "connected",
      state: "synced",
      observedGeneration: 2,
      appliedGeneration: 2,
    });
    expect(catalogPresentation(useSyncStore.getState().catalog).label).toBe("Up to date");
  });

  it("recovers same-generation failures on heartbeat/retry and missed generations from heads", async () => {
    vi.useFakeTimers();
    installEventSource();
    let connectedCalls = 0;
    let failConnected = true;
    const reconcileReasons: string[] = [];
    const updated = vi.fn(() => "synced" as const);
    const unsub = subscribeCatalogSync({
      onConnected: () => {
        connectedCalls += 1;
        if (failConnected) return Promise.reject(new Error("Catalog read failed."));
        return "synced";
      },
      onReconcile: (reason) => {
        reconcileReasons.push(reason);
        return "synced";
      },
      onUpdated: updated,
    });
    cleanups.push(unsub);
    const source = FakeEventSource.instances[0];
    source.emit("connected", { generation: 1 });
    await flush(60);
    expect(useSyncStore.getState().catalog).toMatchObject({
      state: "error",
      error: "Catalog read failed.",
      observedGeneration: 1,
    });
    expect(catalogPresentation(useSyncStore.getState().catalog).label).toBe("Sync failed");

    failConnected = false;
    source.emit("heads", { generation: 1 });
    await flush(60);
    expect(reconcileReasons).toContain("heads");
    expect(useSyncStore.getState().catalog).toMatchObject({
      transport: "connected",
      state: "synced",
      observedGeneration: 1,
      appliedGeneration: 1,
    });
    expect(catalogPresentation(useSyncStore.getState().catalog).label).toBe("Up to date");

    // A missed catalog.updated is recovered from the next heartbeat generation.
    source.emit("heads", { generation: 2 });
    await flush(60);
    expect(reconcileReasons.filter((reason) => reason === "heads")).toHaveLength(2);
    expect(useSyncStore.getState().catalog).toMatchObject({
      state: "synced",
      observedGeneration: 2,
      appliedGeneration: 2,
    });
    expect(catalogPresentation(useSyncStore.getState().catalog).label).toBe("Up to date");

    // Duplicate same-generation update after success is coalesced (no extra read).
    const before = connectedCalls;
    updated.mockClear();
    source.emit("catalog.updated", { generation: 2 });
    await flush(60);
    expect(connectedCalls).toBe(before);
    expect(updated).not.toHaveBeenCalled();
    expect(useSyncStore.getState().catalog).toMatchObject({ state: "synced", appliedGeneration: 2 });
  });

  it("recovers a same-generation failed read through manual retry", async () => {
    installEventSource();
    let failed = true;
    const onReconcile = vi.fn(() => "synced" as const);
    const unsub = subscribeCatalogSync({
      onConnected: () => (failed ? Promise.reject(new Error("Initial catalog read failed.")) : "synced"),
      onReconcile,
    });
    cleanups.push(unsub);
    const source = FakeEventSource.instances[0];
    source.emit("connected", { generation: 4 });
    await flush(60);
    expect(useSyncStore.getState().catalog).toMatchObject({
      state: "error",
      observedGeneration: 4,
    });
    expect(catalogPresentation(useSyncStore.getState().catalog).label).toBe("Sync failed");

    failed = false;
    requestCatalogSyncReconcile("manual");
    await flush(60);
    expect(onReconcile).toHaveBeenCalledWith("manual", expect.objectContaining({ generation: 4, type: "reconcile" }));
    expect(useSyncStore.getState().catalog).toMatchObject({
      transport: "connected",
      state: "synced",
      observedGeneration: 4,
      appliedGeneration: 4,
    });
    expect(catalogPresentation(useSyncStore.getState().catalog).label).toBe("Up to date");
  });

  it.each([401, 403])("stops automatic reconnect after confirmed %i auth failure", async (status) => {
    vi.useFakeTimers();
    installEventSource();
    const fetchMock = vi.fn(async () => jsonResponse({ detail: "Not authorized." }, status));
    vi.stubGlobal("fetch", fetchMock);
    const unsub = subscribeCatalogSync({ onConnected: () => "synced" });
    cleanups.push(unsub);
    const source = FakeEventSource.instances[0];
    source.emit("error");
    await flush(60);
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/projects", { cache: "no-store", signal: expect.any(AbortSignal) });
    expect(source.closed).toBe(true);
    expect(useSyncStore.getState().catalog.transport).toBe("unauthorized");
    expect(catalogPresentation(useSyncStore.getState().catalog).label).toBe("Signed out");
    await vi.advanceTimersByTimeAsync(60000);
    await flush();
    expect(FakeEventSource.instances).toHaveLength(1);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
