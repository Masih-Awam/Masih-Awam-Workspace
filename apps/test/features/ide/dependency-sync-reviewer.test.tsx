// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { HighCodeDependenciesSidebar } from "../../../src/features/ide/dependencies/HighCodeDependenciesSidebar";
import type { DependencyAuditRecord, DependencySummaryResponse } from "../../../src/domain/dependency-graph";
import { useDependencyStore } from "../../../src/store/dependency-store";
import {
  IDS,
  auditSummaryOf,
  jsonResponse,
  makeAuditRecord,
  makeExplainMap,
  makeSummary,
  seedDependencyStore,
  type FetchCall,
} from "./dependency-graph-test-fixtures";

type SyncHandlers = {
  onConnected?: () => void | Promise<void>;
  onReconcile?: () => void | Promise<void>;
  onSourceUpdated?: (event?: unknown) => void | Promise<void>;
  onResourceUpdated?: (event?: { resource?: string }) => void | Promise<void>;
};

const syncMock = vi.hoisted(() => ({
  handlers: null as SyncHandlers | null,
  subscribed: [] as string[],
  unsubscribe: null as ReturnType<typeof vi.fn> | null,
}));

vi.mock("@/lib/project-sync", () => ({
  subscribeProjectSync: vi.fn((projectId: string, handlers: SyncHandlers) => {
    syncMock.handlers = handlers;
    syncMock.subscribed.push(projectId);
    syncMock.unsubscribe = vi.fn();
    return syncMock.unsubscribe;
  }),
}));

const ROOT_A = "npm:.";
const ROOT_B = "go:services/gateway";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  syncMock.handlers = null;
  syncMock.subscribed = [];
  syncMock.unsubscribe = null;
  useDependencyStore.getState().reset();
});

function scopeSummary(rootId: string, overrides: Partial<DependencySummaryResponse> = {}): DependencySummaryResponse {
  const base = makeSummary();
  const roots = rootId ? base.roots.filter((r) => r.rootId === rootId) : base.roots;
  const nodes = rootId ? base.nodes.filter((n) => n.rootId === rootId) : base.nodes;
  const digest = rootId ? `digest-${rootId}` : "digest-all";
  const nonRoot = nodes.filter((n) => n.category !== "root");
  return makeSummary({
    roots,
    nodes,
    coverage: { ...base.coverage, totalNodes: nodes.length },
    counts: {
      ...base.counts,
      instances: nonRoot.length,
      roots: roots.length,
      findings: 0,
    },
    consentPreview: {
      eligible: Math.max(1, nonRoot.length),
      coordinates: [{ ecosystem: "npm", name: "lodash", version: "4.17.20" }],
      exclusions: [],
      excludedCount: 0,
      scopeDigest: digest,
      destination: "api.osv.dev",
    },
    ...overrides,
  });
}

function cleanAudit(overrides: Partial<DependencyAuditRecord> = {}): DependencyAuditRecord {
  return makeAuditRecord({
    id: "aud-clean",
    status: "completed",
    queried: 8,
    succeeded: 8,
    skipped: 0,
    failed: 0,
    eligible: 8,
    exclusions: [],
    findingCount: 0,
    affectedInstances: 0,
    distinctAdvisories: 0,
    auditComplete: true,
    findings: [],
    scopeDigest: "digest-8",
    ...overrides,
  });
}

function summaryWithAudit(record: DependencyAuditRecord, overrides: Partial<DependencySummaryResponse> = {}) {
  return makeSummary({
    audit: auditSummaryOf(record),
    counts: { ...makeSummary().counts, findings: record.findingCount },
    ...overrides,
  });
}

function postCalls(calls: FetchCall[]) {
  return calls.filter((c) => c.method === "POST");
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((res) => {
    resolve = res;
  });
  return { promise, resolve };
}

function seedScopedStore(input: {
  summary: DependencySummaryResponse;
  rootId: string;
  audit?: DependencyAuditRecord | null;
  lastApprovedScope?: ReturnType<typeof useDependencyStore.getState>["lastApprovedScope"];
}) {
  seedDependencyStore({
    summary: input.summary,
    audit: input.audit ?? null,
    lastApprovedScope: input.lastApprovedScope,
  });
  useDependencyStore.setState({
    rootId: input.rootId,
    summaryRootId: input.rootId,
  });
}

function renderSidebar() {
  return render(
    <HighCodeDependenciesSidebar
      projectId={IDS.project}
      revision={4}
      dirty={false}
      sidebarWidth={260}
      onOpenFile={vi.fn()}
    />,
  );
}

describe("dependency sync reviewer findings", () => {
  it("clears pending consent on root switch, aborts the request, and never sends a start POST", async () => {
    const summaryA = scopeSummary(ROOT_A);
    const summaryB = scopeSummary(ROOT_B);
    const consentGate = deferred<Response>();
    const calls: FetchCall[] = [];
    let consentSignal: AbortSignal | undefined;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const raw = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
        const url = new URL(raw, "http://localhost");
        const method = (init?.method ?? "GET").toUpperCase();
        const call: FetchCall = { method, url: raw, body: null };
        calls.push(call);
        if (method === "GET" && url.pathname.endsWith("/dependencies")) {
          return jsonResponse(url.searchParams.get("rootId") === ROOT_A ? summaryA : summaryB);
        }
        if (method === "POST" && url.pathname.endsWith("/audit-consents")) {
          consentSignal = init?.signal ?? undefined;
          return consentGate.promise;
        }
        return jsonResponse({ code: "unexpected", message: "unexpected request" }, 500);
      }),
    );
    seedScopedStore({
      summary: summaryA,
      rootId: ROOT_A,
      lastApprovedScope: {
        scope: "all_eligible",
        eligibleCount: 1,
        scopeDigest: `digest-${ROOT_A}`,
        revision: 4,
        rootId: ROOT_A,
      },
    });

    const pending = useDependencyStore.getState().startAudit(IDS.project, 4, ROOT_A);
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/audit-consents"))).toBe(true));
    expect(useDependencyStore.getState().scanStarting).toBe(true);

    act(() => {
      useDependencyStore.getState().setRootId(ROOT_B);
    });
    expect(useDependencyStore.getState().scanStarting).toBe(false);
    expect(consentSignal?.aborted).toBe(true);

    await act(async () => {
      consentGate.resolve(
        jsonResponse(
          {
            id: "consent-1",
            projectId: IDS.project,
            revision: 4,
            treeDigest: "tree-4",
            snapshotId: "snap-4",
            rootId: ROOT_A,
            scope: "all_eligible",
            eligibleCount: 1,
            scopeDigest: `digest-${ROOT_A}`,
            createdAt: "2026-12-28T00:00:00Z",
            expiresAt: "2026-12-28T01:00:00Z",
          },
          201,
        ),
      );
      await pending;
    });
    expect(await pending).toBe(false);
    expect(calls.some((c) => c.method === "POST" && c.url.endsWith("/dependencies/audits"))).toBe(false);
    expect(postCalls(calls).filter((c) => c.url.endsWith("/audit-consents"))).toHaveLength(1);
    expect(useDependencyStore.getState().rootId).toBe(ROOT_B);
    expect(useDependencyStore.getState().scanStarting).toBe(false);

    // Returning to the original root only performs read-only summary reads.
    await act(async () => {
      useDependencyStore.getState().setRootId(ROOT_A);
      await useDependencyStore.getState().loadSummary(IDS.project, 4);
    });
    expect(calls.filter((c) => c.method === "POST")).toHaveLength(1);
    expect(calls.some((c) => c.method === "POST" && c.url.endsWith("/dependencies/audits"))).toBe(false);
  });

  it("reconciles a server-accepted scan after root switch and lost POST response via GET summary/audit polling", async () => {
    vi.useFakeTimers();
    const summaryA = scopeSummary(ROOT_A);
    const summaryB = scopeSummary(ROOT_B);
    const scanning = makeAuditRecord({
      id: "aud-scan",
      rootId: ROOT_A,
      scopeDigest: `digest-${ROOT_A}`,
      status: "scanning",
      findings: [],
      queried: 1,
      succeeded: 0,
      skipped: 0,
      failed: 0,
      eligible: 1,
      exclusions: [],
      findingCount: 0,
      affectedInstances: 0,
      distinctAdvisories: 0,
      auditComplete: false,
    });
    const completed = { ...scanning, status: "completed", succeeded: 1, auditComplete: true };
    const auditPosted = deferred<Response>();
    let serverAccepted = false;
    let auditReads = 0;
    const calls: FetchCall[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const raw = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
        const url = new URL(raw, "http://localhost");
        const method = (init?.method ?? "GET").toUpperCase();
        const call: FetchCall = { method, url: raw, body: null };
        calls.push(call);
        if (method === "GET" && url.pathname.endsWith("/dependencies")) {
          const rootId = url.searchParams.get("rootId") ?? "";
          if (rootId === ROOT_B) return jsonResponse(summaryB);
          if (serverAccepted) {
            return jsonResponse({
              ...summaryA,
              audit: auditSummaryOf(scanning),
            });
          }
          return jsonResponse(summaryA);
        }
        if (method === "POST" && url.pathname.endsWith("/audit-consents")) {
          return jsonResponse({ id: "consent-1", projectId: IDS.project, revision: 4 }, 201);
        }
        if (method === "POST" && url.pathname.endsWith("/dependencies/audits")) {
          serverAccepted = true;
          return auditPosted.promise;
        }
        if (method === "GET" && url.pathname.endsWith("/dependencies/audits/aud-scan")) {
          auditReads += 1;
          return jsonResponse(auditReads >= 2 ? completed : scanning);
        }
        return jsonResponse({ code: "unexpected", message: "unexpected request" }, 500);
      }),
    );
    seedScopedStore({
      summary: summaryA,
      rootId: ROOT_A,
      lastApprovedScope: {
        scope: "all_eligible",
        eligibleCount: 1,
        scopeDigest: `digest-${ROOT_A}`,
        revision: 4,
        rootId: ROOT_A,
      },
    });

    const pending = useDependencyStore.getState().startAudit(IDS.project, 4, ROOT_A);
    for (let i = 0; i < 5; i += 1) {
      await act(async () => {
        await Promise.resolve();
      });
    }
    expect(calls.some((c) => c.method === "POST" && c.url.endsWith("/dependencies/audits"))).toBe(true);
    expect(useDependencyStore.getState().scanStarting).toBe(true);

    act(() => {
      useDependencyStore.getState().setRootId(ROOT_B);
    });
    expect(useDependencyStore.getState().scanStarting).toBe(false);
    // Server accepted the request even though the client response is lost/aborted after switching away.
    await act(async () => {
      auditPosted.resolve(jsonResponse(scanning, 202));
      await pending;
    });
    expect(await pending).toBe(false);
    expect(useDependencyStore.getState().rootId).toBe(ROOT_B);
    expect(useDependencyStore.getState().audit).toBeNull();
    const postCountAfterSwitch = postCalls(calls).length;
    expect(postCountAfterSwitch).toBe(2);

    // Return to root A: GET summary attaches the authoritative scanning summary, GET audit polls to terminal.
    await act(async () => {
      useDependencyStore.getState().setRootId(ROOT_A);
      await useDependencyStore.getState().loadSummary(IDS.project, 4);
    });
    expect(useDependencyStore.getState().audit?.id).toBe("aud-scan");
    expect(useDependencyStore.getState().audit?.status).toBe("scanning");
    expect(useDependencyStore.getState().scanStarting).toBe(false);
    expect(postCalls(calls)).toHaveLength(postCountAfterSwitch);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    expect(useDependencyStore.getState().audit?.status).toBe("completed");
    expect(useDependencyStore.getState().audit?.auditComplete).toBe(true);
    expect(postCalls(calls)).toHaveLength(postCountAfterSwitch);
    expect(calls.some((c) => c.method === "POST" && c.url.endsWith("/dependencies/audits"))).toBe(true);
    expect(calls.filter((c) => c.method === "POST" && c.url.endsWith("/dependencies/audits"))).toHaveLength(1);
    expect(calls.filter((c) => c.method === "POST" && c.url.endsWith("/audit-consents"))).toHaveLength(1);
  });

  it("switches away during an active scan, remounts, and recovers terminal status without duplicate POSTs", async () => {
    vi.useFakeTimers();
    const scanning = makeAuditRecord({
      id: "aud-active",
      status: "scanning",
      findings: [],
      queried: 8,
      succeeded: 0,
      skipped: 0,
      failed: 0,
      eligible: 8,
      exclusions: [],
      findingCount: 0,
      affectedInstances: 0,
      distinctAdvisories: 0,
      auditComplete: false,
    });
    const completed = cleanAudit({ id: "aud-active" });
    const summaryScanning = summaryWithAudit(scanning, { counts: { ...makeSummary().counts, findings: 0 } });
    const summaryDone = summaryWithAudit(completed, { counts: { ...makeSummary().counts, findings: 0 } });
    let phase = "scanning" as string;
    const calls: FetchCall[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const raw = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
        const url = new URL(raw, "http://localhost");
        const method = (init?.method ?? "GET").toUpperCase();
        calls.push({ method, url: raw, body: null });
        if (method === "GET" && url.pathname.endsWith("/dependencies")) {
          return jsonResponse(phase === "done" ? summaryDone : summaryScanning);
        }
        if (method === "GET" && url.pathname.endsWith("/dependencies/audits/aud-active")) {
          return jsonResponse(phase === "done" ? completed : scanning);
        }
        if (method === "GET" && url.pathname.endsWith("/dependencies/explain")) {
          return jsonResponse(makeExplainMap()[IDS.lodash]);
        }
        return jsonResponse({ code: "unexpected", message: "unexpected request" }, 500);
      }),
    );

    const first = renderSidebar();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(screen.getAllByText("Scanning...").length).toBeGreaterThanOrEqual(1);
    expect(useDependencyStore.getState().audit?.status).toBe("scanning");
    expect(syncMock.subscribed).toEqual([IDS.project]);
    expect(postCalls(calls)).toHaveLength(0);

    // Switch root while active poll is running; the audit poll/state is cancelled cleanly.
    act(() => {
      useDependencyStore.getState().setRootId(ROOT_B);
    });
    expect(useDependencyStore.getState().audit).toBeNull();
    expect(useDependencyStore.getState().scanStarting).toBe(false);

    // Unmount while disconnected and remount: old subscription unsubscribes, no duplicate EventSource/POST.
    first.unmount();
    expect(syncMock.unsubscribe).toHaveBeenCalledTimes(1);
    const callsBeforeRemount = calls.length;
    renderSidebar();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });
    const remountCalls = calls.slice(callsBeforeRemount);
    expect(remountCalls.some((c) => c.method === "GET" && c.url.includes("/dependencies"))).toBe(true);
    expect(postCalls(calls)).toHaveLength(0);
    expect(useDependencyStore.getState().rootId).toBe(ROOT_B);
    expect(screen.getAllByText("Not scanned").length).toBeGreaterThanOrEqual(1);

    // Return to the root with the in-flight scan, finish it on the bounded poll, and never POST again.
    await act(async () => {
      useDependencyStore.getState().setRootId("");
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(useDependencyStore.getState().audit?.id).toBe("aud-active");
    expect(useDependencyStore.getState().audit?.status).toBe("scanning");
    expect(screen.getAllByText("Scanning...").length).toBeGreaterThanOrEqual(1);
    phase = "done";
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    expect(useDependencyStore.getState().audit?.status).toBe("completed");
    expect(screen.getAllByText("No known vulnerabilities").length).toBeGreaterThanOrEqual(1);
    expect(screen.queryByText("Stale result")).toBeNull();
    expect(postCalls(calls)).toHaveLength(0);
  });

  it("marks expired audit as stale locally and refreshes with GET summary only on timer/visibility", async () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-12-28T12:00:00.000Z"));
    const expired = cleanAudit({ expiresAt: "2026-12-28T11:59:59.000Z" });
    const expiredSummary = summaryWithAudit(expired, { counts: { ...makeSummary().counts, findings: 0 } });
    const calls: FetchCall[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const raw = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
        const url = new URL(raw, "http://localhost");
        const method = (init?.method ?? "GET").toUpperCase();
        calls.push({ method, url: raw, body: null });
        if (method === "GET" && url.pathname.endsWith("/dependencies")) {
          return jsonResponse({
            ...expiredSummary,
            audit: auditSummaryOf({ ...expired, status: "stale" }),
          });
        }
        if (method === "GET" && url.pathname.endsWith("/dependencies/audits/aud-clean")) {
          return jsonResponse({ ...expired, status: "stale" });
        }
        return jsonResponse({ code: "unexpected", message: "unexpected request" }, 500);
      }),
    );
    seedDependencyStore({ summary: expiredSummary, audit: expired });

    renderSidebar();
    // Cached same-root summary is expired, so loadSummary must not early-return; local status is stale immediately.
    expect(screen.getAllByText("Stale result").length).toBeGreaterThanOrEqual(1);
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(calls.some((c) => c.method === "GET" && new URL(c.url, "http://localhost").pathname.endsWith("/dependencies"))).toBe(
      true,
    );
    expect(postCalls(calls)).toHaveLength(0);
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();

    // Visibility reconciliation is read-only GET summary refresh.
    const beforeVisibility = calls.length;
    Object.defineProperty(document, "visibilityState", { configurable: true, value: "visible" });
    await act(async () => {
      document.dispatchEvent(new Event("visibilitychange"));
      await vi.advanceTimersByTimeAsync(0);
    });
    expect(calls.length).toBeGreaterThan(beforeVisibility);
    expect(calls.slice(beforeVisibility).every((c) => c.method === "GET")).toBe(true);
    expect(postCalls(calls)).toHaveLength(0);
  });

  it("expires a mounted clean audit via a bounded cleanup timer without sending POST", async () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-12-28T12:00:00.000Z"));
    const fresh = cleanAudit({ expiresAt: "2026-12-28T12:00:05.000Z" });
    const freshSummary = summaryWithAudit(fresh, { counts: { ...makeSummary().counts, findings: 0 } });
    const calls: FetchCall[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const raw = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
        const url = new URL(raw, "http://localhost");
        const method = (init?.method ?? "GET").toUpperCase();
        calls.push({ method, url: raw, body: null });
        if (method === "GET" && url.pathname.endsWith("/dependencies")) {
          return jsonResponse({
            ...freshSummary,
            audit: auditSummaryOf({ ...fresh, status: "stale" }),
          });
        }
        if (method === "GET" && url.pathname.endsWith("/dependencies/audits/aud-clean")) {
          return jsonResponse({ ...fresh, status: "stale" });
        }
        return jsonResponse({ code: "unexpected", message: "unexpected request" }, 500);
      }),
    );
    seedDependencyStore({ summary: freshSummary, audit: fresh });
    const view = renderSidebar();
    expect(screen.getAllByText("No known vulnerabilities").length).toBeGreaterThanOrEqual(1);
    expect(postCalls(calls)).toHaveLength(0);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(5001);
    });
    expect(screen.getAllByText("Stale result").length).toBeGreaterThanOrEqual(1);
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();
    expect(calls.some((c) => c.method === "GET" && new URL(c.url, "http://localhost").pathname.endsWith("/dependencies"))).toBe(
      true,
    );
    expect(postCalls(calls)).toHaveLength(0);
    view.unmount();
    const callsAfterUnmount = calls.length;
    await act(async () => {
      await vi.advanceTimersByTimeAsync(60_000);
    });
    expect(calls.length).toBe(callsAfterUnmount);
  });

  it("reconciles dependency sync events with GET summary only, preserving data/selection/root and unsubscribing on unmount", async () => {
    const summary = makeSummary();
    const updated = makeSummary({ capturedAt: "2026-12-28T00:00:10Z" });
    let responses = 0;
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
          responses += 1;
          if (responses === 2) return delayed.promise;
          return jsonResponse(responses > 2 ? updated : summary);
        }
        return jsonResponse({ code: "unexpected", message: "unexpected request" }, 500);
      }),
    );
    const view = renderSidebar();
    await screen.findByText("minimist");
    expect(syncMock.handlers).not.toBeNull();
    act(() => {
      useDependencyStore.getState().selectNode(IDS.lodash);
    });
    const initialGets = calls.filter((c) => c.method === "GET").length;

    // Non-dependency resources are ignored.
    await act(async () => {
      await syncMock.handlers!.onResourceUpdated?.({ resource: "catalog" });
    });
    expect(calls.filter((c) => c.method === "GET")).toHaveLength(initialGets);

    // Dependency resource event starts a GET summary refresh and keeps current visible data/selection/root.
    await act(async () => {
      void syncMock.handlers!.onResourceUpdated?.({ resource: "dependencies" });
    });
    expect(calls.filter((c) => c.method === "GET" && new URL(c.url, "http://localhost").pathname.endsWith("/dependencies"))).toHaveLength(
      2,
    );
    expect(screen.getByText("minimist")).toBeInTheDocument();
    expect(useDependencyStore.getState().selectedNodeId).toBe(IDS.lodash);
    expect(useDependencyStore.getState().rootId).toBe("");
    await act(async () => {
      delayed.resolve(jsonResponse(updated));
      await delayed.promise;
    });
    await waitFor(() => expect(useDependencyStore.getState().summary?.capturedAt).toBe("2026-12-28T00:00:10Z"));
    expect(useDependencyStore.getState().selectedNodeId).toBe(IDS.lodash);

    const getsBeforeHooks = calls.filter((c) => c.method === "GET").length;
    await act(async () => {
      await syncMock.handlers!.onConnected?.();
      await syncMock.handlers!.onReconcile?.();
      await syncMock.handlers!.onSourceUpdated?.({ changedPaths: ["package.json"] });
    });
    expect(calls.filter((c) => c.method === "GET").length).toBeGreaterThan(getsBeforeHooks);
    expect(syncMock.subscribed).toEqual([IDS.project]);
    expect(syncMock.subscribed).toHaveLength(1);
    expect(postCalls(calls)).toHaveLength(0);

    view.unmount();
    expect(syncMock.unsubscribe).toHaveBeenCalledTimes(1);
    expect(postCalls(calls)).toHaveLength(0);
  });
});
