import { ShieldAlert } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import type { DependencyConsentPreview } from "@/domain/dependency-graph";

interface Props {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  revision: number;
  consent?: DependencyConsentPreview | null;
  scanning: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}

export function DependencyAuditDialog({
  open,
  onOpenChange,
  revision,
  consent,
  scanning,
  onConfirm,
  onCancel,
}: Props) {
  const eligible = consent?.eligible ?? 0;
  const coordinates = consent?.coordinates ?? [];
  const exclusions = consent?.exclusions ?? [];
  const excludedCount = consent?.excludedCount ?? exclusions.length;
  const canScan = eligible > 0 && !scanning;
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

        <div className="space-y-2 text-xs">
          <div className="rounded-md border border-border bg-muted/25 px-2.5 py-2">
            <div className="flex items-center justify-between gap-2">
              <span className="font-medium">Destination</span>
              <span className="font-mono text-[11px]">{consent?.destination ?? "api.osv.dev"}</span>
            </div>
            <div className="mt-1 flex items-center justify-between gap-2 text-muted-foreground">
              <span>Eligible coordinates</span>
              <span className="font-mono tabular-nums">{eligible}</span>
            </div>
            <div className="mt-0.5 flex items-center justify-between gap-2 text-muted-foreground">
              <span>Excluded from scan</span>
              <span className="font-mono tabular-nums">{excludedCount}</span>
            </div>
          </div>

          {coordinates.length > 0 ? (
            <div>
              <p className="mb-1 text-[11px] font-medium text-muted-foreground">Public coordinates to send</p>
              <div className="max-h-36 overflow-y-auto rounded-md border border-border bg-background/60 p-1.5 font-mono text-[10px] leading-relaxed">
                {coordinates.slice(0, 80).map((c) => (
                  <div key={`${c.ecosystem}:${c.name}@${c.version}`} className="truncate" title={`${c.ecosystem}:${c.name}@${c.version}`}>
                    {c.ecosystem}:{c.name}@{c.version}
                  </div>
                ))}
                {eligible > coordinates.length ? (
                  <div className="text-muted-foreground">…and {eligible - coordinates.length} more eligible coordinates</div>
                ) : null}
              </div>
            </div>
          ) : (
            <p className="rounded-md border border-warning/40 bg-warning/10 px-2.5 py-2 text-[11px] text-warning">
              No resolved public registry coordinates are eligible for OSV scanning in this selection.
            </p>
          )}

          {exclusions.length > 0 ? (
            <div>
              <p className="mb-1 text-[11px] font-medium text-muted-foreground">Not sent (exclusions)</p>
              <div className="max-h-24 overflow-y-auto rounded-md border border-border bg-background/60 p-1.5 text-[10px] leading-relaxed">
                {exclusions.slice(0, 40).map((e) => (
                  <div key={`${e.ecosystem}:${e.name}@${e.version}:${e.reason}`} className="truncate" title={`${e.name}@${e.version}: ${e.reason}`}>
                    <span className="font-mono">{e.name}{e.version ? `@${e.version}` : ""}</span>
                    <span className="text-muted-foreground"> — {e.reason}</span>
                  </div>
                ))}
                {excludedCount > exclusions.length ? (
                  <div className="text-muted-foreground">…and {excludedCount - exclusions.length} more exclusions</div>
                ) : null}
              </div>
            </div>
          ) : null}
        </div>

        <DialogFooter className="gap-2">
          <Button type="button" size="sm" variant="outline" className="h-7 text-xs" disabled={scanning} onClick={onCancel}>
            Cancel
          </Button>
          <Button type="button" size="sm" className="h-7 text-xs" disabled={!canScan} onClick={onConfirm}>
            {scanning ? "Scanning vulnerabilities..." : "Scan"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
