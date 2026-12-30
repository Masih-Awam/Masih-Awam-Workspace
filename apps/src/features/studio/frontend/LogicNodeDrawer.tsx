import { useMemo, useState, type DragEvent } from "react";
import { ChevronDown, ChevronRight, Search, X } from "lucide-react";
import { Input } from "@/components/ui/input";
import { ScrollArea } from "@/components/ui/scroll-area";
import { NODE_DRAG_TYPE, nextPosition, nodesFor, owningBlock, placeNode } from "@/domain/flow";
import type { FlowElement, NodeType } from "@/domain/model";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { NODE_ICONS, nodeTint } from "../editors/flow/node-style";

const GROUPS = ["Control", "Data", "Logic", "Service", "Other"] as const;

/**
 * Docked left drawer for adding Logic flow nodes (Control, Data, Logic, Service),
 * supporting both drag-and-drop onto FlowCanvas and 1-click insertion.
 */
export function LogicNodeDrawer({
  project,
  action,
  onClose,
  onInserted,
}: {
  project: Project;
  action: FlowElement;
  onClose?: () => void;
  onInserted?: () => void;
}) {
  const [query, setQuery] = useState("");
  const [collapsed, setCollapsed] = useState<Set<string>>(() => new Set());
  const updateElement = useProjectsStore((s) => s.updateElement);
  const selectNode = useStudioStore((s) => s.selectNode);

  const available = useMemo(
    () => nodesFor(action.kind, project.kind, Boolean(owningBlock(action, project.elements))),
    [action, project.elements, project.kind],
  );

  const grouped = useMemo(() => {
    const q = query.trim().toLowerCase();
    return GROUPS.map((group) => ({
      group,
      items: available.filter((def) => def.group === group && (!q || def.label.toLowerCase().includes(q))),
    })).filter((entry) => entry.items.length > 0);
  }, [available, query]);

  const insertNode = (type: NodeType) => {
    let insertedId = "";
    updateElement<FlowElement>(project.id, action.id, (current) => {
      const { x, y } = nextPosition(current);
      const next = placeNode(current, type, x, y);
      insertedId = (next.nodes.find((n) => n.type === type) ?? next.nodes[next.nodes.length - 1]).id;
      return next;
    });
    if (insertedId) selectNode(insertedId);
    onInserted?.();
  };

  const onDragStart = (event: DragEvent, type: NodeType) => {
    event.dataTransfer.setData(NODE_DRAG_TYPE, type);
    event.dataTransfer.effectAllowed = "copy";
  };

  const forceOpen = query.trim().length > 0;

  return (
    <aside aria-label="Add node" className="flex h-full min-h-0 w-full min-w-0 flex-col bg-card">
      <div className="flex h-11 shrink-0 items-center justify-between border-b border-border px-4">
        <span className="text-xs font-semibold text-foreground">Add node</span>
        {onClose && (
          <button
            type="button"
            aria-label="Close node drawer"
            onClick={onClose}
            className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-foreground"
          >
            <X className="size-3.5" />
          </button>
        )}
      </div>

      <div className="border-b border-border px-4 py-2.5">
        <div className="relative">
          <Search className="pointer-events-none absolute top-2.5 left-2.5 size-3.5 text-muted-foreground" aria-hidden="true" />
          <Input
            aria-label="Search nodes"
            placeholder="Search flow nodes..."
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className="h-8 bg-secondary/60 pl-8 text-xs"
          />
        </div>
      </div>

      <ScrollArea className="min-h-0 flex-1">
        {grouped.length === 0 ? (
          <p className="px-3 py-6 text-center text-xs text-muted-foreground">No matching nodes.</p>
        ) : (
          grouped.map(({ group, items }) => {
            const isOpen = forceOpen || !collapsed.has(group);
            return (
              <div key={group} className="border-b border-border/70 px-4 py-3">
                <button
                  type="button"
                  aria-expanded={isOpen}
                  onClick={() =>
                    setCollapsed((prev) => {
                      const next = new Set(prev);
                      if (next.has(group)) next.delete(group);
                      else next.add(group);
                      return next;
                    })
                  }
                  className="flex w-full items-center justify-between py-1 text-left text-xs font-semibold text-foreground hover:text-ring"
                >
                  <span>{group}</span>
                  {isOpen ? <ChevronDown className="size-3.5 text-muted-foreground" /> : <ChevronRight className="size-3.5 text-muted-foreground" />}
                </button>
                {isOpen && (
                  <div className="mt-2 grid grid-cols-2 gap-1.5 pb-1">
                    {items.map((def) => {
                      const Icon = NODE_ICONS[def.type];
                      return (
                        <button
                          key={def.type}
                          type="button"
                          title={`Click or drag ${def.label}`}
                          draggable
                          onDragStart={(e) => onDragStart(e, def.type)}
                          onClick={() => insertNode(def.type)}
                          className="group flex flex-col items-center justify-center gap-1.5 rounded-lg border border-border bg-secondary/45 px-2 py-2.5 text-center transition-colors hover:border-ring/50 hover:bg-accent focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring cursor-grab active:cursor-grabbing"
                        >
                          <span className={cn("grid size-7 place-items-center rounded-md", nodeTint(def.type, def.group))}>
                            <Icon className="size-4" aria-hidden="true" />
                          </span>
                          <span className="w-full truncate text-[10px] font-medium text-muted-foreground group-hover:text-foreground">
                            {def.label}
                          </span>
                        </button>
                      );
                    })}
                  </div>
                )}
              </div>
            );
          })
        )}
      </ScrollArea>
    </aside>
  );
}
