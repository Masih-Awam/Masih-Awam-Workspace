// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { HighCodeDependenciesSidebar } from "../../../src/features/ide/dependencies/HighCodeDependenciesSidebar";
import type { DependencyFinding, DependencyRoot } from "../../../src/domain/dependency-graph";
import { useDependencyStore } from "../../../src/store/dependency-store";
import {
  IDS,
  auditSummaryOf,
  installDependencyFetch,
  jsonResponse,
  makeAuditRecord,
  makeExplainMap,
  makeFindings,
  makeSummary,
  seedDependencyStore,
  type FetchCall,
} from "./dependency-graph-test-fixtures";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  useDependencyStore.getState().reset();
});

const ROOT_A = "npm:.";
const ROOT_B = "npm:svc";
const ROOT_A_NODE = "npm:.::node_modules/pkg-a";
const ROOT_B_NODE = "npm:svc::node_modules/pkg-b";

function rowFor(instanceId: string): HTMLElement {
  const el = Array.from(document.querySelectorAll<HTMLElement>("[data-instance-id]")).find(
    (node) => node.getAttribute("data-instance-id") === instanceId,
  );
  if (!el) throw new Error(`Row not rendered: ${instanceId}`);
  return el;
}

function hasRow(instanceId: string): boolean {
  return Array.from(document.querySelectorAll("[data-instance-id]")).some(
    (node) => node.getAttribute("data-instance-id") === instanceId,
  );
}

function rowToggle(instanceId: string): HTMLElement {
  const button = rowFor(instanceId).querySelector<HTMLElement>("button[aria-expanded]");
  if (!button) throw new Error(`Toggle not found: ${instanceId}`);
  return button;
}

function renderSidebar(revision = 4) {
  return render(
    <HighCodeDependenciesSidebar
      projectId={IDS.project}
      revision={revision}
      dirty={false}
      sidebarWidth={260}
      onOpenFile={vi.fn()}
    />,
  );
}

function expectNoAutomaticAuditRequests(calls: FetchCall[]) {
  expect(calls.filter((c) => c.method === "POST")).toEqual([]);
  expect(calls.some((c) => c.method === "POST" && c.url.includes("/audits"))).toBe(false);
  expect(calls.some((c) => c.method === "POST" && c.url.includes("/audit-consents"))).toBe(false);
  expect(calls.some((c) => c.url.includes("/audit-preview"))).toBe(false);
}

function rootFixture(rootId: string, manifestPath: string, lockfilePath: string): DependencyRoot {
  return {
    rootId,
    ecosystem: "npm",
    manifestPath,
    lockfilePath,
    resolutionSource: "canonical_lockfile",
    completeness: "resolved",
    declaredCount: 1,
  };
}

function nodesForRoot(rootId: string, manifestPath: string, name: string, version: string) {
  const rootInstance = `${rootId}::root`;
  const pkgInstance = `${rootId}::node_modules/${name}`;
  return [
    {
      instanceId: rootInstance,
      rootId,
      ecosystem: "npm",
      name: rootId === ROOT_A ? "root-app" : "svc-app",
      version: "1.0.0",
      sourceKind: "root",
      direct: false,
      scope: "runtime",
      status: "resolved",
      category: "root",
      manifestPath,
    },
    {
      instanceId: pkgInstance,
      rootId,
      ecosystem: "npm",
      name,
      version,
      purl: `pkg:npm/${name}@${version}`,
      sourceKind: "registry",
      direct: true,
      scope: "runtime",
      status: "resolved",
      category: "direct",
      manifestPath,
      auditEligible: true,
    },
  ];
}

function resolvedCoverage(totalNodes: number) {
  return {
    completeness: "resolved" as const,
    truncated: false,
    hiddenNodes: 0,
    hiddenEdges: 0,
    totalNodes,
    totalEdges: 0,
    page: 1,
    pageSize: 200,
    hasMore: false,
  };
}

function makeRootSet() {
  const rootA = rootFixture(ROOT_A, "package.json", "package-lock.json");
  const rootB = rootFixture(ROOT_B, "svc/package.json", "svc/package-lock.json");
  const nodesA = nodesForRoot(ROOT_A, "package.json", "pkg-a", "1.0.0");
  const nodesB = nodesForRoot(ROOT_B, "svc/package.json", "pkg-b", "1.0.0");
  const auditA = makeAuditRecord({
    id: "aud-root-a",
    revision: 4,
    treeDigest: "tree-4",
    snapshotId: "snap-4",
    rootId: ROOT_A,
    scope: "all_eligible",
    scopeDigest: "digest-root-a",
    status: "completed",
    queried: 1,
    succeeded: 1,
    skipped: 0,
    failed: 0,
    eligible: 1,
    exclusions: [],
    findingCount: 0,
    affectedInstances: 0,
    distinctAdvisories: 0,
    auditComplete: true,
    findings: [],
  });
  const summaryA = makeSummary({
    roots: [rootA],
    nodes: nodesA,
    edges: [],
    coverage: resolvedCoverage(nodesA.length),
    counts: { instances: 1, uniqueCoordinates: 1, direct: 1, unresolved: 0, findings: 0, distinctAdvisories: 0, roots: 1 },
    consentPreview: {
      eligible: 1,
      coordinates: [{ ecosystem: "npm", name: "pkg-a", version: "1.0.0" }],
      exclusions: [],
      excludedCount: 0,
      scopeDigest: "digest-root-a",
      destination: "api.osv.dev",
    },
    audit: auditSummaryOf(auditA),
  });
  const summaryB = makeSummary({
    roots: [rootB],
    nodes: nodesB,
    edges: [],
    coverage: resolvedCoverage(nodesB.length),
    counts: { instances: 1, uniqueCoordinates: 1, direct: 1, unresolved: 0, findings: 0, distinctAdvisories: 0, roots: 1 },
    consentPreview: {
      eligible: 1,
      coordinates: [{ ecosystem: "npm", name: "pkg-b", version: "1.0.0" }],
      exclusions: [],
      excludedCount: 0,
      scopeDigest: "digest-root-b",
      destination: "api.osv.dev",
    },
  });
  const summaryAll = makeSummary({
    roots: [rootA, rootB],
    nodes: [...nodesA, ...nodesB],
    edges: [],
    coverage: resolvedCoverage(nodesA.length + nodesB.length),
    counts: { instances: 2, uniqueCoordinates: 2, direct: 2, unresolved: 0, findings: 0, distinctAdvisories: 0, roots: 2 },
    consentPreview: {
      eligible: 2,
      coordinates: [
        { ecosystem: "npm", name: "pkg-a", version: "1.0.0" },
        { ecosystem: "npm", name: "pkg-b", version: "1.0.0" },
      ],
      exclusions: [],
      excludedCount: 0,
      scopeDigest: "digest-all",
      destination: "api.osv.dev",
    },
  });
  return { summaryA, summaryB, summaryAll, auditA };
}

describe("dependency audit scope correctness regressions", () => {
  it("isolates equal-count roots, shows clean only for the matching root audit and never auto-starts OSV requests", async () => {
    const { summaryA, summaryB, summaryAll, auditA } = makeRootSet();
    const { calls } = installDependencyFetch({
      summary: summaryAll,
      audit: auditA,
      explain: makeExplainMap(),
      onRequest: (call) => {
        const url = new URL(call.url, "http://localhost");
        if (call.method === "GET" && url.pathname.endsWith("/dependencies")) {
          const rootId = url.searchParams.get("rootId") ?? "";
          if (rootId === ROOT_A) return jsonResponse(summaryA);
          if (rootId === ROOT_B) return jsonResponse(summaryB);
          return jsonResponse(summaryAll);
        }
      },
    });
    renderSidebar();

    await waitFor(() => expect(hasRow(ROOT_A_NODE)).toBe(true));
    expect(hasRow(ROOT_B_NODE)).toBe(true);
    expect(screen.getAllByText("Not scanned").length).toBeGreaterThanOrEqual(1);
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();
    expect(useDependencyStore.getState().audit).toBeNull();
    expect(calls.some((c) => c.method === "GET" && c.url.includes("/dependencies/audits/"))).toBe(false);
    expectNoAutomaticAuditRequests(calls);

    // Refresh and local filtering must stay read-only and never attach the root-A audit to all roots.
    const beforeRefresh = calls.length;
    fireEvent.click(screen.getByRole("button", { name: "Refresh dependency graph" }));
    await waitFor(() => expect(calls.length).toBeGreaterThan(beforeRefresh));
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();
    fireEvent.click(within(screen.getByRole("group", { name: "Filter dependencies" })).getByRole("button", { name: "Direct" }));
    fireEvent.change(screen.getByRole("textbox", { name: "Search packages" }), { target: { value: "pkg" } });
    expect(calls.filter((c) => c.method === "POST")).toHaveLength(0);
    expectNoAutomaticAuditRequests(calls);

    // Switch to root A: its matching completed clean audit attaches and loads via GET /audits/:id.
    act(() => {
      useDependencyStore.getState().setRootId(ROOT_A);
    });
    await waitFor(() => expect(useDependencyStore.getState().audit?.id).toBe(auditA.id));
    await waitFor(() => expect(screen.getAllByText("No known vulnerabilities").length).toBeGreaterThanOrEqual(1));
    expect(screen.getByText(/r4 · 1 coordinate checked/)).toBeInTheDocument();
    fireEvent.click(rowToggle(ROOT_A_NODE));
    const rowA = rowFor(ROOT_A_NODE);
    await waitFor(() => expect(within(rowA).getByText("No known vulnerabilities in the scanned scope.")).toBeInTheDocument());
    expect(within(rowA).queryByText("Not scanned.")).toBeNull();
    const auditReadsAfterRootA = calls.filter(
      (c) => c.method === "GET" && new URL(c.url, "http://localhost").pathname.endsWith(`/dependencies/audits/${auditA.id}`),
    ).length;
    expect(auditReadsAfterRootA).toBe(1);

    // Switch to root B: equal eligible count and distinct scope digest must never inherit root A's clean result.
    act(() => {
      useDependencyStore.getState().setRootId(ROOT_B);
    });
    await waitFor(() => {
      const state = useDependencyStore.getState();
      expect(state.rootId).toBe(ROOT_B);
      expect(state.summaryRootId).toBe(ROOT_B);
      expect(state.summary?.roots.map((r) => r.rootId)).toEqual([ROOT_B]);
    });
    expect(useDependencyStore.getState().audit).toBeNull();
    expect(screen.getAllByText("Not scanned").length).toBeGreaterThanOrEqual(1);
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();
    fireEvent.click(rowToggle(ROOT_B_NODE));
    const rowB = rowFor(ROOT_B_NODE);
    await waitFor(() => expect(within(rowB).getByText("Not scanned.")).toBeInTheDocument());
    expect(within(rowB).queryByText("No known vulnerabilities in the scanned scope.")).toBeNull();
    expect(within(rowB).queryByText(/No known vulnerabilities/)).toBeNull();

    // Switch to All roots: still unscanned, never clean.
    act(() => {
      useDependencyStore.getState().setRootId("");
    });
    await waitFor(() => {
      const state = useDependencyStore.getState();
      expect(state.rootId).toBe("");
      expect(state.summaryRootId).toBe("");
      expect(state.summary?.roots).toHaveLength(2);
    });
    expect(useDependencyStore.getState().audit).toBeNull();
    expect(screen.getAllByText("Not scanned").length).toBeGreaterThanOrEqual(1);
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();
    fireEvent.click(rowToggle(ROOT_A_NODE));
    const allRowA = rowFor(ROOT_A_NODE);
    await waitFor(() => expect(within(allRowA).getByText("Not scanned.")).toBeInTheDocument());
    expect(within(allRowA).queryByText(/No known vulnerabilities/)).toBeNull();

    // Only the one matching root-A summary triggered GET /audits/:id; nothing started a scan or preview.
    expect(
      calls.filter((c) => c.method === "GET" && c.url.includes("/dependencies/audits/")).length,
    ).toBe(1);
    expectNoAutomaticAuditRequests(calls);
  });

  it("restores matching persisted findings after remount and keeps file loading read-only", async () => {
    const persisted = makeAuditRecord();
    const summary = makeSummary({ audit: auditSummaryOf(persisted) });
    const { calls } = installDependencyFetch({ summary, audit: persisted, explain: makeExplainMap() });

    renderSidebar();
    await waitFor(() => expect(useDependencyStore.getState().audit?.id).toBe(persisted.id));
    await waitFor(() => expect(screen.getByText("5 Vulnerabilities")).toBeInTheDocument());
    expect(screen.getByText("Partial scan")).toBeInTheDocument();
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();
    fireEvent.click(rowToggle(IDS.lodash));
    await waitFor(() =>
      expect(within(rowFor(IDS.lodash)).getByText("[High] Prototype pollution in lodash")).toBeInTheDocument(),
    );
    expect(
      calls.filter((c) => c.method === "GET" && c.url.includes("/dependencies/audits/aud-1")).length,
    ).toBe(1);
    expectNoAutomaticAuditRequests(calls);

    cleanup();
    useDependencyStore.getState().reset();
    const callsBeforeRemount = calls.length;
    renderSidebar();
    await waitFor(() => expect(useDependencyStore.getState().audit?.id).toBe(persisted.id));
    await waitFor(() => expect(screen.getByText("5 Vulnerabilities")).toBeInTheDocument());
    expect(screen.getByText("Partial scan")).toBeInTheDocument();
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();
    fireEvent.click(rowToggle(IDS.minimist));
    await waitFor(() =>
      expect(within(rowFor(IDS.minimist)).getByText("[Critical] Prototype pollution in minimist")).toBeInTheDocument(),
    );
    const remountCalls = calls.slice(callsBeforeRemount);
    expect(
      remountCalls.filter((c) => c.method === "GET" && c.url.includes("/dependencies/audits/aud-1")).length,
    ).toBe(1);
    expectNoAutomaticAuditRequests(calls);
  });

  it("marks a matching clean r4 audit stale when the editor is at r5, including expanded rows", async () => {
    const clean = makeAuditRecord({
      id: "aud-clean-r4",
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
    });
    const summary = makeSummary({
      audit: auditSummaryOf(clean),
      counts: { ...makeSummary().counts, findings: 0 },
    });
    const { calls } = installDependencyFetch({ summary, audit: clean, explain: makeExplainMap() });
    seedDependencyStore({ summary, audit: clean });
    renderSidebar(5);

    expect(screen.getAllByText("Stale scan result").length).toBeGreaterThanOrEqual(1);
    expect(screen.getByText("Stale result · r4")).toBeInTheDocument();
    expect(screen.getByText("This inventory is for r4; the editor is at r5. Refresh to inspect r5.")).toBeInTheDocument();
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();
    expect(screen.queryByText("No known vulnerabilities in the scanned scope.")).toBeNull();

    fireEvent.click(rowToggle(IDS.lodash));
    const staleRow = rowFor(IDS.lodash);
    await waitFor(() => expect(within(staleRow).getByText("Stale scan result; rescan to confirm.")).toBeInTheDocument());
    expect(staleRow).not.toHaveTextContent("No known vulnerabilities");
    expect(within(staleRow).queryByText("No known vulnerabilities in the scanned scope.")).toBeNull();
    expect(within(staleRow).queryByText("Not scanned.")).toBeNull();
    expect(staleRow).toHaveTextContent("Stale scan result; rescan to confirm.");
    expectNoAutomaticAuditRequests(calls);
  });

  it("rejects legacy or mismatched audits in summary and store so cards and rows stay unscanned", async () => {
    const baseClean = makeAuditRecord({
      id: "aud-legacy",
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
    });
    const legacy = { ...baseClean };
    delete legacy.rootId;
    delete legacy.scope;
    delete legacy.scopeDigest;
    const missingScope = { ...baseClean, id: "aud-missing-scope", scope: undefined };
    const wrongRoot = { ...baseClean, id: "aud-wrong-root", rootId: ROOT_B };
    const wrongDigest = { ...baseClean, id: "aud-wrong-digest", scopeDigest: "digest-wrong" };

    for (const variant of [legacy, missingScope, wrongRoot, wrongDigest]) {
      cleanup();
      useDependencyStore.getState().reset();
      const summary = makeSummary({
        audit: auditSummaryOf(variant),
        counts: { ...makeSummary().counts, findings: 0 },
      });
      const { calls } = installDependencyFetch({ summary, audit: variant, explain: makeExplainMap() });
      renderSidebar();

      await waitFor(() => expect(hasRow(IDS.lodash)).toBe(true));
      expect(useDependencyStore.getState().summary?.audit?.id).toBe(variant.id);
      expect(useDependencyStore.getState().audit).toBeNull();
      expect(calls.some((c) => c.method === "GET" && c.url.includes("/dependencies/audits/"))).toBe(false);
      expect(screen.getAllByText("Not scanned").length).toBeGreaterThanOrEqual(1);
      expect(screen.queryByText("No known vulnerabilities")).toBeNull();
      fireEvent.click(rowToggle(IDS.lodash));
      const row = rowFor(IDS.lodash);
      await waitFor(() => expect(within(row).getByText("Not scanned.")).toBeInTheDocument());
      expect(within(row).queryByText(/No known vulnerabilities/)).toBeNull();
      expectNoAutomaticAuditRequests(calls);
    }

    // Even a preloaded mismatched audit record is rejected by the sidebar/store scope check.
    cleanup();
    useDependencyStore.getState().reset();
    const seededSummary = makeSummary();
    const seeded = installDependencyFetch({ summary: seededSummary, audit: wrongRoot, explain: makeExplainMap() });
    seedDependencyStore({ summary: seededSummary, audit: wrongRoot });
    renderSidebar();
    expect(screen.getAllByText("Not scanned").length).toBeGreaterThanOrEqual(1);
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();
    fireEvent.click(rowToggle(IDS.lodash));
    await waitFor(() => expect(within(rowFor(IDS.lodash)).getByText("Not scanned.")).toBeInTheDocument());
    expect(seeded.calls.some((c) => c.url.includes("/dependencies/audits/"))).toBe(false);
    expectNoAutomaticAuditRequests(seeded.calls);
  });

  it("still shows matching completed clean and matching completed findings accurately", async () => {
    const clean = makeAuditRecord({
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
    });
    const cleanSummary = makeSummary({
      audit: auditSummaryOf(clean),
      counts: { ...makeSummary().counts, findings: 0 },
    });
    const cleanFetch = installDependencyFetch({ summary: cleanSummary, audit: clean, explain: makeExplainMap() });
    renderSidebar();
    await waitFor(() => expect(useDependencyStore.getState().audit?.id).toBe(clean.id));
    await waitFor(() => expect(screen.getAllByText("No known vulnerabilities").length).toBeGreaterThanOrEqual(1));
    expect(screen.getByText(/r4 · 8 coordinates checked/)).toBeInTheDocument();
    expect(screen.queryByText("Not scanned")).toBeNull();
    fireEvent.click(rowToggle(IDS.lodash));
    const cleanRow = rowFor(IDS.lodash);
    await waitFor(() =>
      expect(within(cleanRow).getByText("No known vulnerabilities in the scanned scope.")).toBeInTheDocument(),
    );
    expect(within(cleanRow).queryByText("Not scanned.")).toBeNull();
    expectNoAutomaticAuditRequests(cleanFetch.calls);

    cleanup();
    useDependencyStore.getState().reset();
    const lodashFinding: DependencyFinding = makeFindings().find((f) => f.advisoryId === "GHSA-high-lodash")!;
    const withFinding = makeAuditRecord({
      id: "aud-findings",
      status: "completed",
      queried: 8,
      succeeded: 8,
      skipped: 0,
      failed: 0,
      eligible: 8,
      exclusions: [],
      findingCount: 1,
      affectedInstances: 1,
      distinctAdvisories: 1,
      auditComplete: true,
      findings: [lodashFinding],
      scopeDigest: "digest-8",
    });
    const findingsSummary = makeSummary({
      audit: auditSummaryOf(withFinding),
      counts: { ...makeSummary().counts, findings: 1 },
    });
    const findingFetch = installDependencyFetch({
      summary: findingsSummary,
      audit: withFinding,
      explain: makeExplainMap(),
    });
    renderSidebar();
    await waitFor(() => expect(useDependencyStore.getState().audit?.id).toBe(withFinding.id));
    await waitFor(() => expect(screen.getByText("1 Vulnerability")).toBeInTheDocument());
    expect(screen.getByText("1 finding in 1 advisory")).toBeInTheDocument();
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();
    fireEvent.click(rowToggle(IDS.lodash));
    const findingRow = rowFor(IDS.lodash);
    await waitFor(() =>
      expect(within(findingRow).getByText("[High] Prototype pollution in lodash")).toBeInTheDocument(),
    );
    expect(within(findingRow).queryByText(/No known vulnerabilities/)).toBeNull();
    expectNoAutomaticAuditRequests(findingFetch.calls);
  });
});
