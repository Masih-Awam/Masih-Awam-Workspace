import { useEffect, useMemo, useState } from "react";
import { Eye, Monitor, Pencil, Play, Smartphone, Square, Tablet, Type } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { UiElement } from "@/domain/model";
import { codeClasses, findWidget, patchWidget, widgetPath } from "@/domain/widgets";
import type { Project } from "@/domain/project";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { startRun, stopRun } from "../../debug";
import { EditableTitle } from "../EditableTitle";
import { BlockInserter } from "./BlockInserter";
import { WidgetPreview } from "./WidgetPreview";
import { useWidgetActions } from "./use-widget-actions";
import { useWidgetTailwind } from "./use-widget-tailwind";
import { tailwindTheme } from "@/lib/tailwind-theme";
import { VIEWPORTS } from "@/domain/ui-styles";
import { withDesignSystem } from "@/domain/design-system";

/**
 * A screen or a block: a canvas that draws its widgets at the chosen screen size, in the same shell as every other
 * editor. The Toolbox adds widgets, the List View beside it picks and moves them, and Properties sets the selected one.
 * Run opens it and closes it again, running what its lifecycle events run, in the order they happen.
 */
export function UiEditor({ project: own, element }: { project: Project; element: UiElement }) {
  const projects = useProjectsStore((state) => state.projects);
  // What the screen can use: the project's own UI Components, and those of its Design System.
  const project = useMemo(() => withDesignSystem(own, projects), [own, projects]);
  const running = useStudioStore((state) => state.debugRunning);
  const selectedId = useStudioStore((state) => state.selectedNodeId);
  const select = useStudioStore((state) => state.selectNode);
  const selectElement = useStudioStore((state) => state.select);
  const viewport = useStudioStore((state) => state.viewport);
  const setViewport = useStudioStore((state) => state.setViewport);
  const setTreePanel = useStudioStore((state) => state.setTreePanel);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const actions = useWidgetActions(project, element);
  useWidgetTailwind(codeClasses(project, tailwindTheme));
  const [mode, setMode] = useState<"edit" | "preview">("edit");
  const [inserterOpen, setInserterOpen] = useState(false);
  const [insertionPoint, setInsertionPoint] = useState<{ parentId: string | null; index: number }>({ parentId: null, index: element.widgets.length });
  const [editingTextId, setEditingTextId] = useState<string | null>(null);
  const selectedWidget = selectedId ? findWidget(element.widgets, selectedId) : undefined;
  const selectWidget = (id: string | null) => {
    select(id);
    if (id) setTreePanel("widgets");
  };

  useEffect(() => {
    if (selectedId && !findWidget(element.widgets, selectedId)) {
      select(null);
    }
  }, [element.widgets, selectedId, select]);

  const openInserter = (parentId: string | null, index: number) => {
    setInsertionPoint({ parentId, index });
    setInserterOpen(true);
  };

  const insertBlock = (blockId: string) => actions.addBlock(blockId, insertionPoint.parentId, insertionPoint.index);
  const insertComponent = (componentId: string) => { actions.addComponent(componentId, insertionPoint.parentId, insertionPoint.index); setTreePanel("widgets"); };
  const selectRoot = () => { selectElement(element.id); select(null); };
  const selectParent = (id: string) => {
    const path = widgetPath(element.widgets, id);
    const parent = path.at(-2);
    if (parent) selectWidget(parent.id);
    else selectRoot();
  };

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-center gap-2 border-b px-3 py-1.5">
        <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-base" />
        <span className="text-xs text-muted-foreground">{element.kind === "screen" ? `Screen · ${element.route}` : "Block"}</span>
        <div className="ml-auto flex flex-wrap items-center gap-1">
          <div role="group" className="flex items-center rounded-md border p-0.5" aria-label="Canvas size">
            {VIEWPORTS.map((item) => {
              const Icon = item.id === "desktop" ? Monitor : item.id === "tablet" ? Tablet : Smartphone;
              return <Button key={item.id} type="button" variant={viewport === item.id ? "secondary" : "ghost"} size="icon-xs" title={item.label} aria-label={item.label} aria-pressed={viewport === item.id} onClick={() => setViewport(item.id)}><Icon className="size-3.5" /></Button>;
            })}
          </div>
          {selectedWidget?.type === "text" && mode === "edit" && editingTextId !== selectedWidget.id && (
            <Button type="button" variant="ghost" size="xs" onClick={() => setEditingTextId(selectedWidget.id)}>
              <Type className="size-3.5" /> Edit text
            </Button>
          )}
          <Button type="button" variant={mode === "edit" ? "secondary" : "ghost"} size="xs" aria-pressed={mode === "edit"} onClick={() => setMode("edit")}>
            <Pencil className="size-3.5" /> Edit
          </Button>
          <Button type="button" variant={mode === "preview" ? "secondary" : "ghost"} size="xs" aria-pressed={mode === "preview"} onClick={() => { setEditingTextId(null); setInserterOpen(false); setMode("preview"); }}>
            <Eye className="size-3.5" /> Preview
          </Button>
          <Button type="button" variant="outline" size="xs" onClick={() => (running ? stopRun() : void startRun(project, element))}>
            {running ? <Square className="size-3.5" /> : <Play className="size-3.5" />} {running ? "Stop" : "Run"}
          </Button>
        </div>
      </div>
      <div className="flex min-h-0 flex-1 flex-col">
        <WidgetPreview
          project={project}
          owner={element}
          mode={mode}
          viewport={viewport}
          onSelectRoot={selectRoot}
          onSelectParent={selectParent}
          onDuplicate={actions.duplicate}
          onRemove={actions.remove}
          onNudge={actions.nudge}
          editingTextId={editingTextId}
          onStartEditingText={(id) => { selectWidget(id); setEditingTextId(id); }}
          onChangeText={(id, text) => updateElement<UiElement>(project.id, element.id, (current) => patchWidget(current, id, { props: { text } }))}
          onFinishEditingText={() => setEditingTextId(null)}
          onInsertAt={openInserter}
          onPlace={(data, parentId, index) => { actions.place(data, parentId, index); setTreePanel("widgets"); }}
        />
      </div>
      <BlockInserter
        open={inserterOpen}
        project={project}
        owner={element}
        onOpenChange={setInserterOpen}
        onInsertBlock={insertBlock}
        onInsertComponent={insertComponent}
      />
    </div>
  );
}
