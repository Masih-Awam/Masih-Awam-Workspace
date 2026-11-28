import type { DragEvent } from "react";
import { PanelLeftClose } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ELEMENT_LABELS, isFlowElement, type ModelElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { NODE_DRAG_TYPE, nextPosition, nodesFor, placeNode } from "@/domain/flow";
import type { NodeType, FlowElement } from "@/domain/model";
import { useLayout } from "@/lib/use-layout";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { NODE_ICONS, nodeTint } from "../editors/flow/node-style";

const GROUPS = ["Service", "Control", "Data", "Logic", "Other"] as const;

function NodePalette({ project, action }: { project: Project; action: FlowElement }) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const mobile = useLayout() === "mobile";
  const setMobilePane = useStudioStore((state) => state.setMobilePane);
  const selectNode = useStudioStore((state) => state.selectNode);
  const add = (type: NodeType) => {
    let added = "";
    updateElement<FlowElement>(project.id, action.id, (current) => {
      const { x, y } = nextPosition(current);
      const next = placeNode(current, type, x, y);
      // Another protocol node changes the one the service has, so the node to show is that one, not the last.
      added = (next.nodes.find((node) => node.type === type) ?? next.nodes[next.nodes.length - 1]).id;
      return next;
    });
    // A phone cannot drag from the toolbox, so a tap adds the node and shows it in the editor, where it can be moved.
    if (mobile) {
      selectNode(added);
      setMobilePane("editor");
    }
  };
  const onDragStart = (event: DragEvent, type: NodeType) => {
    event.dataTransfer.setData(NODE_DRAG_TYPE, type);
    event.dataTransfer.effectAllowed = "copy";
  };

  return (
    <div className="px-2 py-1">
      {GROUPS.filter((group) => nodesFor(action.kind).some((def) => def.group === group)).map((group) => (
        <div key={group} className="mb-2">
          <h3 className="px-2 pt-2 pb-1 text-[11px] font-semibold tracking-wide text-muted-foreground uppercase">{group}</h3>
          <ul>
            {nodesFor(action.kind)
              .filter((def) => def.group === group)
              .map((def) => {
                const Icon = NODE_ICONS[def.type];
                return (
                  <li key={def.type}>
                    <button
                      type="button"
                      draggable
                      onDragStart={(event) => onDragStart(event, def.type)}
                      onClick={() => add(def.type)}
                      className="flex w-full cursor-grab items-center gap-2.5 rounded-md px-2 py-1 text-left text-sm hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none active:cursor-grabbing"
                    >
                      <span className={`grid size-7 shrink-0 place-items-center rounded-md ${nodeTint(def.type, def.group)}`}>
                        <Icon className="size-4" aria-hidden="true" />
                      </span>
                      {def.label}
                    </button>
                  </li>
                );
              })}
          </ul>
        </div>
      ))}
      <p className="mt-3 border-t px-2 pt-3 text-xs text-muted-foreground">
        {action.kind === "externalService"
          ? "A service has one protocol node. Drag it onto a line to put it in the flow; dragging another replaces it. Double-click it to set it up."
          : mobile
            ? "Tap a node to add it to the flow, then drag it into place."
            : "Drag onto the canvas, or onto a line to insert it. Click to add at the bottom."}
      </p>
    </div>
  );
}

export function Toolbox({
  project,
  active,
  onCollapse,
}: {
  project: Project;
  active: ModelElement | null;
  onCollapse?: () => void;
}) {
  return (
    <section aria-label="Toolbox" className="flex h-full flex-col">
      <div className="flex items-center border-b py-1 pr-1 pl-3">
        <h2 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">Toolbox</h2>
        {onCollapse && (
          <Button variant="ghost" size="icon-xs" className="ml-auto" aria-label="Hide Toolbox" onClick={onCollapse}>
            <PanelLeftClose className="size-4" />
          </Button>
        )}
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto">
        {isFlowElement(active) ? (
          <NodePalette project={project} action={active} />
        ) : (
          <p className="p-3 text-sm text-muted-foreground">
            {active
              ? `The ${ELEMENT_LABELS[active.kind]} has no toolbox.`
              : "Open an element from the tree to see its toolbox."}
          </p>
        )}
      </div>
    </section>
  );
}
