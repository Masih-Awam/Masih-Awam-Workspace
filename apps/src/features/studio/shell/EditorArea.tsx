import { useMemo } from "react";
import { X } from "lucide-react";
import type { ModelElement } from "@/domain/model";
import { changedDraftTables, changedElementIds } from "@/domain/pending";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/store/projects-store";
import { elementIdForTab, isDataTab, useStudioStore } from "@/store/studio-store";
import { EditorFor } from "../editors/EditorFor";
import { TableDataEditor } from "../editors/TableDataEditor";
import { ElementIcon } from "./ElementIcon";
import { UnsavedBar } from "./UnsavedBar";

export function EditorArea({ project }: { project: Project }) {
  const openIds = useStudioStore((state) => state.openIds);
  const activeId = useStudioStore((state) => state.activeId);
  const activate = useStudioStore((state) => state.activate);
  const close = useStudioStore((state) => state.closeElement);

  const open = openIds
    .map((id) => ({ id, element: project.elements.find((element) => element.id === elementIdForTab(id)) }))
    .filter((tab): tab is { id: string; element: ModelElement } => tab.element !== undefined);
  const active = open.find((tab) => tab.id === activeId) ?? null;
  const saved = useProjectsStore((state) => state.pending[project.id]);
  const dirty = useMemo(() => new Set(saved ? changedElementIds(saved, project) : []), [saved, project]);
  const drafts = useStudioStore((state) => state.dataDrafts);
  const savedDrafts = useStudioStore((state) => state.savedDataDrafts);
  const draftDirty = useMemo(() => new Set(changedDraftTables(savedDrafts, drafts)), [savedDrafts, drafts]);

  return (
    <section aria-label="Editor" className="relative flex h-full min-w-0 flex-col">
      <div role="tablist" className="flex h-9 shrink-0 overflow-x-auto overflow-y-hidden border-b bg-muted/40">
        {open.map(({ id, element }) => {
          const selected = id === activeId;
          const data = isDataTab(id);
          return (
            <div
              key={id}
              className={cn(
                "flex shrink-0 items-center border-r text-sm",
                selected ? "bg-background" : "text-muted-foreground hover:bg-accent/60",
              )}
            >
              <button
                type="button"
                role="tab"
                aria-selected={selected}
                onClick={() => activate(id)}
                className="flex items-center gap-1.5 py-2 pr-1 pl-3 focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
              >
                <ElementIcon element={element} className="size-3.5" />
                {element.name || "(unnamed)"}{data ? " · Data" : ""}
                {(data ? draftDirty.has(element.id) : dirty.has(element.id)) && (
                  <span role="img" aria-label="Unsaved changes" className="ml-0.5 size-2 rounded-full bg-warning" />
                )}
              </button>
              <button
                type="button"
                aria-label={`Close ${element.name || "editor"}${data ? " data" : ""}`}
                onClick={() => close(id)}
                className="mr-1 rounded p-1 hover:bg-accent focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
              >
                <X className="size-3" />
              </button>
            </div>
          );
        })}
      </div>

      <div className="min-h-0 flex-1">
        {active ? (
          isDataTab(active.id) && active.element.kind === "entity" ? (
            <TableDataEditor entity={active.element} project={project} />
          ) : <EditorFor project={project} element={active.element} />
        ) : (
          <div className="flex h-full items-center justify-center p-6 text-center">
            <div>
              <p className="font-medium">{project.name}</p>
              <p className="mt-1 text-sm text-muted-foreground">
                Double-click an element in the tree to open it here.
              </p>
            </div>
          </div>
        )}
      </div>
      <UnsavedBar project={project} />
    </section>
  );
}
