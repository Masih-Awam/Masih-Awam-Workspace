import { useEffect, useMemo, useRef, useState } from "react";
import {
  AlertTriangle,
  Loader2,
  Network,
  PanelRight,
  RefreshCw,
  Save,
  ShieldCheck,
} from "lucide-react";
import { CodeEditorSkeleton, PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  issueRootState,
  type DependencyNode,
  type DependencyView,
} from "@/domain/dependency-graph";
import type { IdeRevisionMeta } from "@/domain/ide";
import { cn } from "@/lib/utils";
import { useDependencyStore } from "@/store/dependency-store";
import { DependencyAuditDialog } from "./DependencyAuditDialog";
import { DependencyCompareView } from "./DependencyCompareView";
import { DependencyFindingsView } from "./DependencyFindingsView";
import { DependencyGraphView } from "./DependencyGraphView";
import { DependencyInspectorBody, DependencyInspectorPanel } from "./DependencyInspector";
import { DependencyListView } from "./DependencyListView";
import { findingsForCurrentSnapshot } from "./helpers";
import { useElementWidth } from "./useElementWidth";

interface Props {
  projectId: string;
  revision: number;
  dirty: boolean;
  history: IdeRevisionMeta[];
  historyLoading: boolean;
  onOpenFile: (path: string, line?: number) => void;
  onOpenRevisionDiff: (from: number, to: number) => void;
  onLoadHistory: () => void;
  onSaveDirty?: () => void;
}

const VIEWS: Array<{ id: DependencyView; label: string }> = [
  { id: "graph", label: "Graph" },
  { id: "list", label: "List" },
  { id: "findings", label: "Findings" },
  { id: "compare", label: "Compare" },
];

export function HighCodeDependenciesTab({
  projectId,
  revision,
  dirty,
  history,
  historyLoading,
  onOpenFile,
  onOpenRevisionDiff,
  onLoadHistory,
  onSaveDirty,
}: Props) {
  const summary = useDependencyStore((s) => s.summary);
  const summaryLoading = useDependencyStore((s) => s.summaryLoading);
  const summaryRefreshing = useDependencyStore((s) => s.summaryRefreshing);
  const summaryError = useDependencyStore((s) => s.summaryError);
  const graph = useDependencyStore((s) => s.graph);
  const graphLoading = useDependencyStore((s) => s.graphLoading);
  const graphError = useDependencyStore((s) => s.graphError);
  const explain = useDependencyStore((s) => s.explain);
  const explainLoading = useDependencyStore((s) => s.explainLoading);
  const explainError = useDependencyStore((s) => s.explainError);
  const audit = useDependencyStore((s) => s.audit);
  const lastKnownAudit = useDependencyStore((s) => s.lastKnownAudit);
  const scanStarting = useDependencyStore((s) => s.scanStarting);
  const scanError = useDependencyStore((s) => s.scanError);
  const auditPreview = useDependencyStore((s) => s.auditPreview);
  const auditPreviewPage = useDependencyStore((s) => s.auditPreviewPage);
  const auditPreviewLoading = useDependencyStore((s) => s.auditPreviewLoading);
  const auditPreviewError = useDependencyStore((s) => s.auditPreviewError);
  const rootId = useDependencyStore((s) => s.rootId);
  const view = useDependencyStore((s) => s.view);
  const viewTouched = useDependencyStore((s) => s.viewTouched);
  const selectedNodeId = useDependencyStore((s) => s.selectedNodeId);
  const inspectorOpen = useDependencyStore((s) => s.inspectorOpen);
  const setView = useDependencyStore((s) => s.setView);
  const initializeView = useDependencyStore((s) => s.initializeView);
  const selectNode = useDependencyStore((s) => s.selectNode);
  const setInspectorOpen = useDependencyStore((s) => s.setInspectorOpen);
  const loadSummary = useDependencyStore((s) => s.loadSummary);
  const loadGraph = useDependencyStore((s) => s.loadGraph);
  const loadExplain = useDependencyStore((s) => s.loadExplain);
  const loadAudit = useDependencyStore((s) => s.loadAudit);
  const loadAuditPreview = useDependencyStore((s) => s.loadAuditPreview);
  const startAudit = useDependencyStore((s) => s.startAudit);
  const clearScanError = useDependencyStore((s) => s.clearScanError);

  const [consentOpen, setConsentOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);
  const containerWidth = useElementWidth(containerRef, 900);
  const wideInspector = containerWidth >= 760;

  // Initial responsive view: Graph on desktop, List at <=768px; preserve user selection on resize.
  useEffect(() => {
    if (viewTouched) return;
    const narrow = typeof window !== "undefined" && typeof window.matchMedia === "function" && window.matchMedia("(max-width: 767px)").matches;
    initializeView(narrow ? "list" : "graph");
  }, [viewTouched, initializeView, projectId]);

  useEffect(() => {
    void loadSummary(projectId, revision);
  }, [projectId, rootId, revision, loadSummary]);

  useEffect(() => {
    if (view === "graph" && summary) {
      void loadGraph(projectId, summary.revision);
    }
  }, [view, projectId, rootId, summary, loadGraph]);

  useEffect(() => {
    if (selectedNodeId && summary) {
      void loadExplain(projectId, summary.revision, selectedNodeId);
    }
  }, [selectedNodeId, projectId, summary, loadExplain]);

  useEffect(() => {
    if (consentOpen && summary) {
      void loadAuditPreview(projectId, summary.revision, rootId, 1);
    }
  }, [consentOpen, projectId, summary, rootId, loadAuditPreview]);

  // Resume an in-flight audit poll after remount, and cancel pending reads on unmount.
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

  const activeRevision = summary?.revision ?? revision;
  const stale = Boolean(summary && summary.revision !== revision);
  const { findings, isLastKnown } = findingsForCurrentSnapshot(summary, audit, lastKnownAudit);
  const nodeMap = useMemo(() => {
    const map = new Map<string, DependencyNode>();
    for (const n of summary?.nodes ?? []) map.set(n.instanceId, n);
    for (const n of graph?.nodes ?? []) map.set(n.instanceId, n);
    return map;
  }, [summary?.nodes, graph?.nodes]);
  const selectedNode = selectedNodeId ? nodeMap.get(selectedNodeId) ?? null : null;
  const roots = summary?.roots ?? [];
  const nonRootNodes = (summary?.nodes ?? []).filter((n) => n.category !== "root");
  const hasDependencyContent = nonRootNodes.length > 0;
  const scanning = scanStarting || audit?.status === "scanning";
  const consent = summary?.consentPreview;
  const scanDisabledReason = !summary
    ? "Dependencies are still loading."
    : summary.coverage.completeness === "empty" || summary.roots.length === 0
      ? "No dependencies were detected in this revision."
      : consent && consent.eligible === 0
        ? "No resolved public registry coordinates are eligible for OSV scanning."
        : scanning
          ? "A scan is already running."
          : "";
  const rootIssueBanners = roots
    .map((r) => ({ root: r, state: issueRootState(r) }))
    .filter((x) => x.state && (x.state === "missing_lock" || x.state === "missing_go_evidence" || x.state === "unsupported" || x.state === "error"));

  const refreshGraph = async () => {
    const wantGraph = view === "graph" || Boolean(useDependencyStore.getState().graph);
    await loadSummary(projectId, revision, { force: true });
    if (wantGraph) {
      await loadGraph(projectId, revision, { force: true });
    }
  };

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
    void startAudit(projectId, summary.revision, rootId);
  };

  const inspectorProps = summary
    ? {
        summary,
        node: selectedNode,
        nodesById: nodeMap,
        explain: explain && explain.nodeId === selectedNodeId ? explain : null,
        explainLoading,
        explainError,
        findings,
        isLastKnown,
        audit: audit ?? null,
        onSelectNode: (id: string) => selectNode(id, { openInspector: true }),
        onOpenFile,
        onShowPath: () => setView("graph"),
      }
    : null;

  return (
    <div ref={containerRef} className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-background">
      <div className="flex min-h-9 shrink-0 flex-wrap items-center gap-1.5 border-b border-border bg-card/40 px-3 py-1.5 text-xs">
        <Badge variant="outline" className="h-5 shrink-0 px-1.5 font-mono text-[11px]" data-testid="dependencies-revision-badge">
          r{activeRevision}
        </Badge>
        <div className="flex flex-wrap items-center gap-0.5" role="tablist" aria-label="Dependency views">
          {VIEWS.map((v) => (
            <Button
              key={v.id}
              type="button"
              role="tab"
              aria-selected={view === v.id}
              size="xs"
              variant={view === v.id ? "secondary" : "ghost"}
              className="h-6 px-2 text-xs"
              onClick={() => setView(v.id)}
            >
              {v.label}
            </Button>
          ))}
        </div>
        <div className="ml-auto flex flex-wrap items-center gap-1.5">
          {selectedNodeId ? (
            <Button
              type="button"
              size="xs"
              variant={inspectorOpen ? "secondary" : "ghost"}
              aria-pressed={inspectorOpen}
              className="h-6 gap-1 px-2 text-[11px]"
              onClick={() => setInspectorOpen(!inspectorOpen)}
            >
              <PanelRight className="size-3" /> Details
            </Button>
          ) : null}
          <Button
            type="button"
            size="xs"
            variant="outline"
            className="h-6 gap-1 px-2 text-[11px]"
            disabled={summaryLoading || summaryRefreshing}
            onClick={() => void refreshGraph()}
          >
            <RefreshCw className={cn("size-3", (summaryLoading || summaryRefreshing) && "animate-spin")} />
            Refresh graph
          </Button>
          <Button
            type="button"
            size="sm"
            className="h-7 gap-1 px-2.5 text-xs"
            disabled={Boolean(scanDisabledReason)}
            title={scanDisabledReason || "Send selected public package coordinates to OSV"}
            onClick={openScanConsent}
          >
            {scanning ? <Loader2 className="size-3.5 animate-spin" /> : <ShieldCheck className="size-3.5" />}
            {scanning ? "Scanning vulnerabilities..." : "Scan vulnerabilities"}
          </Button>
        </div>
      </div>

      {stale && summary ? (
        <div role="status" className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-warning/30 bg-warning/10 px-3 py-1.5 text-[11px] text-warning">
          <span>This result is for r{summary.revision}. Refresh the graph to inspect r{revision}.</span>
          <Button type="button" size="xs" variant="outline" className="h-6 text-[11px]" onClick={() => void refreshGraph()}>
            Refresh graph
          </Button>
        </div>
      ) : null}

      {dirty ? (
        <div role="status" className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/30 px-3 py-1.5 text-[11px] text-muted-foreground">
          <span>Unsaved changes are not included. Save then refresh.</span>
          {onSaveDirty ? (
            <Button type="button" size="xs" variant="outline" className="h-6 gap-1 text-[11px]" onClick={onSaveDirty}>
              <Save className="size-3" /> Save
            </Button>
          ) : null}
        </div>
      ) : null}

      {scanError ? (
        <div role="alert" className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-destructive/30 bg-destructive/10 px-3 py-1.5 text-[11px] text-destructive">
          <span>Scan failed: {scanError}</span>
          <div className="flex items-center gap-1.5">
            <Button type="button" size="xs" variant="outline" className="h-6 text-[11px]" onClick={retryScan}>
              Retry scan (same approved scope)
            </Button>
            <Button type="button" size="xs" variant="ghost" className="h-6 text-[11px]" onClick={clearScanError}>
              Dismiss
            </Button>
          </div>
        </div>
      ) : null}

      {rootIssueBanners.map(({ root, state }) => (
        <div key={root.rootId} role="status" className="flex shrink-0 items-start gap-1.5 border-b border-warning/30 bg-warning/10 px-3 py-1.5 text-[11px] text-warning">
          <AlertTriangle className="mt-0.5 size-3.5 shrink-0" />
          <span>
            {state === "missing_lock" ? (
              <>Lockfile missing · Declared dependencies only. Resolve and commit the lockfile with your agent.</>
            ) : state === "missing_go_evidence" ? (
              <>Resolution evidence required · Ask your agent to collect the Go module graph for this revision.</>
            ) : state === "unsupported" ? (
              <>Unsupported ecosystem / Unsupported lockfile format{root.reason ? ` · ${root.reason}` : ""}</>
            ) : (
              <>Could not read this root{root.reason ? ` · ${root.reason}` : ""}</>
            )}{" "}
            <span className="font-mono opacity-80">{root.manifestPath || root.rootId}</span>
          </span>
        </div>
      ))}

      {summaryLoading && !summary ? (
        <div className="flex min-h-0 flex-1 flex-col">
          <CodeEditorSkeleton label="Loading dependencies..." />
        </div>
      ) : summaryError && !summary ? (
        <div role="alert" className="flex flex-1 flex-col items-center justify-center gap-2 p-6 text-center text-xs text-destructive">
          <p>Could not load dependencies.</p>
          <p className="max-w-md text-muted-foreground">{summaryError}</p>
          <Button type="button" size="xs" variant="outline" onClick={() => void refreshGraph()}>
            Retry
          </Button>
        </div>
      ) : !summary ? (
        <div className="flex flex-1 flex-col">
          <PanelListSkeleton rows={6} label="Loading dependencies..." />
        </div>
      ) : !hasDependencyContent ? (
        <div className="flex min-h-0 flex-1 flex-col items-center justify-center gap-2 overflow-y-auto p-6 text-center text-xs">
          <Network className="size-7 text-muted-foreground" />
          {summary.coverage.completeness === "empty" || summary.roots.length === 0 ? (
            <>
              <p className="text-sm font-medium text-foreground">No dependencies detected</p>
              <p className="max-w-md text-muted-foreground">
                No supported project manifests were found in r{summary.revision}. This is not a clean audit result.
              </p>
            </>
          ) : (
            <>
              <p className="text-sm font-medium text-foreground">Unsupported ecosystem / Unsupported lockfile format</p>
              <div className="max-w-md space-y-1 text-muted-foreground">
                {summary.roots.map((r) => (
                  <p key={r.rootId}>
                    <span className="font-mono">{r.manifestPath || r.rootId}</span>: {r.reason || r.completeness}
                  </p>
                ))}
              </div>
            </>
          )}
        </div>
      ) : (
        <div className="flex min-h-0 min-w-0 flex-1 overflow-hidden">
          <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
            {view === "graph" ? (
              graphLoading && !graph ? (
                <div className="flex min-h-0 flex-1 flex-col">
                  <CodeEditorSkeleton label="Loading dependencies..." />
                </div>
              ) : graphError && !graph ? (
                <div role="alert" className="flex flex-1 flex-col items-center justify-center gap-2 p-6 text-center text-xs text-destructive">
                  <p>Could not load dependencies.</p>
                  <p className="max-w-md text-muted-foreground">{graphError}</p>
                  <Button type="button" size="xs" variant="outline" onClick={() => void loadGraph(projectId, activeRevision, { force: true })}>
                    Retry
                  </Button>
                </div>
              ) : (
                <DependencyGraphView />
              )
            ) : view === "list" ? (
              <DependencyListView />
            ) : view === "findings" ? (
              <DependencyFindingsView onOpenScan={openScanConsent} />
            ) : (
              <DependencyCompareView
                history={history}
                historyLoading={historyLoading}
                onLoadHistory={onLoadHistory}
                onOpenRevisionDiff={onOpenRevisionDiff}
              />
            )}
          </div>

          {wideInspector && inspectorOpen && inspectorProps ? (
            <DependencyInspectorPanel
              {...inspectorProps}
              width={containerWidth >= 1160 ? 300 : 280}
              onCollapse={() => setInspectorOpen(false)}
            />
          ) : null}
        </div>
      )}

      {!wideInspector && inspectorProps && selectedNodeId ? (
        <Dialog open={inspectorOpen} onOpenChange={setInspectorOpen}>
          <DialogContent className="max-h-[86dvh] w-[calc(100vw-1rem)] max-w-md gap-0 overflow-hidden p-0">
            <DialogHeader className="sr-only">
              <DialogTitle>Dependency details</DialogTitle>
              <DialogDescription>Inspect the selected dependency instance.</DialogDescription>
            </DialogHeader>
            <div className="flex max-h-[86dvh] min-h-0 flex-col">
              <div className="flex h-10 shrink-0 items-center justify-between border-b border-border px-3 pr-9">
                <span className="text-xs font-semibold">Details</span>
              </div>
              <DependencyInspectorBody {...inspectorProps} />
            </div>
          </DialogContent>
        </Dialog>
      ) : null}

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
