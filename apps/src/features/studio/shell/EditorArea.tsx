import { useEffect, useMemo, useRef } from "react";
import { X } from "lucide-react";
import { BrandMark } from "@/components/BrandMark";
import { projectSchemas, supportsSchemas } from "@/domain/database";
import { OVERVIEW_SCOPE } from "@/domain/diagram";
import { VARIABLE_TITLES, isVariableKind, type ModelElement } from "@/domain/model";
import { changedElementIds } from "@/domain/pending";
import type { Project } from "@/domain/project";
import { useLayout } from "@/lib/use-layout";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";
import { elementIdForTab, isDataTab, useStudioStore } from "@/features/studio/state/studio-store";
import { EditorFor } from "../editors/EditorFor";
import { TableDataEditor } from "../editors/TableDataEditor";
import { ElementIcon } from "./ElementIcon";
import { OpenTabsMenu } from "./OpenTabsMenu";
import { UnsavedBar } from "./UnsavedBar";

/** A variable list opens as one tab named for the list, not for the first variable in it. */
const tabTitle = (element: ModelElement) => (isVariableKind(element.kind) ? VARIABLE_TITLES[element.kind] : element.name || "(unnamed)");

export function EditorArea({ project }: { project: Project }) {
  const layout = useLayout();
  const openIds = useStudioStore((state) => state.openIds);
  const activeId = useStudioStore((state) => state.activeId);
  const diagramScope = useStudioStore((state) => state.diagramScope);
  const activate = useStudioStore((state) => state.activate);
  const close = useStudioStore((state) => state.closeElement);

  const schemas = useMemo(() => (supportsSchemas(project) ? projectSchemas(project) : []), [project]);
  const resolveTabTitle = (element: ModelElement, tabId: string) => {
    if (element.kind === "entityDiagram" && supportsSchemas(project)) {
      const scope =
        diagramScope === OVERVIEW_SCOPE || (diagramScope && schemas.includes(diagramScope))
          ? diagramScope
          : schemas.length > 1
            ? OVERVIEW_SCOPE
            : (schemas[0] ?? "public");
      return scope === OVERVIEW_SCOPE ? "Diagram · Overview" : `Diagram · ${scope}`;
    }
    return `${tabTitle(element)}${isDataTab(tabId) ? " · Data" : ""}`;
  };

  const open = openIds
    .map((id) => ({ id, element: project.elements.find((element) => element.id === elementIdForTab(id)) }))
    .filter((tab): tab is { id: string; element: ModelElement } => tab.element !== undefined);
  const active = open.find((tab) => tab.id === activeId) ?? null;
  const tabs = useRef<HTMLDivElement>(null);
  // Keep the active tab in view when many are open on a narrow screen.
  useEffect(() => {
    tabs.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: "nearest", inline: "nearest" });
  }, [activeId]);
  const saved = useProjectsStore((state) => state.pending[project.id]);
  const dirty = useMemo(() => new Set(saved ? changedElementIds(saved, project) : []), [saved, project]);

  return (
    <section aria-label="Editor" className="relative flex h-full min-w-0 flex-col">
      {layout === "mobile" ? (
        <OpenTabsMenu
          tabs={open}
          activeId={activeId}
          isDirty={(tab) => !isDataTab(tab.id) && dirty.has(tab.element.id)}
          getTitle={(tab) => resolveTabTitle(tab.element, tab.id)}
          onActivate={activate}
          onClose={close}
        />
      ) : (
        <div ref={tabs} role="tablist" className="flex h-9 shrink-0 touch-pan-x overflow-x-auto overflow-y-hidden border-b border-border bg-card/70">
          {open.map(({ id, element }) => {
            const selected = id === activeId;
            const data = isDataTab(id);
            return (
              <div
                key={id}
                className={cn(
                  "flex shrink-0 items-center border-r border-border text-sm",
                  selected
                    ? "bg-background text-foreground shadow-[inset_0_2px_0_0_var(--ring)]"
                    : "text-muted-foreground hover:bg-accent/50 hover:text-foreground",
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
                  {resolveTabTitle(element, id)}
                  {!data && dirty.has(element.id) && (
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
      )}
      <div className="min-h-0 flex-1">
        {active ? (
          isDataTab(active.id) && active.element.kind === "entity" ? (
            <TableDataEditor entity={active.element} project={project} />
          ) : <EditorFor project={project} element={active.element} />
        ) : (
          <div className="workspace-dot-grid flex h-full items-center justify-center p-6 text-center">
            <div>
              <BrandMark className="mx-auto mb-3 size-9" />
              <p className="font-medium tracking-[-0.02em]">{project.name}</p>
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
