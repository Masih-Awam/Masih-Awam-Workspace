export const SLOW_QUERY_WARN_MS = 250;
export const SLOW_QUERY_CRITICAL_MS = 1000;
export const HOT_LOOP_ITERATIONS = 50;
export const NPLUS1_MIN_REPEATS = 3;

export type DurationSeverity = "fast" | "moderate" | "warn" | "critical";

export function classifyDuration(ms: number): DurationSeverity {
  if (ms >= SLOW_QUERY_CRITICAL_MS) return "critical";
  if (ms >= SLOW_QUERY_WARN_MS) return "warn";
  if (ms >= 100) return "moderate";
  return "fast";
}

export function formatDurationMs(ms: number): string {
  if (!Number.isFinite(ms) || ms < 0) return "0ms";
  if (ms > 0 && ms < 1) return "<1ms";
  if (ms < 1000) return `${Math.round(ms)}ms`;
  return `${(ms / 1000).toFixed(2)}s`;
}

export type SpanKind =
  | "handler"
  | "auth"
  | "serverAction"
  | "workflow"
  | "repositoryAction"
  | "clientAction"
  | "externalService"
  | "db"
  | "http"
  | "crypto"
  | "loop"
  | "node";

export interface TraceSpan {
  id: string;
  parentId: string | null;
  name: string;
  kind: SpanKind;
  actionName: string;
  nodeType?: string;
  depth: number;
  startMs: number;
  durationMs: number;
  selfMs: number;
  dbMs?: number;
  status: "ok" | "error";
  detail?: string;
  signature?: string;
  iterations?: number;
}

export interface TraceFinding {
  kind: "slow_query" | "n_plus_one" | "hot_loop" | "bottleneck";
  severity: "warn" | "critical";
  title: string;
  detail: string;
  spanId?: string;
  durationMs?: number;
  count?: number;
}

export interface TraceSummary {
  dbCount: number;
  dbMs: number;
  dbPct: number;
  httpCount: number;
  httpMs: number;
  cryptoMs: number;
  logicMs: number;
  stepCount: number;
}

export interface TraceReport {
  title: string;
  startedAt: number;
  totalMs: number;
  spans: TraceSpan[];
  summary: TraceSummary;
  findings: TraceFinding[];
  bottleneckSpanId: string | null;
}

function nowMs(): number {
  return typeof performance !== "undefined" && typeof performance.now === "function" ? performance.now() : Date.now();
}

/**
 * Analyzes finalized trace spans for industry-standard performance anomalies:
 * slow queries (>=250ms / >=1000ms), runtime N+1 DB calls, hot loops, and top bottleneck.
 */
export function analyzeTrace(
  spans: readonly TraceSpan[],
  totalMs: number,
): { summary: TraceSummary; findings: TraceFinding[]; bottleneckSpanId: string | null } {
  const safeTotal = Math.max(totalMs, 0.01);
  let dbCount = 0;
  let dbMs = 0;
  let httpCount = 0;
  let httpMs = 0;
  let cryptoMs = 0;
  let stepCount = 0;

  const byId = new Map<string, TraceSpan>();
  for (const s of spans) byId.set(s.id, s);

  const findings: TraceFinding[] = [];
  const dbGroups = new Map<string, { spans: TraceSpan[]; inLoop: boolean }>();

  for (const s of spans) {
    if (s.kind === "db") {
      dbCount += 1;
      const qMs = s.dbMs ?? s.durationMs;
      dbMs += qMs;

      if (qMs >= SLOW_QUERY_WARN_MS) {
        const sev = qMs >= SLOW_QUERY_CRITICAL_MS ? "critical" : "warn";
        findings.push({
          kind: "slow_query",
          severity: sev,
          title: `${sev === "critical" ? "Critical slow" : "Slow"} query in ${s.actionName}.${s.name} (${formatDurationMs(qMs)})`,
          detail: s.detail || s.signature || "Consider adding an index, narrowing WHERE filters, or reducing LIMIT.",
          spanId: s.id,
          durationMs: qMs,
        });
      }

      if (s.signature) {
        let inLoop = false;
        let curParent = s.parentId ? byId.get(s.parentId) : undefined;
        while (curParent) {
          if (curParent.kind === "loop") {
            inLoop = true;
            break;
          }
          curParent = curParent.parentId ? byId.get(curParent.parentId) : undefined;
        }
        const key = `${s.parentId ?? "root"}::${s.signature}`;
        const grp = dbGroups.get(key) ?? { spans: [], inLoop };
        grp.spans.push(s);
        if (inLoop) grp.inLoop = true;
        dbGroups.set(key, grp);
      }
    } else if (s.kind === "http") {
      httpCount += 1;
      httpMs += s.durationMs;
    } else if (s.kind === "crypto") {
      cryptoMs += s.durationMs;
    } else if (s.kind === "loop") {
      const iters = s.iterations ?? 0;
      if (iters >= HOT_LOOP_ITERATIONS) {
        findings.push({
          kind: "hot_loop",
          severity: iters >= 200 ? "critical" : "warn",
          title: `Hot loop in ${s.actionName}.${s.name} (${iters} iterations, ${formatDurationMs(s.durationMs)})`,
          detail: "Large in-memory loops increase latency. Push filtering/aggregation down to SQL or Aggregate.",
          spanId: s.id,
          durationMs: s.durationMs,
          count: iters,
        });
      }
    }

    if (s.kind === "db" || s.kind === "http" || s.kind === "crypto" || s.kind === "node") {
      stepCount += 1;
    }
  }

  for (const [, grp] of dbGroups) {
    const threshold = grp.inLoop ? 2 : NPLUS1_MIN_REPEATS;
    if (grp.spans.length >= threshold) {
      const cumMs = grp.spans.reduce((sum, entry) => sum + (entry.dbMs ?? entry.durationMs), 0);
      const first = grp.spans[0];
      findings.push({
        kind: "n_plus_one",
        severity: grp.spans.length >= 10 || cumMs >= SLOW_QUERY_WARN_MS ? "critical" : "warn",
        title: `Runtime N+1 query detected: ${first.name} ran ${grp.spans.length}x (${formatDurationMs(cumMs)} total)`,
        detail: `Repeated ${first.signature ?? first.name}${grp.inLoop ? " inside a For Each loop" : ""}. Replace with a single Aggregate JOIN or SQL IN/batch query.`,
        spanId: first.id,
        durationMs: cumMs,
        count: grp.spans.length,
      });
    }
  }

  // Top bottleneck among leaf/work spans (excluding root container spans)
  let bottleneckSpanId: string | null = null;
  let maxLeafMs = 0;
  let bottleneckSpan: TraceSpan | undefined;
  for (const s of spans) {
    if (s.kind === "db" || s.kind === "http" || s.kind === "crypto" || s.kind === "node") {
      const w = s.kind === "db" ? (s.dbMs ?? s.durationMs) : s.durationMs;
      if (w > maxLeafMs) {
        maxLeafMs = w;
        bottleneckSpan = s;
      }
    }
  }
  if (bottleneckSpan && totalMs >= 5 && maxLeafMs / safeTotal >= 0.4) {
    bottleneckSpanId = bottleneckSpan.id;
    const pct = Math.round((maxLeafMs / safeTotal) * 100);
    findings.push({
      kind: "bottleneck",
      severity: maxLeafMs >= SLOW_QUERY_CRITICAL_MS ? "critical" : "warn",
      title: `Top bottleneck: ${bottleneckSpan.actionName}.${bottleneckSpan.name} (${pct}% of total time)`,
      detail: `${formatDurationMs(maxLeafMs)} out of ${formatDurationMs(totalMs)} total execution time.`,
      spanId: bottleneckSpan.id,
      durationMs: maxLeafMs,
    });
  }

  const logicMs = Math.max(0, totalMs - dbMs - httpMs - cryptoMs);
  const dbPct = totalMs > 0 ? Math.min(100, Math.round((dbMs / safeTotal) * 100)) : 0;

  return {
    summary: { dbCount, dbMs, dbPct, httpCount, httpMs, cryptoMs, logicMs, stepCount },
    findings,
    bottleneckSpanId,
  };
}

export type StartSpanInput = Omit<TraceSpan, "id" | "startMs" | "durationMs" | "selfMs" | "status">;

/**
 * Collects hierarchical execution spans with millisecond precision for the Studio Trace Waterfall.
 */
export class TraceRecorder {
  private readonly startedAtWall = Date.now();
  private readonly originMs = nowMs();
  private readonly spans: TraceSpan[] = [];
  private readonly byId = new Map<string, TraceSpan>();
  private readonly openIds = new Set<string>();
  private seq = 0;

  startSpan(input: StartSpanInput): string {
    const id = `sp-${++this.seq}`;
    const span: TraceSpan = {
      ...input,
      id,
      startMs: Math.max(0, nowMs() - this.originMs),
      durationMs: 0,
      selfMs: 0,
      status: "ok",
    };
    this.spans.push(span);
    this.byId.set(id, span);
    this.openIds.add(id);
    return id;
  }

  endSpan(
    spanId: string,
    outcome?: { status?: "ok" | "error"; dbMs?: number; detail?: string; iterations?: number },
  ): number {
    const span = this.byId.get(spanId);
    if (!span || !this.openIds.has(spanId)) return span?.durationMs ?? 0;
    this.openIds.delete(spanId);

    const endRel = Math.max(span.startMs, nowMs() - this.originMs);
    span.durationMs = Math.max(0, endRel - span.startMs);
    if (outcome?.status) span.status = outcome.status;
    if (outcome?.dbMs !== undefined) span.dbMs = outcome.dbMs;
    if (outcome?.detail !== undefined) span.detail = outcome.detail;
    if (outcome?.iterations !== undefined) span.iterations = outcome.iterations;

    let childSum = 0;
    for (const s of this.spans) {
      if (s.parentId === spanId) childSum += s.durationMs;
    }
    span.selfMs = Math.max(0, span.durationMs - childSum);
    return span.durationMs;
  }

  finish(title: string): TraceReport {
    for (const openId of [...this.openIds].reverse()) {
      this.endSpan(openId);
    }
    const totalMs = Math.max(
      0,
      nowMs() - this.originMs,
      ...this.spans.map((s) => s.startMs + s.durationMs),
    );
    const { summary, findings, bottleneckSpanId } = analyzeTrace(this.spans, totalMs);
    return {
      title,
      startedAt: this.startedAtWall,
      totalMs,
      spans: this.spans,
      summary,
      findings,
      bottleneckSpanId,
    };
  }
}
