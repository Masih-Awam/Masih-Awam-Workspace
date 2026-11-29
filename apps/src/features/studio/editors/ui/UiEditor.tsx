import { useEffect, useState } from "react";
import { Eye, ListTree, Pencil, Plus, Play, Square, Type } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { UiElement, WidgetType } from "@/domain/model";
import { findWidget, patchWidget } from "@/domain/widgets";
import type { Project } from "@/domain/project";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { startRun, stopRun } from "../../debug";
import { EditableTitle } from "../EditableTitle";
import { BlockInserter } from "./BlockInserter";
import { WidgetPreview } from "./WidgetPreview";
import { WidgetTree } from "./WidgetTree";
import { useWidgetActions } from "./use-widget-actions";

/** A Screen or Block editor with a canvas, searchable inserter, and optional List View. */
export function UiEditor({ project, element }: { project: Project; element: UiElement }) {
  const running = useStudioStore((state) => state.debugRunning);
  const selectedId = useStudioStore((state) => state.selectedNodeId);
  const select = useStudioStore((state) => state.selectNode);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const actions = useWidgetActions(project, element);
  const [mode, setMode] = useState<"edit" | "preview">("edit");
  const [listOpen, setListOpen] = useState(false);
  const [inserterOpen, setInserterOpen] = useState(false);
  const [insertionPoint, setInsertionPoint] = useState<{ parentId: string | null; index: number }>({ parentId: null, index: element.widgets.length });
  const [editingTextId, setEditingTextId] = useState<string | null>(null);
  const selectedWidget = selectedId ? findWidget(element.widgets, selectedId) : undefined;

  useEffect(() => {
    if (selectedId && !findWidget(element.widgets, selectedId)) {
      select(null);
    }
  }, [element.widgets, selectedId, select]);

  const openInserter = (parentId: string | null, index: number) => {
    setInsertionPoint({ parentId, index });
    setInserterOpen(true);
  };

  const insertWidget = (type: WidgetType) => actions.addAt(type, insertionPoint.parentId, insertionPoint.index);
  const insertBlock = (blockId: string) => actions.addBlock(blockId, insertionPoint.parentId, insertionPoint.index);

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-center gap-1 border-b px-2 py-1.5 sm:px-3">
        <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="mr-1 text-sm" />
        <span className="text-xs text-muted-foreground">{element.kind === "screen" ? `Screen · ${element.route}` : "Block"}</span>
        <span className="ml-auto flex items-center gap-1">
          <Button type="button" variant="outline" size="xs" onClick={() => openInserter(null, element.widgets.length)}>
            <Plus className="size-3.5" /> Add block
          </Button>
          <Button type="button" variant={listOpen ? "secondary" : "ghost"} size="xs" aria-pressed={listOpen} onClick={() => setListOpen((open) => !open)}>
            <ListTree className="size-3.5" /> List View
          </Button>
          {selectedWidget?.type === "text" && mode === "edit" && editingTextId !== selectedWidget.id && (
            <Button type="button" variant="ghost" size="xs" onClick={() => setEditingTextId(selectedWidget.id)}>
              <Type className="size-3.5" /> Edit text
            </Button>
          )}
          <Button type="button" variant={mode === "edit" ? "secondary" : "ghost"} size="xs" aria-pressed={mode === "edit"} onClick={() => setMode("edit")}>
            <Pencil className="size-3.5" /> Edit
          </Button>
          <Button type="button" variant={mode === "preview" ? "secondary" : "ghost"} size="xs" aria-pressed={mode === "preview"} onClick={() => { setEditingTextId(null); setMode("preview"); }}>
            <Eye className="size-3.5" /> Preview
          </Button>
          <Button type="button" variant="outline" size="xs" onClick={() => (running ? stopRun() : void startRun(project, element))}>
            {running ? <Square className="size-3.5" /> : <Play className="size-3.5" />} {running ? "Stop" : "Run"}
          </Button>
        </span>
      </div>
      <div className="flex min-h-0 flex-1 flex-col sm:flex-row">
        {listOpen && (
          <aside className="max-h-48 min-h-0 border-b p-2 sm:w-60 sm:max-h-none sm:border-r sm:border-b-0">
            <WidgetTree project={project} owner={element} onClose={() => setListOpen(false)} onSelect={() => setEditingTextId(null)} />
          </aside>
        )}
        <div className="flex min-h-0 min-w-0 flex-1 flex-col">
          <WidgetPreview
            project={project}
            owner={element}
            mode={mode}
            editingTextId={editingTextId}
            onStartEditingText={(id) => { select(id); setEditingTextId(id); }}
            onChangeText={(id, text) => updateElement<UiElement>(project.id, element.id, (current) => patchWidget(current, id, { props: { text } }))}
            onFinishEditingText={() => setEditingTextId(null)}
            onInsertAt={openInserter}
          />
        </div>
      </div>
      <BlockInserter
        open={inserterOpen}
        project={project}
        owner={element}
        onOpenChange={setInserterOpen}
        onInsertWidget={insertWidget}
        onInsertBlock={insertBlock}
      />
    </div>
  );
}
