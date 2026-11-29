import { type DragEvent } from "react";
import { ArrowDown, ArrowUp, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { UiElement, WidgetType } from "@/domain/model";
import type { Project } from "@/domain/project";
import { WIDGET_DEFS, walkWidgets } from "@/domain/widgets";
import { cn } from "@/lib/utils";
import { useStudioStore } from "@/store/studio-store";
import { WIDGET_DRAG_TYPE, WIDGET_MOVE_TYPE, useWidgetActions } from "./use-widget-actions";
import { WIDGET_ICONS } from "./widget-style";

/**
 * The widgets of a screen or block as a tree, the way OutSystems lists them: what is inside what, in order. Click to
 * select, drag a widget from the toolbox or from the tree onto a row to put it in (a container) or after it.
 */
export function WidgetTree({ project, owner }: { project: Project; owner: UiElement }) {
  const selectedId = useStudioStore((state) => state.selectedNodeId);
  const select = useStudioStore((state) => state.selectNode);
  const { add, remove, nudge, move } = useWidgetActions(project, owner);
  const rows = walkWidgets(owner.widgets);

  const drop = (event: DragEvent, targetId: string | null) => {
    event.preventDefault();
    event.stopPropagation();
    const type = event.dataTransfer.getData(WIDGET_DRAG_TYPE) as WidgetType;
    const moving = event.dataTransfer.getData(WIDGET_MOVE_TYPE);
    if (type && WIDGET_DEFS[type]) {
      add(type, targetId);
      return;
    }
    if (!moving || moving === targetId) return;
    const target = rows.find((row) => row.widget.id === targetId);
    if (!target) return move(moving, null, owner.widgets.length);
    if (WIDGET_DEFS[target.widget.type].container) return move(moving, target.widget.id, target.widget.children.length);
    const siblings = target.parent ? target.parent.children : owner.widgets;
    move(moving, target.parent?.id ?? null, siblings.findIndex((entry) => entry.id === target.widget.id) + 1);
  };
  const over = (event: DragEvent) => {
    if (event.dataTransfer.types.includes(WIDGET_DRAG_TYPE) || event.dataTransfer.types.includes(WIDGET_MOVE_TYPE)) event.preventDefault();
  };

  return (
    <div className="flex min-h-0 flex-col" onDragOver={over} onDrop={(event) => drop(event, null)}>
      <h3 className="px-2 pb-1 text-xs font-semibold tracking-wide text-muted-foreground uppercase">Widget Tree</h3>
      {rows.length === 0 ? (
        <p className="px-2 py-3 text-xs text-muted-foreground">Nothing here yet. Click a widget in the toolbox, or drag it here.</p>
      ) : (
        <ul aria-label="Widget tree" className="min-h-0 overflow-y-auto">
          {rows.map(({ widget, depth }, index) => {
            const Icon = WIDGET_ICONS[widget.type];
            const selected = selectedId === widget.id;
            return (
              <li key={widget.id} className="group/row">
                <div
                  draggable
                  onDragStart={(event) => {
                    event.dataTransfer.setData(WIDGET_MOVE_TYPE, widget.id);
                    event.dataTransfer.effectAllowed = "move";
                  }}
                  onDragOver={over}
                  onDrop={(event) => drop(event, widget.id)}
                  className={cn("flex items-center gap-1 rounded pr-1 text-sm hover:bg-accent", selected && "bg-accent")}
                  style={{ paddingLeft: `${depth * 14 + 4}px` }}
                >
                  <button
                    type="button"
                    aria-pressed={selected}
                    onClick={() => select(widget.id)}
                    className="flex min-w-0 flex-1 items-center gap-1.5 rounded py-1 text-left focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
                  >
                    <Icon className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
                    <span className="min-w-0 truncate" title={`${widget.name} · ${WIDGET_DEFS[widget.type].label}`}>{widget.name}</span>
                  </button>
                  <span className="flex shrink-0 opacity-0 group-focus-within/row:opacity-100 group-hover/row:opacity-100">
                    <Button variant="ghost" size="icon-xs" aria-label={`Move ${widget.name} up`} disabled={index === 0} onClick={() => nudge(widget.id, -1)}>
                      <ArrowUp className="size-3.5" />
                    </Button>
                    <Button variant="ghost" size="icon-xs" aria-label={`Move ${widget.name} down`} onClick={() => nudge(widget.id, 1)}>
                      <ArrowDown className="size-3.5" />
                    </Button>
                    <Button variant="ghost" size="icon-xs" aria-label={`Delete ${widget.name}`} onClick={() => remove(widget.id)}>
                      <Trash2 className="size-3.5" />
                    </Button>
                  </span>
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
