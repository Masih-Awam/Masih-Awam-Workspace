import { AlertTriangle, Check, CircleAlert, Loader2, RefreshCw, WifiOff } from "lucide-react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

export interface SyncPillPresentation {
  key?: string;
  label: string;
  tone: "muted" | "warning" | "success" | "destructive";
  detail: string;
}

const TONE_CLASS = {
  success: "text-success",
  warning: "text-warning",
  destructive: "text-destructive",
  muted: "text-muted-foreground",
} as const;

/** Compact truthful sync indicator shared by Low-Code Studio headers and the project catalog. */
export function SyncStatusPill({
  presentation,
  retryLabel,
  onRetry,
}: {
  presentation: SyncPillPresentation;
  retryLabel?: string;
  onRetry?: () => void;
}) {
  const failed = presentation.label === "Sync failed";
  const showRetry = failed && onRetry;
  return (
    <span
      title={presentation.detail}
      className={cn(
        "inline-flex shrink-0 items-center gap-1 rounded-md border border-border bg-secondary/40 px-1.5 py-0.5 text-[11px] font-medium",
        TONE_CLASS[presentation.tone],
      )}
    >
      <span role="status" aria-live="polite" className="inline-flex items-center gap-1">
        {presentation.tone === "success" ? (
          <Check aria-hidden="true" className="size-3 shrink-0" />
        ) : failed ? (
          <CircleAlert aria-hidden="true" className="size-3 shrink-0" />
        ) : presentation.label === "Conflict" ? (
          <AlertTriangle aria-hidden="true" className="size-3 shrink-0" />
        ) : presentation.label === "Reconnecting..." ? (
          <WifiOff aria-hidden="true" className="size-3 shrink-0" />
        ) : (
          <Loader2 aria-hidden="true" className="size-3 shrink-0 animate-spin" />
        )}
        <span className="whitespace-nowrap">Sync: {presentation.label}</span>
      </span>
      {showRetry && (
        <Button
          type="button"
          size="xs"
          variant="ghost"
          aria-label={retryLabel ?? "Retry sync"}
          title={retryLabel ?? "Retry sync"}
          onClick={onRetry}
          className="h-4 gap-0.5 px-1 text-[10px]"
        >
          <RefreshCw aria-hidden="true" className="size-2.5" />
          Retry
        </Button>
      )}
    </span>
  );
}
