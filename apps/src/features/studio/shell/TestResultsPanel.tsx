import { useMemo, useState } from "react";
import { CheckCircle2, ChevronDown, ChevronRight, Circle, Filter, Loader2, Play, XCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { computeProjectCoverage } from "@/domain/coverage";
import type { TestLayer, TestSuiteElement } from "@/domain/model";
import { formatDurationMs } from "@/domain/profiler";
import type { Project } from "@/domain/project";
import { layerTestBadge } from "@/domain/testing";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { LAYER_ORDER, orderedProjectTestSuites, runSuitesInStudio } from "../test-runner-client";

const LAYER_LABELS: Record<TestLayer, string> = {
  interface: "Interface (Playwright E2E)",
  handlers: "Handlers",
  logic: "Logic",
  repository: "Repository",
};

function coverageColor(pct: number): string {
  if (pct >= 80) return "text-emerald-700 dark:text-emerald-300";
  if (pct >= 50) return "text-amber-700 dark:text-amber-300";
  return "text-destructive";
}

export function TestResultsPanel({ project, onGenerateCode }: { project: Project; onGenerateCode?: () => void }) {
  const projects = useProjectsStore((state) => state.projects);
  const testResults = useStudioStore((state) => state.testResults);
  const runningTestIds = useStudioStore((state) => state.runningTestIds);
  const testRunError = useStudioStore((state) => state.testRunError);
  const openElement = useStudioStore((state) => state.openElement);

  const [layerFilter, setLayerFilter] = useState<TestLayer | "all">("all");
  const [failedOnly, setFailedOnly] = useState(false);
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(new Set());

  const allSuites = useMemo(() => orderedProjectTestSuites(project), [project]);
  const coverage = useMemo(() => computeProjectCoverage(project, testResults), [project, testResults]);
  const isRunning = runningTestIds.length > 0;
  const overallTotal = coverage.targets.total + coverage.nodes.total + coverage.branches.total;
  const overallCovered = coverage.targets.covered + coverage.nodes.covered + coverage.branches.covered;
  const overallPct = overallTotal <= 0 ? 100 : Math.round((overallCovered / overallTotal) * 100);

  const summary = useMemo(() => {
    let passed = 0;
    let failed = 0;
    let pending = 0;
    let totalMs = 0;
    for (const suite of allSuites) {
      const res = testResults[suite.id];
      if (!res) {
        pending += suite.cases.length;
      } else {
        passed += res.passedCount;
        failed += res.failedCount;
        totalMs += res.totalMs;
      }
    }
    return { passed, failed, pending, totalMs };
  }, [allSuites, testResults]);

  const toggleExpand = (suiteId: string) =>
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(suiteId)) next.delete(suiteId);
      else next.add(suiteId);
      return next;
    });

  const handleRunSuites = (suites: readonly TestSuiteElement[]) => {
    if (isRunning || suites.length === 0) return;
    void runSuitesInStudio(project, projects, suites);
  };

  if (allSuites.length === 0) {
    return (
      <p className="p-1 text-xs text-muted-foreground">
        No test suites yet. Open the Tests sub-tab in Handlers, Logic, or Repository to create test suites.
      </p>
    );
  }

  const visibleLayers = layerFilter === "all" ? LAYER_ORDER : [layerFilter];

  return (
    <div className="flex h-full min-h-0 flex-col gap-2">
      {/* Top Toolbar */}
      <div className="flex flex-wrap items-center gap-1.5 border-b pb-1.5">
        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              size="xs"
              disabled={isRunning || allSuites.length === 0}
              onClick={() => handleRunSuites(allSuites)}
            >
              {isRunning ? <Loader2 className="size-3.5 animate-spin" /> : <Play className="size-3.5" />}
              <span>{isRunning ? "Running..." : "Run All"}</span>
            </Button>
          </TooltipTrigger>
          <TooltipContent>Run all tests: Handlers (E2E) → Logic (Unit) → Repository (Integration)</TooltipContent>
        </Tooltip>

        <div className="inline-flex rounded-md border bg-muted/30 p-0.5" role="tablist" aria-label="Filter test layer">
          {(["all", ...LAYER_ORDER] as const).map((entry) => (
            <button
              key={entry}
              type="button"
              role="tab"
              aria-selected={layerFilter === entry}
              onClick={() => setLayerFilter(entry)}
              className={cn(
                "rounded px-2 py-0.5 text-[11px] font-medium transition-colors",
                layerFilter === entry
                  ? "bg-background text-foreground shadow-xs"
                  : "text-muted-foreground hover:text-foreground",
              )}
            >
              {entry === "all" ? "All" : LAYER_LABELS[entry]}
            </button>
          ))}
        </div>

        <Button
          size="xs"
          variant={failedOnly ? "secondary" : "ghost"}
          onClick={() => setFailedOnly((prev) => !prev)}
          className="text-[11px]"
        >
          <Filter className="size-3" /> Failed only
        </Button>

        <div className="ml-auto flex flex-wrap items-center gap-3 font-mono text-[11px]">
          <Tooltip>
            <TooltipTrigger asChild>
              <span className="inline-flex cursor-default items-center gap-1.5 rounded border bg-muted/20 px-2 py-0.5 text-[10px]">
                <span className={summary.passed + summary.failed > 0 ? coverageColor(overallPct) : "text-muted-foreground"}>
                  Coverage {overallPct}%
                </span>
              </span>
            </TooltipTrigger>
            <TooltipContent className="font-mono text-xs">
              Targets: {coverage.targets.covered}/{coverage.targets.total} · Nodes: {coverage.nodes.covered}/{coverage.nodes.total} · Branches: {coverage.branches.covered}/{coverage.branches.total}
            </TooltipContent>
          </Tooltip>
          <span className="text-emerald-700 dark:text-emerald-300">{summary.passed} passed</span>
          {summary.failed > 0 && <span className="font-semibold text-destructive">{summary.failed} failed</span>}
          {summary.pending > 0 && <span className="text-muted-foreground">{summary.pending} pending</span>}
          {summary.totalMs > 0 && <span className="text-muted-foreground">{formatDurationMs(summary.totalMs)}</span>}
        </div>
      </div>

      {testRunError && (
        <div
          role="alert"
          data-testid="test-run-error-banner"
          className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive"
        >
          <span>{testRunError.message}</span>
          {testRunError.code === "code_not_generated" && onGenerateCode && (
            <Button size="xs" onClick={onGenerateCode}>
              Generate Code Now
            </Button>
          )}
        </div>
      )}

      {/* Grouped Layer Sections */}
      <div className="min-h-0 flex-1 space-y-2.5 overflow-y-auto pr-1">
        {visibleLayers.map((layer) => {
          const layerSuites = allSuites.filter((s) => s.layer === layer);
          if (layerSuites.length === 0) return null;

          const filteredSuites = failedOnly
            ? layerSuites.filter((s) => {
                const res = testResults[s.id];
                return res && res.failedCount > 0;
              })
            : layerSuites;
          if (failedOnly && filteredSuites.length === 0) return null;

          const layerPassed = layerSuites.reduce((sum, s) => sum + (testResults[s.id]?.passedCount ?? 0), 0);
          const layerFailed = layerSuites.reduce((sum, s) => sum + (testResults[s.id]?.failedCount ?? 0), 0);
          const layerRan = layerSuites.some((s) => Boolean(testResults[s.id]));
          const layerCov = coverage.byLayer[layer];

          return (
            <div key={layer} className="overflow-hidden rounded-md border bg-card">
              <div className="flex items-center gap-2 border-b bg-muted/25 px-2.5 py-1.5">
                <span className="text-xs font-semibold text-foreground">{LAYER_LABELS[layer]}</span>
                <span className="rounded bg-muted px-1.5 py-0.2 font-mono text-[10px] text-muted-foreground">
                  {layerTestBadge(layer)}
                </span>
                {layerRan && (
                  <span
                    className={cn(
                      "font-mono text-[11px]",
                      layerFailed > 0 ? "font-semibold text-destructive" : "text-emerald-700 dark:text-emerald-300",
                    )}
                  >
                    {layerPassed}/{layerPassed + layerFailed} passed
                  </span>
                )}
                <span className="font-mono text-[10px] text-muted-foreground">
                  {(() => {
                    const tot = layerCov.targets.total + layerCov.nodes.total + layerCov.branches.total;
                    const cov = layerCov.targets.covered + layerCov.nodes.covered + layerCov.branches.covered;
                    const pct = tot <= 0 ? 100 : Math.round((cov / tot) * 100);
                    return `Coverage ${pct}%`;
                  })()}
                </span>
                <Button
                  variant="ghost"
                  size="icon-xs"
                  className="ml-auto"
                  disabled={isRunning}
                  aria-label={`Run ${LAYER_LABELS[layer]} tests`}
                  title={`Run ${layerSuites.length} ${LAYER_LABELS[layer]} suite(s)`}
                  onClick={() => handleRunSuites(layerSuites)}
                >
                  <Play className="size-3" />
                </Button>
              </div>

              <ul className="divide-y font-mono text-xs">
                {filteredSuites.map((suite) => {
                  const res = testResults[suite.id];
                  const suiteRunning = runningTestIds.includes(suite.id);
                  const isExpanded = expanded.has(suite.id) || Boolean(res && res.failedCount > 0);
                  const suiteCov = coverage.bySuiteId[suite.id];

                  return (
                    <li key={suite.id}>
                      <div className="flex items-center gap-1.5 px-2.5 py-1.5 hover:bg-muted/20">
                        <button
                          type="button"
                          onClick={() => toggleExpand(suite.id)}
                          aria-label={`Toggle ${suite.name} cases`}
                          className="inline-flex size-4 shrink-0 items-center justify-center text-muted-foreground hover:text-foreground"
                        >
                          {isExpanded ? <ChevronDown className="size-3.5" /> : <ChevronRight className="size-3.5" />}
                        </button>
                        {suiteRunning ? (
                          <Loader2 className="size-3.5 shrink-0 animate-spin text-amber-500" />
                        ) : !res ? (
                          <Circle className="size-3.5 shrink-0 text-muted-foreground/50" />
                        ) : res.failedCount === 0 ? (
                          <CheckCircle2 className="size-3.5 shrink-0 text-emerald-600 dark:text-emerald-400" />
                        ) : (
                          <XCircle className="size-3.5 shrink-0 text-destructive" />
                        )}
                        <button
                          type="button"
                          onClick={() => openElement(suite.id)}
                          className="min-w-0 flex-1 truncate text-left font-sans text-xs font-medium text-foreground hover:underline"
                        >
                          {suite.name}
                        </button>
                        {suiteCov && suite.methodology === "whitebox" && (
                          <Tooltip>
                            <TooltipTrigger asChild>
                              <span className={cn("rounded px-1.5 py-0.2 text-[10px]", coverageColor(suiteCov.branches.total > 0 ? Math.min(suiteCov.nodes.pct, suiteCov.branches.pct) : suiteCov.nodes.pct))}>
                                {suiteCov.nodes.pct}% cov
                              </span>
                            </TooltipTrigger>
                            <TooltipContent className="max-w-xs font-mono text-xs">
                              <div>Nodes: {suiteCov.nodes.covered}/{suiteCov.nodes.total} ({suiteCov.nodes.pct}%)</div>
                              <div>Branches: {suiteCov.branches.covered}/{suiteCov.branches.total} ({suiteCov.branches.pct}%)</div>
                              {suiteCov.nodes.uncoveredNames.length > 0 && (
                                <div className="mt-1 font-medium text-amber-300 dark:text-amber-700">Uncovered nodes: {suiteCov.nodes.uncoveredNames.join(", ")}</div>
                              )}
                              {suiteCov.branches.uncoveredLabels.length > 0 && (
                                <div className="font-medium text-amber-300 dark:text-amber-700">Uncovered branches: {suiteCov.branches.uncoveredLabels.join(", ")}</div>
                              )}
                            </TooltipContent>
                          </Tooltip>
                        )}
                        <span
                          className={cn(
                            "rounded px-1.5 py-0.2 text-[10px]",
                            !res
                              ? "text-muted-foreground"
                              : res.failedCount === 0
                                ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
                                : "bg-destructive/15 font-semibold text-destructive",
                          )}
                        >
                          {res ? `${res.passedCount}/${res.cases.length}` : `${suite.cases.length} cases`}
                        </span>
                        {res && (
                          <span className="w-12 text-right text-[11px] text-muted-foreground">
                            {formatDurationMs(res.totalMs)}
                          </span>
                        )}
                        <Button
                          variant="ghost"
                          size="icon-xs"
                          disabled={isRunning}
                          aria-label={`Run ${suite.name}`}
                          onClick={() => handleRunSuites([suite])}
                        >
                          <Play className="size-3" />
                        </Button>
                      </div>

                      {isExpanded && res && (
                        <ul className="divide-y border-t bg-muted/10 pl-8">
                          {res.cases.map((c) => {
                            const firstFail = c.assertions.find((a) => !a.passed);
                            return (
                              <li key={c.caseId} className="space-y-0.5 px-2.5 py-1 text-[11px]">
                                <div className="flex items-center gap-2">
                                  {c.passed ? (
                                    <CheckCircle2 className="size-3 shrink-0 text-emerald-600 dark:text-emerald-400" />
                                  ) : (
                                    <XCircle className="size-3 shrink-0 text-destructive" />
                                  )}
                                  <span className="min-w-0 flex-1 truncate font-sans text-foreground">{c.caseName}</span>
                                  <span className="text-muted-foreground">{c.dbCount} DB</span>
                                  <span className="w-12 text-right text-muted-foreground">{formatDurationMs(c.durationMs)}</span>
                                </div>
                                {!c.passed && (firstFail?.message || c.outcome.errorMessage) && (
                                  <div className="pl-5 text-[10px] text-destructive">
                                    {firstFail?.message ?? c.outcome.errorMessage}
                                  </div>
                                )}
                              </li>
                            );
                          })}
                        </ul>
                      )}
                    </li>
                  );
                })}
              </ul>
            </div>
          );
        })}
      </div>
    </div>
  );
}
