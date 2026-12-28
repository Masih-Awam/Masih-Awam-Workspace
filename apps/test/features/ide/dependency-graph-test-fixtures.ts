import { vi } from "vitest";
import type {
  DependencyAuditPreview,
  DependencyAuditRecord,
  DependencyAuditSummary,
  DependencyExplain,
  DependencyFinding,
  DependencyNode,
  DependencyRoot,
  DependencySummaryResponse,
} from "../../../src/domain/dependency-graph";
import { useDependencyStore, type DependencyState } from "../../../src/store/dependency-store";

export const IDS = {
  project: "hc-1",
  rootNpm: "npm:.::root",
  rootGo: "go:services/gateway::root",
  lodash: "npm:.::node_modules/lodash",
  minimist: "npm:.::node_modules/minimist",
  reactDom: "npm:.::node_modules/react-dom",
  vitest: "npm:.::node_modules/vitest",
  pkgC300: "npm:.::node_modules/pkg-c",
  pkgC310: "npm:.::node_modules/pkg-b/node_modules/pkg-c",
  tiny: "npm:.::node_modules/tiny-pkg",
  goText: "go:services/gateway::golang.org/x/text",
  leftPad: "npm:.::node_modules/left-pad",
} as const;

export function makeRoots(): DependencyRoot[] {
  return [
    {
      rootId: "npm:.",
      ecosystem: "npm",
      manifestPath: "package.json",
      lockfilePath: "package-lock.json",
      resolutionSource: "canonical_lockfile",
      completeness: "resolved",
      declaredCount: 6,
    },
    {
      rootId: "go:services/gateway",
      ecosystem: "go",
      manifestPath: "services/gateway/go.mod",
      resolutionSource: "declared_manifest",
      completeness: "partial",
      issues: [{ code: "resolution_evidence_missing", detail: "No Go module evidence for this revision" }],
      declaredCount: 1,
    },
  ];
}

export function makeNodes(): DependencyNode[] {
  return [
    {
      instanceId: IDS.rootNpm, rootId: "npm:.", ecosystem: "npm", name: "atlas", version: "1.0.0",
      sourceKind: "root", direct: false, scope: "runtime", status: "resolved", category: "root",
      manifestPath: "package.json",
    },
    {
      instanceId: IDS.lodash, rootId: "npm:.", ecosystem: "npm", name: "lodash", version: "4.17.20",
      purl: "pkg:npm/lodash@4.17.20", sourceKind: "registry", direct: true, scope: "runtime",
      status: "resolved", category: "direct", manifestPath: "package.json", line: 6, auditEligible: true,
    },
    {
      instanceId: IDS.minimist, rootId: "npm:.", ecosystem: "npm", name: "minimist", version: "1.2.5",
      purl: "pkg:npm/minimist@1.2.5", sourceKind: "registry", direct: true, scope: "runtime",
      status: "resolved", category: "direct", manifestPath: "package.json", line: 7, auditEligible: true,
    },
    {
      instanceId: IDS.reactDom, rootId: "npm:.", ecosystem: "npm", name: "react-dom", version: "18.3.1",
      purl: "pkg:npm/react-dom@18.3.1", sourceKind: "registry", direct: true, scope: "runtime",
      status: "resolved", category: "direct", manifestPath: "package.json", line: 8, auditEligible: true,
    },
    {
      instanceId: IDS.vitest, rootId: "npm:.", ecosystem: "npm", name: "vitest", version: "5.1.2",
      purl: "pkg:npm/vitest@5.1.2", sourceKind: "registry", direct: true, scope: "dev",
      status: "resolved", category: "direct", manifestPath: "package.json", line: 9, auditEligible: true,
    },
    {
      instanceId: IDS.pkgC300, rootId: "npm:.", ecosystem: "npm", name: "pkg-c", version: "3.0.0",
      purl: "pkg:npm/pkg-c@3.0.0", sourceKind: "registry", direct: false, scope: "runtime",
      status: "resolved", category: "transitive", manifestPath: "package.json", line: 10, auditEligible: true,
    },
    {
      instanceId: IDS.pkgC310, rootId: "npm:.", ecosystem: "npm", name: "pkg-c", version: "3.1.0",
      purl: "pkg:npm/pkg-c@3.1.0", sourceKind: "registry", direct: false, scope: "runtime",
      status: "resolved", category: "transitive", manifestPath: "package.json", line: 11, auditEligible: true,
    },
    {
      instanceId: IDS.tiny, rootId: "npm:.", ecosystem: "npm", name: "tiny-pkg", version: "1.0.0",
      purl: "pkg:npm/tiny-pkg@1.0.0", sourceKind: "registry", direct: false, scope: "runtime",
      status: "resolved", category: "transitive", manifestPath: "package.json", line: 12, auditEligible: true,
    },
    {
      instanceId: IDS.goText, rootId: "go:services/gateway", ecosystem: "go", name: "golang.org/x/text", version: "",
      declaredRange: "v0.14.0", sourceKind: "module", direct: true, scope: "runtime", status: "declared",
      category: "direct", manifestPath: "services/gateway/go.mod", auditEligible: false,
      auditExcluded: "selected version not resolved",
    },
    {
      instanceId: IDS.leftPad, rootId: "npm:.", ecosystem: "npm", name: "left-pad", version: "",
      declaredRange: "^1.3.0", sourceKind: "registry", direct: true, scope: "runtime", status: "unresolved",
      category: "direct", manifestPath: "package.json", line: 13, auditEligible: false,
      auditExcluded: "version range did not resolve",
    },
  ];
}

function instanceRef(nodeId: string, name: string, version: string) {
  return [{ nodeId, rootId: "npm:.", name, version, ecosystem: "npm" }];
}

export function makeFindings(): DependencyFinding[] {
  return [
    {
      advisoryId: "GHSA-crit-minimist", aliases: ["CVE-2026-0001"], summary: "Prototype pollution in minimist",
      severity: "critical", affectedRange: ">=1.0.0 <1.2.6", fixedVersions: ["1.2.6"],
      sourceUrl: "https://osv.dev/vulnerability/GHSA-crit-minimist",
      package: { ecosystem: "npm", name: "minimist", version: "1.2.5" },
      instances: instanceRef(IDS.minimist, "minimist", "1.2.5"),
    },
    {
      advisoryId: "GHSA-high-lodash", aliases: ["CVE-2026-0002"], summary: "Prototype pollution in lodash",
      severity: "high", affectedRange: "<4.17.21", fixedVersions: ["4.17.21"],
      sourceUrl: "https://osv.dev/vulnerability/GHSA-high-lodash",
      package: { ecosystem: "npm", name: "lodash", version: "4.17.20" },
      instances: instanceRef(IDS.lodash, "lodash", "4.17.20"),
    },
    {
      advisoryId: "GHSA-mod-lodash", aliases: ["CVE-2026-0003"], summary: "Command injection in lodash",
      severity: "moderate", affectedRange: "<4.17.21", fixedVersions: ["4.17.21"],
      sourceUrl: "https://osv.dev/vulnerability/GHSA-mod-lodash",
      package: { ecosystem: "npm", name: "lodash", version: "4.17.20" },
      instances: instanceRef(IDS.lodash, "lodash", "4.17.20"),
    },
    {
      advisoryId: "GHSA-low-pkg-c", summary: "Low severity issue in pkg-c",
      severity: "low", affectedRange: "<3.0.1", fixedVersions: ["3.0.1"],
      sourceUrl: "https://osv.dev/vulnerability/GHSA-low-pkg-c",
      package: { ecosystem: "npm", name: "pkg-c", version: "3.0.0" },
      instances: instanceRef(IDS.pkgC300, "pkg-c", "3.0.0"),
    },
    {
      advisoryId: "GHSA-unknown-tiny", summary: "Unrated issue in tiny-pkg",
      severity: "weird", affectedRange: "*", fixedVersions: [],
      sourceUrl: "https://osv.dev/vulnerability/GHSA-unknown-tiny",
      package: { ecosystem: "npm", name: "tiny-pkg", version: "1.0.0" },
      instances: instanceRef(IDS.tiny, "tiny-pkg", "1.0.0"),
    },
  ];
}

export function makeSummary(overrides: Partial<DependencySummaryResponse> = {}): DependencySummaryResponse {
  const nodes = overrides.nodes ?? makeNodes();
  const roots = overrides.roots ?? makeRoots();
  const counts = overrides.counts ?? {
    instances: nodes.filter((n) => n.category !== "root").length,
    uniqueCoordinates: 8,
    direct: nodes.filter((n) => n.direct && n.category !== "root").length,
    unresolved: nodes.filter((n) => n.status !== "resolved" && n.category !== "root").length,
    findings: 5,
    distinctAdvisories: 5,
    roots: roots.length,
  };
  return {
    schemaVersion: "projectdeps.graph.v1",
    parserSchemaVersion: "1",
    snapshotId: "snap-4",
    projectId: IDS.project,
    authoringMode: "highcode",
    revision: 4,
    treeDigest: "tree-4",
    capturedAt: "2026-12-28T00:00:00Z",
    roots,
    nodes,
    edges: [],
    issues: [],
    counts,
    coverage: {
      completeness: "partial", truncated: false, hiddenNodes: 0, hiddenEdges: 0,
      totalNodes: nodes.length, totalEdges: 0, page: 1, pageSize: 200, hasMore: false,
    },
    evidence: [],
    consentPreview: {
      eligible: 8,
      coordinates: [{ ecosystem: "npm", name: "lodash", version: "4.17.20" }],
      exclusions: [{ ecosystem: "go", name: "golang.org/x/text", version: "", reason: "unresolved version" }],
      excludedCount: 1,
      scopeDigest: "digest-8",
      destination: "api.osv.dev",
    },
    ...overrides,
  };
}

export function auditSummaryOf(record: DependencyAuditRecord): DependencyAuditSummary {
  const { findings, ...summary } = record;
  void findings;
  return summary;
}

export function makeAuditRecord(overrides: Partial<DependencyAuditRecord> = {}): DependencyAuditRecord {
  return {
    id: "aud-1",
    projectId: IDS.project,
    revision: 4,
    treeDigest: "tree-4",
    snapshotId: "snap-4",
    rootId: "",
    scope: "all_eligible",
    scopeDigest: "digest-8",
    provider: "OSV",
    status: "partial",
    queried: 9,
    succeeded: 9,
    skipped: 2,
    failed: 0,
    eligible: 9,
    exclusions: [{ ecosystem: "go", name: "golang.org/x/text", version: "", reason: "unresolved version" }],
    findingCount: 5,
    affectedInstances: 4,
    distinctAdvisories: 5,
    auditComplete: false,
    findings: makeFindings(),
    ...overrides,
  };
}

export function makeExplain(nodeId: string, overrides: Partial<DependencyExplain> = {}): DependencyExplain {
  return {
    nodeId,
    rootId: "npm:.",
    rootContext: "atlas",
    direct: true,
    scope: "runtime",
    parents: [],
    children: [],
    paths: [],
    impact: [],
    pathsTruncated: false,
    impactTruncated: false,
    auditEligible: true,
    ...overrides,
  };
}

export function makeExplainMap(): Record<string, DependencyExplain> {
  const nodes = makeNodes();
  const byId = new Map(nodes.map((n) => [n.instanceId, n]));
  return {
    [IDS.lodash]: makeExplain(IDS.lodash, {
      parents: [byId.get(IDS.rootNpm)!, byId.get(IDS.reactDom)!],
      children: [byId.get(IDS.pkgC300)!],
      paths: [{ nodeIds: [IDS.rootNpm, IDS.lodash] }],
      impact: [{ nodeIds: [IDS.lodash, IDS.rootNpm] }],
      manifestPath: "package.json",
      line: 6,
    }),
    [IDS.reactDom]: makeExplain(IDS.reactDom, {
      parents: [byId.get(IDS.rootNpm)!],
      children: [],
      paths: [{ nodeIds: [IDS.rootNpm, IDS.reactDom] }],
      impact: [{ nodeIds: [IDS.reactDom, IDS.rootNpm] }],
      manifestPath: "package.json",
      line: 8,
    }),
    [IDS.pkgC300]: makeExplain(IDS.pkgC300, { direct: false, parents: [byId.get(IDS.lodash)!] }),
  };
}

export function makePreview(page: number): DependencyAuditPreview {
  const isFirst = page <= 1;
  const start = isFirst ? 0 : 50;
  const count = isFirst ? 50 : 5;
  return {
    projectId: IDS.project,
    revision: 4,
    treeDigest: "tree-4",
    snapshotId: "snap-4",
    scope: "all_eligible",
    scopeDigest: "digest-55",
    eligible: 55,
    coordinates: Array.from({ length: count }, (_, i) => ({
      ecosystem: "npm",
      name: `pkg-${start + i}`,
      version: "1.0.0",
    })),
    page: isFirst ? 1 : 2,
    pageSize: 50,
    hasMore: isFirst,
    nextCursor: isFirst ? "2" : undefined,
    exclusions: [{ ecosystem: "go", name: "private", version: "", reason: "unresolved version" }],
    excludedCount: 4,
    exclusionsTruncated: false,
    destination: "api.osv.dev",
  };
}

export interface FetchCall {
  method: string;
  url: string;
  body: Record<string, unknown> | null;
}

export function jsonResponse(data: unknown, status = 200): Response {
  return new Response(JSON.stringify(data), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

export interface FetchOptions {
  summary: DependencySummaryResponse;
  audit?: DependencyAuditRecord | null;
  explain?: Record<string, DependencyExplain>;
  preview?: (page: number) => DependencyAuditPreview;
  startedAudit?: DependencyAuditRecord;
  consentId?: string;
  onRequest?: (call: FetchCall) => Response | Promise<Response> | undefined | void;
}

export function installDependencyFetch(options: FetchOptions) {
  const calls: FetchCall[] = [];
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const raw = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
    const url = new URL(raw, "http://localhost");
    const method = (init?.method ?? "GET").toUpperCase();
    let body: Record<string, unknown> | null = null;
    if (init?.body) {
      try {
        body = JSON.parse(String(init.body)) as Record<string, unknown>;
      } catch {
        body = null;
      }
    }
    const call: FetchCall = { method, url: raw, body };
    calls.push(call);
    const custom = await options.onRequest?.(call);
    if (custom) return custom;

    if (method === "GET" && url.pathname.endsWith("/dependencies")) {
      return jsonResponse(options.summary);
    }
    if (method === "GET" && url.pathname.endsWith("/dependencies/explain")) {
      const nodeId = url.searchParams.get("nodeId") ?? "";
      const explain = options.explain?.[nodeId] ?? makeExplain(nodeId);
      return jsonResponse(explain);
    }
    if (method === "GET" && url.pathname.includes("/dependencies/audits/")) {
      const id = decodeURIComponent(url.pathname.split("/").pop() ?? "");
      if (options.audit && options.audit.id === id) return jsonResponse(options.audit);
      return jsonResponse({ code: "audit_not_found", detail: `Audit ${id} not found`, message: "not found" }, 404);
    }
    if (method === "GET" && url.pathname.endsWith("/dependencies/audit-preview")) {
      if (options.preview) {
        const cursor = url.searchParams.get("cursor");
        return jsonResponse(options.preview(cursor ? Number(cursor) : 1));
      }
      return jsonResponse({ code: "preview_missing", detail: "No preview fixture", message: "no preview" }, 500);
    }
    if (method === "POST" && url.pathname.endsWith("/dependencies/audit-consents")) {
      return jsonResponse(
        {
          id: options.consentId ?? "consent-1",
          projectId: IDS.project,
          revision: 4,
          treeDigest: "tree-4",
          snapshotId: "snap-4",
          scope: "all_eligible",
          eligibleCount: 55,
          scopeDigest: "digest-55",
          createdAt: "2026-12-28T00:00:00Z",
          expiresAt: "2026-12-28T01:00:00Z",
        },
        201,
      );
    }
    if (method === "POST" && url.pathname.endsWith("/dependencies/audits")) {
      const started = options.startedAudit ?? makeAuditRecord({ id: "aud-new", status: "scanning", findings: [] });
      return jsonResponse(started, 202);
    }
    return jsonResponse(
      { code: "unexpected_request", detail: `Unexpected ${method} ${raw}`, message: "unexpected request" },
      500,
    );
  });
  vi.stubGlobal("fetch", fetchMock);
  return { calls, fetchMock };
}

export function seedDependencyStore(input: {
  summary: DependencySummaryResponse;
  audit?: DependencyAuditRecord | null;
  lastKnownAudit?: DependencyAuditRecord | null;
  lastApprovedScope?: DependencyState["lastApprovedScope"];
  scanError?: string | null;
  auditError?: string | null;
  auditLoading?: boolean;
  scanStarting?: boolean;
  filter?: DependencyState["filter"];
  query?: string;
  scopeFilter?: DependencyState["scopeFilter"];
}) {
  useDependencyStore.setState({
    projectId: input.summary.projectId,
    summaryRootId: "",
    summary: input.summary,
    summaryLoading: false,
    summaryRefreshing: false,
    summaryError: null,
    explain: null,
    explainNodeId: null,
    explainLoading: false,
    explainError: null,
    audit: input.audit ?? null,
    lastKnownAudit: input.lastKnownAudit ?? null,
    auditLoading: input.auditLoading ?? false,
    auditError: input.auditError ?? null,
    scanStarting: input.scanStarting ?? false,
    scanError: input.scanError ?? null,
    auditPreview: null,
    auditPreviewPage: 1,
    auditPreviewLoading: false,
    auditPreviewError: null,
    lastApprovedScope: input.lastApprovedScope ?? null,
    rootId: "",
    query: input.query ?? "",
    filter: input.filter ?? "all",
    scopeFilter: input.scopeFilter ?? "all",
    selectedNodeId: null,
  });
}
