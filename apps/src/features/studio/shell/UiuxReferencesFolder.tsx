import { useMemo, useState } from "react";
import { ChevronRight, Layout, Plus, Trash2 } from "lucide-react";
import { DialogBody, ScrollableDialogContent } from "@/components/scrollable-dialog";
import { Button } from "@/components/ui/button";
import { Dialog, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import type { ScreenElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/store/projects-store";
import { ImportPicker, type PickerGroup } from "./ImportPicker";

function UiuxScreensDialog({ refProject, onClose }: { refProject: Project; onClose: () => void }) {
  const screens = refProject.elements.filter((el): el is ScreenElement => el.kind === "screen");
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <ScrollableDialogContent className="sm:max-w-md">
        <DialogHeader className="px-6 pt-6">
          <DialogTitle>{refProject.name}</DialogTitle>
          <DialogDescription>UI/UX Prototype reference ({screens.length} HTML screens).</DialogDescription>
        </DialogHeader>
        <DialogBody>
          {screens.length === 0 ? (
            <p className="text-xs text-muted-foreground">This UI/UX prototype has no screens yet.</p>
          ) : (
            <ul className="grid text-sm">
              {screens.map((sc) => (
                <li key={sc.id} className="flex justify-between gap-4 border-b py-1.5">
                  <span>{sc.name}</span>
                  <span className="font-mono text-xs text-muted-foreground">{sc.route || "/"}</span>
                </li>
              ))}
            </ul>
          )}
        </DialogBody>
      </ScrollableDialogContent>
    </Dialog>
  );
}

/** UI/UX Prototype projects linked as visual & AI implementation references for Frontend projects. */
export function UiuxReferencesFolder({ project }: { project: Project }) {
  const projects = useProjectsStore((state) => state.projects);
  const addUiuxImport = useProjectsStore((state) => state.addUiuxImport);
  const removeUiuxImport = useProjectsStore((state) => state.removeUiuxImport);
  const [expanded, setExpanded] = useState(false);
  const [importing, setImporting] = useState(false);
  const [viewing, setViewing] = useState<Project | null>(null);

  const uiuxProjects = useMemo(() => projects.filter((p) => p.kind === "uiux"), [projects]);
  const linkedProjects = useMemo(
    () =>
      (project.uiuxImports ?? [])
        .map((ref) => uiuxProjects.find((p) => p.id === ref.projectId))
        .filter((p): p is Project => p !== undefined),
    [project.uiuxImports, uiuxProjects],
  );

  const groups: PickerGroup[] = useMemo(
    () =>
      uiuxProjects.length === 0
        ? []
        : [
            {
              id: "uiux-prototypes",
              name: "UI/UX Prototypes",
              items: uiuxProjects.map((p) => {
                const count = p.elements.filter((e) => e.kind === "screen").length;
                return { key: p.id, name: p.name, note: `${count} ${count === 1 ? "screen" : "screens"}` };
              }),
            },
          ],
    [uiuxProjects],
  );

  return (
    <li>
      <div className="flex items-center">
        <button
          type="button"
          aria-expanded={expanded}
          onClick={() => setExpanded(!expanded)}
          className="flex min-w-0 flex-1 items-center gap-1 rounded px-2 py-1 text-sm font-medium hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
        >
          <ChevronRight className={cn("size-3.5 shrink-0 transition-transform", expanded && "rotate-90")} />
          <span className="min-w-0 break-words">UI/UX References</span>
        </button>
        <Button variant="ghost" size="icon-xs" aria-label="Link UI/UX reference" onClick={() => setImporting(true)}>
          <Plus className="size-4" />
        </Button>
      </div>

      {expanded && (
        <ul className="ml-3 border-l pl-1">
          {linkedProjects.length === 0 && (
            <li className="px-2 py-1 text-xs text-muted-foreground">Use + to link a UI/UX prototype.</li>
          )}
          {linkedProjects.map((refProj) => (
            <li key={refProj.id} className="group flex items-center gap-1 pr-1">
              <button
                type="button"
                onClick={() => setViewing(refProj)}
                className="flex min-w-0 flex-1 items-center gap-1.5 rounded px-2 py-1 text-left text-sm hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
              >
                <Layout className="size-3.5 shrink-0 text-muted-foreground" />
                <span className="min-w-0 truncate">{refProj.name}</span>
              </button>
              <Button
                variant="ghost"
                size="icon-xs"
                aria-label={`Remove ${refProj.name} reference`}
                className="opacity-0 group-hover:opacity-100"
                onClick={() => removeUiuxImport(project.id, refProj.id)}
              >
                <Trash2 className="size-3.5 text-muted-foreground" />
              </Button>
            </li>
          ))}
        </ul>
      )}

      {importing && (
        <ImportPicker
          title="Link UI/UX Reference"
          description="Attach a UI/UX Prototype project so developers and AI know which HTML screens this Frontend implements."
          groupsLabel="Workspace"
          itemsLabel="UI/UX Prototypes"
          emptyMessage="No UI/UX Prototype project exists yet. Create one from Projects -> New Project -> UI/UX."
          blockedMessage=""
          groups={groups}
          current={(project.uiuxImports ?? []).map((r) => r.projectId)}
          onSave={({ add, remove }) => {
            for (const id of remove) removeUiuxImport(project.id, id);
            for (const id of add) addUiuxImport(project.id, id);
            return [];
          }}
          onClose={() => setImporting(false)}
        />
      )}

      {viewing && <UiuxScreensDialog refProject={viewing} onClose={() => setViewing(null)} />}
    </li>
  );
}
