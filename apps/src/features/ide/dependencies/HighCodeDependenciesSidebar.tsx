import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import {
  Boxes,
  GitFork,
  Loader2,
  ShieldAlert,
  ShieldCheck,
  TriangleAlert,
} from "lucide-react";
import {
  DependencyPanelHeader,
  DependencySearchInput,
  DependencySegmentedFilters,
  DependencySummaryCard,
} from "@/components/DependencyPresentation";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ScrollArea } from "@/components/ui/scroll-area";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  SEVERITY_ORDER,
  auditScopeLabel,
  auditStatusCopy,
  countFindingsBySeverity,
  ecosystemLabel,
  filterDependencyNodes,
  filterFindingsBySeverity,
  issueRootState,
  nodeFindingSeverity,
  severityLabel,
  type DependencyAuditSummary,
  type DependencyNode,
  type DependencyRoot,
  type DependencySeverityFilter,
  type DependencyScopeFilter,
} from "@/domain/dependency-graph";
import { cn } from "@/lib/utils";
import { useDependencyStore } from "@/store/dependency-store";
import { DependencyAuditDialog } from "./DependencyAuditDialog";
import { HighCodeDependencyAuditStatus } from "./HighCodeDependencyAuditStatus";
import { HighCodeDependencyRow } from "./HighCodeDependencyRow";
import { findingsForCurrentSnapshot } from "./helpers";

interface Props {
  projectId: string;
  revision: number;
  dirty: boolean;
  sidebarWidth: number;
  onOpenFile?: (path: string, line?: number) => void;
  onSaveDirty?: () => void;
}

type MainFilter = "all" | "direct" | "findings";

function rootHeading(root: DependencyRoot): string {
  return root.manifestPath || root.rootId;
}

function rootNoticeText(state: string | null): string | null {
  if (state === "missing_lock") return "Lockfile missing · Declared dependencies only";
  if (state === "missing_go_evidence") return "Resolution evidence required";
  if (state === "unsupported") return "Unsupported ecosystem / lockfile format";
  if (state === "error") return "Could not read this root";
  if (state === "empty") return "No dependencies declared";
  return null;
}

function rootNoticeHint(state: string | null): string | null {
  if (state === "missing_lock") return "Resolve and commit the lockfile with your agent.";
  if (state === "missing_go_evidence") return "Ask your agent to collect the Go module graph for this revision.";
  return null;
}

function placeholderAudit(projectId: string, revision: number, summary: ReturnType<typeof useDependencyStore.getState>["summary"]): DependencyAuditSummary {
  return {
    id: "",
    projectId,
    revision: summary?.revision ?? revision,
    treeDigest: summary?.treeDigest ?? "",
    snapshotId: summary?.snapshotId ?? "",
    provider: "OSV",
    status: "not_scanned",
    queried: 0,
    succeeded: 0,
    skipped: 0,
    failed: 0,
    eligible: summary?.consentPreview?.eligible ?? 0,
    findingCount: 0,
    affectedInstances: 0,
    distinctAdvisories: 0,
    auditComplete: false,
  };
}

export function HighCodeDependenciesSidebar({
  projectId,
  revision,
  dirty,
  sidebarWidth,
  onOpenFile,
  onSaveDirty,
}: Props) {
  const summary = useDependencyStore((s) => s.summary);
  const rootsCatalog = useDependencyStore((s) => s.rootsCatalog);
  const summaryLoading = useDependencyStore((s) => s.summaryLoading);
  const summaryRefreshing = useDependencyStore((s) => s.summaryRefreshing);
  const summaryError = useDependencyStore((s) => s.summaryError);
  const audit = useDependencyStore((s) => s.audit);
  const lastKnownAudit = useDependencyStore((s) => s.lastKnownAudit);
  const auditLoading = useDependencyStore((s) => s.auditLoading);
  const auditError = useDependencyStore((s) => s.auditError);
  const scanStarting = useDependencyStore((s) => s.scanStarting);
  const scanError = useDependencyStore((s) => s.scanError);
  const auditPreview = useDependencyStore((s) => s.auditPreview);
  const auditPreviewPage = useDependencyStore((s) => s.auditPreviewPage);
  const auditPreviewLoading = useDependencyStore((s) => s.auditPreviewLoading);
  const auditPreviewError = useDependencyStore((s) => s.auditPreviewError);
  const lastApprovedScope = useDependencyStore((s) => s.lastApprovedScope);
  const rootId = useDependencyStore((s) => s.rootId);
  const query = useDependencyStore((s) => s.query);
  const filter = useDependencyStore((s) => s.filter);
  const scopeFilter = useDependencyStore((s) => s.scopeFilter);
  const setRootId = useDependencyStore((s) => s.setRootId);
  const setQuery = useDependencyStore((s) => s.setQuery);
  const setFilter = useDependencyStore((s) => s.setFilter);
  const setScopeFilter = useDependencyStore((s) => s.setScopeFilter);
  const selectNode = useDependencyStore((s) => s.selectNode);
  const loadSummary = useDependencyStore((s) => s.loadSummary);
  const loadExplain = useDependencyStore((s) => s.loadExplain);
  const loadAudit = useDependencyStore((s) => s.loadAudit);
  const loadAuditPreview = useDependencyStore((s) => s.loadAuditPreview);
  const startAudit = useDependencyStore((s) => s.startAudit);
  const clearScanError = useDependencyStore((s) => s.clearScanError);

  const scopeKey = `${projectId}::${rootId}`;
  const [expandedState, setExpandedState] = useState<{ scope: string; id: string | null }>({
    scope: scopeKey,
    id: null,
  });
  const expandedId = expandedState.scope === scopeKey ? expandedState.id : null;
  const setExpandedId = useCallback((id: string | null) => setExpandedState({ scope: scopeKey, id }), [scopeKey]);
  const [consentOpen, setConsentOpen] = useState(false);
  const [severityFilter, setSeverityFilter] = useState<DependencySeverityFilter>("all");

  useEffect(() => {
    void loadSummary(projectId, revision);
  }, [projectId, revision, rootId, loadSummary]);

  useEffect(() => {
    if (!expandedId) return;
    const el = Array.from(document.querySelectorAll("[data-instance-id]")).find(
      (node) => node.getAttribute("data-instance-id") === expandedId,
    );
    if (el && typeof (el as HTMLElement).scrollIntoView === "function") {
      (el as HTMLElement).scrollIntoView({ block: "nearest" });
    }
  }, [expandedId]);

  useEffect(() => {
    if (consentOpen && summary) {
      void loadAuditPreview(projectId, summary.revision, rootId, 1);
    }
  }, [consentOpen, projectId, rootId, summary, loadAuditPreview]);

  // Resume an in-flight audit poll after remounting the sidebar; cancel pending reads on unmount.
  useEffect(() => {
    const state = useDependencyStore.getState();
    if (state.audit?.status === "scanning" && state.audit.id) {
      void loadAudit(state.projectId ?? projectId, state.audit.id);
    }
    return () => {
      useDependencyStore.getState().cancelReads();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const staleByRevision = Boolean(summary && summary.revision !== revision);
  const roots = useMemo(() => summary?.roots ?? [], [summary?.roots]);
  const allNodes = useMemo(() => (summary?.nodes ?? []).filter((n) => n.category !== "root"), [summary?.nodes]);
  const nodesById = useMemo(() => new Map((summary?.nodes ?? []).map((n) => [n.instanceId, n])), [summary?.nodes]);
  const rootsById = useMemo(() => new Map(roots.map((r) => [r.rootId, r])), [roots]);
  const { findings, isLastKnown, staleRevision } = useMemo(
    () => findingsForCurrentSnapshot(summary, audit, lastKnownAudit),
    [summary, audit, lastKnownAudit],
  );
  const severityCounts = useMemo(() => countFindingsBySeverity(findings), [findings]);
  const activeSeverity: DependencySeverityFilter = filter === "findings" ? severityFilter : "all";
  const visibleFindings = useMemo(
    () => filterFindingsBySeverity(findings, activeSeverity),
    [findings, activeSeverity],
  );
  const findingNodeIds = useMemo(() => {
    const ids = new Set<string>();
    for (const finding of visibleFindings) {
      for (const instance of finding.instances) ids.add(instance.nodeId);
    }
    return ids;
  }, [visibleFindings]);

  const mainFilter: MainFilter =
    filter === "direct" ? "direct" : filter === "findings" ? "findings" : "all";

  const auditForDisplay: DependencyAuditSummary | null = scanStarting
    ? { ...(audit ?? summary?.audit ?? placeholderAudit(projectId, revision, summary)), status: "scanning" }
    : audit ?? summary?.audit ?? null;

  const rawStatus = scanStarting ? "scanning" : auditForDisplay?.status ?? "not_scanned";
  const skipped = auditForDisplay?.skipped ?? auditForDisplay?.exclusions?.length ?? summary?.consentPreview?.excludedCount ?? 0;
  const auditComplete = auditForDisplay?.auditComplete ?? false;
  const incompleteCompleted = rawStatus === "completed" && (!auditComplete || skipped > 0);
  const effectiveStatus = incompleteCompleted ? "partial" : rawStatus;
  const expectedFindingCount = Math.max(auditForDisplay?.findingCount ?? 0, findings.length);
  const findingsPending = Boolean(summary?.audit?.id && auditLoading && expectedFindingCount > findings.length);
  const unloadedFindings = !findingsPending && expectedFindingCount > 0 && findings.length === 0;
  const staleAudit = auditForDisplay?.status === "stale" || staleRevision !== undefined;
  const effectiveStale = staleByRevision || staleAudit;
  const scanning = scanStarting || effectiveStatus === "scanning";
  const showClean =
    effectiveStatus === "completed" &&
    auditComplete &&
    findings.length === 0 &&
    skipped === 0 &&
    !findingsPending &&
    !unloadedFindings &&
    !effectiveStale;
  const auditCopy = auditStatusCopy(auditForDisplay);
  const rootsEmpty = Boolean(summary && (roots.length === 0 || summary.coverage.completeness === "empty"));

  let summaryLabel: ReactNode = "Loading dependencies...";
  let summaryIcon: ReactNode;
  let summaryTone: "destructive" | "success" | "warning" | "muted" = "muted";
  if (summary) {
    if (rootsEmpty) {
      summaryLabel = "No dependencies detected";
      summaryIcon = <ShieldAlert className="size-3.5 shrink-0" />;
      summaryTone = "warning";
    } else if (findings.length > 0) {
      summaryLabel = `${findings.length} Vulnerabilit${findings.length === 1 ? "y" : "ies"}`;
      summaryIcon = <ShieldAlert className="size-3.5 shrink-0" />;
      summaryTone = "destructive";
    } else if (findingsPending) {
      summaryLabel = "Loading audit findings...";
      summaryIcon = <Loader2 className="size-3.5 shrink-0 animate-spin" />;
      summaryTone = "warning";
    } else if (unloadedFindings) {
      summaryLabel = "Audit findings unavailable";
      summaryIcon = <ShieldAlert className="size-3.5 shrink-0" />;
      summaryTone = "warning";
    } else if (scanning) {
      summaryLabel = "Scanning vulnerabilities...";
      summaryIcon = <Loader2 className="size-3.5 shrink-0 animate-spin" />;
      summaryTone = "warning";
    } else if (effectiveStatus === "failed") {
      summaryLabel = "Scan failed";
      summaryIcon = <ShieldAlert className="size-3.5 shrink-0" />;
      summaryTone = "destructive";
    } else if (effectiveStale) {
      summaryLabel = "Stale scan result";
      summaryIcon = <ShieldAlert className="size-3.5 shrink-0" />;
      summaryTone = "warning";
    } else if (effectiveStatus === "partial") {
      summaryLabel = "No findings in scanned subset";
      summaryIcon = <ShieldAlert className="size-3.5 shrink-0" />;
      summaryTone = "warning";
    } else if (showClean) {
      summaryLabel = "No known vulnerabilities";
      summaryIcon = <ShieldCheck className="size-3.5 shrink-0" />;
      summaryTone = "success";
    } else if (effectiveStatus === "unsupported") {
      summaryLabel = "Unsupported";
      summaryIcon = <ShieldAlert className="size-3.5 shrink-0" />;
      summaryTone = "warning";
    } else {
      summaryLabel = "Not scanned";
      summaryIcon = <ShieldAlert className="size-3.5 shrink-0" />;
      summaryTone = "warning";
    }
  } else if (!summaryLoading) {
    summaryLabel = summaryError ? "Unavailable" : "Loading dependencies...";
    summaryTone = "muted";
  }

  const auditDetail = (() => {
    if (!summary) return "";
    if (rootsEmpty) {
      return `No supported project manifests were found in r${summary.revision}. This is not a clean audit result.`;
    }
    if (scanning) {
      const requested = auditForDisplay?.queried || auditForDisplay?.eligible || summary.consentPreview?.eligible || 0;
      return requested > 0
        ? `Requested ${requested} eligible coordinate${requested === 1 ? "" : "s"}; waiting for bounded OSV response.`
        : "Waiting for the approved OSV scan to start.";
    }
    if (findingsPending) return "Loading persisted audit findings...";
    if (unloadedFindings) return "This audit reports findings that could not be loaded. Retry loading the audit before treating the result as inspected.";
    if (effectiveStatus === "not_scanned") {
      return "Public package coordinates are sent to OSV only after explicit confirmation.";
    }
    if (effectiveStatus === "failed") {
      return auditForDisplay?.error?.detail || "The OSV scan did not complete.";
    }
    if (effectiveStatus === "partial") {
      const succeeded = auditForDisplay?.succeeded ?? 0;
      const queried = auditForDisplay?.queried ?? 0;
      const excluded = skipped > 0 ? ` · ${skipped} excluded` : "";
      return `${succeeded} of ${queried} coordinate${queried === 1 ? "" : "s"} checked${excluded}. This is not a whole-project clean result.${auditForDisplay?.error?.detail ? ` ${auditForDisplay.error.detail}` : ""}`;
    }
    if (effectiveStatus === "stale" || staleRevision !== undefined) return `Last known result for r${auditForDisplay?.revision ?? staleRevision ?? summary.revision}. Rescan to refresh.`;
    if (effectiveStatus === "unsupported") return auditForDisplay?.error?.detail || "This project cannot be scanned.";
    if (effectiveStatus === "completed" && auditForDisplay) {
      const scope = auditScopeLabel({
        revision: auditForDisplay.revision,
        queried: auditForDisplay.queried,
        skipped: auditForDisplay.skipped,
        exclusions: auditForDisplay.exclusions ?? [],
      });
      const completedAt = auditForDisplay.completedAt ? ` · ${new Date(auditForDisplay.completedAt).toLocaleString()}` : "";
      return `${scope}${completedAt}`;
    }
    return auditCopy.detail;
  })();

  const consent = summary?.consentPreview;
  const scanDisabledReason = !summary
    ? "Dependencies are still loading."
    : rootsEmpty
      ? "No dependencies were detected in this revision."
      : consent && consent.eligible === 0
        ? "No resolved public registry coordinates are eligible for OSV scanning."
        : scanning
          ? "A scan is already running."
          : "";
  const canRetrySameScope = Boolean(
    lastApprovedScope &&
      summary &&
      lastApprovedScope.revision === summary.revision &&
      lastApprovedScope.rootId === rootId,
  );
  const retryCandidate = effectiveStatus === "failed" || effectiveStatus === "partial";

  const refresh = useCallback(async () => {
    if (scanning) return;
    setExpandedId(null);
    selectNode(null);
    await loadSummary(projectId, revision, { force: true });
  }, [projectId, revision, scanning, loadSummary, selectNode, setExpandedId]);

  const openScanConsent = () => {
    clearScanError();
    setConsentOpen(true);
  };

  const confirmScan = (approval: { scope: string; eligibleCount: number; scopeDigest: string }) => {
    if (!summary) return;
    setConsentOpen(false);
    void startAudit(projectId, summary.revision, rootId, approval);
  };

  const retryScan = () => {
    if (!summary) return;
    clearScanError();
    if (canRetrySameScope) {
      void startAudit(projectId, summary.revision, rootId);
      return;
    }
    setConsentOpen(true);
  };

  const onScanClick = retryCandidate && canRetrySameScope ? retryScan : openScanConsent;
  const scanLabel = scanning ? "Scanning vulnerabilities..." : retryCandidate ? "Retry scan" : "Scan vulnerabilities";

  const availableRoots = rootsCatalog.length > 0 ? rootsCatalog : roots;
  const rootsForGroups = roots.filter((r) => !rootId || r.rootId === rootId);
  const rootNotices = rootsForGroups
    .map((root) => ({ root, state: issueRootState(root) }))
    .filter((item) => item.state !== null);

  const presentScopes = useMemo(() => {
    const set = new Set<string>();
    for (const node of allNodes) set.add((node.scope || "unknown").toLowerCase());
    return Array.from(set).sort();
  }, [allNodes]);

  const searchFindings = findings;
  const matchesSearch = useCallback(
    (node: DependencyNode, q: string): boolean => {
      if (!q) return true;
      const root = rootsById.get(node.rootId);
      const nodeFindingText = searchFindings
        .filter((f) => f.instances.some((i) => i.nodeId === node.instanceId))
        .map((f) => `${f.advisoryId} ${(f.aliases ?? []).join(" ")} ${f.summary}`)
        .join(" ");
      const haystack = [
        node.name,
        node.version,
        node.declaredRange,
        node.purl,
        node.rootId,
        node.ecosystem,
        node.scope,
        node.status,
        node.location,
        node.manifestPath,
        root?.manifestPath,
        nodeFindingText,
      ]
        .filter(Boolean)
        .join(" ")
        .toLowerCase();
      return haystack.includes(q);
    },
    [rootsById, searchFindings],
  );

  const filteredNodes = useMemo(() => {
    const base = filterDependencyNodes(allNodes, {
      rootId,
      query: "",
      filter,
      scope: scopeFilter,
      findingNodeIds: filter === "findings" ? findingNodeIds : undefined,
    }).filter((n) => n.category !== "root");
    const q = query.trim().toLowerCase();
    const searched = q ? base.filter((node) => matchesSearch(node, q)) : base;
    if (filter !== "findings") return searched;
    return [...searched].sort((a, b) => {
      const sevA = nodeFindingSeverity(visibleFindings, a.instanceId);
      const sevB = nodeFindingSeverity(visibleFindings, b.instanceId);
      const rankA = sevA ? SEVERITY_ORDER[sevA] : Number.MAX_SAFE_INTEGER;
      const rankB = sevB ? SEVERITY_ORDER[sevB] : Number.MAX_SAFE_INTEGER;
      if (rankA !== rankB) return rankA - rankB;
      if (a.name !== b.name) return a.name.localeCompare(b.name);
      if (a.version !== b.version) return a.version.localeCompare(b.version);
      return a.instanceId.localeCompare(b.instanceId);
    });
  }, [allNodes, rootId, filter, scopeFilter, findingNodeIds, query, matchesSearch, visibleFindings]);

  const toggleRow = (node: DependencyNode) => {
    if (!summary) return;
    if (expandedId === node.instanceId) {
      setExpandedId(null);
      selectNode(null);
      return;
    }
    setExpandedId(node.instanceId);
    selectNode(node.instanceId);
    void loadExplain(projectId, summary.revision, node.instanceId);
  };

  const jumpToNode = (instanceId: string) => {
    const target = nodesById.get(instanceId);
    if (!summary || !target || target.category === "root") return;
    setFilter("all");
    setSeverityFilter("all");
    setQuery("");
    setScopeFilter("all");
    setExpandedId(instanceId);
    selectNode(instanceId);
    void loadExplain(projectId, summary.revision, instanceId);
  };

  const exclusions = auditForDisplay?.exclusions ?? summary?.consentPreview?.exclusions ?? [];
  const excludedCount = auditForDisplay?.skipped ?? summary?.consentPreview?.excludedCount ?? exclusions.length;
  const showExclusions = Boolean(auditForDisplay && auditForDisplay.status !== "not_scanned" && excludedCount > 0);
  const compact = sidebarWidth < 240;

  const severityOptions: ReadonlyArray<{ value: DependencySeverityFilter; label: ReactNode }> = [
    { value: "all", label: <>All ({findings.length})</> },
    ...(["critical", "high", "moderate", "low", "unknown"] as const).map((sev) => ({
      value: sev as DependencySeverityFilter,
      label: `${severityLabel(sev)} (${severityCounts[sev]})`,
    })),
  ];

  return (
    <div className="flex h-full min-h-0 w-full min-w-0 flex-col bg-card text-card-foreground">
      <DependencyPanelHeader
        icon={<GitFork className="size-3.5 text-primary" />}
        title="Dependencies"
        onRefresh={() => void refresh()}
        refreshing={summaryLoading || summaryRefreshing}
        refreshLabel="Refresh dependency graph"
      />

      <div className="flex shrink-0 flex-col gap-2.5 border-b border-border p-3">
        <DependencySummaryCard
          icon={summaryIcon}
          label={summaryLabel}
          tone={summaryTone}
          wrapLabel
          metaLeft={summary ? `${summary.counts.direct} direct` : undefined}
          metaRight={summary ? `${summary.counts.instances} total pkgs` : undefined}
        />
        {summary && summary.counts.unresolved > 0 ? (
          <div role="status" className="flex items-center gap-1 px-0.5 text-[10px] text-warning">
            <TriangleAlert className="size-3 shrink-0" />
            <span>{summary.counts.unresolved} unresolved requirement{summary.counts.unresolved === 1 ? "" : "s"} not treated as resolved.</span>
          </div>
        ) : null}

        <DependencySearchInput
          value={query}
          onChange={setQuery}
          placeholder="Search library (package, version, root)..."
          ariaLabel="Search packages"
        />

        <DependencySegmentedFilters<MainFilter>
          ariaLabel="Filter dependencies"
          value={mainFilter}
          onChange={(next) => setFilter(next)}
          options={[
            { value: "all", label: "All" },
            { value: "direct", label: "Direct" },
            { value: "findings", label: `Findings (${findings.length})` },
          ]}
        />

        {mainFilter === "findings" ? (
          <DependencySegmentedFilters<DependencySeverityFilter>
            ariaLabel="Filter findings by severity"
            layout="wrap"
            size="compact"
            value={severityFilter}
            onChange={setSeverityFilter}
            options={severityOptions}
          />
        ) : null}

        {summary && (availableRoots.length > 1 || rootId !== "" || presentScopes.length > 1) ? (
          <div className={compact ? "flex flex-col gap-1.5" : "grid grid-cols-2 gap-1.5"}>
            {availableRoots.length > 1 || rootId !== "" ? (
              <Select
                value={rootId || "all"}
                onValueChange={(v) => {
                  setRootId(v === "all" ? "" : v);
                  setScopeFilter("all");
                  setExpandedId(null);
                }}
              >
                <SelectTrigger aria-label="Dependency root" className="h-6 w-full px-2 text-[11px]">
                  <SelectValue placeholder="All roots" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">All roots</SelectItem>
                  {availableRoots.map((r) => (
                    <SelectItem key={r.rootId} value={r.rootId}>
                      {r.manifestPath || r.rootId} ({ecosystemLabel(r.ecosystem)})
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            ) : null}
            {presentScopes.length > 1 ? (
              <Select value={scopeFilter} onValueChange={(v) => setScopeFilter(v as DependencyScopeFilter)}>
                <SelectTrigger aria-label="Filter dependency scope" className="h-6 w-full px-2 text-[11px]">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">All scopes</SelectItem>
                  {presentScopes.map((scope) => (
                    <SelectItem key={scope} value={scope}>
                      {scope.charAt(0).toUpperCase() + scope.slice(1)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            ) : null}
          </div>
        ) : null}

        <Button
          type="button"
          size="sm"
          variant="secondary"
          className="h-7 w-full gap-1.5 text-xs"
          disabled={Boolean(scanDisabledReason)}
          title={scanDisabledReason || (canRetrySameScope ? "Retry scan (same approved scope)" : "Review public coordinates and scan with OSV")}
          onClick={onScanClick}
        >
          {scanning ? <Loader2 className="size-3.5 animate-spin" /> : <ShieldCheck className="size-3.5" />}
          {scanLabel}
        </Button>

        {summary ? (
          <HighCodeDependencyAuditStatus
            summary={summary}
            auditForDisplay={auditForDisplay}
            auditCopy={auditCopy}
            auditDetail={auditDetail}
            effectiveStale={effectiveStale}
            staleByRevision={staleByRevision}
            revision={revision}
            isLastKnown={isLastKnown || (scanning && findings.length > 0)}
            hasFindings={findings.length > 0}
            scanning={scanning}
            auditError={auditError}
            scanError={scanError}
            showExclusions={showExclusions}
            excludedCount={excludedCount}
            exclusions={exclusions}
            onRetryLoadAudit={(auditId) => void loadAudit(projectId, auditId)}
          />
        ) : null}

        {scanError ? (
          <div role="alert" className="rounded-md border border-destructive/30 bg-destructive/10 px-2 py-1.5 text-[10px] text-destructive">
            <p className="break-words">Scan failed: {scanError}</p>
            <div className="mt-1 flex flex-wrap items-center gap-1">
              <Button
                type="button"
                size="xs"
                variant="outline"
                className="h-5 px-1.5 text-[10px]"
                disabled={scanning}
                onClick={retryScan}
              >
                Retry scan
              </Button>
              <Button
                type="button"
                size="xs"
                variant="ghost"
                className="h-5 px-1.5 text-[10px]"
                onClick={clearScanError}
              >
                Dismiss
              </Button>
            </div>
          </div>
        ) : null}
      </div>

      <ScrollArea className="min-h-0 flex-1">
        <div className="flex flex-col divide-y divide-border/60 p-2">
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
            <div className="p-4 text-center text-xs text-muted-foreground">Loading dependencies...</div>
          ) : (
            <>
              {dirty ? (
                <div role="status" className="mb-1.5 flex flex-wrap items-center justify-between gap-1.5 rounded border border-warning/40 bg-warning/10 px-2 py-1 text-[10px] leading-snug text-warning">
                  <span>Unsaved changes are not included. Save then refresh.</span>
                  {onSaveDirty ? (
                    <Button type="button" size="xs" variant="outline" className="h-5 px-1.5 text-[10px]" onClick={onSaveDirty}>
                      Save
                    </Button>
                  ) : null}
                </div>
              ) : null}
              {summaryError ? (
                <div role="alert" className="mb-1.5 flex flex-wrap items-center justify-between gap-1 rounded border border-destructive/30 bg-destructive/10 px-2 py-1 text-[10px] text-destructive">
                  <span>Refresh failed: {summaryError}</span>
                  <Button type="button" size="xs" variant="outline" className="h-5 px-1.5 text-[10px]" onClick={() => void refresh()}>
                    Retry
                  </Button>
                </div>
              ) : null}

              {roots.length === 0 ? (
                <div className="space-y-1 px-2 py-4 text-center text-xs text-muted-foreground">
                  <p className="font-medium text-foreground">No dependencies detected</p>
                  <p>No supported project manifests were found in r{summary.revision}. This is not a clean audit result.</p>
                </div>
              ) : (
                <>
                  {rootNotices.map(({ root, state }) => {
                    const text = rootNoticeText(state);
                    const hint = rootNoticeHint(state);
                    if (!text) return null;
                    return (
                      <div
                        key={root.rootId}
                        role="status"
                        className={cn(
                          "mb-1.5 rounded border px-2 py-1 text-[10px] leading-snug",
                          state === "empty"
                            ? "border-border bg-muted/20 text-muted-foreground"
                            : "border-warning/40 bg-warning/10 text-warning",
                        )}
                      >
                        <div className="flex flex-wrap items-center gap-1">
                          <Boxes className="size-3 shrink-0" />
                          <span className="font-mono break-all">{rootHeading(root)}</span>
                          <Badge variant="outline" className="h-4 px-1 text-[9px] font-normal normal-case">
                            {ecosystemLabel(root.ecosystem)}
                          </Badge>
                        </div>
                        <p className="mt-0.5">
                          {text}
                          {root.completeness === "unsupported" && root.reason ? ` · ${root.reason}` : ""}
                          {state === "error" && root.reason ? ` · ${root.reason}` : ""}
                        </p>
                        {hint ? <p className="mt-0.5 text-muted-foreground">{hint}</p> : null}
                      </div>
                    );
                  })}

                  {filteredNodes.length === 0 ? (
                    <div className="p-4 text-center text-xs text-muted-foreground">
                      {mainFilter === "findings" && findings.length > 0 && severityFilter !== "all"
                        ? `No ${severityLabel(severityFilter)} findings.`
                        : "No matching dependencies found."}
                    </div>
                  ) : (
                    filteredNodes.map((node) => (
                      <HighCodeDependencyRow
                        key={node.instanceId}
                        node={node}
                        root={rootsById.get(node.rootId)}
                        summary={summary}
                        findings={findings}
                        visibleFindings={visibleFindings}
                        nodesById={nodesById}
                        isOpen={expandedId === node.instanceId}
                        onToggle={toggleRow}
                        onOpenFile={onOpenFile}
                        onJumpToNode={jumpToNode}
                        scanning={scanning}
                        findingsPending={findingsPending}
                        unloadedFindings={unloadedFindings}
                        isLastKnown={isLastKnown}
                        effectiveStatus={effectiveStatus}
                        auditComplete={auditComplete}
                        compact={compact}
                      />
                    ))
                  )}

                  {summary.coverage && (summary.coverage.truncated || summary.coverage.hiddenNodes > 0) ? (
                    <p className="px-2 py-1 text-[10px] text-muted-foreground">
                      Showing {summary.nodes.length} of {summary.coverage.totalNodes} instances (bounded response).
                    </p>
                  ) : null}
                  {summary.evidence && summary.evidence.length > 0 ? (
                    <p className="px-2 py-1 text-[10px] text-muted-foreground">
                      {summary.evidence.length} agent-reported resolution record{summary.evidence.length === 1 ? "" : "s"} (AGENT_REPORTED, not TRUSTED_VERIFIED)
                    </p>
                  ) : null}
                </>
              )}
            </>
          )}
        </div>
      </ScrollArea>

      {summary ? (
        <DependencyAuditDialog
          open={consentOpen}
          onOpenChange={setConsentOpen}
          revision={summary.revision}
          preview={auditPreview}
          loading={auditPreviewLoading}
          error={auditPreviewError}
          page={auditPreviewPage}
          scanning={scanStarting}
          onPageChange={(page) => void loadAuditPreview(projectId, summary.revision, rootId, page)}
          onRetryPreview={() => void loadAuditPreview(projectId, summary.revision, rootId, auditPreviewPage)}
          onConfirm={confirmScan}
          onCancel={() => setConsentOpen(false)}
        />
      ) : null}
    </div>
  );
}
