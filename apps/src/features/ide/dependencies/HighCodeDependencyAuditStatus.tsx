import { Button } from "@/components/ui/button";
import type {
  DependencyAuditExclusion,
  DependencyAuditSummary,
  DependencySummaryResponse,
} from "@/domain/dependency-graph";
import { cn } from "@/lib/utils";

const TONE_CLASS = {
  muted: "text-muted-foreground",
  warning: "text-warning",
  success: "text-success",
  destructive: "text-destructive",
} as const;

interface Props {
  summary: DependencySummaryResponse;
  auditForDisplay: DependencyAuditSummary | null;
  auditCopy: { tone: keyof typeof TONE_CLASS; headline: string };
  auditDetail: string;
  effectiveStale: boolean;
  staleByRevision: boolean;
  revision: number;
  isLastKnown: boolean;
  hasFindings: boolean;
  scanning: boolean;
  auditError: string | null;
  scanError: string | null;
  showExclusions: boolean;
  excludedCount: number;
  exclusions: readonly DependencyAuditExclusion[];
  onRetryLoadAudit: (auditId: string) => void;
}

export function HighCodeDependencyAuditStatus({
  summary,
  auditForDisplay,
  auditCopy,
  auditDetail,
  effectiveStale,
  staleByRevision,
  revision,
  isLastKnown,
  hasFindings,
  scanning,
  auditError,
  scanError,
  showExclusions,
  excludedCount,
  exclusions,
  onRetryLoadAudit,
}: Props) {
  return (
    <div
      role="status"
      className={cn(
        "rounded-md border border-border/70 bg-muted/20 px-2 py-1.5 text-[10px] leading-snug",
        effectiveStale ? "border-warning/40 bg-warning/10" : "",
      )}
    >
      <div className="flex flex-wrap items-center justify-between gap-1">
        <span className={cn("font-medium", effectiveStale ? "text-warning" : TONE_CLASS[auditCopy.tone])}>
          {effectiveStale ? `Stale result · r${auditForDisplay?.revision ?? summary.revision}` : auditCopy.headline}
        </span>
        {auditForDisplay?.id && auditForDisplay.status !== "scanning" ? (
          <span className="font-mono text-muted-foreground">r{auditForDisplay.revision}</span>
        ) : null}
      </div>
      <p className="mt-0.5 text-muted-foreground">{auditDetail}</p>
      {isLastKnown && hasFindings ? (
        <p className="mt-0.5 text-warning">
          {scanning ? "Previous last known findings are retained while scanning; they are not current scan results." : "Last known findings are retained and labeled; they were not re-verified by this scan."}
        </p>
      ) : null}
      {staleByRevision ? (
        <p className="mt-0.5 text-warning">
          This inventory is for r{summary.revision}; the editor is at r{revision}. Refresh to inspect r{revision}.
        </p>
      ) : null}
      {auditError && !scanError ? (
        <div className="mt-1 flex flex-wrap items-center justify-between gap-1 text-destructive">
          <span>Audit load failed: {auditError}</span>
          {auditForDisplay?.id ? (
            <Button
              type="button"
              size="xs"
              variant="outline"
              className="h-5 px-1.5 text-[10px]"
              onClick={() => {
                if (auditForDisplay.id) onRetryLoadAudit(auditForDisplay.id);
              }}
            >
              Retry
            </Button>
          ) : null}
        </div>
      ) : null}
      {showExclusions ? (
        <details className="mt-1 rounded border border-border bg-muted/20 p-1.5">
          <summary className="cursor-pointer text-foreground">Excluded from scan ({excludedCount})</summary>
          <div className="mt-1 max-h-24 space-y-0.5 overflow-y-auto pr-1 text-muted-foreground">
            {exclusions.slice(0, 20).map((e) => (
              <div key={`${e.ecosystem}:${e.name}@${e.version}:${e.reason}`} className="break-words">
                <span className="font-mono text-foreground">{e.name}{e.version ? `@${e.version}` : ""}</span> — {e.reason}
              </div>
            ))}
            {excludedCount > exclusions.length ? (
              <div>…and {excludedCount - exclusions.length} more excluded. Excluded coordinates are never sent.</div>
            ) : null}
          </div>
        </details>
      ) : null}
    </div>
  );
}
