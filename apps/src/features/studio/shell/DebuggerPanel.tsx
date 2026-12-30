import { useState } from "react";
import { Activity, Clock, Database, Play, ScrollText, SlidersHorizontal, Square, TriangleAlert } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { isFlowElement, isUiElement, type ExposedServiceElement, type FlowElement, type ServiceOperation, type UiElement } from "@/domain/model";
import { classifyDuration, formatDurationMs, type SpanKind } from "@/domain/profiler";
import type { Project } from "@/domain/project";
import type { RunLevel } from "@/domain/run";
import { needsInputPrompt } from "@/domain/run-inputs";
import { cn } from "@/lib/utils";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { startRun, stopRun } from "../debug";

const LEVEL_STYLE: Record<RunLevel, string> = {
  step: "text-muted-foreground",
  info: "text-foreground/80",
  log: "font-medium text-sky-700 dark:text-sky-300",
  http: "text-violet-700 dark:text-violet-300",
  error: "font-medium text-destructive",
  response: "font-medium text-emerald-700 dark:text-emerald-300",
};

const LEVEL_TAG: Record<RunLevel, string> = { step: "step", info: "info", log: "log", http: "http", error: "error", response: "response" };

const KIND_BADGE: Record<SpanKind, { label: string; badge: string; bar: string }> = {
  handler: { label: "HANDLER", badge: "bg-blue-500/15 text-blue-700 dark:text-blue-300", bar: "bg-blue-500/70" },
  auth: { label: "AUTH", badge: "bg-amber-500/15 text-amber-700 dark:text-amber-300", bar: "bg-amber-500/70" },
  serverAction: { label: "LOGIC", badge: "bg-violet-500/15 text-violet-700 dark:text-violet-300", bar: "bg-violet-500/70" },
  workflow: { label: "WORKFLOW", badge: "bg-teal-500/15 text-teal-700 dark:text-teal-300", bar: "bg-teal-500/70" },
  repositoryAction: { label: "REPO", badge: "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300", bar: "bg-emerald-500/70" },
  clientAction: { label: "CLIENT", badge: "bg-sky-500/15 text-sky-700 dark:text-sky-300", bar: "bg-sky-500/70" },
  externalService: { label: "SERVICE", badge: "bg-orange-500/15 text-orange-700 dark:text-orange-300", bar: "bg-orange-500/70" },
  db: { label: "DB", badge: "bg-emerald-500/20 text-emerald-700 dark:text-emerald-300", bar: "bg-emerald-500" },
  http: { label: "HTTP", badge: "bg-violet-500/20 text-violet-700 dark:text-violet-300", bar: "bg-violet-500" },
  crypto: { label: "CRYPTO", badge: "bg-cyan-500/20 text-cyan-700 dark:text-cyan-300", bar: "bg-cyan-500" },
  loop: { label: "LOOP", badge: "bg-amber-500/20 text-amber-700 dark:text-amber-300", bar: "bg-amber-500/80" },
  node: { label: "NODE", badge: "bg-muted text-muted-foreground", bar: "bg-muted-foreground/50" },
};

/**
 * What a run writes: each step, the Log Message nodes, the calls it makes and what they answer,
 * plus an industry-standard Trace Waterfall with per-node ms timing, slow query alerts, and bottleneck findings.
 */
export function DebuggerPanel({ project, showRun = false }: { project: Project; showRun?: boolean }) {
  const lines = useStudioStore((state) => state.debugLines);
  const trace = useStudioStore((state) => state.debugTrace);
  const running = useStudioStore((state) => state.debugRunning);
  const activeId = useStudioStore((state) => state.activeId);
  const lastRunRequest = useStudioStore((state) => state.lastRunRequest);
  const active = project.elements.find((element) => element.id === activeId);
  const runnable = isFlowElement(active) || isUiElement(active) ? active : null;
  const [view, setView] = useState<"logs" | "waterfall">("logs");
  const [highlightedSpanId, setHighlightedSpanId] = useState<string | null>(null);

  const lastRunTarget = (() => {
    if (!lastRunRequest || lastRunRequest.projectId !== project.id) return null;
    const target = project.elements.find(
      (element): element is FlowElement | UiElement =>
        element.id === lastRunRequest.actionId && (isFlowElement(element) || isUiElement(element)),
    );
    if (!target) return null;
    let handlerContext: { service: ExposedServiceElement; operation: ServiceOperation } | undefined;
    if (lastRunRequest.handlerContext) {
      const service = project.elements.find(
        (element): element is ExposedServiceElement =>
          element.kind === "exposedService" && element.id === lastRunRequest.handlerContext?.serviceId,
      );
      const operation = service?.operations.find(
        (entry) => entry.id === lastRunRequest.handlerContext?.operationId,
      );
      if (service && operation) handlerContext = { service, operation };
    }
    if (!needsInputPrompt(project, target, handlerContext)) return null;
    return { target, operationId: lastRunRequest.operationId, handlerContext };
  })();

  const criticalCount = trace?.findings.filter((f) => f.severity === "critical").length ?? 0;
  const warnCount = trace?.findings.length ?? 0;

  return (
    <div className="flex h-full min-h-0 flex-col gap-2">
      <div className="flex flex-wrap items-center gap-1.5 border-b pb-1.5">
        {showRun && (
          <div className="mr-1">
            {running ? (
              <Button size="xs" variant="outline" onClick={stopRun}>
                <Square className="size-3.5" /> Stop
              </Button>
            ) : (
              <Button size="xs" disabled={!runnable} onClick={() => runnable && void startRun(project, runnable)}>
                <Play className="size-3.5" /> {runnable ? `Run ${runnable.name}` : "Run"}
              </Button>
            )}
          </div>
        )}
        {!running && lastRunTarget && (
          <Button
            size="xs"
            variant="outline"
            onClick={() =>
              void startRun(
                project,
                lastRunTarget.target,
                lastRunTarget.operationId,
                lastRunTarget.handlerContext,
              )
            }
          >
            <SlidersHorizontal className="size-3.5" /> Inputs &amp; Re-run
          </Button>
        )}
        <div className="inline-flex rounded-md border bg-muted/30 p-0.5" role="tablist" aria-label="Debugger view">
          <button
            type="button"
            role="tab"
            aria-selected={view === "logs"}
            onClick={() => setView("logs")}
            className={cn(
              "inline-flex items-center gap-1.5 rounded px-2.5 py-1 text-xs font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
              view === "logs" ? "bg-background text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground",
            )}
          >
            <ScrollText className="size-3.5" />
            <span>Logs</span>
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={view === "waterfall"}
            onClick={() => setView("waterfall")}
            className={cn(
              "inline-flex items-center gap-1.5 rounded px-2.5 py-1 text-xs font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
              view === "waterfall" ? "bg-background text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground",
            )}
          >
            <Activity className="size-3.5" />
            <span>Trace Waterfall</span>
          </button>
        </div>

        {trace && (
          <div className="ml-auto flex flex-wrap items-center gap-1.5 font-mono text-[11px]">
            <span className="inline-flex items-center gap-1 rounded border bg-muted/30 px-2 py-0.5 text-foreground">
              <Clock className="size-3 text-muted-foreground" />
              {formatDurationMs(trace.totalMs)}
            </span>
            <span className="inline-flex items-center gap-1 rounded border bg-muted/30 px-2 py-0.5 text-muted-foreground">
              <Database className="size-3" />
              {trace.summary.dbCount} DB ({formatDurationMs(trace.summary.dbMs)})
            </span>
            {warnCount > 0 && (
              <button
                type="button"
                onClick={() => setView("waterfall")}
                className={cn(
                  "inline-flex items-center gap-1 rounded border px-2 py-0.5 font-sans text-[11px] font-medium transition-colors",
                  criticalCount > 0
                    ? "border-destructive/40 bg-destructive/10 text-destructive hover:bg-destructive/20"
                    : "border-amber-500/40 bg-amber-500/10 text-amber-700 hover:bg-amber-500/20 dark:text-amber-300",
                )}
              >
                <TriangleAlert className="size-3" />
                {warnCount} {warnCount === 1 ? "finding" : "findings"}
              </button>
            )}
          </div>
        )}
      </div>

      {view === "logs" ? (
        lines.length === 0 ? (
          <p className="p-1 text-muted-foreground">Nothing has run yet. Press Run on a flow, and what a Log Message node writes, and each call, shows here.</p>
        ) : (
          <ol className="min-h-0 flex-1 overflow-y-auto font-mono text-xs" aria-label="Run log">
            {lines.map((line, index) => (
              <li key={index} className={cn("py-0.5", LEVEL_STYLE[line.level])} style={{ paddingLeft: `${line.depth * 16}px` }}>
                <div className="flex items-baseline gap-2">
                  <span className="inline-block w-10 shrink-0 text-[10px] uppercase opacity-60">{line.severity ?? LEVEL_TAG[line.level]}</span>
                  <span className="min-w-0 flex-1">{line.text}</span>
                  {line.durationMs !== undefined && (
                    <span
                      className={cn(
                        "shrink-0 rounded px-1.5 py-0.2 text-[10px] font-medium",
                        line.slow === "critical"
                          ? "bg-destructive/15 text-destructive"
                          : line.slow === "warn"
                            ? "bg-amber-500/15 text-amber-700 dark:text-amber-300"
                            : "text-muted-foreground",
                      )}
                    >
                      {line.slow ? `SLOW · ${formatDurationMs(line.durationMs)}` : formatDurationMs(line.durationMs)}
                    </span>
                  )}
                </div>
                {line.detail && <pre className="mt-0.5 ml-12 overflow-x-auto rounded border bg-muted/40 p-2 text-[11px] whitespace-pre-wrap text-foreground/80">{line.detail}</pre>}
              </li>
            ))}
          </ol>
        )
      ) : !trace ? (
        <p className="p-1 text-muted-foreground">
          {running ? "Collecting trace spans..." : "Nothing has run yet. Run any Handler, Server Action, or Repository Action to inspect its execution waterfall."}
        </p>
      ) : (
        <div className="min-h-0 flex-1 space-y-2 overflow-y-auto pr-1">
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1 border-b px-1 pb-2 font-mono text-[11px] text-muted-foreground">
            <span>
              Total <strong className="font-semibold text-foreground">{formatDurationMs(trace.totalMs)}</strong>
            </span>
            <span>
              DB <strong className="font-semibold text-foreground">{trace.summary.dbCount}</strong> ({formatDurationMs(trace.summary.dbMs)}, {trace.summary.dbPct}%)
            </span>
            <span>
              Crypto <strong className="font-semibold text-foreground">{formatDurationMs(trace.summary.cryptoMs)}</strong>
            </span>
            <span>
              HTTP <strong className="font-semibold text-foreground">{formatDurationMs(trace.summary.httpMs)}</strong>
            </span>
            <span>
              Steps <strong className="font-semibold text-foreground">{trace.summary.stepCount}</strong>
            </span>
          </div>

          {trace.findings.length > 0 && (
            <div className="divide-y rounded-md border bg-card" aria-label="Performance findings">
              {trace.findings.map((finding, idx) => {
                const tag =
                  finding.kind === "bottleneck"
                    ? "BOTTLENECK"
                    : finding.kind === "n_plus_one"
                      ? "N+1"
                      : finding.kind === "hot_loop"
                        ? "HOT LOOP"
                        : "SLOW QUERY";
                const metric =
                  finding.durationMs !== undefined
                    ? formatDurationMs(finding.durationMs)
                    : finding.count !== undefined
                      ? `×${finding.count}`
                      : null;
                return (
                  <Tooltip key={`${finding.kind}-${idx}`}>
                    <TooltipTrigger asChild>
                      <button
                        type="button"
                        onClick={() => {
                          if (!finding.spanId) return;
                          setHighlightedSpanId((prev) => (prev === finding.spanId ? null : finding.spanId ?? null));
                        }}
                        className={cn(
                          "flex w-full items-center gap-2 border-l-2 px-2.5 py-1.5 text-left text-xs transition-colors hover:bg-muted/40 focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring",
                          finding.severity === "critical" ? "border-l-destructive" : "border-l-amber-500",
                          finding.spanId && highlightedSpanId === finding.spanId && "bg-muted/50",
                        )}
                      >
                        <span
                          className={cn(
                            "size-1.5 shrink-0 rounded-full",
                            finding.severity === "critical" ? "bg-destructive" : "bg-amber-500",
                          )}
                          aria-hidden="true"
                        />
                        <span className="shrink-0 font-mono text-[10px] font-medium text-muted-foreground">{tag}</span>
                        <span className="min-w-0 flex-1 truncate font-medium text-foreground">{finding.title}</span>
                        {metric && <span className="shrink-0 font-mono text-[11px] text-muted-foreground">{metric}</span>}
                      </button>
                    </TooltipTrigger>
                    <TooltipContent className="max-w-xs">{finding.detail}</TooltipContent>
                  </Tooltip>
                );
              })}
            </div>
          )}

          <div className="overflow-hidden rounded-md border">
            <div className="grid grid-cols-[minmax(180px,1.5fr)_minmax(120px,1.2fr)_72px_52px] items-center gap-2 border-b bg-muted/30 px-2.5 py-1.5 text-[11px] font-medium text-muted-foreground">
              <span>Span</span>
              <span>Timeline</span>
              <span className="text-right">Duration</span>
              <span className="text-right">Share</span>
            </div>
            <ul className="divide-y font-mono text-xs">
              {trace.spans.map((span) => {
                const total = Math.max(trace.totalMs, 0.01);
                const effectiveMs = span.kind === "db" ? Math.max(span.durationMs, span.dbMs ?? 0) : span.durationMs;
                const leftPct = Math.min(98, Math.max(0, (span.startMs / total) * 100));
                const widthPct = Math.min(100 - leftPct, Math.max(2, (effectiveMs / total) * 100));
                const sharePct = Math.min(100, Math.round((effectiveMs / total) * 100));
                const style = KIND_BADGE[span.kind];
                const sev = span.kind === "db" ? classifyDuration(effectiveMs) : "fast";
                const isBottleneck = trace.bottleneckSpanId === span.id;
                const isHighlighted = highlightedSpanId === span.id;
                const barClass =
                  span.status === "error" || sev === "critical"
                    ? "bg-destructive"
                    : sev === "warn" || isBottleneck
                      ? "bg-amber-500"
                      : style.bar;

                return (
                  <li
                    key={span.id}
                    className={cn(
                      "grid grid-cols-[minmax(180px,1.5fr)_minmax(120px,1.2fr)_72px_52px] items-center gap-2 border-l-2 border-l-transparent px-2.5 py-1 hover:bg-muted/20",
                      span.status === "error" && "border-l-destructive",
                      span.status !== "error" && (isBottleneck || sev === "warn") && "border-l-amber-500",
                      isHighlighted && "bg-accent/50",
                    )}
                  >
                    <div className="flex min-w-0 items-center gap-1.5" style={{ paddingLeft: `${Math.min(span.depth, 6) * 12}px` }}>
                      <span className={cn("shrink-0 rounded px-1 py-0.5 text-[9px] font-semibold", style.badge)}>{style.label}</span>
                      <span className={cn("truncate font-sans text-xs font-medium", span.status === "error" && "text-destructive")} title={span.detail || span.name}>
                        {span.name}
                      </span>
                      {span.status === "error" && (
                        <span className="shrink-0 rounded bg-destructive/15 px-1 py-0.2 text-[9px] font-medium text-destructive">Err</span>
                      )}
                      {sev === "warn" || sev === "critical" ? (
                        <span className="shrink-0 rounded bg-amber-500/15 px-1 py-0.2 text-[9px] font-medium text-amber-700 dark:text-amber-300">Slow</span>
                      ) : isBottleneck ? (
                        <span className="shrink-0 rounded bg-amber-500/15 px-1 py-0.2 text-[9px] font-medium text-amber-700 dark:text-amber-300">Peak</span>
                      ) : null}
                      {span.iterations !== undefined && (
                        <span className="shrink-0 text-[10px] text-muted-foreground">×{span.iterations}</span>
                      )}
                    </div>
                    <div className="relative h-1.5 w-full overflow-hidden rounded-sm bg-muted/40">
                      <div
                        className={cn("absolute top-0 bottom-0 rounded-sm", barClass)}
                        style={{ left: `${leftPct}%`, width: `${widthPct}%` }}
                      />
                    </div>
                    <span
                      className={cn(
                        "text-right text-[11px]",
                        sev === "critical"
                          ? "font-semibold text-destructive"
                          : sev === "warn" || isBottleneck
                            ? "font-semibold text-amber-700 dark:text-amber-300"
                            : "text-foreground/85",
                      )}
                    >
                      {formatDurationMs(effectiveMs)}
                    </span>
                    <span className="text-right text-[11px] text-muted-foreground">{sharePct}%</span>
                  </li>
                );
              })}
            </ul>
          </div>
        </div>
      )}
    </div>
  );
}
