import { useEffect, useState } from "react";
import { CircleAlert, CircleCheck, Loader2, TriangleAlert } from "lucide-react";
import { publishProjectApi } from "@/adapters/migrations-api";
import { DialogBody, ScrollableDialogContent } from "@/components/scrollable-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Dialog,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import type { ApplyStatementAction } from "@/domain/database-apply";
import type { PublishOutcome } from "@/domain/migrations";
import type { Project } from "@/domain/project";
import { databaseSchemaSignature } from "@/domain/publish-state";
import { useMigrationsStore } from "@/store/migrations-store";
import { useProjectsStore } from "@/store/projects-store";

const ACTION_LABELS: Record<ApplyStatementAction, string> = {
  "create schema": "Create Schema",
  "drop schema": "Drop Schema",
  "create table": "Create Table",
  "drop table": "Drop Table",
  "add column": "Add Column",
  "alter column": "Alter Column",
  "drop column": "Drop Column",
  "add foreign key": "Add FK",
  "drop foreign key": "Drop FK",
  skip: "Skip",
};

interface Props {
  project: Project;
  onClose: () => void;
  onPublished: (steps: string[], ok: boolean) => void;
}

export function PublishDialog({ project, onClose, onPublished }: Props) {
  const saveProject = useProjectsStore((state) => state.saveProject);
  const loadMigrations = useMigrationsStore((state) => state.load);
  const syncPublishPreview = useMigrationsStore((state) => state.syncPublishPreview);
  const markPublished = useMigrationsStore((state) => state.markPublished);

  const [loading, setLoading] = useState(true);
  const [publishing, setPublishing] = useState(false);
  const [preview, setPreview] = useState<PublishOutcome | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [confirmDestructive, setConfirmDestructive] = useState(false);

  useEffect(() => {
    let active = true;
    const prepare = async () => {
      setLoading(true);
      setError(null);
      const hasPending = Boolean(useProjectsStore.getState().pending[project.id]);
      if (hasPending) {
        const saved = await saveProject(project.id);
        if (!active) return;
        if (!saved.ok) {
          setError(saved.message);
          setLoading(false);
          return;
        }
      }
      const res = await publishProjectApi(project.id, { dryRun: true, confirmDestructive: false });
      if (!active) return;
      setLoading(false);
      if (!res.ok) {
        setError(res.message);
      } else {
        setPreview(res.outcome);
        const latestProject = useProjectsStore.getState().projects.find((p) => p.id === project.id) ?? project;
        syncPublishPreview(project.id, res.outcome, databaseSchemaSignature(latestProject));
      }
    };
    void prepare();
    return () => {
      active = false;
    };
    // Intentionally run once per dialog open (keyed by project.id) without re-running when pending clears after save.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [project.id, saveProject, syncPublishPreview]);

  const execute = async () => {
    if (!preview || publishing) return;
    setPublishing(true);
    setError(null);
    const res = await publishProjectApi(project.id, {
      dryRun: false,
      confirmDestructive: preview.hasDestructive ? confirmDestructive : true,
      planFingerprint: preview.planFingerprint,
    });
    setPublishing(false);
    if (!res.ok) {
      setError(res.message);
      return;
    }
    const { outcome } = res;
    if (outcome.ok && outcome.applied) {
      const latestProject = useProjectsStore.getState().projects.find((p) => p.id === project.id) ?? project;
      markPublished(project.id, databaseSchemaSignature(latestProject));
    }
    await loadMigrations(project.id);
    const steps = [
      "Validating the model... no errors.",
      outcome.message,
      outcome.migration ? `Recorded migration v${outcome.migration.version} (${outcome.migration.status}).` : "",
    ].filter(Boolean);
    onPublished(steps, outcome.ok);
    onClose();
  };

  const canPublish =
    !loading &&
    !publishing &&
    preview !== null &&
    preview.ok &&
    preview.hasChanges &&
    (!preview.hasDestructive || confirmDestructive);

  return (
    <Dialog open onOpenChange={(open) => !open && !publishing && onClose()}>
      <ScrollableDialogContent className="sm:max-w-2xl">
        <DialogHeader className="px-6 pt-6">
          <DialogTitle>1-Click Publish — {project.name}</DialogTitle>
          <DialogDescription>
            Review the schema migration plan before applying changes to your database. Every publish is recorded in the Migration Journal.
          </DialogDescription>
        </DialogHeader>

        <DialogBody>
          <div className="grid gap-4">
          {loading && (
            <div className="flex items-center justify-center gap-2 py-8 text-sm text-muted-foreground">
              <Loader2 className="size-4 animate-spin" /> Inspecting database and computing diff...
            </div>
          )}

          {error && (
            <p role="alert" className="flex items-start gap-2 rounded-md border border-destructive/40 bg-destructive/10 p-3 text-sm text-destructive">
              <CircleAlert className="mt-0.5 size-4 shrink-0" />
              <span>{error}</span>
            </p>
          )}

          {!loading && preview && (
            <>
              <p className="flex items-start gap-2 text-sm">
                {preview.ok ? (
                  <CircleCheck className="mt-0.5 size-4 shrink-0 text-success" />
                ) : (
                  <CircleAlert className="mt-0.5 size-4 shrink-0 text-destructive" />
                )}
                <span>{preview.message}</span>
              </p>

              {preview.statements.length > 0 && (
                <ul className="grid gap-2">
                  {preview.statements.map((stmt, idx) => (
                    <li key={`${stmt.action}-${stmt.schema ?? ""}-${stmt.table}-${idx}`} className="grid gap-1.5 rounded-md border p-2.5 text-sm">
                      <div className="flex flex-wrap items-center gap-2">
                        <Badge variant={stmt.destructive ? "destructive" : stmt.action === "skip" ? "outline" : "secondary"}>
                          {ACTION_LABELS[stmt.action]}
                        </Badge>
                        <span className="font-medium">
                          {[stmt.schema, stmt.table].filter(Boolean).join(".") || "(database)"}
                        </span>
                        {stmt.reason && <span className="text-xs text-muted-foreground">{stmt.reason}</span>}
                      </div>
                      {stmt.sql && (
                        <details>
                          <summary className="cursor-pointer text-xs text-muted-foreground">Show SQL &amp; Rollback SQL</summary>
                          <pre className="mt-1 max-h-40 overflow-auto rounded bg-muted p-2 font-mono text-xs whitespace-pre-wrap">{stmt.sql}</pre>
                          {stmt.downSql && (
                            <pre className="mt-1 max-h-40 overflow-auto rounded bg-muted/60 p-2 font-mono text-xs text-muted-foreground whitespace-pre-wrap">
                              -- Rollback{"\n"}{stmt.downSql}
                            </pre>
                          )}
                        </details>
                      )}
                    </li>
                  ))}
                </ul>
              )}

              {preview.hasDestructive && (
                <div className="grid gap-2 rounded-md border border-destructive/40 bg-destructive/5 p-3">
                  <p className="flex items-center gap-2 text-xs font-medium text-destructive">
                    <TriangleAlert className="size-4 shrink-0" />
                    This publish includes destructive DROP statements that may delete data.
                  </p>
                  <div className="flex items-center gap-2">
                    <Checkbox
                      id="confirm-destructive"
                      checked={confirmDestructive}
                      onCheckedChange={(checked) => setConfirmDestructive(checked === true)}
                    />
                    <Label htmlFor="confirm-destructive" className="text-xs">
                      I understand destructive changes will be executed in a transaction and logged.
                    </Label>
                  </div>
                </div>
              )}
            </>
          )}
          </div>
        </DialogBody>

        <DialogFooter className="border-t px-6 py-4">
          <Button variant="outline" disabled={publishing} onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={() => void execute()} disabled={!canPublish}>
            {publishing && <Loader2 className="size-4 animate-spin" />}
            Publish &amp; Record Migration
          </Button>
        </DialogFooter>
      </ScrollableDialogContent>
    </Dialog>
  );
}
