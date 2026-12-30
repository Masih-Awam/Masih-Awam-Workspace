import { useCallback, useEffect, useMemo, useState } from "react";
import { AlertTriangle, Loader2, RefreshCw } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { changesSince } from "@/domain/pending";
import type { Project } from "@/domain/project";
import { useProjectsStore } from "@/shared/state/projects-store";

/**
 * Floats over the bottom of the editor while the project has unsaved edits, so it never moves the content
 * and stays next to the work. Save keeps the edits; Discard asks first, then puts everything back.
 */
export function UnsavedBar({ project }: { project: Project }) {
  const saved = useProjectsStore((state) => state.pending[project.id]);
  const saving = useProjectsStore((state) => state.saving.includes(project.id));
  const saveError = useProjectsStore((state) => state.saveError[project.id]);
  const conflict = useProjectsStore((state) => state.conflicts[project.id]);
  const remoteVersion = useProjectsStore((state) => state.remoteVersion[project.id]);
  const remoteDeleted = useProjectsStore((state) => state.remoteDeleted[project.id]);
  const saveProject = useProjectsStore((state) => state.saveProject);
  const reloadProject = useProjectsStore((state) => state.reloadProject);
  const forceSaveProject = useProjectsStore((state) => state.forceSaveProject);
  const cancelProject = useProjectsStore((state) => state.cancelProject);
  const [confirming, setConfirming] = useState(false);
  const [reloading, setReloading] = useState(false);
  const names = useMemo(() => (saved ? changesSince(saved, project) : []), [saved, project]);
  const save = useCallback(() => void saveProject(project.id), [saveProject, project.id]);
  const reload = useCallback(() => {
    setReloading(true);
    void reloadProject(project.id).finally(() => setReloading(false));
  }, [reloadProject, project.id]);
  const overwrite = useCallback(() => void forceSaveProject(project.id), [forceSaveProject, project.id]);
  const discard = () => cancelProject(project.id);
  const has = names.length > 0;
  const hasBanner = Boolean(conflict || remoteVersion !== undefined || remoteDeleted);
  const busy = saving || reloading;

  useEffect(() => {
    if (!has) return;
    // Ctrl+S or Cmd+S saves instead of opening the browser's save page.
    const onKey = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "s") {
        event.preventDefault();
        save();
      }
    };
    // Closing or reloading the tab would lose the edits, so let the browser ask first.
    const onLeave = (event: BeforeUnloadEvent) => event.preventDefault();
    window.addEventListener("keydown", onKey);
    window.addEventListener("beforeunload", onLeave);
    return () => {
      window.removeEventListener("keydown", onKey);
      window.removeEventListener("beforeunload", onLeave);
    };
  }, [has, save]);

  if (!has && !hasBanner) return null;
  const count = `${names.length} ${names.length === 1 ? "change" : "changes"}`;
  const bannerMessage = conflict
    ? conflict.currentVersion
      ? `${conflict.message} (Server version: v${conflict.currentVersion})`
      : conflict.message
    : remoteDeleted
      ? "This project was deleted elsewhere. Your local edits are still preserved."
      : remoteVersion !== undefined
        ? `A newer version (v${remoteVersion}) is available. Reload the latest version or overwrite to keep your edits.`
        : "";

  return (
    <>
      {hasBanner && (
        <div
          role={conflict || remoteDeleted ? "alert" : "status"}
          className="flex shrink-0 flex-wrap items-center gap-2 border-t border-border bg-card px-3 py-2 text-xs min-[400px]:gap-3"
        >
          <AlertTriangle
            aria-hidden
            className={conflict || remoteDeleted ? "size-4 shrink-0 text-destructive" : "size-4 shrink-0 text-warning"}
          />
          <span
            className={
              conflict || remoteDeleted
                ? "mr-auto min-w-0 font-medium text-destructive"
                : "mr-auto min-w-0 font-medium text-foreground"
            }
          >
            {bannerMessage}
          </span>
          {!remoteDeleted && (
            <>
              <Button variant="outline" size="sm" disabled={busy} onClick={reload}>
                {reloading ? <Loader2 className="size-3.5 animate-spin" /> : <RefreshCw className="size-3.5" />}
                Reload latest
              </Button>
              <Button variant="destructive" size="sm" disabled={busy} onClick={overwrite}>
                {saving && <Loader2 className="size-3.5 animate-spin" />}
                Overwrite
              </Button>
            </>
          )}
        </div>
      )}
      {has && (
        <div
          role="status"
          title={names.join(", ")}
          className="flex shrink-0 items-center gap-2 border-t border-border bg-card px-3 py-2 text-sm min-[400px]:gap-3"
        >
          <span aria-hidden className="size-2 rounded-full bg-warning" />
          <span className="mr-auto min-w-0 truncate font-medium min-[400px]:mr-0">Unsaved changes</span>
          <span className="mr-auto hidden font-mono text-xs whitespace-nowrap text-muted-foreground tabular-nums min-[400px]:inline md:mr-0">{count}</span>
          {saveError && (
            <span role="alert" className="max-w-xs truncate text-xs text-destructive" title={saveError}>
              {saveError}
            </span>
          )}
          <Button variant="ghost" size="sm" disabled={busy} onClick={() => setConfirming(true)}>
            Discard
          </Button>
          <Button size="sm" disabled={busy} onClick={save} className="rounded-full">
            {saving && <Loader2 className="size-4 animate-spin" />}
            Save
          </Button>
        </div>
      )}
      {confirming && (
        <Dialog open onOpenChange={(open) => !open && setConfirming(false)}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Discard unsaved changes?</DialogTitle>
              <DialogDescription>
                {project.name} goes back to how it was when you last saved: {names.join(", ")}. This cannot be undone.
              </DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <Button variant="outline" onClick={() => setConfirming(false)}>
                Keep editing
              </Button>
              <Button
                variant="destructive"
                onClick={() => {
                  discard();
                  setConfirming(false);
                }}
              >
                Discard changes
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      )}
    </>
  );
}
