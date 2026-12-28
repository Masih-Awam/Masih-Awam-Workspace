import { AlertTriangle, X } from "lucide-react";

interface Props {
  bannerMessage: string | null;
  error: string | null;
  onClearBanner: () => void;
}

export function IdeStatusBanners({ bannerMessage, error, onClearBanner }: Props) {
  return (
    <>
      {bannerMessage && (
        <div
          role="status"
          className="flex items-center justify-between gap-2 border-b border-amber-500/30 bg-amber-500/10 px-3 py-1.5 text-xs text-amber-700 dark:text-amber-300"
        >
          <span className="flex items-center gap-1.5">
            <AlertTriangle className="size-3.5 shrink-0" />
            {bannerMessage}
          </span>
          <button type="button" onClick={onClearBanner} aria-label="Dismiss notice" className="rounded p-0.5 hover:bg-amber-500/20">
            <X className="size-3.5" />
          </button>
        </div>
      )}
      {error && (
        <div role="alert" className="border-b border-destructive/30 bg-destructive/10 px-3 py-1.5 text-xs text-destructive">
          {error}
        </div>
      )}
    </>
  );
}
