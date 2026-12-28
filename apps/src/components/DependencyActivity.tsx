import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Check, ChevronDown, ChevronRight, Copy, Loader2, RefreshCw, RotateCw } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useVisibilityPoll } from "@/lib/use-visibility-poll";
import {
  actionLabel,
  elapsedLabel,
  formatOperationLogs,
  isActiveOperation,
  operationStatusLabel,
  phaseLabel,
  type DependencyKind,
  type DependencyOperation,
} from "@/domain/dependencies";
import { selectOperationsForKind, useDependenciesStore } from "@/store/dependencies-store";

function copyTextFallback(text: string): boolean {
  try {
    if (typeof document === "undefined") return false;
    const mount = document.querySelector('[role="dialog"]') ?? document.body;
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.setAttribute("readonly", "");
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    ta.style.pointerEvents = "none";
    mount.appendChild(ta);
    ta.focus({ preventScroll: true });
    ta.select();
    ta.setSelectionRange(0, text.length);
    const ok = document.execCommand("copy");
    mount.removeChild(ta);
    return ok;
  } catch {
    return false;
  }
}

function OperationRow({
  op,
  itemName,
  expanded,
  onToggle,
}: {
  op: DependencyOperation;
  itemName: string;
  expanded: boolean;
  onToggle: () => void;
}) {
  const retryOperation = useDependenciesStore((s) => s.retryOperation);
  const pollOperation = useDependenciesStore((s) => s.pollOperation);
  const actionPending = useDependenciesStore((s) => s.actionPending);
  const [copied, setCopied] = useState(false);
  const [copyError, setCopyError] = useState<string | null>(null);
  const logRef = useRef<HTMLPreElement>(null);
  const atBottomRef = useRef(true);

  const active = isActiveOperation(op);
  const logs = useMemo(() => formatOperationLogs(op), [op]);
  const canRetry = !active && op.status !== "succeeded" && op.retryable;

  const lastEventSequence = op.events?.reduce((max, event) => Math.max(max, event.sequence), 0) ?? 0;
  const eventsIncomplete = !op.events || lastEventSequence < op.latestSequence;
  useEffect(() => {
    if (!expanded || !eventsIncomplete) return;
    const ac = new AbortController();
    void pollOperation(op.id, ac.signal);
    return () => ac.abort();
  }, [eventsIncomplete, expanded, op.id, pollOperation]);

  useEffect(() => {
    const el = logRef.current;
    if (!el || !expanded) return;
    if (atBottomRef.current) {
      el.scrollTop = el.scrollHeight;
    }
  }, [logs, expanded]);

  async function handleCopy() {
    setCopyError(null);
    let latest = useDependenciesStore.getState().operations[op.id] ?? op;
    const latestLastSequence = latest.events?.reduce((max, event) => Math.max(max, event.sequence), 0) ?? 0;
    if (!latest.events?.length || latestLastSequence < latest.latestSequence) {
      await pollOperation(op.id);
      latest = useDependenciesStore.getState().operations[op.id] ?? latest;
    }
    const text = formatOperationLogs(latest) || "No log output recorded.";
    try {
      if (typeof window !== "undefined" && window.isSecureContext && navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(text);
      } else if (!copyTextFallback(text)) {
        throw new Error("execCommand failed");
      }
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      setCopyError("Could not access clipboard. Select the log text and copy it manually.");
    }
  }

  const bytesTotal = op.bytesTotal ?? 0;
  const bytesDone = op.bytesDone ?? 0;
  const measured = bytesTotal > 0;
  const percent = measured ? Math.min(100, Math.max(0, Math.round((bytesDone / bytesTotal) * 100))) : 0;

  return (
    <div
      className="rounded-md border border-border bg-card text-xs"
      data-operation-id={op.id}
    >
      <div className="flex flex-wrap items-start justify-between gap-2 p-2.5">
        <div className="min-w-0 flex-1 space-y-1">
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="font-medium text-foreground">{itemName || op.targetId}</span>
            <span className="text-muted-foreground">{actionLabel(op.action)}</span>
            <span
              className={
                op.status === "succeeded"
                  ? "rounded-full bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-medium text-emerald-700 dark:text-emerald-300"
                  : op.status === "failed" || op.status === "blocked"
                    ? "rounded-full bg-destructive/15 px-1.5 py-0.5 text-[10px] font-medium text-destructive"
                    : "rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground"
              }
            >
              {operationStatusLabel(op)}
            </span>
            {active && <Loader2 className="size-3 animate-spin text-muted-foreground" aria-hidden="true" />}
          </div>
          <div role="status" aria-live="polite" className="text-[11px] text-muted-foreground">
            {active
              ? `${phaseLabel(op.phase)} · ${elapsedLabel(op)}`
              : op.status === "succeeded"
                ? `Completed in ${elapsedLabel(op)}`
                : op.error
                  ? `${op.error.code} · ${op.error.message}`
                  : `${operationStatusLabel(op)} · ${elapsedLabel(op)}`}
          </div>
          {active && (
            <div className="space-y-1">
              {measured ? (
                <div
                  role="progressbar"
                  aria-label="Download progress"
                  aria-valuemin={0}
                  aria-valuemax={bytesTotal}
                  aria-valuenow={bytesDone}
                  className="h-1.5 w-full overflow-hidden rounded-full bg-muted"
                >
                  <div className="h-full rounded-full bg-primary transition-[width]" style={{ width: `${percent}%` }} />
                </div>
              ) : null}
              <p className="text-[10px] text-muted-foreground">
                {measured
                  ? `${bytesDone} / ${bytesTotal} bytes (${percent}%)`
                  : "No byte total reported for this stage."}
              </p>
            </div>
          )}
          {op.error && (
            <div role="alert" className="rounded border border-destructive/30 bg-destructive/10 px-2 py-1.5 text-[11px] text-destructive">
              <p className="font-medium">{op.error.message}</p>
              {op.error.remediation && <p className="mt-0.5 opacity-90">{op.error.remediation}</p>}
            </div>
          )}
          <p className="truncate font-mono text-[10px] text-muted-foreground">
            {op.id} · {op.os}/{op.arch}
            {op.resolvedVersion || op.requestedVersion ? ` · ${op.resolvedVersion ?? op.requestedVersion}` : ""}
            {op.resolvedProfiles?.length ? ` · profiles: ${op.resolvedProfiles.join(", ")}` : ""}
            {op.previousOperationId ? ` · retry of ${op.previousOperationId}` : ""}
          </p>
        </div>
        <div className="flex shrink-0 items-center gap-1">
          {canRetry && (
            <Button
              type="button"
              size="xs"
              variant="outline"
              disabled={actionPending}
              onClick={() => void retryOperation(op.id)}
            >
              <RotateCw className="size-3.5" /> Retry
            </Button>
          )}
          <Button
            type="button"
            size="xs"
            variant="ghost"
            onClick={onToggle}
            aria-expanded={expanded}
            aria-label={`${expanded ? "Hide" : "Show"} logs for ${op.id}`}
          >
            {expanded ? <ChevronDown className="size-3.5" /> : <ChevronRight className="size-3.5" />}
            Logs
          </Button>
        </div>
      </div>
      {expanded && (
        <div className="space-y-2 border-t border-border p-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-[11px] text-muted-foreground">
              Operation log{op.logsTruncated ? " (truncated to 64 KiB)" : ""}
            </span>
            <Button
              type="button"
              size="xs"
              variant="ghost"
              onClick={() => void handleCopy()}
              aria-label={copied ? "Copied operation logs" : "Copy operation logs"}
            >
              {copied ? <Check className="size-3.5 text-primary" /> : <Copy className="size-3.5" />}
              {copied ? "Copied" : "Copy logs"}
            </Button>
          </div>
          {copyError && (
            <p role="alert" className="text-[11px] text-destructive">
              {copyError}
            </p>
          )}
          <pre
            ref={logRef}
            aria-label="Operation log output"
            aria-live="off"
            onScroll={(event) => {
              const el = event.currentTarget;
              atBottomRef.current = el.scrollTop + el.clientHeight >= el.scrollHeight - 8;
            }}
            className="max-h-44 overflow-auto whitespace-pre-wrap break-words rounded bg-muted/40 p-2 font-mono text-[10px] leading-relaxed text-foreground"
          >
            {logs || (active ? "Waiting for stage output..." : "No log output recorded.")}
          </pre>
        </div>
      )}
    </div>
  );
}

export function DependencyActivity({
  kind,
  itemNames,
}: {
  kind: DependencyKind;
  itemNames: Record<string, string>;
}) {
  const operationsMap = useDependenciesStore((s) => s.operations);
  const operationOrder = useDependenciesStore((s) => s.operationOrder);
  const operationsLoaded = useDependenciesStore((s) => s.operationsLoaded);
  const operationsLoading = useDependenciesStore((s) => s.operationsLoading);
  const operationsError = useDependenciesStore((s) => s.operationsError);
  const loadOperations = useDependenciesStore((s) => s.loadOperations);
  const pollOperation = useDependenciesStore((s) => s.pollOperation);
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(new Set());
  const autoExpandedRef = useRef<Set<string>>(new Set());

  const operations = useMemo(() => {
    const state = { operations: operationsMap, operationOrder };
    return selectOperationsForKind(state, kind);
  }, [operationsMap, operationOrder, kind]);

  const activeIds = useMemo(
    () => operations.filter(isActiveOperation).map((op) => op.id),
    [operations],
  );
  const activeKey = activeIds.join(",");
  const latestOperation = useMemo(
    () => operations.find(isActiveOperation) ?? operations[0],
    [operations],
  );

  useEffect(() => {
    if (!activeKey) return;
    const ids = activeKey.split(",");
    const fresh = ids.filter((id) => !autoExpandedRef.current.has(id));
    if (fresh.length === 0) return;
    for (const id of fresh) autoExpandedRef.current.add(id);
    setExpanded((prev) => {
      const next = new Set(prev);
      for (const id of fresh) next.add(id);
      return next;
    });
  }, [activeKey]);

  useEffect(() => {
    const ac = new AbortController();
    void loadOperations(ac.signal);
    return () => ac.abort();
  }, [loadOperations]);

  const pollActive = useCallback(
    async (signal: AbortSignal) => {
      for (const id of activeIds) {
        await pollOperation(id, signal);
      }
    },
    [activeIds, pollOperation],
  );
  useVisibilityPoll(pollActive, 900, activeIds.length > 0);

  useEffect(() => {
    if (activeIds.length === 0) return;
    const ac = new AbortController();
    for (const id of activeIds) void pollOperation(id, ac.signal);
    return () => ac.abort();
    // Only kick off immediately when the active operation set changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeKey, pollOperation]);

  const toggle = (id: string) =>
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });

  return (
    <section aria-label="Installation Activity" className="space-y-3 rounded-xl border border-border/80 bg-card/60 p-4">
      <div className="flex items-start justify-between gap-3">
        <div className="space-y-0.5">
          <h3 className="text-xs font-semibold text-foreground">Installation Activity</h3>
          <p className="text-[11px] leading-relaxed text-muted-foreground">
            Showing the latest operation only. Earlier history is hidden.
          </p>
        </div>
        <Button
          type="button"
          size="xs"
          variant="outline"
          disabled={operationsLoading}
          onClick={() => {
            const ac = new AbortController();
            void loadOperations(ac.signal);
          }}
        >
          <RefreshCw className={`size-3.5 ${operationsLoading ? "animate-spin" : ""}`} /> Refresh history
        </Button>
      </div>

      {operationsError && (
        <div role="alert" className="flex items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive">
          <span>{operationsError}</span>
          <Button
            type="button"
            size="xs"
            variant="ghost"
            onClick={() => void loadOperations()}
          >
            Retry history
          </Button>
        </div>
      )}

      {operations.length === 0 && !operationsError ? (
        <div className="rounded-lg border border-dashed border-border/80 bg-background/30 px-3 py-2.5 text-xs text-muted-foreground">
          {operationsLoaded || operationsLoading
            ? "No installation activity recorded for this tab yet."
            : "Loading installation activity..."}
        </div>
      ) : latestOperation ? (
        <div className="space-y-2">
          <OperationRow
            key={latestOperation.id}
            op={latestOperation}
            itemName={itemNames[latestOperation.targetId] ?? latestOperation.targetId}
            expanded={expanded.has(latestOperation.id)}
            onToggle={() => toggle(latestOperation.id)}
          />
        </div>
      ) : null}
    </section>
  );
}
