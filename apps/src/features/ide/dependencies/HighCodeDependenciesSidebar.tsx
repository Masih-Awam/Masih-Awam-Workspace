import { useEffect, useMemo } from "react";
import {
  Boxes,
  Network,
  Package,
  RefreshCw,
  Search,
  ShieldAlert,
  TriangleAlert,
} from "lucide-react";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  auditStatusCopy,
  ecosystemLabel,
  filterDependencyNodes,
  findingCountForNode,
  issueRootState,
  nodeFindingSeverity,
  nodeLabel,
  severityLabel,
  type DependencyFilter,
  type DependencyNode,
  type DependencyRoot,
  type DependencyScopeFilter,
} from "@/domain/dependency-graph";
import { cn } from "@/lib/utils";
import { useDependencyStore } from "@/store/dependency-store";
import { findingsForCurrentSnapshot } from "./helpers";

interface Props {
  projectId: string;
  revision: number;
  dirty: boolean;
  sidebarWidth: number;
  onOpenGraph: () => void;
}

const TONE_CLASS = {
  muted: "text-muted-foreground",
  warning: "text-warning",
  success: "text-success",
  destructive: "text-destructive",
} as const;

function rootHeading(root: DependencyRoot): string {
  return root.manifestPath || root.rootId;
}

function rootIssueText(root: DependencyRoot): string | null {
  const state = issueRootState(root);
  if (state === "missing_lock") return "Lockfile missing · Declared dependencies only";
  if (state === "missing_go_evidence") return "Resolution evidence required";
  if (state === "unsupported") return "Unsupported ecosystem / lockfile format";
  if (state === "error") return "Could not read this root";
  return null;
}

export function HighCodeDependenciesSidebar({
  projectId,
  revision,
  dirty,
  sidebarWidth,
  onOpenGraph,
}: Props) {
  const summary = useDependencyStore((s) => s.summary);
  const summaryLoading = useDependencyStore((s) => s.summaryLoading);
  const summaryRefreshing = useDependencyStore((s) => s.summaryRefreshing);
  const summaryError = useDependencyStore((s) => s.summaryError);
  const audit = useDependencyStore((s) => s.audit);
  const lastKnownAudit = useDependencyStore((s) => s.lastKnownAudit);
  const scanStarting = useDependencyStore((s) => s.scanStarting);
  const rootId = useDependencyStore((s) => s.rootId);
  const query = useDependencyStore((s) => s.query);
  const filter = useDependencyStore((s) => s.filter);
  const scopeFilter = useDependencyStore((s) => s.scopeFilter);
  const selectedNodeId = useDependencyStore((s) => s.selectedNodeId);
  const setRootId = useDependencyStore((s) => s.setRootId);
  const setQuery = useDependencyStore((s) => s.setQuery);
  const setFilter = useDependencyStore((s) => s.setFilter);
  const setScopeFilter = useDependencyStore((s) => s.setScopeFilter);
  const selectNode = useDependencyStore((s) => s.selectNode);
  const loadSummary = useDependencyStore((s) => s.loadSummary);
  const loadGraph = useDependencyStore((s) => s.loadGraph);

  useEffect(() => {
    void loadSummary(projectId, revision);
  }, [projectId, revision, rootId, loadSummary]);

  const stale = Boolean(summary && summary.revision !== revision);
  const roots = summary?.roots ?? [];
  const allNodes = useMemo(() => summary?.nodes ?? [], [summary?.nodes]);
  const { findings } = findingsForCurrentSnapshot(summary, audit, lastKnownAudit);
  const findingNodeIds = useMemo(() => {
    const set = new Set<string>();
    for (const f of findings) for (const inst of f.instances) set.add(inst.nodeId);
    return set;
  }, [findings]);

  const filtered = useMemo(
    () =>
      filterDependencyNodes(allNodes, {
        rootId,
        query,
        filter,
        scope: scopeFilter,
        findingNodeIds,
      }).filter((n) => n.category !== "root"),
    [allNodes, rootId, query, filter, scopeFilter, findingNodeIds],
  );

  const auditForDisplay = scanStarting
    ? { ...(audit ?? summary?.audit ?? {
        id: "", projectId, revision: summary?.revision ?? revision, treeDigest: summary?.treeDigest ?? "",
        snapshotId: summary?.snapshotId ?? "", provider: "OSV", status: "scanning",
        queried: summary?.consentPreview?.eligible ?? 0, succeeded: 0, skipped: 0, failed: 0,
        eligible: summary?.consentPreview?.eligible ?? 0, findingCount: 0, affectedInstances: 0,
        distinctAdvisories: 0, auditComplete: false,
      }), status: "scanning" }
    : audit ?? summary?.audit ?? null;
  const auditCopy = auditStatusCopy(auditForDisplay);
  const effectiveStale = stale || auditForDisplay?.status === "stale";
  const compact = sidebarWidth < 240;

  const refresh = async () => {
    await loadSummary(projectId, revision, { force: true });
    if (useDependencyStore.getState().graph) {
      await loadGraph(projectId, revision, { force: true });
    }
  };

  const rootsForGroups = roots.filter((r) => !rootId || r.rootId === rootId);
  const rowsByRoot = new Map<string, DependencyNode[]>();
  for (const node of filtered) {
    const list = rowsByRoot.get(node.rootId) ?? [];
    list.push(node);
    rowsByRoot.set(node.rootId, list);
  }

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex h-11 shrink-0 items-center justify-between gap-2 border-b border-border px-3">
        <span className="flex items-center gap-1.5 text-xs font-semibold">
          <Network className="size-3.5" /> Dependencies
        </span>
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          aria-label="Refresh graph"
          title="Refresh graph"
          disabled={summaryLoading || summaryRefreshing}
          onClick={() => void refresh()}
        >
          <RefreshCw className={cn("size-3.5", (summaryLoading || summaryRefreshing) && "animate-spin")} />
        </Button>
      </div>

      <div className="flex shrink-0 flex-col gap-2 border-b border-border p-2">
        <Select value={rootId || "all"} onValueChange={(v) => setRootId(v === "all" ? "" : v)}>
          <SelectTrigger aria-label="Dependency root" className="h-7 w-full text-xs">
            <SelectValue placeholder="All roots" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">All roots</SelectItem>
            {roots.map((r) => (
              <SelectItem key={r.rootId} value={r.rootId}>
                {r.manifestPath || r.rootId} ({ecosystemLabel(r.ecosystem)})
              </SelectItem>
            ))}
          </SelectContent>
        </Select>

        <div className="relative">
          <Search className="pointer-events-none absolute top-1.5 left-2 size-3.5 text-muted-foreground" />
          <Input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search packages..."
            aria-label="Search packages"
            className="h-7 pl-7 text-xs"
          />
        </div>

        {summary ? (
          <div className="space-y-0.5 px-0.5 text-[11px] leading-snug">
            <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-foreground">
              <span>{summary.counts.instances} resolved</span>
              <span className="text-muted-foreground">·</span>
              <span>{summary.counts.direct} direct</span>
              {summary.counts.unresolved > 0 ? (
                <>
                  <span className="text-muted-foreground">·</span>
                  <span className="text-warning">{summary.counts.unresolved} unresolved</span>
                </>
              ) : null}
            </div>
            <div className={cn("flex items-center gap-1", TONE_CLASS[auditCopy.tone], effectiveStale && "text-warning")} title={auditCopy.detail}>
              {effectiveStale ? (
                <span>This result is for r{summary.revision}. Refresh the graph to inspect r{revision}.</span>
              ) : (
                <span className="truncate">{auditCopy.label}</span>
              )}
            </div>
          </div>
        ) : null}

        <Button
          type="button"
          size="sm"
          variant="secondary"
          className="h-7 w-full gap-1.5 text-xs"
          onClick={onOpenGraph}
        >
          <Network className="size-3.5" /> Open graph
        </Button>

        <div className={compact ? "flex flex-col gap-1.5" : "grid grid-cols-2 gap-1.5"}>
          <Select value={filter} onValueChange={(v) => setFilter(v as DependencyFilter)}>
            <SelectTrigger aria-label="Filter dependencies" className="h-7 w-full text-xs">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All</SelectItem>
              <SelectItem value="direct">Direct</SelectItem>
              <SelectItem value="transitive">Transitive</SelectItem>
              <SelectItem value="findings">Findings</SelectItem>
              <SelectItem value="unresolved">Unresolved</SelectItem>
            </SelectContent>
          </Select>
          <Select value={scopeFilter} onValueChange={(v) => setScopeFilter(v as DependencyScopeFilter)}>
            <SelectTrigger aria-label="Filter dependency scope" className="h-7 w-full text-xs">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All scopes</SelectItem>
              <SelectItem value="runtime">Runtime</SelectItem>
              <SelectItem value="dev">Dev</SelectItem>
              <SelectItem value="build">Build</SelectItem>
              <SelectItem value="optional">Optional</SelectItem>
              <SelectItem value="peer">Peer</SelectItem>
              <SelectItem value="unknown">Unknown</SelectItem>
            </SelectContent>
          </Select>
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto p-1.5" aria-label="Dependency inventory">
        {summaryLoading && !summary ? (
          <PanelListSkeleton rows={7} label="Loading dependencies..." />
        ) : summaryError && !summary ? (
          <div role="alert" className="space-y-2 rounded-md border border-destructive/30 bg-destructive/10 p-2.5 text-xs text-destructive">
            <p>Could not load dependencies.</p>
            <Button type="button" size="xs" variant="outline" onClick={() => void refresh()}>
              Retry
            </Button>
          </div>
        ) : !summary ? (
          <p className="px-2 py-4 text-center text-xs text-muted-foreground">Loading dependencies...</p>
        ) : roots.length === 0 ? (
          <div className="space-y-1 px-2 py-4 text-center text-xs text-muted-foreground">
            <p className="font-medium text-foreground">No dependencies detected</p>
            <p>No supported project manifests were found in r{summary.revision}.</p>
          </div>
        ) : (
          <div className="space-y-2">
            {dirty ? (
              <p className="rounded border border-warning/40 bg-warning/10 px-2 py-1 text-[10px] leading-snug text-warning">
                Unsaved changes are not included. Save then refresh.
              </p>
            ) : null}
            {summaryError ? (
              <div role="alert" className="flex items-center justify-between gap-1 rounded border border-destructive/30 bg-destructive/10 px-2 py-1 text-[10px] text-destructive">
                <span>Refresh failed: {summaryError}</span>
                <button type="button" className="underline" onClick={() => void refresh()}>Retry</button>
              </div>
            ) : null}
            {rootsForGroups.map((root) => {
              const rows = rowsByRoot.get(root.rootId) ?? [];
              const issue = rootIssueText(root);
              return (
                <section key={root.rootId} aria-label={`${ecosystemLabel(root.ecosystem)} root ${rootHeading(root)}`}>
                  <div className="flex items-center gap-1.5 px-2 py-1 text-[10px] font-semibold uppercase tracking-wide text-muted-foreground">
                    <Boxes className="size-3 shrink-0" />
                    <span className="truncate" title={rootHeading(root)}>{rootHeading(root)}</span>
                    <Badge variant="outline" className="ml-auto h-4 shrink-0 px-1 text-[9px] font-normal normal-case">
                      {ecosystemLabel(root.ecosystem)}
                    </Badge>
                  </div>
                  {issue ? (
                    <div className="mx-1.5 mb-1 rounded border border-warning/30 bg-warning/10 px-2 py-1 text-[10px] leading-snug text-warning">
                      {issue}
                      {root.ecosystem === "go" ? (
                        <p className="mt-0.5 text-muted-foreground">Ask your agent to collect the Go module graph for this revision.</p>
                      ) : null}
                      {rootIssueText(root) === "Lockfile missing · Declared dependencies only" ? (
                        <p className="mt-0.5 text-muted-foreground">Resolve and commit the lockfile with your agent.</p>
                      ) : null}
                    </div>
                  ) : null}
                  {root.completeness === "unsupported" && root.reason ? (
                    <p className="px-2 pb-1 text-[10px] leading-snug text-muted-foreground">{root.reason}</p>
                  ) : null}
                  {rows.length === 0 ? (
                    <p className="px-2 py-1 text-[11px] text-muted-foreground">
                      {root.completeness === "empty"
                        ? "No dependencies declared."
                        : root.completeness === "unsupported"
                          ? "Unsupported — not inspected."
                          : "No matching packages."}
                    </p>
                  ) : (
                    <div className="space-y-0.5">
                      {rows.map((node) => {
                        const selected = node.instanceId === selectedNodeId;
                        const sev = nodeFindingSeverity(findings, node.instanceId);
                        const count = findingCountForNode(findings, node.instanceId);
                        return (
                          <button
                            key={node.instanceId}
                            type="button"
                            title={`${nodeLabel(node)} · ${node.rootId}`}
                            onClick={() => selectNode(node.instanceId, { openInspector: true })}
                            className={cn(
                              "flex w-full items-center gap-2 rounded px-2 py-1 text-left transition-colors hover:bg-accent/60",
                              selected && "bg-accent",
                            )}
                          >
                            <Package className="size-3 shrink-0 text-muted-foreground" />
                            <span className="flex min-w-0 flex-1 flex-col">
                              <span className="flex min-w-0 items-center gap-1.5">
                                <span className="truncate text-xs text-foreground">{node.name}</span>
                                <span className="shrink-0 font-mono text-[10px] text-muted-foreground">
                                  {node.version || node.declaredRange || "Unresolved"}
                                </span>
                              </span>
                              <span className="flex min-w-0 items-center gap-1.5 text-[10px] text-muted-foreground">
                                <span className="truncate">{node.direct ? "Direct" : "Transitive"} · {node.scope || "unknown"}</span>
                                {node.status !== "resolved" ? (
                                  <span className="inline-flex shrink-0 items-center gap-0.5 text-warning">
                                    <TriangleAlert className="size-2.5" /> Unresolved
                                  </span>
                                ) : null}
                                {sev ? (
                                  <span className={cn(
                                    "inline-flex shrink-0 items-center gap-0.5",
                                    sev === "critical" || sev === "high" ? "text-destructive" : sev === "moderate" || sev === "low" ? "text-warning" : "text-muted-foreground",
                                  )}>
                                    <ShieldAlert className="size-2.5" /> {severityLabel(sev)}{count > 1 ? ` ×${count}` : ""}
                                  </span>
                                ) : null}
                              </span>
                            </span>
                          </button>
                        );
                      })}
                    </div>
                  )}
                </section>
              );
            })}
            {roots.length > 0 && filtered.length === 0 ? (
              <p className="px-2 py-2 text-center text-[11px] text-muted-foreground">No matching dependencies found.</p>
            ) : null}
            {summary.coverage && (summary.coverage.truncated || summary.coverage.hiddenNodes > 0) ? (
              <p className="px-2 py-1 text-[10px] text-muted-foreground">
                Showing {allNodes.length} of {summary.coverage.totalNodes} instances. Open graph for the capped neighborhood.
              </p>
            ) : null}
            {summary.evidence && summary.evidence.length > 0 ? (
              <p className="px-2 py-1 text-[10px] text-muted-foreground">
                {summary.evidence.length} agent-reported resolution record{summary.evidence.length === 1 ? "" : "s"} (AGENT_REPORTED, not TRUSTED_VERIFIED)
              </p>
            ) : null}
          </div>
        )}
      </div>
    </div>
  );
}
