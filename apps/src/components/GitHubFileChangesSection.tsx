import { useState } from "react";
import { AlertTriangle, ChevronDown, ChevronRight, Minus, Plus, RotateCcw } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import type { GitHubDiffEntry, GitHubSnapshotWarning } from "@/domain/github";

interface Props {
  diffs: GitHubDiffEntry[];
  stagedPaths: string[];
  diverged: boolean;
  warnings: GitHubSnapshotWarning[];
  busy: boolean;
  confirmSensitive: boolean;
  onConfirmSensitiveChange: (checked: boolean) => void;
  onStageFile: (path: string) => void;
  onUnstageFile: (path: string) => void;
  onStageAll: () => void;
  onUnstageAll: () => void;
  onOpenFileDiff?: (path: string) => void;
  onResolveConflict?: (path: string) => void;
  onDiscardFile?: (path: string) => void;
}

const STATUS_BADGE: Record<GitHubDiffEntry["status"], { label: string; cls: string }> = {
  added: { label: "A", cls: "text-emerald-600 dark:text-emerald-400" },
  modified: { label: "M", cls: "text-amber-600 dark:text-amber-400" },
  deleted: { label: "D", cls: "text-destructive" },
};

export function GitHubFileChangesSection({
  diffs,
  stagedPaths,
  diverged,
  warnings,
  busy,
  confirmSensitive,
  onConfirmSensitiveChange,
  onStageFile,
  onUnstageFile,
  onStageAll,
  onUnstageAll,
  onOpenFileDiff,
  onResolveConflict,
  onDiscardFile,
}: Props) {
  const [conflictsOpen, setConflictsOpen] = useState(true);
  const [stagedOpen, setStagedOpen] = useState(true);
  const [changesOpen, setChangesOpen] = useState(true);
  const [warningsOpen, setWarningsOpen] = useState(true);

  const stagedSet = new Set(stagedPaths);
  const stagedDiffs = diffs.filter((d) => stagedSet.has(d.path));
  const unstagedDiffs = diffs.filter((d) => !stagedSet.has(d.path));

  const renderDiffRow = (d: GitHubDiffEntry, mode: "staged" | "unstaged" | "conflict") => {
    const st = STATUS_BADGE[d.status] ?? STATUS_BADGE.modified;
    const handleClick = () => {
      if (mode === "conflict" && onResolveConflict) {
        onResolveConflict(d.path);
        return;
      }
      onOpenFileDiff?.(d.path);
    };

    return (
      <div
        key={`${mode}:${d.path}`}
        className="group flex items-center justify-between gap-1 rounded px-1.5 py-0.5 text-xs hover:bg-accent/60"
      >
        <button
          type="button"
          onClick={handleClick}
          disabled={mode === "conflict" ? !onResolveConflict : !onOpenFileDiff}
          title={mode === "conflict" ? `Resolve conflict: ${d.path}` : d.path}
          className="flex min-w-0 flex-1 items-center gap-1.5 text-left"
        >
          <span className={`w-3 shrink-0 font-mono text-[11px] font-semibold ${st.cls}`}>{st.label}</span>
          <span className="truncate font-mono text-[11px]">{d.path}</span>
        </button>

        <div className="flex shrink-0 items-center gap-0.5 opacity-80 group-hover:opacity-100">
          {mode === "conflict" && onResolveConflict && (
            <button
              type="button"
              disabled={busy}
              onClick={() => onResolveConflict(d.path)}
              className="rounded px-1.5 py-0.5 text-[10px] font-medium text-destructive hover:bg-destructive/15"
            >
              Resolve
            </button>
          )}
          {mode === "unstaged" && onDiscardFile && (
            <button
              type="button"
              disabled={busy}
              aria-label={`Discard ${d.path}`}
              title="Discard changes (restore remote)"
              onClick={() => onDiscardFile(d.path)}
              className="rounded p-0.5 text-muted-foreground hover:bg-accent hover:text-foreground"
            >
              <RotateCcw className="size-3" />
            </button>
          )}
          {mode === "unstaged" && (
            <button
              type="button"
              disabled={busy}
              aria-label={`Stage ${d.path}`}
              title="Stage file"
              onClick={() => onStageFile(d.path)}
              className="rounded p-0.5 text-muted-foreground hover:bg-accent hover:text-foreground"
            >
              <Plus className="size-3" />
            </button>
          )}
          {mode === "staged" && (
            <button
              type="button"
              disabled={busy}
              aria-label={`Unstage ${d.path}`}
              title="Unstage file"
              onClick={() => onUnstageFile(d.path)}
              className="rounded p-0.5 text-muted-foreground hover:bg-accent hover:text-foreground"
            >
              <Minus className="size-3" />
            </button>
          )}
        </div>
      </div>
    );
  };

  return (
    <div className="space-y-2">
      {diverged && diffs.length > 0 && (
        <div className="rounded-md border border-destructive/40 bg-destructive/5 p-1.5">
          <button
            type="button"
            onClick={() => setConflictsOpen((v) => !v)}
            className="flex w-full items-center justify-between text-xs font-medium text-destructive"
          >
            <span className="flex items-center gap-1">
              {conflictsOpen ? <ChevronDown className="size-3.5" /> : <ChevronRight className="size-3.5" />}
              Merge Conflicts
            </span>
            <Badge variant="destructive" className="h-4 px-1.5 text-[10px]">
              {diffs.length}
            </Badge>
          </button>
          {conflictsOpen && (
            <div className="mt-1 max-h-32 space-y-0.5 overflow-y-auto">
              {diffs.map((d) => renderDiffRow(d, "conflict"))}
            </div>
          )}
        </div>
      )}

      <div className="rounded-md border border-border/80 bg-background/40 p-1.5">
        <div className="flex items-center justify-between px-1">
          <button
            type="button"
            onClick={() => setStagedOpen((v) => !v)}
            className="flex items-center gap-1 text-[11px] font-medium uppercase tracking-wide text-muted-foreground hover:text-foreground"
          >
            {stagedOpen ? <ChevronDown className="size-3" /> : <ChevronRight className="size-3" />}
            Staged Changes
          </button>
          <div className="flex items-center gap-1">
            {stagedDiffs.length > 0 && (
              <button
                type="button"
                disabled={busy}
                aria-label="Unstage all"
                title="Unstage all"
                onClick={onUnstageAll}
                className="rounded p-0.5 text-muted-foreground hover:bg-accent hover:text-foreground"
              >
                <Minus className="size-3" />
              </button>
            )}
            <Badge variant="secondary" className="h-4 px-1.5 text-[10px]">
              {stagedDiffs.length}
            </Badge>
          </div>
        </div>
        {stagedOpen && (
          <div className="mt-1 max-h-36 space-y-0.5 overflow-y-auto">
            {stagedDiffs.length === 0 ? (
              <p className="px-1.5 py-1 text-[11px] text-muted-foreground">
                No staged files. Stage individual files or commit all changes.
              </p>
            ) : (
              stagedDiffs.map((d) => renderDiffRow(d, "staged"))
            )}
          </div>
        )}
      </div>

      <div className="rounded-md border border-border/80 bg-background/40 p-1.5">
        <div className="flex items-center justify-between px-1">
          <button
            type="button"
            onClick={() => setChangesOpen((v) => !v)}
            className="flex items-center gap-1 text-[11px] font-medium uppercase tracking-wide text-muted-foreground hover:text-foreground"
          >
            {changesOpen ? <ChevronDown className="size-3" /> : <ChevronRight className="size-3" />}
            Changes
          </button>
          <div className="flex items-center gap-1">
            {unstagedDiffs.length > 0 && (
              <button
                type="button"
                disabled={busy}
                aria-label="Stage all"
                title="Stage all"
                onClick={onStageAll}
                className="rounded p-0.5 text-muted-foreground hover:bg-accent hover:text-foreground"
              >
                <Plus className="size-3" />
              </button>
            )}
            <Badge variant="secondary" className="h-4 px-1.5 text-[10px]">
              {unstagedDiffs.length}
            </Badge>
          </div>
        </div>
        {changesOpen && (
          <div className="mt-1 max-h-40 space-y-0.5 overflow-y-auto">
            {unstagedDiffs.length === 0 ? (
              <p className="px-1.5 py-1 text-[11px] text-muted-foreground">No unstaged file differences.</p>
            ) : (
              unstagedDiffs.map((d) => renderDiffRow(d, "unstaged"))
            )}
          </div>
        )}
      </div>

      {warnings.length > 0 && (
        <div className="space-y-1.5 rounded-md border border-amber-500/40 bg-amber-500/10 p-2">
          <button
            type="button"
            onClick={() => setWarningsOpen((v) => !v)}
            className="flex w-full items-center justify-between text-xs font-medium text-amber-700 dark:text-amber-300"
          >
            <span className="flex items-center gap-1.5">
              <AlertTriangle className="size-3.5 shrink-0" />
              Sensitive Content Warnings ({warnings.length})
            </span>
            {warningsOpen ? <ChevronDown className="size-3.5" /> : <ChevronRight className="size-3.5" />}
          </button>
          {warningsOpen && (
            <div className="max-h-24 space-y-1 overflow-y-auto rounded bg-background/60 p-1.5 text-[11px]">
              {warnings.map((w, idx) => (
                <div key={`${w.path}-${idx}`} className="flex flex-col border-b border-border/50 pb-1 last:border-b-0 last:pb-0">
                  <span className="truncate font-mono font-medium">{w.path}</span>
                  <span className="text-muted-foreground">{w.reason}</span>
                </div>
              ))}
            </div>
          )}
          <div className="flex items-center gap-2 pt-0.5">
            <Checkbox
              id="gh-confirm-sensitive"
              checked={confirmSensitive}
              onCheckedChange={(v) => onConfirmSensitiveChange(Boolean(v))}
            />
            <Label htmlFor="gh-confirm-sensitive" className="text-[11px] text-amber-700 dark:text-amber-300">
              I reviewed the {warnings.length} sensitive content warning(s) and confirm export
            </Label>
          </div>
        </div>
      )}
    </div>
  );
}
