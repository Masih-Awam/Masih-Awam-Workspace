import { useState, type DragEvent, type ReactNode } from "react";
import { ArrowDown, ArrowUp, ChevronDown, ChevronRight, PanelLeftClose, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { UiElement, Widget, WidgetType } from "@/domain/model";
import type { Project } from "@/domain/project";
import { WIDGET_DEFS, findWidget, widgetPath } from "@/domain/widgets";
import { cn } from "@/lib/utils";
import { useStudioStore } from "@/store/studio-store";
import { WIDGET_DRAG_TYPE, WIDGET_MOVE_TYPE, useWidgetActions } from "./use-widget-actions";
import { WIDGET_ICONS } from "./widget-style";

/** A hierarchical List View for choosing, moving, and removing widgets in a Screen or Block. */
export function WidgetTree({ project, owner, onClose, onSelect }: { project: Project; owner: UiElement; onClose?: () => void; onSelect?: () => void }) {
  const selectedId = useStudioStore((state) => state.selectedNodeId);
  const select = useStudioStore((state) => state.selectNode);
  const { addAt, remove, nudge, move } = useWidgetActions(project, owner);
  const [collapsedIds, setCollapsedIds] = useState<Set<string>>(() => new Set());
  const [dropTarget, setDropTarget] = useState<string | null>(null);
  const visibleCollapsedIds = new Set(collapsedIds);
  if (selectedId) {
    for (const ancestor of widgetPath(owner.widgets, selectedId).slice(0, -1)) visibleCollapsedIds.delete(ancestor.id);
  }

  const acceptDrop = (event: DragEvent) => {
    const types = event.dataTransfer.types;
    if (types.includes(WIDGET_DRAG_TYPE) || types.includes(WIDGET_MOVE_TYPE)) event.preventDefault();
  };

  const placeDrop = (event: DragEvent, parentId: string | null, index: number) => {
    event.preventDefault();
    event.stopPropagation();
    setDropTarget(null);
    const type = event.dataTransfer.getData(WIDGET_DRAG_TYPE) as WidgetType;
    if (type && WIDGET_DEFS[type]) {
      addAt(type, parentId, index);
      return;
    }
    const movingId = event.dataTransfer.getData(WIDGET_MOVE_TYPE);
    if (!movingId) return;
    const siblings = parentId ? findWidget(owner.widgets, parentId)?.children ?? [] : owner.widgets;
    const withoutMoving = siblings.filter((widget) => widget.id !== movingId);
    const movingIndex = siblings.findIndex((widget) => widget.id === movingId);
    const adjustedIndex = movingIndex >= 0 && movingIndex < index ? index - 1 : index;
    move(movingId, parentId, Math.max(0, Math.min(adjustedIndex, withoutMoving.length)));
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
        const Icon = WIDGET_ICONS[widget.type];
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
              <button
                type="button"
                aria-pressed={selected}
                onClick={() => {
                  onSelect?.();
                  select(widget.id);
                }}
                onKeyDown={(event) => {
                  if (!event.altKey || (event.key !== "ArrowUp" && event.key !== "ArrowDown")) return;
                  event.preventDefault();
                  nudge(widget.id, event.key === "ArrowUp" ? -1 : 1);
                }}
                className="flex min-w-0 flex-1 items-center gap-1.5 rounded py-1 text-left focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
                title={`${widget.name} · ${WIDGET_DEFS[widget.type].label}`}
              >
                <Icon className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
                <span className="min-w-0 truncate">{widget.name}</span>
              </button>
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
      <div className="flex items-center justify-between px-2 pb-1">
        <h3 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">List View</h3>
        {onClose && <Button variant="ghost" size="icon-xs" aria-label="Close List View" onClick={onClose}><PanelLeftClose className="size-4" /></Button>}
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto">
        {owner.widgets.length === 0 ? (
          <p className="px-2 py-3 text-xs text-muted-foreground">This {owner.kind === "screen" ? "Screen" : "Block"} is empty. Use Add block to get started.</p>
        ) : renderRows(owner.widgets, null)}
      </div>
      {owner.widgets.length > 0 && <div className="border-t px-2 pt-1 text-[10px] text-muted-foreground">Alt + ↑ / ↓ moves the selected widget.</div>}
    </section>
  );
}
