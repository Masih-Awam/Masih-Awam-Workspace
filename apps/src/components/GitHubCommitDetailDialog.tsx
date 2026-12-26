import { ExternalLink, FileCode2, GitCommitHorizontal } from "lucide-react";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import type { GitHubRemoteCommitDetail } from "@/domain/github";

interface Props {
  open: boolean;
  onClose: () => void;
  loading: boolean;
  error: string | null;
  detail: GitHubRemoteCommitDetail | null;
  onRetry: () => void;
}

export function GitHubCommitDetailDialog({
  open,
  onClose,
  loading,
  error,
  detail,
  onRetry,
}: Props) {
  return (
    <Dialog open={open} onOpenChange={(isOpen) => { if (!isOpen) onClose(); }}>
      <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2 text-sm">
            <GitCommitHorizontal className="size-4 text-primary" />
            <span>{detail ? detail.shortSha : "Commit Details"}</span>
            {detail?.pending && <Badge variant="secondary" className="text-[10px]">Local Pending</Badge>}
          </DialogTitle>
          <DialogDescription className="text-xs">
            Read-only commit inspection. Viewing history does not modify your working tree.
          </DialogDescription>
        </DialogHeader>

        {loading ? (
          <PanelListSkeleton rows={4} label="Loading commit details..." />
        ) : error ? (
          <div role="alert" className="space-y-2 rounded-md border border-destructive/30 bg-destructive/10 p-3 text-xs text-destructive">
            <p>{error}</p>
            <Button type="button" size="xs" variant="outline" onClick={onRetry}>
              Retry
            </Button>
          </div>
        ) : detail ? (
          <div className="space-y-3 text-xs">
            <div className="space-y-1 rounded-md border border-border bg-muted/20 p-2.5">
              <p className="font-medium text-foreground whitespace-pre-wrap">{detail.message}</p>
              <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-muted-foreground">
                <span>{detail.authorName || detail.authorLogin || "Unknown"}</span>
                <span>{detail.timestamp}</span>
                {detail.parents.length > 0 && (
                  <span className="font-mono">Parents: {detail.parents.map((p) => p.slice(0, 7)).join(", ")}</span>
                )}
                {detail.htmlUrl && (
                  <a
                    href={detail.htmlUrl}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="inline-flex items-center gap-1 text-primary hover:underline"
                  >
                    <ExternalLink className="size-3" /> Open on GitHub
                  </a>
                )}
              </div>
            </div>

            <div className="space-y-2">
              <p className="text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">
                Changed Files ({detail.files.length})
              </p>
              {detail.files.length === 0 ? (
                <p className="text-[11px] text-muted-foreground">No file changes recorded.</p>
              ) : (
                <div className="space-y-2">
                  {detail.files.map((f) => (
                    <div key={f.path} className="rounded-md border border-border bg-card">
                      <div className="flex items-center justify-between gap-2 border-b border-border/60 px-2.5 py-1.5">
                        <span className="flex min-w-0 items-center gap-1.5 font-mono text-[11px]">
                          <FileCode2 className="size-3.5 shrink-0 text-muted-foreground" />
                          <span className="truncate">{f.path}</span>
                        </span>
                        <div className="flex shrink-0 items-center gap-1.5 font-mono text-[10px]">
                          <Badge variant="outline" className="text-[10px]">{f.status}</Badge>
                          {(f.additions > 0 || f.deletions > 0) && (
                            <span className="text-muted-foreground">+{f.additions} / -{f.deletions}</span>
                          )}
                        </div>
                      </div>
                      {f.patch && (
                        <pre className="max-h-56 overflow-x-auto p-2 font-mono text-[10px] leading-relaxed text-muted-foreground">
                          {f.patch}
                        </pre>
                      )}
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>
        ) : null}
      </DialogContent>
    </Dialog>
  );
}
