import { useState, type DragEvent, type ReactNode } from "react";
import { ArrowDown, ArrowUp, ChevronDown, ChevronRight, FolderPlus, Trash2 } from "lucide-react";
import { InlineNameInput } from "@/components/inline-name-input";
import { Button } from "@/components/ui/button";
import type { UiElement, Widget } from "@/domain/model";
import type { Project } from "@/domain/project";
import { WIDGET_DEFS, patchWidget, widgetPath } from "@/domain/widgets";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { WIDGET_MOVE_TYPE, isWidgetDrag, useWidgetActions } from "./use-widget-actions";
import { resolveWidgetTreeVisual } from "./widget-style";

/** A hierarchical List View for choosing, moving, and removing widgets in a Screen or Block. */
export function WidgetTree({ project, owner }: { project: Project; owner: UiElement }) {
  const selectedId = useStudioStore((state) => state.selectedNodeId);
  const select = useStudioStore((state) => state.selectNode);
  const { add, place, remove, nudge } = useWidgetActions(project, owner);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const [renamingId, setRenamingId] = useState<string | null>(null);
  const [collapsedIds, setCollapsedIds] = useState<Set<string>>(() => new Set());
  const [dropTarget, setDropTarget] = useState<string | null>(null);
  const visibleCollapsedIds = new Set(collapsedIds);
  if (selectedId) {
    for (const ancestor of widgetPath(owner.widgets, selectedId).slice(0, -1)) visibleCollapsedIds.delete(ancestor.id);
  }

  const acceptDrop = (event: DragEvent) => {
    if (isWidgetDrag(event.dataTransfer)) event.preventDefault();
  };

  const placeDrop = (event: DragEvent, parentId: string | null, index: number) => {
    event.preventDefault();
    event.stopPropagation();
    setDropTarget(null);
    place(event.dataTransfer, parentId, index);
  };

  const placeInto = (event: DragEvent, parent: Widget) => {
    if (!WIDGET_DEFS[parent.type].container) return;
    placeDrop(event, parent.id, parent.children.length);
  };

  const marker = (id: string, edge: "before" | "after", parentId: string | null, index: number) => {
    const key = `${id}:${edge}`;
    return (
      <div
        aria-label={`Drop ${edge} ${id}`}
        onDragOver={acceptDrop}
        onDragEnter={() => setDropTarget(key)}
        onDragLeave={() => setDropTarget(null)}
        onDrop={(event) => placeDrop(event, parentId, index)}
        className={cn("relative z-10 h-1 rounded-full", dropTarget === key && "bg-primary")}
      />
    );
  };

  const renderRows = (widgets: Widget[], parentId: string | null): ReactNode => (
    <ul aria-label={parentId ? "Nested blocks" : "Widget list"} className="min-w-0">
      {widgets.map((widget, index) => {
        const { icon: Icon, colorClass, kindLabel } = resolveWidgetTreeVisual(widget);
        const selected = selectedId === widget.id;
        const container = WIDGET_DEFS[widget.type].container;
        const collapsed = visibleCollapsedIds.has(widget.id);
        const beforeIndex = index;
        const afterIndex = index + 1;
        return (
          <li key={widget.id} className="group/row">
            {marker(widget.id, "before", parentId, beforeIndex)}
            <div
              draggable
              onDragStart={(event) => {
                event.dataTransfer.setData(WIDGET_MOVE_TYPE, widget.id);
                event.dataTransfer.effectAllowed = "move";
              }}
              onDragOver={acceptDrop}
              onDragEnter={() => container && setDropTarget(`${widget.id}:inside`)}
              onDragLeave={() => setDropTarget(null)}
              onDrop={(event) => container ? placeInto(event, widget) : placeDrop(event, parentId, afterIndex)}
              className={cn("flex items-center gap-0.5 rounded pr-1 text-sm hover:bg-accent", selected && "bg-accent", dropTarget === `${widget.id}:inside` && "outline outline-1 outline-primary")}
              style={{ paddingLeft: "4px" }}
            >
              {container ? (
                <button
                  type="button"
                  aria-label={`${collapsed ? "Expand" : "Collapse"} ${widget.name}`}
                  aria-expanded={!collapsed}
                  onClick={() => setCollapsedIds((current) => {
                    const next = new Set(current);
                    if (next.has(widget.id)) next.delete(widget.id);
                    else next.add(widget.id);
                    return next;
                  })}
                  className="grid size-6 shrink-0 place-items-center rounded hover:bg-muted focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
                >
                  {collapsed ? <ChevronRight className="size-3.5" /> : <ChevronDown className="size-3.5" />}
                </button>
              ) : <span className="size-6 shrink-0" />}
              {renamingId === widget.id ? (
                <span className="flex min-w-0 flex-1 items-center gap-1.5 py-0.5">
                  <Icon className={cn("size-3.5 shrink-0", colorClass)} aria-hidden="true" />
                  <InlineNameInput
                    value={widget.name}
                    label={`Rename ${widget.name}`}
                    className="h-6 min-w-0 flex-1 px-1.5 text-sm"
                    onCommit={(name) => {
                      updateElement<UiElement>(project.id, owner.id, (current) => patchWidget(current, widget.id, { name }));
                      setRenamingId(null);
                    }}
                    onCancel={() => setRenamingId(null)}
                  />
                </span>
              ) : (
              <button
                type="button"
                aria-pressed={selected}
                onClick={() => select(widget.id)}
                onDoubleClick={() => setRenamingId(widget.id)}
                onKeyDown={(event) => {
                  if (!event.altKey || (event.key !== "ArrowUp" && event.key !== "ArrowDown")) return;
                  event.preventDefault();
                  nudge(widget.id, event.key === "ArrowUp" ? -1 : 1);
                }}
                className="flex min-w-0 flex-1 items-center gap-1.5 rounded py-1 text-left focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
                title={`${widget.name} · ${kindLabel}`}
              >
                <Icon className={cn("size-3.5 shrink-0", colorClass)} aria-hidden="true" />
                <span className="min-w-0 truncate">{widget.name}</span>
              </button>
              )}
              <span className="flex shrink-0 opacity-100 sm:opacity-0 sm:group-focus-within/row:opacity-100 sm:group-hover/row:opacity-100">
                <Button variant="ghost" size="icon-xs" aria-label={`Move ${widget.name} up`} disabled={index === 0} onClick={() => nudge(widget.id, -1)}>
                  <ArrowUp className="size-3.5" />
                </Button>
                <Button variant="ghost" size="icon-xs" aria-label={`Move ${widget.name} down`} disabled={index === widgets.length - 1} onClick={() => nudge(widget.id, 1)}>
                  <ArrowDown className="size-3.5" />
                </Button>
                <Button variant="ghost" size="icon-xs" aria-label={`Delete ${widget.name}`} onClick={() => remove(widget.id)}>
                  <Trash2 className="size-3.5" />
                </Button>
              </span>
            </div>
            {container && !collapsed && widget.children.length > 0 && (
              <div className="ml-3 border-l pl-1">{renderRows(widget.children, widget.id)}</div>
            )}
            {marker(widget.id, "after", parentId, afterIndex)}
          </li>
        );
      })}
      {widgets.length === 0 && parentId && (
        <li className="px-2 py-2 text-xs text-muted-foreground">Drop a widget here to add it to this container.</li>
      )}
    </ul>
  );

  const rootDrop = (event: DragEvent) => {
    event.preventDefault();
    placeDrop(event, null, owner.widgets.length);
  };

  return (
    <section aria-label="List View" className="flex h-full min-h-0 flex-col" onDragOver={acceptDrop} onDrop={rootDrop}>
      <div className="flex items-center px-2 pb-1">
        <Button type="button" variant="ghost" size="xs" onClick={() => setRenamingId(add("folder"))}>
          <FolderPlus className="size-3.5" /> New folder
        </Button>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto px-2">
        {owner.widgets.length === 0 ? (
          <p className="px-2 py-3 text-xs text-muted-foreground">This {owner.kind === "screen" ? "Screen" : "Block"} is empty. Pick a widget from the Toolbox to get started.</p>
        ) : renderRows(owner.widgets, null)}
      </div>
    </section>
  );
}
