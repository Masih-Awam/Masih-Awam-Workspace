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
  auditMatchesSummary,
  countFindingsBySeverity,
  ecosystemLabel,
  effectiveAuditStatus,
  filterDependencyNodes,
  filterFindingsBySeverity,
  issueRootState,
  nodeFindingSeverity,
  severityLabel,
  type DependencyAuditSummary,
  type DependencyNode,
  type DependencySeverityFilter,
  type DependencyScopeFilter,
} from "@/domain/dependency-graph";
import type { SyncApplyResult } from "@/domain/sync";
import { subscribeProjectSync } from "@/lib/project-sync";
import { cn } from "@/lib/utils";
import { useDependencyStore } from "@/store/dependency-store";
import { DependencyAuditDialog } from "./DependencyAuditDialog";
import { HighCodeDependencyAuditStatus } from "./HighCodeDependencyAuditStatus";
import { HighCodeDependencyRow } from "./HighCodeDependencyRow";
import {
  auditDetailText,
  findingsForCurrentSnapshot,
  placeholderAudit,
  rootHeading,
  rootNoticeHint,
  rootNoticeText,
} from "./helpers";

interface Props {
  projectId: string;
  revision: number;
  dirty: boolean;
  sidebarWidth: number;
  onOpenFile?: (path: string, line?: number) => void;
  onSaveDirty?: () => void;
}

type MainFilter = "all" | "direct" | "findings";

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
  const [expiryNow, setExpiryNow] = useState<number>(() => Date.now());

  useEffect(() => {
    void loadSummary(projectId, revision);
  }, [projectId, revision, rootId, loadSummary]);

  useEffect(() => {
    if (typeof document === "undefined") return;
    const onVisibility = () => {
      if (document.visibilityState === "hidden") return;
      setExpiryNow(Date.now());
      void loadSummary(projectId, revision, { force: true });
    };
    document.addEventListener("visibilitychange", onVisibility);
    return () => document.removeEventListener("visibilitychange", onVisibility);
  }, [projectId, revision, loadSummary]);

  useEffect(() => {
    const reconcile = async (): Promise<SyncApplyResult> => {
      if (typeof document !== "undefined" && document.hidden) return "skipped";
      setExpiryNow(Date.now());
      const outcome = await loadSummary(projectId, revision, { force: true });
      if (outcome === "error") throw new Error(useDependencyStore.getState().summaryError || "Failed to load dependencies.");
      return outcome === "applied" ? "synced" : "skipped";
    };
    return subscribeProjectSync(projectId, {
      ownedResources: ["dependencies"],
      onReconcile: reconcile,
      onSourceUpdated: reconcile,
      onResourceUpdated: (event) =>
        event?.resource === "dependencies" ? reconcile() : "skipped",
    });
  }, [projectId, revision, loadSummary]);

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
    () => findingsForCurrentSnapshot(summary, audit, lastKnownAudit, rootId),
    [summary, audit, lastKnownAudit, rootId],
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

  const scopedAudit: DependencyAuditSummary | null =
    audit && auditMatchesSummary(audit, summary, rootId)
      ? audit
      : summary?.audit && auditMatchesSummary(summary.audit, summary, rootId)
        ? summary.audit
        : null;
  const auditForDisplay: DependencyAuditSummary | null = scanStarting
    ? { ...(scopedAudit ?? placeholderAudit(projectId, revision, summary, rootId)), status: "scanning" }
    : scopedAudit;

  const currentNow = expiryNow;
  const rawStatus = scanStarting ? "scanning" : effectiveAuditStatus(auditForDisplay, currentNow);
  const skipped = auditForDisplay?.skipped ?? auditForDisplay?.exclusions?.length ?? summary?.consentPreview?.excludedCount ?? 0;
  const auditComplete = auditForDisplay?.auditComplete ?? false;
  const incompleteCompleted = rawStatus === "completed" && (!auditComplete || skipped > 0);
  const effectiveStatus = incompleteCompleted ? "partial" : rawStatus;
  const expectedFindingCount = Math.max(auditForDisplay?.findingCount ?? 0, findings.length);
  const findingsPending = Boolean(auditForDisplay?.id && auditLoading && expectedFindingCount > findings.length);
  const unloadedFindings = !findingsPending && expectedFindingCount > 0 && findings.length === 0;
  const staleAudit = rawStatus === "stale" || staleRevision !== undefined;
  const effectiveStale = staleByRevision || staleAudit;
  const scanning = scanStarting || effectiveStatus === "scanning";
  const rootsEmpty = Boolean(summary && (roots.length === 0 || summary.coverage.completeness === "empty"));
  const coverageVerified =
    Boolean(summary && auditForDisplay && auditMatchesSummary(auditForDisplay, summary, rootId)) &&
    effectiveStatus === "completed" &&
    auditComplete &&
    skipped === 0 &&
    !findingsPending &&
    !unloadedFindings &&
    !effectiveStale &&
    !rootsEmpty;
  const showClean = coverageVerified && findings.length === 0;

  let summaryLabel: ReactNode = "Loading...";
  let summaryIcon: ReactNode;
  let summaryTone: "destructive" | "success" | "warning" | "muted" = "muted";
  if (summary) {
    if (rootsEmpty) {
      summaryLabel = "No dependencies";
      summaryIcon = <ShieldAlert className="size-3.5 shrink-0" />;
      summaryTone = "muted";
    } else if (findings.length > 0) {
      summaryLabel = `${findings.length} vulnerabilit${findings.length === 1 ? "y" : "ies"}`;
      summaryIcon = <ShieldAlert className="size-3.5 shrink-0" />;
      summaryTone = "destructive";
    } else if (findingsPending) {
      summaryLabel = "Loading findings...";
      summaryIcon = <Loader2 className="size-3.5 shrink-0 animate-spin" />;
      summaryTone = "warning";
    } else if (unloadedFindings) {
      summaryLabel = "Findings unavailable";
      summaryIcon = <ShieldAlert className="size-3.5 shrink-0" />;
      summaryTone = "warning";
    } else if (scanning) {
      summaryLabel = "Scanning...";
      summaryIcon = <Loader2 className="size-3.5 shrink-0 animate-spin" />;
      summaryTone = "warning";
    } else if (effectiveStatus === "failed") {
      summaryLabel = "Scan failed";
      summaryIcon = <ShieldAlert className="size-3.5 shrink-0" />;
      summaryTone = "destructive";
    } else if (effectiveStale) {
      summaryLabel = "Stale result";
      summaryIcon = <TriangleAlert className="size-3.5 shrink-0" />;
      summaryTone = "warning";
    } else if (effectiveStatus === "partial") {
      summaryLabel = "Partial scan";
      summaryIcon = <TriangleAlert className="size-3.5 shrink-0" />;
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
      summaryTone = "muted";
    }
  } else if (!summaryLoading) {
    summaryLabel = summaryError ? "Unavailable" : "Loading...";
    summaryTone = "muted";
  }

  const auditStateLabel = scanning
    ? "Scanning..."
    : effectiveStatus === "failed"
      ? "Scan failed"
      : effectiveStale
        ? "Stale result"
        : effectiveStatus === "partial"
          ? "Partial scan"
          : effectiveStatus === "unsupported"
            ? "Unsupported"
            : effectiveStatus === "completed"
              ? findings.length > 0
                ? `${findings.length} finding${findings.length === 1 ? "" : "s"}`
                : "No known vulnerabilities"
              : "Not scanned";

  const auditRowLabel =
    typeof summaryLabel === "string" && summaryLabel === auditStateLabel ? "Scan details" : auditStateLabel;

  const auditDetail = summary
    ? auditDetailText({
        summary,
        auditForDisplay,
        rootsEmpty,
        scanning,
        findingsPending,
        unloadedFindings,
        effectiveStatus,
        staleRevision,
        skipped,
      })
    : "";

  const auditExpiresAt = auditForDisplay?.expiresAt;
  const auditExpiryStatus = auditForDisplay?.status;
  useEffect(() => {
    if (!auditExpiresAt) return;
    if (auditExpiryStatus !== "completed" && auditExpiryStatus !== "partial" && auditExpiryStatus !== "failed") return;
    const expiresMs = Date.parse(auditExpiresAt);
    if (!Number.isFinite(expiresMs)) return;
    const delay = expiresMs - Date.now();
    if (delay <= 0 || delay > 2_147_483_647) return;
    const timer = window.setTimeout(() => {
      setExpiryNow(Date.now());
      void loadSummary(projectId, revision, { force: true });
    }, delay);
    return () => window.clearTimeout(timer);
  }, [auditExpiresAt, auditExpiryStatus, expiryNow, projectId, revision, loadSummary]);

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
  const scanLabel = scanning ? "Scanning..." : retryCandidate ? "Retry scan" : "Scan for vulnerabilities";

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
  const showRootPath = availableRoots.length > 1 && rootId === "";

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

      <div className="flex shrink-0 flex-col gap-2 border-b border-border p-3">
        <DependencySummaryCard
          icon={summaryIcon}
          label={summaryLabel}
          tone={summaryTone}
          metaLeft={summary ? `${summary.counts.direct} direct` : undefined}
          metaRight={summary ? `${summary.counts.instances} package${summary.counts.instances === 1 ? "" : "s"}` : undefined}
          warning={
            summary && summary.counts.unresolved > 0 ? (
              <span className="inline-flex items-center gap-1" title="Unresolved requirements are not treated as resolved.">
                <TriangleAlert className="size-3 shrink-0" />
                {summary.counts.unresolved} unresolved
              </span>
            ) : undefined
          }
        />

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
                <SelectTrigger aria-label="Dependency root" className="h-7 w-full px-2 text-[11px]">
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
                <SelectTrigger aria-label="Filter dependency scope" className="h-7 w-full px-2 text-[11px]">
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
          variant={!scanning && (effectiveStatus === "not_scanned" || retryCandidate) ? "default" : "secondary"}
          className="h-7 w-full gap-1.5 text-xs"
          disabled={Boolean(scanDisabledReason)}
          title={scanDisabledReason || (canRetrySameScope ? "Retry scan (same approved scope)" : "Review public coordinates and scan with OSV")}
          onClick={onScanClick}
        >
          {scanning ? <Loader2 className="size-3.5 animate-spin" /> : <ShieldCheck className="size-3.5" />}
          {scanLabel}
        </Button>

        <DependencySearchInput
          value={query}
          onChange={setQuery}
          placeholder="Search packages"
          ariaLabel="Search packages"
        />

        <DependencySegmentedFilters<MainFilter>
          ariaLabel="Filter dependencies"
          value={mainFilter}
          onChange={(next) => setFilter(next)}
          options={[
            { value: "all", label: "All" },
            { value: "direct", label: "Direct" },
            {
              value: "findings",
              label: (
                <>
                  Findings <span className="tabular-nums opacity-70">{findings.length}</span>
                </>
              ),
              ariaLabel: `Findings (${findings.length})`,
            },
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

        {summary && (auditForDisplay?.id || effectiveStale || auditError || scanning || findingsPending || effectiveStatus !== "not_scanned") ? (
          <HighCodeDependencyAuditStatus
            summary={summary}
            auditForDisplay={auditForDisplay}
            auditStateLabel={auditRowLabel}
            auditDetail={auditDetail}
            effectiveStale={effectiveStale}
            staleByRevision={staleByRevision}
            revision={revision}
            isLastKnown={isLastKnown || (scanning && findings.length > 0)}
            hasFindings={findings.length > 0}
            scanning={scanning}
            auditError={auditError}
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
                  <span>Unsaved changes excluded</span>
                  {onSaveDirty ? (
                    <Button type="button" size="xs" variant="outline" className="h-5 px-1.5 text-[10px]" onClick={onSaveDirty}>
                      Save
                    </Button>
                  ) : null}
                </div>
              ) : null}
              {summaryError ? (
                <div role="alert" className="mb-1.5 flex flex-wrap items-center justify-between gap-1 rounded border border-destructive/30 bg-destructive/10 px-2 py-1 text-[10px] text-destructive">
                  <span>Refresh failed</span>
                  <Button type="button" size="xs" variant="outline" className="h-5 px-1.5 text-[10px]" onClick={() => void refresh()}>
                    Retry
                  </Button>
                </div>
              ) : null}

              {roots.length === 0 ? (
                <div className="space-y-1 px-2 py-4 text-center text-xs text-muted-foreground">
                  <p className="font-medium text-foreground">No dependencies</p>
                  <p>No supported manifests in r{summary.revision}.</p>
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
                        title={[text, hint, root.reason].filter(Boolean).join(" · ")}
                        className={cn(
                          "mb-1 flex items-center gap-1.5 rounded-md border px-2 py-1 text-[10px]",
                          state === "empty"
                            ? "border-border bg-muted/20 text-muted-foreground"
                            : "border-warning/40 bg-warning/10 text-warning",
                        )}
                      >
                        <Boxes className="size-3 shrink-0" />
                        <span className="min-w-0 flex-1 truncate font-mono">{rootHeading(root)}</span>
                        <span className="shrink-0">{text}</span>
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
                        effectiveStale={effectiveStale}
                        coverageVerified={coverageVerified}
                        showRootPath={showRootPath}
                        compact={compact}
                      />
                    ))
                  )}

                  {summary.coverage && (summary.coverage.truncated || summary.coverage.hiddenNodes > 0) ? (
                    <p className="px-2 py-1 text-[10px] text-muted-foreground">
                      Showing {summary.nodes.length} of {summary.coverage.totalNodes}
                    </p>
                  ) : null}
                  {summary.evidence && summary.evidence.length > 0 ? (
                    <p
                      className="px-2 py-1 text-[10px] text-muted-foreground"
                      title="Agent-reported evidence; not TRUSTED_VERIFIED."
                    >
                      {summary.evidence.length} evidence record{summary.evidence.length === 1 ? "" : "s"}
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
