import { useState, type DragEvent, type ReactNode } from "react";
import { ArrowDown, ArrowUp, ChevronDown, ChevronRight, FolderPlus, Trash2, X } from "lucide-react";
import { InlineNameInput } from "@/components/inline-name-input";
import { Button } from "@/components/ui/button";
import { ScrollArea } from "@/components/ui/scroll-area";
import type { UiElement, Widget } from "@/domain/model";
import type { Project } from "@/domain/project";
import { WIDGET_DEFS, patchWidget, widgetPath } from "@/domain/widgets";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { WIDGET_MOVE_TYPE, isWidgetDrag, useWidgetActions } from "../use-widget-actions";
import { resolveWidgetTreeVisual } from "../widget-style";

/**
 * Webflow-style Navigator drawer with emerald container cubes, vertical indent guide lines,
 * drag-and-drop reordering, and inline double-click renaming.
 */
export function NavigatorDrawer({
  project,
  owner,
  onClose,
}: {
  project: Project;
  owner: UiElement;
  onClose: () => void;
}) {
  const selectedId = useStudioStore((s) => s.selectedNodeId);
  const select = useStudioStore((s) => s.selectNode);
  const { add, place, remove, nudge } = useWidgetActions(project, owner);
  const updateElement = useProjectsStore((s) => s.updateElement);
  const [renamingId, setRenamingId] = useState<string | null>(null);
  const [collapsedIds, setCollapsedIds] = useState<Set<string>>(() => new Set());
  const [dropTarget, setDropTarget] = useState<string | null>(null);

  const visibleCollapsedIds = new Set(collapsedIds);
  if (selectedId) {
    for (const ancestor of widgetPath(owner.widgets, selectedId).slice(0, -1)) {
      visibleCollapsedIds.delete(ancestor.id);
    }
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

  const marker = (id: string, edge: "before" | "after", parentId: string | null, index: number) => {
    const key = `${id}:${edge}`;
    return (
      <div
        aria-label={`Drop ${edge} ${id}`}
        onDragOver={acceptDrop}
        onDragEnter={() => setDropTarget(key)}
        onDragLeave={() => setDropTarget(null)}
        onDrop={(e) => placeDrop(e, parentId, index)}
        className={cn("relative z-10 h-0.5 rounded-full", dropTarget === key && "bg-ring")}
      />
    );
  };

  const renderRows = (widgets: Widget[], parentId: string | null): ReactNode => (
    <ul aria-label={parentId ? "Nested elements" : "Navigator tree"} className="min-w-0">
      {widgets.map((widget, index) => {
        const container = WIDGET_DEFS[widget.type].container;
        const { icon: Icon, colorClass, kindLabel } = resolveWidgetTreeVisual(widget);
        const selected = selectedId === widget.id;
        const collapsed = visibleCollapsedIds.has(widget.id);

        return (
          <li key={widget.id}>
            {marker(widget.id, "before", parentId, index)}
            <div
              draggable
              onDragStart={(e) => {
                e.dataTransfer.setData(WIDGET_MOVE_TYPE, widget.id);
                e.dataTransfer.effectAllowed = "move";
              }}
              onDragOver={acceptDrop}
              onDragEnter={() => container && setDropTarget(`${widget.id}:inside`)}
              onDragLeave={() => setDropTarget(null)}
              onDrop={(e) => (container ? placeDrop(e, widget.id, widget.children.length) : placeDrop(e, parentId, index + 1))}
              className={cn(
                "group/row relative flex items-center gap-1 rounded-md px-1 py-0.5 text-xs transition-colors",
                selected ? "bg-accent text-foreground" : "text-muted-foreground hover:bg-accent/50 hover:text-foreground",
                dropTarget === `${widget.id}:inside` && "outline outline-1 outline-ring",
              )}
            >
              {container ? (
                <button
                  type="button"
                  aria-label={`${collapsed ? "Expand" : "Collapse"} ${widget.name}`}
                  aria-expanded={!collapsed}
                  onClick={() =>
                    setCollapsedIds((curr) => {
                      const next = new Set(curr);
                      if (next.has(widget.id)) next.delete(widget.id);
                      else next.add(widget.id);
                      return next;
                    })
                  }
                  className="grid size-4 shrink-0 place-items-center rounded hover:bg-muted"
                >
                  {collapsed ? <ChevronRight className="size-3" /> : <ChevronDown className="size-3" />}
                </button>
              ) : (
                <span className="w-3 shrink-0" />
              )}

              {renamingId === widget.id ? (
                <span className="flex min-w-0 flex-1 items-center gap-1.5 py-0.5">
                  <Icon className={cn("size-3.5 shrink-0", colorClass)} aria-hidden="true" />
                  <InlineNameInput
                    value={widget.name}
                    label={`Rename ${widget.name}`}
                    className="h-5 min-w-0 flex-1 px-1 text-xs"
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
                  title={`${widget.name} · ${kindLabel}`}
                  aria-pressed={selected}
                  onClick={() => select(widget.id)}
                  onDoubleClick={() => setRenamingId(widget.id)}
                  className="flex min-w-0 flex-1 items-center gap-1.5 py-1 text-left focus-visible:outline-none"
                >
                  <Icon className={cn("size-3.5 shrink-0", colorClass)} aria-hidden="true" />
                  <span className={cn("min-w-0 truncate", selected && "font-medium text-foreground")}>{widget.name}</span>
                </button>
              )}

              <span
                className={cn(
                  "pointer-events-none absolute top-1/2 right-1 hidden -translate-y-1/2 items-center rounded pl-1 shadow-xs group-focus-within/row:pointer-events-auto group-focus-within/row:flex group-hover/row:pointer-events-auto group-hover/row:flex",
                  selected ? "bg-accent/95" : "bg-card/95",
                )}
              >
                <Button variant="ghost" size="icon-xs" aria-label={`Move ${widget.name} up`} disabled={index === 0} onClick={() => nudge(widget.id, -1)}>
                  <ArrowUp className="size-3" />
                </Button>
                <Button variant="ghost" size="icon-xs" aria-label={`Move ${widget.name} down`} disabled={index === widgets.length - 1} onClick={() => nudge(widget.id, 1)}>
                  <ArrowDown className="size-3" />
                </Button>
                <Button variant="ghost" size="icon-xs" aria-label={`Delete ${widget.name}`} onClick={() => remove(widget.id)}>
                  <Trash2 className="size-3" />
                </Button>
              </span>
            </div>
            {container && !collapsed && (widget.children?.length ?? 0) > 0 && (
              <div className="ml-2.5 border-l border-border/50 pl-1">{renderRows(widget.children ?? [], widget.id)}</div>
            )}
            {marker(widget.id, "after", parentId, index + 1)}
          </li>
        );
      })}
    </ul>
  );

  return (
    <aside
      aria-label="Navigator"
      onDragOver={acceptDrop}
      onDrop={(e) => {
        e.preventDefault();
        placeDrop(e, null, owner.widgets.length);
      }}
      className="flex h-full min-h-0 w-full min-w-0 flex-col bg-card"
    >
      <div className="flex h-11 shrink-0 items-center gap-1 border-b border-border px-4">
        <span className="text-xs font-semibold text-foreground">Navigator</span>
        <div className="ml-auto flex items-center gap-0.5">
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            title="New folder"
            aria-label="New folder"
            onClick={() => setRenamingId(add("folder"))}
          >
            <FolderPlus className="size-3.5" />
          </Button>
          <button
            type="button"
            aria-label="Close navigator"
            onClick={onClose}
            className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-foreground"
          >
            <X className="size-3.5" />
          </button>
        </div>
      </div>

      <ScrollArea className="min-h-0 flex-1 px-2 py-2">
        {owner.widgets.length === 0 ? (
          <p className="px-2 py-4 text-xs text-muted-foreground">
            This {owner.kind === "screen" ? "Screen" : "Block"} is empty. Add elements from the + menu.
          </p>
        ) : (
          renderRows(owner.widgets, null)
        )}
      </ScrollArea>
    </aside>
  );
}
