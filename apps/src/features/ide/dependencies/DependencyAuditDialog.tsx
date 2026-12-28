import { ChevronLeft, ChevronRight, ShieldAlert } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Skeleton } from "@/components/ui/skeleton";
import type { DependencyAuditPreview, DependencyAuditScopeApproval } from "@/domain/dependency-graph";

interface Props {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  revision: number;
  preview: DependencyAuditPreview | null;
  loading: boolean;
  error: string | null;
  page: number;
  scanning: boolean;
  onPageChange: (page: number) => void;
  onRetryPreview: () => void;
  onConfirm: (approval: DependencyAuditScopeApproval) => void;
  onCancel: () => void;
}

const EXCLUSIONS_SHOWN = 40;

export function DependencyAuditDialog({
  open,
  onOpenChange,
  revision,
  preview,
  loading,
  error,
  page,
  scanning,
  onPageChange,
  onRetryPreview,
  onConfirm,
  onCancel,
}: Props) {
  const eligible = preview?.eligible ?? 0;
  const coordinates = preview?.coordinates ?? [];
  const exclusions = preview?.exclusions ?? [];
  const excludedCount = preview?.excludedCount ?? 0;
  const canScan = Boolean(preview) && eligible > 0 && !loading && !error && !scanning;
  const start = eligible > 0 && coordinates.length > 0 ? ((preview?.page ?? page) - 1) * (preview?.pageSize ?? 50) + 1 : 0;
  const end = start > 0 ? start + coordinates.length - 1 : 0;
  const shownExclusions = exclusions.slice(0, EXCLUSIONS_SHOWN);
  const moreExclusions = Math.max(0, excludedCount - shownExclusions.length);

  const confirm = () => {
    if (!preview || !canScan) return;
    onConfirm({
      scope: preview.scope,
      eligibleCount: preview.eligible,
      scopeDigest: preview.scopeDigest,
    });
  };

  return (
    <Dialog open={open} onOpenChange={(next) => { if (!scanning) onOpenChange(next); }}>
      <DialogContent className="max-w-md gap-3 rounded-lg p-4">
        <DialogHeader className="space-y-1">
          <DialogTitle className="flex items-center gap-2 text-sm">
            <ShieldAlert className="size-4 text-warning" /> Scan vulnerabilities in r{revision}
          </DialogTitle>
          <DialogDescription className="text-xs leading-relaxed text-muted-foreground">
            Send the selected public package names and versions to OSV (api.osv.dev). Source files and credentials are not sent.
          </DialogDescription>
        </DialogHeader>

        {loading && !preview ? (
          <div role="status" aria-busy="true" className="space-y-2 py-1">
            <span className="sr-only">Loading disclosure preview...</span>
            <Skeleton className="h-4 w-40" />
            <Skeleton className="h-16 w-full rounded-md" />
            <Skeleton className="h-20 w-full rounded-md" />
          </div>
        ) : error ? (
          <div role="alert" className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/10 p-2.5 text-xs text-destructive">
            <span>Could not load disclosure preview: {error}</span>
            <Button type="button" size="xs" variant="outline" onClick={onRetryPreview}>Retry</Button>
          </div>
        ) : preview ? (
          <div className="space-y-2 text-xs">
            <div className="rounded-md border border-border bg-muted/25 px-2.5 py-2">
              <div className="flex items-center justify-between gap-2">
                <span className="font-medium">Destination</span>
                <span className="font-mono text-[11px]">{preview.destination || "api.osv.dev"}</span>
              </div>
              <div className="mt-1 flex items-center justify-between gap-2 text-muted-foreground">
                <span>Reviewed snapshot</span>
                <span className="font-mono text-[11px]">r{preview.revision} · all eligible</span>
              </div>
              <div className="mt-0.5 flex items-center justify-between gap-2 text-muted-foreground">
                <span>Eligible coordinates</span>
                <span className="font-mono tabular-nums">{eligible}</span>
              </div>
              <div className="mt-0.5 flex items-center justify-between gap-2 text-muted-foreground">
                <span>Excluded from scan</span>
                <span className="font-mono tabular-nums">{excludedCount}</span>
              </div>
            </div>

            {eligible > 0 ? (
              <div>
                <div className="mb-1 flex items-center justify-between gap-2">
                  <p className="text-[11px] font-medium text-muted-foreground">Public coordinates to send</p>
                  <span className="font-mono text-[10px] text-muted-foreground">
                    {start}–{end} of {eligible}
                  </span>
                </div>
                <div className="max-h-36 overflow-y-auto rounded-md border border-border bg-background/60 p-1.5 font-mono text-[10px] leading-relaxed">
                  {coordinates.map((c) => (
                    <div key={`${c.ecosystem}:${c.name}@${c.version}`} className="truncate" title={`${c.ecosystem}:${c.name}@${c.version}`}>
                      {c.ecosystem}:{c.name}@{c.version}
                    </div>
                  ))}
                </div>
                {(preview.page > 1 || preview.hasMore) ? (
                  <div className="mt-1.5 flex items-center justify-between gap-2">
                    <Button
                      type="button"
                      size="xs"
                      variant="outline"
                      className="h-6 gap-1 px-1.5 text-[10px]"
                      disabled={preview.page <= 1 || loading}
                      onClick={() => onPageChange(preview.page - 1)}
                    >
                      <ChevronLeft className="size-3" /> Previous
                    </Button>
                    <span className="font-mono text-[10px] text-muted-foreground">{loading ? "Loading..." : `Page ${preview.page}`}</span>
                    <Button
                      type="button"
                      size="xs"
                      variant="outline"
                      className="h-6 gap-1 px-1.5 text-[10px]"
                      disabled={!preview.hasMore || loading || !preview.nextCursor}
                      onClick={() => onPageChange(Number(preview.nextCursor) || preview.page + 1)}
                    >
                      Next <ChevronRight className="size-3" />
                    </Button>
                  </div>
                ) : null}
              </div>
            ) : (
              <p className="rounded-md border border-warning/40 bg-warning/10 px-2.5 py-2 text-[11px] text-warning">
                No resolved public registry coordinates are eligible for OSV scanning in this selection.
              </p>
            )}

            {excludedCount > 0 ? (
              <div>
                <p className="mb-1 text-[11px] font-medium text-muted-foreground">
                  Not sent (exclusions {shownExclusions.length > 0 ? `1–${shownExclusions.length}` : "0"} of {excludedCount})
                </p>
                <div className="max-h-24 overflow-y-auto rounded-md border border-border bg-background/60 p-1.5 text-[10px] leading-relaxed">
                  {shownExclusions.map((e) => (
                    <div key={`${e.ecosystem}:${e.name}@${e.version}:${e.reason}`} className="truncate" title={`${e.name}@${e.version}: ${e.reason}`}>
                      <span className="font-mono">{e.name}{e.version ? `@${e.version}` : ""}</span>
                      <span className="text-muted-foreground"> — {e.reason}</span>
                    </div>
                  ))}
                </div>
                {moreExclusions > 0 ? (
                  <p className="mt-1 text-[10px] leading-snug text-muted-foreground">
                    {moreExclusions} more exclusion{moreExclusions === 1 ? "" : "s"} not listed here{preview.exclusionsTruncated ? " (list capped at 100 on the server)" : ""}. Excluded coordinates are never sent.
                  </p>
                ) : null}
              </div>
            ) : null}

            <p className="text-[10px] leading-snug text-muted-foreground">
              Approval is bound to you, this project, r{preview.revision} snapshot, its evidence, and these exact coordinates. Changes require a new review.
            </p>
          </div>
        ) : null}

        <DialogFooter className="gap-2">
          <Button type="button" size="sm" variant="outline" className="h-7 text-xs" disabled={scanning} onClick={onCancel}>
            Cancel
          </Button>
          <Button type="button" size="sm" className="h-7 text-xs" disabled={!canScan} onClick={confirm}>
            {scanning ? "Scanning vulnerabilities..." : "Scan"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
