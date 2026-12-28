import { ChevronDown } from "lucide-react";
import { Button } from "@/components/ui/button";
import type {
  DependencyAuditExclusion,
  DependencyAuditSummary,
  DependencySummaryResponse,
} from "@/domain/dependency-graph";

interface Props {
  summary: DependencySummaryResponse;
  auditForDisplay: DependencyAuditSummary | null;
  auditStateLabel: string;
  auditDetail: string;
  effectiveStale: boolean;
  staleByRevision: boolean;
  revision: number;
  isLastKnown: boolean;
  hasFindings: boolean;
  scanning: boolean;
  auditError: string | null;
  showExclusions: boolean;
  excludedCount: number;
  exclusions: readonly DependencyAuditExclusion[];
  onRetryLoadAudit: (auditId: string) => void;
}

export function HighCodeDependencyAuditStatus({
  summary,
  auditForDisplay,
  auditStateLabel,
  auditDetail,
  effectiveStale,
  staleByRevision,
  revision,
  isLastKnown,
  hasFindings,
  scanning,
  auditError,
  showExclusions,
  excludedCount,
  exclusions,
  onRetryLoadAudit,
}: Props) {
  const auditRevision = auditForDisplay?.revision ?? summary.revision;

  return (
    <details className="group rounded-md border border-border/70 bg-muted/15 text-[10px]">
      <summary className="flex cursor-pointer list-none items-center gap-2 px-2 py-1.5 [&::-webkit-details-marker]:hidden">
        <span
          className={`min-w-0 flex-1 truncate font-medium ${effectiveStale ? "text-warning" : "text-foreground"}`}
          title="Scan details"
        >
          {auditStateLabel}
        </span>
        <span className="shrink-0 font-mono text-muted-foreground">
          {staleByRevision ? `r${summary.revision} → r${revision}` : `r${auditRevision}`}
        </span>
        <ChevronDown className="size-3 shrink-0 text-muted-foreground transition-transform group-open:rotate-180" />
      </summary>
      <div className="space-y-1 border-t border-border/60 px-2 py-1.5 leading-snug text-muted-foreground">
        <p className={effectiveStale ? "text-warning" : undefined}>{auditDetail}</p>
        {isLastKnown && hasFindings ? (
          <p className="text-warning">
            {scanning ? "Last known findings retained while scanning." : "Last known findings retained; not re-verified."}
          </p>
        ) : null}
        {staleByRevision ? (
          <p className="text-warning">
            Inventory r{summary.revision} · editor r{revision}. Refresh to update.
          </p>
        ) : null}
        {auditError ? (
          <div className="flex flex-wrap items-center justify-between gap-1 text-destructive">
            <span>{auditError}</span>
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
          <div className="pt-0.5">
            <p className="font-medium text-foreground">Excluded from scan ({excludedCount})</p>
            <div className="mt-1 max-h-24 space-y-0.5 overflow-y-auto pr-1">
              {exclusions.slice(0, 20).map((e) => (
                <div key={`${e.ecosystem}:${e.name}@${e.version}:${e.reason}`} className="break-words">
                  <span className="font-mono text-foreground">{e.name}{e.version ? `@${e.version}` : ""}</span> — {e.reason}
                </div>
              ))}
              {excludedCount > exclusions.length ? (
                <div>…and {excludedCount - exclusions.length} more.</div>
              ) : null}
            </div>
          </div>
        ) : null}
      </div>
    </details>
  );
}
