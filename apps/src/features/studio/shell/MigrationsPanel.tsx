import { useEffect, useRef, useState } from "react";
import { CircleAlert, History, Loader2, RefreshCw, RotateCcw } from "lucide-react";
import { InlineStatusSkeleton, PanelListSkeleton } from "@/components/PageSkeletons";
import { rollbackMigrationApi } from "@/adapters/migrations-api";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import type { ApplyStatement } from "@/domain/database-apply";
import type { MigrationEntry, MigrationStatus } from "@/domain/migrations";
import type { Project } from "@/domain/project";
import { useMigrationsStore } from "@/store/migrations-store";
import { useProjectsStore } from "@/shared/state/projects-store";

const STATUS_LABEL: Record<MigrationStatus, string> = {
  applied: "Applied",
  failed: "Failed",
  rolled_back: "Rolled back",
};

export function MigrationsPanel({ project }: { project: Project }) {
  const items = useMigrationsStore((state) => state.items);
  const loading = useMigrationsStore((state) => state.loading);
  const error = useMigrationsStore((state) => state.error);
  const load = useMigrationsStore((state) => state.load);
  const checkPublishStatus = useMigrationsStore((state) => state.checkPublishStatus);
  const replaceProject = useProjectsStore((state) => state.replaceProject);

  const [target, setTarget] = useState<MigrationEntry | null>(null);
  const [previewStmts, setPreviewStmts] = useState<ApplyStatement[]>([]);
  const [previewLoading, setPreviewLoading] = useState(false);
  const [rollingBack, setRollingBack] = useState(false);
  const [restoreModel, setRestoreModel] = useState(true);
  const [rollbackError, setRollbackError] = useState<string | null>(null);
  const rollbackGenRef = useRef(0);

  useEffect(() => {
    void load(project.id);
  }, [project.id, load]);

  const openRollback = async (entry: MigrationEntry) => {
    const gen = ++rollbackGenRef.current;
    setTarget(entry);
    setPreviewStmts([]);
    setRollbackError(null);
    setRestoreModel(true);
    setPreviewLoading(true);
    const res = await rollbackMigrationApi(project.id, entry.id, { dryRun: true, restoreModel: true });
    if (gen !== rollbackGenRef.current) return;
    setPreviewLoading(false);
    if (!res.ok) {
      setRollbackError(res.message);
      return;
    }
    setPreviewStmts(res.outcome.statements);
  };

  const confirmRollback = async () => {
    if (!target || rollingBack) return;
    setRollingBack(true);
    setRollbackError(null);
    const res = await rollbackMigrationApi(project.id, target.id, { dryRun: false, restoreModel });
    setRollingBack(false);
    if (!res.ok) {
      setRollbackError(res.message);
      return;
    }
    if (!res.outcome.rolledBack) {
      setRollbackError(res.outcome.message);
      return;
    }
    if (res.outcome.project) {
      replaceProject(res.outcome.project);
    }
    const nextProject = res.outcome.project ?? project;
    if (nextProject.database) {
      void checkPublishStatus(nextProject);
    }
    await load(project.id);
    setTarget(null);
  };

  return (
    <div className="grid gap-2 p-1">
      <div className="flex items-center justify-between gap-2">
        <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
          <History className="size-3.5" />
          Migration Journal ({items.length})
        </span>
        <Button
          variant="ghost"
          size="xs"
          disabled={loading}
          onClick={() => {
            void load(project.id);
            if (project.database) {
              void checkPublishStatus(project, useProjectsStore.getState().pending[project.id]);
            }
          }}
        >
          {loading ? <Loader2 className="size-3.5 animate-spin" /> : <RefreshCw className="size-3.5" />}
          Refresh
        </Button>
      </div>

      {error && (
        <p role="alert" className="flex items-center gap-2 text-xs text-destructive">
          <CircleAlert className="size-3.5 shrink-0" />
          {error}
        </p>
      )}

      {loading && items.length === 0 ? (
        <PanelListSkeleton rows={3} label="Loading migration journal..." />
      ) : !loading && items.length === 0 ? (
        <p className="py-2 text-xs text-muted-foreground">
          No migrations recorded yet. Click 1-Click Publish to sync your database and create a journal entry.
        </p>
      ) : (
        <ul className="grid gap-2">
          {items.map((entry) => (
            <li key={entry.id} className="grid gap-1.5 rounded-md border p-2.5 text-xs">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-mono font-semibold">v{entry.version}</span>
                <Badge
                  variant={
                    entry.status === "applied"
                      ? "secondary"
                      : entry.status === "failed"
                        ? "destructive"
                        : "outline"
                  }
                >
                  {STATUS_LABEL[entry.status]}
                </Badge>
                <span className="font-medium">{entry.summary}</span>
                <span className="ml-auto text-muted-foreground">
                  {entry.publishedBy} &middot; {new Date(entry.createdAt).toLocaleString()}
                </span>
                {entry.status === "applied" && (
                  <Button variant="outline" size="xs" onClick={() => void openRollback(entry)}>
                    <RotateCcw className="size-3" /> Rollback
                  </Button>
                )}
              </div>
              {entry.errorMessage && (
                <p className="text-destructive">{entry.errorMessage}</p>
              )}
              {entry.rolledBackAt && (
                <p className="text-muted-foreground">
                  Rolled back by {entry.rolledBackBy} on {new Date(entry.rolledBackAt).toLocaleString()}
                </p>
              )}
              {entry.statements.length > 0 && (
                <details>
                  <summary className="cursor-pointer text-muted-foreground">
                    Statements ({entry.statements.length})
                  </summary>
                  <div className="mt-1 grid gap-1.5">
                    {entry.statements.map((s, idx) => (
                      <div key={idx} className="rounded bg-muted p-2 font-mono text-[11px] whitespace-pre-wrap">
                        <div className="font-sans font-medium text-foreground">
                          {s.action} {s.schema ? `${s.schema}.` : ""}{s.table}
                        </div>
                        {s.sql}
                      </div>
                    ))}
                  </div>
                </details>
              )}
            </li>
          ))}
        </ul>
      )}

      {target && (
        <Dialog open onOpenChange={(open) => !open && !rollingBack && (rollbackGenRef.current++, setTarget(null))}>
          <DialogContent className="sm:max-w-xl">
            <DialogHeader>
              <DialogTitle>Rollback migration v{target.version}?</DialogTitle>
              <DialogDescription>
                Executes the recorded rollback SQL in a single transaction to undo migration v{target.version}.
              </DialogDescription>
            </DialogHeader>

            {previewLoading ? (
              <div className="py-4">
                <InlineStatusSkeleton label="Loading rollback SQL..." />
              </div>
            ) : (
              <div className="grid max-h-64 gap-2 overflow-y-auto">
                {previewStmts.map((s, idx) => (
                  <pre key={idx} className="rounded bg-muted p-2 font-mono text-xs whitespace-pre-wrap">
                    {s.downSql || s.sql}
                  </pre>
                ))}
              </div>
            )}

            <div className="flex items-center gap-2">
              <Checkbox
                id="restore-model-snapshot"
                checked={restoreModel}
                onCheckedChange={(checked) => setRestoreModel(checked === true)}
              />
              <Label htmlFor="restore-model-snapshot" className="text-xs">
                Also restore Studio tables &amp; schemas to the previous snapshot
              </Label>
            </div>

            {rollbackError && (
              <p role="alert" className="text-xs text-destructive">
                {rollbackError}
              </p>
            )}

            <DialogFooter>
              <Button variant="outline" disabled={rollingBack} onClick={() => setTarget(null)}>
                Cancel
              </Button>
              <Button
                variant="destructive"
                disabled={previewLoading || rollingBack || previewStmts.length === 0}
                onClick={() => void confirmRollback()}
              >
                {rollingBack && <Loader2 className="size-4 animate-spin" />}
                Execute Rollback
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      )}
    </div>
  );
}
