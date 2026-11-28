import { useMemo } from "react";
import {
  Background,
  Controls,
  Handle,
  Position,
  ReactFlow,
  type Edge,
  type Node,
  type OnNodesChange,
  type NodeProps,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { useIsDark } from "@/components/use-is-dark";
import { dataTypeLabel } from "@/domain/data-types";
import { autoLayout, withPosition } from "@/domain/diagram";
import { entitiesOf, type DiagramElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { useProjectsStore } from "@/store/projects-store";

type EntityNode = Node<
  { name: string; isStatic: boolean; rows: { id: string; name: string; type: string }[] },
  "entity"
>;

function EntityNodeView({ data }: NodeProps<EntityNode>) {
  return (
    <div className="min-w-48 rounded-md border bg-card text-card-foreground shadow-sm">
      <Handle type="target" position={Position.Right} />
      <div className="border-b px-3 py-1.5 text-sm font-semibold">
        {data.name || "(unnamed)"}
        {data.isStatic && <span className="ml-2 text-xs font-normal text-muted-foreground">static</span>}
      </div>
      <ul className="px-3 py-1.5 text-xs">
        {data.rows.map((row) => (
          <li key={row.id} className="flex justify-between gap-4 py-0.5">
            <span>{row.name}</span>
            <span className="text-muted-foreground">{row.type}</span>
          </li>
        ))}
      </ul>
      <Handle type="source" position={Position.Left} />
    </div>
  );
}

const NODE_TYPES = { entity: EntityNodeView };

export function DiagramEditor({ project, element }: { project: Project; element: DiagramElement }) {
  const dark = useIsDark();
  const updateElement = useProjectsStore((state) => state.updateElement);
  const entities = useMemo(() => entitiesOf(project.elements), [project.elements]);
  const layout = useMemo(() => autoLayout(entities), [entities]);

  const nodes = useMemo<EntityNode[]>(
    () =>
      entities.map((entity) => ({
        id: entity.id,
        type: "entity",
        position: element.positions[entity.id] ?? layout[entity.id],
        data: {
          name: entity.name,
          isStatic: entity.isStatic,
          rows: [
            { id: "id", name: "Id", type: `${entity.name} Identifier` },
            ...entity.attributes.map((attribute) => ({
              id: attribute.id,
              name: attribute.name,
              type: dataTypeLabel(attribute.dataType, attribute.refEntityId, entities),
            })),
          ],
        },
      })),
    [entities, layout, element.positions],
  );

  const edges = useMemo<Edge[]>(
    () =>
      entities.flatMap((entity) =>
        entity.attributes
          .filter(
            (attribute) =>
              attribute.dataType === "identifier" &&
              entities.some((target) => target.id === attribute.refEntityId),
          )
          .map((attribute) => ({
            id: attribute.id,
            source: entity.id,
            target: attribute.refEntityId as string,
            label: attribute.name,
          })),
      ),
    [entities],
  );

  const onNodesChange: OnNodesChange<EntityNode> = (changes) => {
    for (const change of changes) {
      if (change.type === "position" && change.position) {
        const { id, position } = change;
        updateElement<DiagramElement>(project.id, element.id, (current) =>
          withPosition(current, id, position),
        );
      }
    }
  };

  if (entities.length === 0) {
    return (
      <p className="p-6 text-center text-sm text-muted-foreground">
        This diagram is empty. Add a table in the tree to see it here.
      </p>
    );
  }

  return (
    <ReactFlow
      nodes={nodes}
      edges={edges}
      nodeTypes={NODE_TYPES}
      onNodesChange={onNodesChange}
      colorMode={dark ? "dark" : "light"}
      nodesConnectable={false}
      fitView
    >
      <Background />
      <Controls showInteractive={false} />
    </ReactFlow>
  );
}
