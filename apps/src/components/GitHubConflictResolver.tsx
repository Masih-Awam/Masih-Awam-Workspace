import { useEffect, useState } from "react";
import { AlertTriangle, Check, Loader2 } from "lucide-react";
import { getProjectGitHubFileDiffApi, type GitHubFileDiff } from "@/adapters/github-api";
import { applySourceChangesetApi } from "@/adapters/ide-api";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { IdeDiffView } from "@/features/ide/IdeDiffView";

interface Props {
  open: boolean;
  projectId: string;
  filePath: string | null;
  revision: number;
  onClose: () => void;
  onResolved: (filePath: string) => Promise<void> | void;
}

export function GitHubConflictResolver({
  open,
  projectId,
  filePath,
  revision,
  onClose,
  onResolved,
}: Props) {
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [diff, setDiff] = useState<GitHubFileDiff | null>(null);
  const [layout, setLayout] = useState<"split" | "unified">("split");

  useEffect(() => {
    if (!open || !filePath) {
      setDiff(null);
      setError(null);
      return;
    }
    let cancelled = false;
    setLoading(true);
    setError(null);
    void getProjectGitHubFileDiffApi(projectId, filePath)
      .then((res) => {
        if (!cancelled) setDiff(res);
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof Error ? err.message : "Failed to load conflict diff.");
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [filePath, open, projectId]);

  const applyContentAndResolve = async (nextContent: string | null, label: string) => {
    if (!filePath) return;
    setSaving(true);
    setError(null);
    try {
      if (nextContent !== null) {
        const res = await applySourceChangesetApi(
          projectId,
          revision,
          `Resolve conflict on ${filePath} (${label})`,
          [{ op: "upsert", path: filePath, content: nextContent }],
        );
        if (!res.ok) {
          setError(res.message);
          return;
        }
      }
      await onResolved(filePath);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to apply conflict resolution.");
    } finally {
      setSaving(false);
    }
  };

  const handleAcceptBoth = () => {
    if (!diff) return;
    const merged = [
      "<<<<<<< Local (Current)",
      diff.localContent,
      "=======",
      diff.remoteContent,
      ">>>>>>> Remote (Incoming)",
    ].join("\n");
    void applyContentAndResolve(merged, "keep both");
  };

  return (
    <Dialog open={open} onOpenChange={(next) => { if (!next) onClose(); }}>
      <DialogContent className="flex h-[82vh] max-w-5xl flex-col gap-3">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2 text-base">
            <AlertTriangle className="size-4 text-destructive" />
            Resolve Conflict: <span className="font-mono text-sm">{filePath}</span>
          </DialogTitle>
          <DialogDescription>
            Compare Incoming (GitHub Remote) against Current (Workspace Local) and choose how to resolve this file.
          </DialogDescription>
        </DialogHeader>

        {error && (
          <div className="rounded border border-destructive/40 bg-destructive/10 px-3 py-1.5 text-xs text-destructive">
            {error}
          </div>
        )}

        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-1.5">
            <Button
              type="button"
              size="xs"
              variant="outline"
              disabled={loading || saving || !diff}
              onClick={() => void applyContentAndResolve(null, "accept current")}
            >
              <Check className="size-3" /> Accept Current (Local)
            </Button>
            <Button
              type="button"
              size="xs"
              variant="secondary"
              disabled={loading || saving || !diff || Boolean(diff.binary)}
              onClick={() => diff && void applyContentAndResolve(diff.remoteContent, "accept incoming")}
            >
              Accept Incoming (Remote)
            </Button>
            <Button
              type="button"
              size="xs"
              variant="outline"
              disabled={loading || saving || !diff || Boolean(diff.binary)}
              onClick={handleAcceptBoth}
            >
              Accept Both
            </Button>
          </div>

          <div className="flex items-center gap-1">
            <Button type="button" size="xs" variant={layout === "split" ? "secondary" : "ghost"} onClick={() => setLayout("split")}>
              Split
            </Button>
            <Button type="button" size="xs" variant={layout === "unified" ? "secondary" : "ghost"} onClick={() => setLayout("unified")}>
              Unified
            </Button>
          </div>
        </div>

        <div className="min-h-0 flex-1 overflow-hidden rounded-md border border-border">
          {loading ? (
            <div className="flex h-full items-center justify-center gap-2 text-xs text-muted-foreground">
              <Loader2 className="size-4 animate-spin" /> Loading diff...
            </div>
          ) : diff?.binary ? (
            <div className="flex h-full items-center justify-center p-6 text-xs text-muted-foreground">
              Binary file conflict cannot be previewed as text. Choose Accept Current or Pull to overwrite with remote.
            </div>
          ) : diff ? (
            <IdeDiffView original={diff.remoteContent} modified={diff.localContent} layout={layout} />
          ) : null}
        </div>
      </DialogContent>
    </Dialog>
  );
}
