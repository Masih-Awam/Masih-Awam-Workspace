import { Suspense, lazy, useCallback, useEffect, useRef, useState } from "react";
import { AlertTriangle, ArrowDownToLine } from "lucide-react";
import { getProjectGitHubFileDiffApi, pullGitHubApi, type GitHubFileDiff } from "@/adapters/github-api";
import { applySourceChangesetApi } from "@/adapters/ide-api";
import { CodeEditorSkeleton } from "@/components/PageSkeletons";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { useGitHubStore } from "@/store/github-store";

const IdeDiffView = lazy(() =>
  import("@/features/ide/IdeDiffView").then((m) => ({ default: m.IdeDiffView })),
);

interface Props {
  open: boolean;
  projectId: string;
  filePath: string | null;
  revision: number;
  dirtyLocal?: boolean;
  authoringMode?: "highcode" | "lowcode";
  onClose: () => void;
  onResolved: (filePath: string) => Promise<void> | void;
}

export function GitHubConflictResolver({
  open,
  projectId,
  filePath,
  dirtyLocal = false,
  authoringMode = "highcode",
  onClose,
  onResolved,
}: Props) {
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [diff, setDiff] = useState<GitHubFileDiff | null>(null);
  const [layout, setLayout] = useState<"split" | "unified">("split");
  const abortRef = useRef<AbortController | null>(null);

  const loadDiff = useCallback(() => {
    if (!open || !filePath) {
      setDiff(null);
      setError(null);
      setNotice(null);
      return;
    }
    abortRef.current?.abort();
    const ac = new AbortController();
    abortRef.current = ac;
    setLoading(true);
    setError(null);
    setNotice(null);
    const status = useGitHubStore.getState().projectStatuses[projectId];
    void getProjectGitHubFileDiffApi(projectId, filePath, {
      expectedRemoteHead: status?.remoteHeadSha,
      expectedLocalRevision: status?.localRevision,
      signal: ac.signal,
    })
      .then((res) => {
        if (!ac.signal.aborted) setDiff(res);
      })
      .catch((err) => {
        if (!ac.signal.aborted) setError(err instanceof Error ? err.message : "Failed to load conflict diff.");
      })
      .finally(() => {
        if (!ac.signal.aborted) setLoading(false);
      });
  }, [filePath, open, projectId]);

  useEffect(() => {
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) loadDiff();
    });
    return () => {
      cancelled = true;
      abortRef.current?.abort();
    };
  }, [loadDiff]);

  const handleApplyIncomingFile = async () => {
    if (!filePath || !diff || diff.binary || dirtyLocal || authoringMode !== "highcode") return;
    setSaving(true);
    setError(null);
    setNotice(null);
    try {
      const op =
        diff.status === "added"
          ? ({ op: "delete", path: filePath } as const)
          : ({ op: "upsert", path: filePath, content: diff.remoteContent } as const);
      const res = await applySourceChangesetApi(
        projectId,
        diff.localRevision,
        `Apply incoming GitHub file for ${filePath}`,
        [op],
      );
      if (!res.ok) {
        setError(res.message);
        return;
      }
      await onResolved(filePath);
      setNotice("Updated local file to match remote. Branch divergence still requires Force Pull or creating a new branch.");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to apply incoming file.");
    } finally {
      setSaving(false);
    }
  };

  const handleForcePull = async () => {
    if (!filePath || !diff || !diff.remoteHeadSha || dirtyLocal) return;
    setSaving(true);
    setError(null);
    setNotice(null);
    try {
      await pullGitHubApi(projectId, {
        expectedLocalRevision: diff.localRevision,
        expectedRemoteHead: diff.remoteHeadSha,
        expectedRepoId: diff.repoId,
        expectedBranch: diff.branch,
        dirtyLocal: Boolean(dirtyLocal),
        resolution: "overwrite_local",
      });
      await onResolved(filePath);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Force Pull failed.");
    } finally {
      setSaving(false);
    }
  };

  const canApplyIncoming =
    !loading && !saving && Boolean(diff) && !diff?.binary && !dirtyLocal && authoringMode === "highcode";

  return (
    <Dialog open={open} onOpenChange={(next) => { if (!next) onClose(); }}>
      <DialogContent className="flex h-[82vh] max-w-5xl flex-col gap-3">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2 text-base">
            <AlertTriangle className="size-4 text-destructive" />
            Resolve Conflict: <span className="font-mono text-sm">{filePath}</span>
            {diff && (
              <span className="font-mono text-xs font-normal text-muted-foreground">
                (r{diff.localRevision}
                {diff.remoteHeadSha ? ` · ${diff.remoteHeadSha.slice(0, 7)}` : ""})
              </span>
            )}
          </DialogTitle>
          <DialogDescription>
            Compare Incoming (GitHub Remote) against Current (Workspace Local). To preserve local changes on a diverged branch, keep local and create a new branch; to accept remote state, apply the incoming file or Force Pull.
          </DialogDescription>
        </DialogHeader>

        {dirtyLocal && (
          <div role="alert" className="rounded border border-amber-500/40 bg-amber-500/10 px-3 py-1.5 text-xs text-amber-700 dark:text-amber-300">
            Save or discard unsaved editor buffers before applying remote changes.
          </div>
        )}
        {error && (
          <div role="alert" className="flex items-center justify-between gap-2 rounded border border-destructive/40 bg-destructive/10 px-3 py-1.5 text-xs text-destructive">
            <span>{error}</span>
            <Button type="button" size="xs" variant="ghost" onClick={loadDiff}>
              Retry
            </Button>
          </div>
        )}
        {notice && (
          <div role="status" className="rounded border border-emerald-500/40 bg-emerald-500/10 px-3 py-1.5 text-xs text-emerald-700 dark:text-emerald-300">
            {notice}
          </div>
        )}

        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-1.5">
            <Button
              type="button"
              size="xs"
              variant="secondary"
              disabled={!canApplyIncoming}
              onClick={() => void handleApplyIncomingFile()}
            >
              {diff?.status === "added" ? "Delete Local File (Match Remote)" : "Apply Incoming File"}
            </Button>
            <Button
              type="button"
              size="xs"
              variant="destructive"
              disabled={loading || saving || !diff?.remoteHeadSha || dirtyLocal}
              onClick={() => void handleForcePull()}
            >
              <ArrowDownToLine className="size-3" /> Force Pull Branch (Overwrite Local)
            </Button>
            <Button
              type="button"
              size="xs"
              variant="outline"
              disabled={saving}
              onClick={onClose}
            >
              Keep Local (Close)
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
            <CodeEditorSkeleton label="Loading conflict diff..." />
          ) : diff?.binary ? (
            <div className="flex h-full items-center justify-center p-6 text-xs text-muted-foreground">
              Binary file conflict cannot be previewed as text. Use Force Pull Branch to overwrite with remote, or Keep Local and create a new branch.
            </div>
          ) : diff ? (
            <Suspense fallback={<CodeEditorSkeleton label="Loading diff viewer..." />}>
              <IdeDiffView original={diff.remoteContent} modified={diff.localContent} layout={layout} />
            </Suspense>
          ) : null}
        </div>
      </DialogContent>
    </Dialog>
  );
}
