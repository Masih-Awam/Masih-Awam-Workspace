import { afterEach, describe, expect, it, vi } from "vitest";
import {
  createDependencyAuditConsentApi,
  getDependencyAuditPreviewApi,
  getDependencyExplainApi,
  getDependencySummaryApi,
  startDependencyAuditApi,
} from "../../src/adapters/dependencies-graph-api";
import type {
  DependencyAuditRecord,
  DependencyAuditSummary,
  DependencyFinding,
  DependencySummaryResponse,
} from "../../src/domain/dependency-graph";
import { useDependencyStore } from "../../src/store/dependency-store";

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  useDependencyStore.getState().reset();
});

const finding: DependencyFinding = {
  advisoryId: "GHSA-test-1",
  summary: "Prototype pollution",
  severity: "high",
  sourceUrl: "https://osv.dev/vulnerability/GHSA-test-1",
  package: { ecosystem: "npm", name: "lodash", version: "4.17.20" },
  instances: [{ nodeId: "n1", rootId: "npm:.", name: "lodash", version: "4.17.20", ecosystem: "npm" }],
};

function makeSummary(overrides: Partial<DependencySummaryResponse> = {}): DependencySummaryResponse {
  return {
    schemaVersion: "v1",
    parserSchemaVersion: "1",
    snapshotId: "snap-1",
    projectId: "p1",
    authoringMode: "highcode",
    revision: 3,
    treeDigest: "tree-3",
    capturedAt: "2026-12-28T00:00:00Z",
    roots: [],
    nodes: [],
    edges: [],
    issues: [],
    counts: {
      instances: 0,
      uniqueCoordinates: 0,
      direct: 0,
      unresolved: 0,
      findings: 0,
      distinctAdvisories: 0,
      roots: 0,
    },
    coverage: {
      completeness: "resolved",
      truncated: false,
      hiddenNodes: 0,
      hiddenEdges: 0,
      totalNodes: 0,
      totalEdges: 0,
      page: 1,
      pageSize: 200,
      hasMore: false,
    },
    evidence: [],
    consentPreview: {
      eligible: 1,
      coordinates: [{ ecosystem: "npm", name: "lodash", version: "4.17.20" }],
      exclusions: [],
      excludedCount: 0,
      scopeDigest: "digest-3",
      destination: "api.osv.dev",
    },
    ...overrides,
  };
}

function makeAuditRecord(overrides: Partial<DependencyAuditRecord> = {}): DependencyAuditRecord {
  return {
    id: "aud-7",
    projectId: "p1",
    revision: 3,
    treeDigest: "tree-3",
    snapshotId: "snap-1",
    rootId: "",
    scope: "all_eligible",
    scopeDigest: "digest-3",
    provider: "OSV",
    status: "completed",
    queried: 1,
    succeeded: 1,
    skipped: 0,
    failed: 0,
    eligible: 1,
    findingCount: 1,
    affectedInstances: 1,
    distinctAdvisories: 1,
    auditComplete: true,
    findings: [finding],
    ...overrides,
  };
}

function toAuditSummary(record: DependencyAuditRecord): DependencyAuditSummary {
  return {
    id: record.id,
    projectId: record.projectId,
    revision: record.revision,
    treeDigest: record.treeDigest,
    snapshotId: record.snapshotId,
    rootId: record.rootId,
    scope: record.scope,
    scopeDigest: record.scopeDigest,
    provider: record.provider,
    status: record.status,
    queried: record.queried,
    succeeded: record.succeeded,
    skipped: record.skipped,
    failed: record.failed,
    eligible: record.eligible,
    findingCount: record.findingCount,
    affectedInstances: record.affectedInstances,
    distinctAdvisories: record.distinctAdvisories,
    auditComplete: record.auditComplete,
  };
}

describe("dependency graph API adapter and store lifecycle", () => {
  it("builds bounded summary/explain/audit-preview requests and explicit audit consent POST", async () => {
    const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
      if (String(url).includes("/audit-consents")) {
        return new Response(JSON.stringify({ id: "consent-1", projectId: "p1", revision: 3, scope: "all_eligible", eligibleCount: 1 }), { status: 201 });
      }
      if (String(url).includes("/audits")) {
        return new Response(JSON.stringify({ id: "aud-1", status: "scanning", revision: 3, findings: [] }), { status: 202 });
      }
      return new Response(JSON.stringify({ ok: true, url: String(url), method: init?.method ?? "GET" }), { status: 200 });
    });
    vi.stubGlobal("fetch", fetchMock);
    await getDependencySummaryApi("p 1", { revision: 3, rootId: "npm:.", filter: "findings", query: "lod ash", cursor: 200 });
    await getDependencyExplainApi("p1", "n/1", 3);
    await getDependencyAuditPreviewApi("p1", { revision: 3, rootId: "npm:.", page: 2 });
    await createDependencyAuditConsentApi("p1", { revision: 3, rootId: "npm:.", scope: "all_eligible", eligibleCount: 1, scopeDigest: "digest-1" });
    await startDependencyAuditApi("p1", { consentId: "consent-1", revision: 3, rootId: "npm:.", confirm: true });

    const urls = fetchMock.mock.calls.map((c) => String(c[0]));
    expect(urls).toHaveLength(5);
    expect(urls[0]).toContain("/api/v1/projects/p%201/dependencies?");
    expect(urls[0]).toContain("revision=3");
    expect(urls[0]).toContain("rootId=npm%3A.");
    expect(urls[0]).toContain("filter=findings");
    expect(urls[0]).toContain("q=lod+ash");
    expect(urls[0]).toContain("cursor=200");
    expect(urls[1]).toContain("/dependencies/explain?");
    expect(urls[1]).toContain("nodeId=n%2F1");
    expect(urls[1]).toContain("revision=3");
    expect(urls[2]).toContain("/dependencies/audit-preview?");
    expect(urls[2]).toContain("revision=3");
    expect(urls[2]).toContain("rootId=npm%3A.");
    expect(urls[2]).toContain("cursor=2");
    const consentCall = fetchMock.mock.calls[3];
    expect(String(consentCall[0])).toContain("/dependencies/audit-consents");
    expect(JSON.parse(String((consentCall[1] as RequestInit).body))).toEqual({
      revision: 3, rootId: "npm:.", scope: "all_eligible", eligibleCount: 1, scopeDigest: "digest-1",
    });
    const auditCall = fetchMock.mock.calls[4];
    const body = JSON.parse(String((auditCall[1] as RequestInit).body));
    expect(body).toEqual({ consentId: "consent-1", revision: 3, rootId: "npm:.", confirm: true });
    expect(body).not.toHaveProperty("coordinates");
    expect((auditCall[1] as RequestInit).method).toBe("POST");
  });

  it("creates a bound consent record before starting an audit and refuses unapproved retry widening", async () => {
    const fetchMock = vi.fn(async (url: string, _init?: RequestInit) => {
      if (String(url).includes("/audit-consents")) {
        return new Response(JSON.stringify({ id: "consent-9", projectId: "p1", revision: 3, scope: "all_eligible", eligibleCount: 2, scopeDigest: "d9" }), { status: 201 });
      }
      if (String(url).includes("/audits")) {
        return new Response(JSON.stringify({ id: "aud-9", status: "scanning", revision: 3, findings: [] }), { status: 202 });
      }
      return new Response(JSON.stringify({}), { status: 200 });
    });
    vi.stubGlobal("fetch", fetchMock);
    useDependencyStore.setState({ projectId: "p1" });
    expect(await useDependencyStore.getState().startAudit("p1", 3, "", undefined)).toBe(false);
    expect(useDependencyStore.getState().scanError).toContain("approve");
    expect(fetchMock).not.toHaveBeenCalled();
    const ok = await useDependencyStore.getState().startAudit("p1", 3, "", { scope: "all_eligible", eligibleCount: 2, scopeDigest: "d9" });
    expect(ok).toBe(true);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(String(fetchMock.mock.calls[0][0])).toContain("/audit-consents");
    const consentBody = JSON.parse(String((fetchMock.mock.calls[0][1] as RequestInit).body));
    expect(consentBody).toMatchObject({ revision: 3, scope: "all_eligible", eligibleCount: 2, scopeDigest: "d9" });
    expect(String(fetchMock.mock.calls[1][0])).toContain("/audits");
    expect(JSON.parse(String((fetchMock.mock.calls[1][1] as RequestInit).body))).toMatchObject({ consentId: "consent-9", revision: 3, confirm: true });
    expect(useDependencyStore.getState().lastApprovedScope).toMatchObject({ revision: 3, scopeDigest: "d9" });
  });

  it("restores persisted audit findings via GET /audits/:id after reset and project switch", async () => {
    const restoredAudit = makeAuditRecord({
      projectId: "p2",
      revision: 4,
      treeDigest: "tree-4",
    });
    const restoredSummary = makeSummary({
      projectId: "p2",
      revision: 4,
      treeDigest: "tree-4",
      audit: toAuditSummary(restoredAudit),
    });
    const fetchMock = vi.fn(async (url: string, _init?: RequestInit) => {
      if (String(url).includes("/dependencies/audits/aud-7")) {
        return new Response(JSON.stringify(restoredAudit), { status: 200 });
      }
      if (String(url).includes("/dependencies?")) {
        return new Response(JSON.stringify(restoredSummary), { status: 200 });
      }
      throw new Error(`unexpected request ${url}`);
    });
    vi.stubGlobal("fetch", fetchMock);
    const oldAudit = makeAuditRecord({
      id: "aud-old",
      projectId: "old-project",
      revision: 1,
      treeDigest: "tree-old",
      findings: [finding],
    });
    useDependencyStore.setState({
      projectId: "old-project",
      rootId: "old-root",
      selectedNodeId: "old-node",
      summary: makeSummary({ projectId: "old-project", revision: 1, treeDigest: "tree-old" }),
      audit: oldAudit,
      lastKnownAudit: oldAudit,
    });

    await useDependencyStore.getState().loadSummary("p2", 4, { force: true });

    const state = useDependencyStore.getState();
    expect(state.projectId).toBe("p2");
    expect(state.rootId).toBe("");
    expect(state.selectedNodeId).toBeNull();
    expect(state.audit?.id).toBe("aud-7");
    expect(state.audit?.findings).toEqual([finding]);
    expect(state.auditLoading).toBe(false);
    expect(state.lastKnownAudit).toBeNull();
    expect(fetchMock.mock.calls.every(([url]) => !/\/(graph|diff)(\?|$)/.test(String(url)))).toBe(true);

    const auditCall = fetchMock.mock.calls.find(([url]) => String(url).includes("/dependencies/audits/aud-7"));
    expect(auditCall).toBeTruthy();
    expect(String(auditCall![0])).toBe("/api/v1/projects/p2/dependencies/audits/aud-7");
    const auditInit = auditCall![1] as RequestInit;
    expect(auditInit.method ?? "GET").toBe("GET");
    expect(auditInit.body).toBeUndefined();
  });

  it("clears stale audit state when a switched project summary has no audit", async () => {
    const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) => new Response(JSON.stringify(makeSummary({ projectId: "p2", revision: 4, treeDigest: "tree-4" })), { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    const oldAudit = makeAuditRecord({ id: "aud-old", projectId: "old-project" });
    useDependencyStore.setState({
      projectId: "old-project",
      audit: oldAudit,
      lastKnownAudit: oldAudit,
      scanStarting: true,
      scanError: "old error",
    });

    await useDependencyStore.getState().loadSummary("p2", 4, { force: true });

    const state = useDependencyStore.getState();
    expect(state.audit).toBeNull();
    expect(state.lastKnownAudit).toBeNull();
    expect(state.auditLoading).toBe(false);
    expect(state.auditError).toBeNull();
    expect(state.scanStarting).toBe(false);
    expect(state.scanError).toBeNull();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(String(fetchMock.mock.calls[0][0])).not.toContain("/audits");
  });

  it("keeps lastKnownAudit across a same-project refresh and clears it on reset", async () => {
    const lastKnown = makeAuditRecord({ id: "aud-old", status: "failed", findings: [] });
    const summary = makeSummary({ audit: toAuditSummary(lastKnown) });
    const fetchMock = vi.fn(async (url: string, _init?: RequestInit) => {
      if (String(url).includes("/dependencies/audits/aud-old")) {
        return new Response(JSON.stringify(lastKnown), { status: 200 });
      }
      return new Response(JSON.stringify(summary), { status: 200 });
    });
    vi.stubGlobal("fetch", fetchMock);
    useDependencyStore.setState({
      projectId: "p1",
      lastKnownAudit: lastKnown,
      audit: lastKnown,
    });

    await useDependencyStore.getState().loadSummary("p1", 3, { force: true });
    expect(useDependencyStore.getState().lastKnownAudit).toEqual(lastKnown);

    useDependencyStore.getState().reset();
    expect(useDependencyStore.getState().lastKnownAudit).toBeNull();
  });

  it("refetches the full summary when returning a root filter to all roots", async () => {
    const rootA = {
      rootId: "npm:.",
      ecosystem: "npm",
      manifestPath: "package.json",
      lockfilePath: "package-lock.json",
      resolutionSource: "canonical_lockfile",
      completeness: "resolved" as const,
      declaredCount: 1,
    };
    const rootB = {
      rootId: "go:svc",
      ecosystem: "go",
      manifestPath: "svc/go.mod",
      resolutionSource: "declared_manifest",
      completeness: "partial" as const,
      declaredCount: 1,
    };
    const full = makeSummary({ roots: [rootA, rootB] });
    const filtered = makeSummary({
      roots: [rootA],
      counts: { ...full.counts, instances: 1, direct: 1, roots: 1 },
    });
    const fetchMock = vi.fn(async (url: string) => {
      if (String(url).includes("rootId=npm%3A.")) {
        return new Response(JSON.stringify(filtered), { status: 200 });
      }
      return new Response(JSON.stringify(full), { status: 200 });
    });
    vi.stubGlobal("fetch", fetchMock);

    await useDependencyStore.getState().loadSummary("p1", 3);
    expect(useDependencyStore.getState().rootsCatalog).toHaveLength(2);
    useDependencyStore.getState().setRootId("npm:.");
    expect(useDependencyStore.getState().summaryRootId).toBeNull();
    await useDependencyStore.getState().loadSummary("p1", 3);
    expect(useDependencyStore.getState().summaryRootId).toBe("npm:.");
    expect(useDependencyStore.getState().summary?.roots).toHaveLength(1);
    expect(useDependencyStore.getState().rootsCatalog).toHaveLength(2);
    useDependencyStore.getState().setRootId("");
    expect(useDependencyStore.getState().summaryRootId).toBeNull();
    await useDependencyStore.getState().loadSummary("p1", 3);
    expect(useDependencyStore.getState().summaryRootId).toBe("");
    expect(useDependencyStore.getState().summary?.roots).toHaveLength(2);
    expect(fetchMock).toHaveBeenCalledTimes(3);
  });

  it("normalizes persisted audit records whose findings field is null", async () => {
    const clean = {
      ...makeAuditRecord({
        id: "aud-clean-null",
        status: "completed",
        queried: 1,
        succeeded: 1,
        skipped: 0,
        failed: 0,
        eligible: 1,
        findingCount: 0,
        affectedInstances: 0,
        distinctAdvisories: 0,
        auditComplete: true,
        findings: [],
      }),
      exclusions: null,
      findings: null,
    };
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify(clean), { status: 200 })),
    );
    useDependencyStore.setState({ projectId: "p1" });
    await useDependencyStore.getState().loadAudit("p1", "aud-clean-null");
    const state = useDependencyStore.getState();
    expect(state.audit?.findings).toEqual([]);
    expect(state.audit?.exclusions).toEqual([]);
    expect(state.auditError).toBeNull();
  });

  it("aborts in-flight audit reads on cancelReads without wiping audit data", async () => {
    const record = makeAuditRecord();
    useDependencyStore.setState({
      projectId: "p1",
      audit: record,
      lastKnownAudit: record,
    });
    let capturedSignal: AbortSignal | undefined;
    vi.stubGlobal(
      "fetch",
      vi.fn((_url: string, init?: RequestInit) => {
        capturedSignal = init?.signal ?? undefined;
        return new Promise<Response>(() => {
          // Never resolves; simulates a pending audit read.
        });
      }),
    );

    const pending = useDependencyStore.getState().loadAudit("p1", record.id);
    expect(useDependencyStore.getState().auditLoading).toBe(true);
    expect(useDependencyStore.getState().audit?.findings).toEqual([finding]);

    useDependencyStore.getState().cancelReads();
    expect(capturedSignal?.aborted).toBe(true);
    const state = useDependencyStore.getState();
    expect(state.auditLoading).toBe(false);
    expect(state.audit?.id).toBe(record.id);
    expect(state.audit?.findings).toEqual([finding]);
    expect(state.lastKnownAudit?.id).toBe(record.id);
    void pending;
  });

  it("clears the audit poll timer on cancelReads and preserves scan results", async () => {
    vi.useFakeTimers();
    const scanning = makeAuditRecord({ status: "scanning" });
    const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) => new Response(JSON.stringify(scanning), { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    useDependencyStore.setState({ projectId: "p1" });
    await useDependencyStore.getState().loadAudit("p1", scanning.id);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(useDependencyStore.getState().audit?.status).toBe("scanning");
    expect(useDependencyStore.getState().audit?.findings).toEqual([finding]);

    useDependencyStore.getState().cancelReads();
    await vi.advanceTimersByTimeAsync(5000);

    expect(fetchMock).toHaveBeenCalledTimes(1);
    const state = useDependencyStore.getState();
    expect(state.audit?.id).toBe(scanning.id);
    expect(state.audit?.findings).toEqual([finding]);
    expect(state.auditLoading).toBe(false);
  });

  it("aborts in-flight reads on cancel and isolates project switches", async () => {
    let capturedSignal: AbortSignal | undefined;
    vi.stubGlobal(
      "fetch",
      vi.fn((_url: string, init?: RequestInit) => {
        capturedSignal = init?.signal ?? undefined;
        return new Promise<Response>(() => {
          // Never resolves; simulates a pending read.
        });
      }),
    );
    const pending = useDependencyStore.getState().loadSummary("project-a", 3, { force: true });
    expect(useDependencyStore.getState().projectId).toBe("project-a");
    expect(useDependencyStore.getState().summaryLoading).toBe(true);
    useDependencyStore.getState().cancelReads();
    expect(capturedSignal?.aborted).toBe(true);
    expect(useDependencyStore.getState().summaryLoading).toBe(false);
    useDependencyStore.getState().selectNode("node-1");
    expect(useDependencyStore.getState().selectedNodeId).toBe("node-1");
    useDependencyStore.getState().reset();
    expect(useDependencyStore.getState().projectId).toBeNull();
    expect(useDependencyStore.getState().selectedNodeId).toBeNull();
    void pending;
  });
});
