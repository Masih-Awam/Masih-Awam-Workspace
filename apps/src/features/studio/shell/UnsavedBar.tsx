import { useCallback, useEffect, useMemo, useState } from "react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { changedDraftTables, changesSince } from "@/domain/pending";
import type { Project } from "@/domain/project";
import { entitiesOf } from "@/domain/model";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";

/**
 * Floats over the bottom of the editor while the project has unsaved edits, so it never moves the content
 * and stays next to the work. Save keeps the edits; Discard asks first, then puts everything back.
 */
export function UnsavedBar({ project }: { project: Project }) {
  const saved = useProjectsStore((state) => state.pending[project.id]);
  const saveProject = useProjectsStore((state) => state.saveProject);
  const cancelProject = useProjectsStore((state) => state.cancelProject);
  const drafts = useStudioStore((state) => state.dataDrafts);
  const savedDrafts = useStudioStore((state) => state.savedDataDrafts);
  const saveDrafts = useStudioStore((state) => state.saveDataDrafts);
  const discardDrafts = useStudioStore((state) => state.discardDataDrafts);
  const [confirming, setConfirming] = useState(false);
  const tables = useMemo(() => entitiesOf(project.elements), [project.elements]);
  // Rows added in a table's Data view count as edits too.
  const draftIds = useMemo(
    () => changedDraftTables(savedDrafts, drafts).filter((id) => tables.some((table) => table.id === id)),
    [savedDrafts, drafts, tables],
  );
  const names = useMemo(
    () => [
      ...(saved ? changesSince(saved, project) : []),
      ...draftIds.map((id) => `${tables.find((table) => table.id === id)?.name ?? "Table"} data`),
    ],
    [saved, project, draftIds, tables],
  );
  const save = useCallback(() => {
    saveProject(project.id);
    saveDrafts(draftIds);
  }, [saveProject, saveDrafts, project.id, draftIds]);
  const discard = () => {
    cancelProject(project.id);
    discardDrafts(draftIds);
  };
  const has = names.length > 0;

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

  if (!has) return null;
  const count = `${names.length} ${names.length === 1 ? "change" : "changes"}`;
  return (
    <>
      <div
        role="status"
        title={names.join(", ")}
        className="flex shrink-0 items-center gap-2 border-t bg-muted/60 px-3 py-2 text-sm min-[400px]:gap-3"
      >
        <span aria-hidden className="size-2 rounded-full bg-warning" />
        <span className="mr-auto min-w-0 truncate font-medium min-[400px]:mr-0">Unsaved changes</span>
        <span className="mr-auto hidden text-xs whitespace-nowrap text-muted-foreground min-[400px]:inline md:mr-0">{count}</span>
        <Button variant="ghost" size="sm" onClick={() => setConfirming(true)}>
          Discard
        </Button>
        <Button size="sm" onClick={save}>
          Save
        </Button>
      </div>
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
