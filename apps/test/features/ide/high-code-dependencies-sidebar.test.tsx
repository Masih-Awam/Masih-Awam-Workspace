// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { HighCodeDependenciesSidebar } from "../../../src/features/ide/dependencies/HighCodeDependenciesSidebar";
import type { DependencyAuditRecord, DependencySummaryResponse } from "../../../src/domain/dependency-graph";
import { useDependencyStore } from "../../../src/store/dependency-store";
import {
  IDS,
  auditSummaryOf,
  installDependencyFetch,
  jsonResponse,
  makeAuditRecord,
  makeExplainMap,
  makeFindings,
  makePreview,
  makeSummary,
  seedDependencyStore,
} from "./dependency-graph-test-fixtures";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  useDependencyStore.getState().reset();
});

function rowFor(instanceId: string): HTMLElement {
  const el = Array.from(document.querySelectorAll<HTMLElement>("[data-instance-id]")).find(
    (node) => node.getAttribute("data-instance-id") === instanceId,
  );
  if (!el) throw new Error(`Row not rendered: ${instanceId}`);
  return el;
}

function rowToggle(instanceId: string): HTMLElement {
  const button = rowFor(instanceId).querySelector<HTMLElement>("button[aria-expanded]");
  if (!button) throw new Error(`Toggle not found: ${instanceId}`);
  return button;
}

function renderSidebar(props: Partial<React.ComponentProps<typeof HighCodeDependenciesSidebar>> = {}) {
  return render(
    <HighCodeDependenciesSidebar
      projectId={IDS.project}
      revision={4}
      dirty={false}
      sidebarWidth={260}
      onOpenFile={vi.fn()}
      {...props}
    />,
  );
}

function postCalls(calls: { method: string; url: string; body: Record<string, unknown> | null }[]) {
  return calls.filter((c) => c.method === "POST");
}

function failedRecord(overrides: Partial<DependencyAuditRecord> = {}): DependencyAuditRecord {
  return makeAuditRecord({
    id: "aud-failed",
    status: "failed",
    queried: 10,
    succeeded: 0,
    skipped: 1,
    failed: 10,
    eligible: 10,
    findingCount: 0,
    affectedInstances: 0,
    distinctAdvisories: 0,
    auditComplete: false,
    error: { code: "osv_unavailable", detail: "OSV request failed; retry later.", retryable: true },
    exclusions: [{ ecosystem: "npm", name: "private-tool", version: "1.0.0", reason: "local path source" }],
    findings: [],
    ...overrides,
  });
}

describe("High-Code dependencies sidebar audit lifecycle", () => {
  it("opens consent, pages the audit preview, posts bound consent then audit without coordinates and shows scanning progress", async () => {
    const summary = makeSummary({
      consentPreview: {
        eligible: 55,
        coordinates: [{ ecosystem: "npm", name: "pkg-0", version: "1.0.0" }],
        exclusions: [{ ecosystem: "go", name: "private", version: "", reason: "unresolved version" }],
        excludedCount: 4,
        scopeDigest: "digest-55",
        destination: "api.osv.dev",
      },
    });
    const scanning: DependencyAuditRecord = makeAuditRecord({
      id: "aud-scan",
      status: "scanning",
      queried: 55,
      succeeded: 0,
      skipped: 4,
      failed: 0,
      eligible: 55,
      findingCount: 0,
      affectedInstances: 0,
      distinctAdvisories: 0,
      auditComplete: false,
      scopeDigest: "digest-55",
      exclusions: [{ ecosystem: "go", name: "private", version: "", reason: "unresolved version" }],
      findings: [],
    });
    const { calls } = installDependencyFetch({
      summary,
      audit: scanning,
      preview: makePreview,
      startedAudit: scanning,
      explain: makeExplainMap(),
    });
    renderSidebar();

    expect(await screen.findByText("minimist")).toBeInTheDocument();
    expect(calls.filter((c) => c.url.includes("/audit-preview") || c.url.includes("/audits") || c.url.includes("/audit-consents"))).toHaveLength(0);

    fireEvent.click(screen.getByRole("button", { name: "Scan vulnerabilities" }));
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent(
      "Send the selected public package names and versions to OSV (api.osv.dev). Source files and credentials are not sent.",
    );
    expect(await within(dialog).findByText("1–50 of 55")).toBeInTheDocument();
    expect(dialog).toHaveTextContent("npm:pkg-0@1.0.0");
    expect(dialog).toHaveTextContent("Not sent (exclusions 1–1 of 4)");
    expect(postCalls(calls)).toHaveLength(0);
    expect(calls.some((c) => c.url.includes("/dependencies/audit-preview?revision=4"))).toBe(true);

    fireEvent.click(within(dialog).getByRole("button", { name: /Next/i }));
    expect(await within(dialog).findByText("51–55 of 55")).toBeInTheDocument();
    expect(dialog).toHaveTextContent("npm:pkg-50@1.0.0");
    expect(dialog).not.toHaveTextContent("npm:pkg-0@1.0.0");
    expect(within(dialog).getByRole("button", { name: /Next/i })).toBeDisabled();
    expect(
      calls.some((c) => {
        const url = new URL(c.url, "http://localhost");
        return url.pathname.endsWith("/dependencies/audit-preview") && url.searchParams.get("cursor") === "2";
      }),
    ).toBe(true);
    expect(postCalls(calls)).toHaveLength(0);

    fireEvent.click(within(dialog).getByRole("button", { name: "Scan" }));
    await waitFor(() => expect(postCalls(calls)).toHaveLength(2));
    const consentCall = postCalls(calls).find((c) => c.url.endsWith("/audit-consents"))!;
    const auditCall = postCalls(calls).find((c) => c.url.endsWith("/dependencies/audits"))!;
    expect(consentCall.body).toEqual({
      revision: 4,
      scope: "all_eligible",
      eligibleCount: 55,
      scopeDigest: "digest-55",
    });
    expect(consentCall.body).not.toHaveProperty("coordinates");
    expect(auditCall.body).toEqual({ consentId: "consent-1", revision: 4, confirm: true });
    expect(auditCall.body).not.toHaveProperty("coordinates");

    expect(screen.queryByRole("dialog")).toBeNull();
    expect(
      await screen.findByText("Requested 55 eligible coordinates; waiting for bounded OSV response."),
    ).toBeInTheDocument();
    expect(screen.getAllByText("Scanning vulnerabilities...").length).toBeGreaterThanOrEqual(1);
    expect(screen.getByRole("button", { name: "Scanning vulnerabilities..." })).toBeDisabled();
  });

  it("retries a failed scan against the same approved scope without reopening consent, preserving labeled last-known findings and exclusions", async () => {
    const failed = failedRecord({ scopeDigest: "digest-10" });
    const lastKnown = makeAuditRecord({
      id: "aud-previous",
      status: "partial",
      queried: 10,
      succeeded: 9,
      skipped: 1,
      failed: 0,
      eligible: 10,
      findingCount: 2,
      affectedInstances: 1,
      distinctAdvisories: 2,
      auditComplete: false,
      scopeDigest: "digest-10",
      error: undefined,
      findings: makeFindings().filter((f) => f.package.name === "lodash"),
    });
    const retried = { ...lastKnown, id: "aud-retry", status: "partial" };
    const summary = makeSummary({
      audit: auditSummaryOf(failed),
      counts: { ...makeSummary().counts, findings: 0 },
      consentPreview: {
        eligible: 10,
        coordinates: [{ ecosystem: "npm", name: "lodash", version: "4.17.20" }],
        exclusions: [{ ecosystem: "npm", name: "private-tool", version: "1.0.0", reason: "local path source" }],
        excludedCount: 1,
        scopeDigest: "digest-10",
        destination: "api.osv.dev",
      },
    });
    const { calls } = installDependencyFetch({
      summary,
      audit: failed,
      startedAudit: retried,
      explain: makeExplainMap(),
    });
    seedDependencyStore({
      summary,
      audit: failed,
      lastKnownAudit: lastKnown,
      lastApprovedScope: { scope: "all_eligible", eligibleCount: 10, scopeDigest: "digest-10", revision: 4, rootId: "" },
    });
    renderSidebar();

    expect(await screen.findByText("2 Vulnerabilities")).toBeInTheDocument();
    expect(screen.getByText("Scan failed")).toBeInTheDocument();
    expect(screen.getByText("OSV request failed; retry later.")).toBeInTheDocument();
    expect(
      screen.getByText("Last known findings are retained and labeled; they were not re-verified by this scan."),
    ).toBeInTheDocument();
    const exclusions = screen.getByText("Excluded from scan (1)").closest("details");
    expect(exclusions).not.toBeNull();
    expect(exclusions).toHaveTextContent("private-tool@1.0.0 — local path source");

    fireEvent.click(rowToggle(IDS.lodash));
    await waitFor(() =>
      expect(within(rowFor(IDS.lodash)).getByText("[High] Prototype pollution in lodash")).toBeInTheDocument(),
    );
    expect(within(rowFor(IDS.lodash)).getByText("[Moderate] Command injection in lodash")).toBeInTheDocument();

    const retry = screen.getByRole("button", { name: "Retry scan" });
    expect(retry).toBeEnabled();
    fireEvent.click(retry);
    await waitFor(() => expect(postCalls(calls)).toHaveLength(2));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(calls.some((c) => c.url.includes("/audit-preview"))).toBe(false);
    const consentCall = postCalls(calls).find((c) => c.url.endsWith("/audit-consents"))!;
    const auditCall = postCalls(calls).find((c) => c.url.endsWith("/dependencies/audits"))!;
    expect(consentCall.body).toEqual({
      revision: 4,
      scope: "all_eligible",
      eligibleCount: 10,
      scopeDigest: "digest-10",
    });
    expect(auditCall.body).toEqual({ consentId: "consent-1", revision: 4, confirm: true });
    expect(auditCall.body).not.toHaveProperty("coordinates");
    expect(await screen.findByText(/This is not a whole-project clean result\./)).toBeInTheDocument();
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();
  });

  it("returns to the consent dialog for a failed scan retry when no approved scope is available", async () => {
    const failed = failedRecord({ scopeDigest: "digest-55" });
    const summary = makeSummary({
      audit: auditSummaryOf(failed),
      consentPreview: {
        eligible: 55,
        coordinates: [{ ecosystem: "npm", name: "pkg-0", version: "1.0.0" }],
        exclusions: [{ ecosystem: "go", name: "private", version: "", reason: "unresolved version" }],
        excludedCount: 4,
        scopeDigest: "digest-55",
        destination: "api.osv.dev",
      },
    });
    const { calls } = installDependencyFetch({
      summary,
      audit: failed,
      preview: makePreview,
      explain: makeExplainMap(),
    });
    seedDependencyStore({ summary, audit: failed });
    renderSidebar();

    expect(screen.getAllByText("Scan failed").length).toBeGreaterThanOrEqual(1);
    expect(screen.queryByRole("dialog")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Retry scan" }));

    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("Scan vulnerabilities in r4");
    expect(await within(dialog).findByText("1–50 of 55")).toBeInTheDocument();
    expect(calls.some((c) => c.url.includes("/dependencies/audit-preview"))).toBe(true);
    expect(postCalls(calls)).toHaveLength(0);
  });

  it("shows persisted-finding loading state and restores partial findings via GET /audits/:id after store reset and remount", async () => {
    const persisted = makeAuditRecord({
      id: "aud-persist",
      status: "partial",
      queried: 10,
      succeeded: 10,
      skipped: 2,
      failed: 0,
      eligible: 10,
      findingCount: 2,
      affectedInstances: 2,
      distinctAdvisories: 2,
      auditComplete: false,
      error: { code: "scan_partial", detail: "OSV scan covered only part of the resolved dependency scope.", retryable: true },
      exclusions: [
        { ecosystem: "npm", name: "private-tool", version: "1.0.0", reason: "local path source" },
        { ecosystem: "go", name: "golang.org/x/text", version: "", reason: "unresolved version" },
      ],
      findings: makeFindings().filter((f) => f.advisoryId === "GHSA-high-lodash" || f.advisoryId === "GHSA-crit-minimist"),
    });
    const summary = makeSummary({
      audit: auditSummaryOf(persisted),
      counts: { ...makeSummary().counts, findings: 2 },
    });
    let resolveAudit!: (response: Response) => void;
    const auditGate = new Promise<Response>((resolve) => {
      resolveAudit = resolve;
    });
    let auditFetches = 0;
    const { calls } = installDependencyFetch({
      summary,
      audit: persisted,
      explain: makeExplainMap(),
      onRequest: (call) => {
        if (call.method === "GET" && call.url.includes("/dependencies/audits/aud-persist")) {
          auditFetches += 1;
          if (auditFetches === 1) return auditGate;
          return jsonResponse(persisted);
        }
      },
    });
    renderSidebar();

    expect(await screen.findByText("Loading audit findings...")).toBeInTheDocument();
    expect(screen.getByText("Loading persisted audit findings...")).toBeInTheDocument();
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();
    expect(screen.queryByText("No findings in scanned subset")).toBeNull();
    expect(calls.some((c) => c.method === "GET" && new URL(c.url, "http://localhost").pathname.endsWith("/dependencies"))).toBe(true);
    expect(calls.some((c) => c.method === "GET" && c.url.includes("/dependencies/audits/aud-persist"))).toBe(true);

    await act(async () => {
      resolveAudit(jsonResponse(persisted));
      await auditGate;
    });
    expect(await screen.findByText("2 Vulnerabilities")).toBeInTheDocument();
    expect(screen.getByText("Partial scan")).toBeInTheDocument();
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();
    expect(screen.getByText(/10 of 10 coordinates checked · 2 excluded\. This is not a whole-project clean result\./)).toBeInTheDocument();

    fireEvent.click(rowToggle(IDS.minimist));
    await waitFor(() =>
      expect(within(rowFor(IDS.minimist)).getByText("[Critical] Prototype pollution in minimist")).toBeInTheDocument(),
    );
    expect(within(rowFor(IDS.minimist)).getByText("GHSA-crit-minimist")).toBeInTheDocument();
    expect(within(rowFor(IDS.lodash)).getByText("1 vuln")).toBeInTheDocument();

    cleanup();
    useDependencyStore.getState().reset();
    const callsBeforeRemount = calls.length;
    renderSidebar();
    expect(await screen.findByText("2 Vulnerabilities")).toBeInTheDocument();
    expect(screen.getByText("Partial scan")).toBeInTheDocument();
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();
    const remountCalls = calls.slice(callsBeforeRemount);
    expect(remountCalls.some((c) => c.method === "GET" && new URL(c.url, "http://localhost").pathname.endsWith("/dependencies"))).toBe(true);
    expect(remountCalls.some((c) => c.method === "GET" && c.url.includes("/dependencies/audits/aud-persist"))).toBe(true);
    fireEvent.click(rowToggle(IDS.lodash));
    await waitFor(() =>
      expect(within(rowFor(IDS.lodash)).getByText("[High] Prototype pollution in lodash")).toBeInTheDocument(),
    );
    expect(within(rowFor(IDS.lodash)).queryByText("[Moderate] Command injection in lodash")).toBeNull();
    expect(within(rowFor(IDS.minimist)).getByText("1 vuln")).toBeInTheDocument();
  });

  it("never labels unscanned, partial, failed, stale, empty or unresolved snapshots as clean, and labels only a completed whole-scope audit clean", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => {
      throw new Error("unexpected network request in seeded status test");
    }));
    const renderSeeded = (summary: DependencySummaryResponse, audit: DependencyAuditRecord | null, revision = 4) => {
      cleanup();
      useDependencyStore.getState().reset();
      seedDependencyStore({ summary, audit });
      return renderSidebar({ revision });
    };

    // Unscanned.
    renderSeeded(makeSummary(), null);
    expect(screen.getAllByText("Not scanned").length).toBeGreaterThanOrEqual(1);
    expect(screen.getByText("Public package coordinates are sent to OSV only after explicit confirmation.")).toBeInTheDocument();
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();

    // Partial (not whole-scope clean).
    const partial = makeAuditRecord({
      id: "aud-partial",
      status: "partial",
      queried: 10,
      succeeded: 10,
      skipped: 1,
      failed: 0,
      eligible: 10,
      findingCount: 0,
      affectedInstances: 0,
      distinctAdvisories: 0,
      auditComplete: false,
      findings: [],
    });
    renderSeeded(makeSummary({ audit: auditSummaryOf(partial), counts: { ...makeSummary().counts, findings: 0 } }), partial);
    expect(screen.getAllByText("No findings in scanned subset").length).toBeGreaterThanOrEqual(1);
    expect(screen.getByText("10 of 10 coordinates checked · 1 excluded. This is not a whole-project clean result.")).toBeInTheDocument();
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();

    // Failed.
    const failed = failedRecord();
    renderSeeded(makeSummary({ audit: auditSummaryOf(failed), counts: { ...makeSummary().counts, findings: 0 } }), failed);
    expect(screen.getAllByText("Scan failed").length).toBeGreaterThanOrEqual(1);
    expect(screen.getByText("OSV request failed; retry later.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Retry scan" })).toBeEnabled();
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();

    // Stale by persisted audit status.
    const stale = makeAuditRecord({
      id: "aud-stale",
      status: "stale",
      queried: 10,
      succeeded: 10,
      skipped: 0,
      failed: 0,
      eligible: 10,
      findingCount: 0,
      affectedInstances: 0,
      distinctAdvisories: 0,
      auditComplete: true,
      exclusions: [],
      findings: [],
    });
    renderSeeded(makeSummary({ audit: auditSummaryOf(stale), counts: { ...makeSummary().counts, findings: 0 } }), stale);
    expect(screen.getAllByText("Stale scan result").length).toBeGreaterThanOrEqual(1);
    expect(screen.getByText("Stale result · r4")).toBeInTheDocument();
    expect(screen.getByText("Last known result for r4. Rescan to refresh.")).toBeInTheDocument();
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();

    // Stale because the summary is for an older revision than the editor.
    const priorClean = makeAuditRecord({
      id: "aud-r3",
      revision: 3,
      treeDigest: "tree-3",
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
      exclusions: [],
      findings: [],
    });
    const priorSummary = makeSummary({
      revision: 3,
      treeDigest: "tree-3",
      audit: auditSummaryOf(priorClean),
      counts: { ...makeSummary().counts, findings: 0 },
    });
    renderSeeded(priorSummary, priorClean, 4);
    expect(screen.getAllByText("Stale scan result").length).toBeGreaterThanOrEqual(1);
    expect(screen.getByText("Stale result · r3")).toBeInTheDocument();
    expect(screen.getByText("This inventory is for r3; the editor is at r4. Refresh to inspect r4.")).toBeInTheDocument();
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();

    // Empty project is not clean.
    const emptySummary = makeSummary({
      roots: [],
      nodes: [],
      counts: { instances: 0, uniqueCoordinates: 0, direct: 0, unresolved: 0, findings: 0, distinctAdvisories: 0, roots: 0 },
      coverage: {
        completeness: "empty", truncated: false, hiddenNodes: 0, hiddenEdges: 0,
        totalNodes: 0, totalEdges: 0, page: 1, pageSize: 200, hasMore: false,
      },
    });
    renderSeeded(emptySummary, null);
    expect(screen.getAllByText("No dependencies detected").length).toBeGreaterThanOrEqual(1);
    expect(screen.getAllByText("No supported project manifests were found in r4. This is not a clean audit result.").length).toBeGreaterThanOrEqual(1);
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();

    // Unresolved requirement with completed-looking audit still has exclusions -> partial, never clean.
    const excludedClean = makeAuditRecord({
      id: "aud-excluded",
      status: "partial",
      queried: 4,
      succeeded: 4,
      skipped: 1,
      failed: 0,
      eligible: 4,
      findingCount: 0,
      affectedInstances: 0,
      distinctAdvisories: 0,
      auditComplete: false,
      error: { code: "scan_partial", detail: "OSV scan covered only part of the resolved dependency scope.", retryable: true },
      exclusions: [{ ecosystem: "go", name: "golang.org/x/text", version: "", reason: "unresolved version" }],
      findings: [],
    });
    renderSeeded(
      makeSummary({
        audit: auditSummaryOf(excludedClean),
        counts: { ...makeSummary().counts, unresolved: 1, findings: 0, direct: 5 },
      }),
      excludedClean,
    );
    expect(screen.getByText("1 unresolved requirement not treated as resolved.")).toBeInTheDocument();
    expect(screen.getAllByText("No findings in scanned subset").length).toBeGreaterThanOrEqual(1);
    expect(screen.getByText(/4 of 4 coordinates checked · 1 excluded\. This is not a whole-project clean result\./)).toBeInTheDocument();
    expect(screen.getByText("Excluded from scan (1)").closest("details")).toHaveTextContent(
      "golang.org/x/text — unresolved version",
    );
    expect(screen.queryByText("No known vulnerabilities")).toBeNull();

    // Positive control: only a completed whole-scope audit is clean.
    const clean = makeAuditRecord({
      id: "aud-clean",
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
      exclusions: [],
      findings: [],
      rootId: "",
      scope: "all_eligible",
      scopeDigest: "digest-1",
    });
    const cleanSummary = makeSummary({
      nodes: makeSummary().nodes.filter((n) => n.category === "root" || n.instanceId === IDS.lodash),
      roots: [makeSummary().roots[0]],
      counts: { instances: 1, uniqueCoordinates: 1, direct: 1, unresolved: 0, findings: 0, distinctAdvisories: 0, roots: 1 },
      audit: auditSummaryOf(clean),
      consentPreview: {
        eligible: 1,
        coordinates: [{ ecosystem: "npm", name: "lodash", version: "4.17.20" }],
        exclusions: [],
        excludedCount: 0,
        scopeDigest: "digest-1",
        destination: "api.osv.dev",
      },
    });
    renderSeeded(cleanSummary, clean);
    expect(screen.getAllByText("No known vulnerabilities").length).toBeGreaterThanOrEqual(1);
    expect(screen.getByText(/r4 · 1 coordinate checked/)).toBeInTheDocument();
    expect(screen.queryByText(/unresolved requirement/)).toBeNull();
    expect(screen.queryByText(/Excluded from scan/)).toBeNull();
  });
});
