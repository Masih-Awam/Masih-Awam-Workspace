import { useEffect, useMemo, useRef, useState, type PointerEvent as ReactPointerEvent } from "react";
import {
  BaseEdge,
  Background,
  Controls,
  EdgeLabelRenderer,
  Handle,
  MarkerType,
  Position,
  ReactFlow,
  useReactFlow,
  useUpdateNodeInternals,
  type Edge,
  type EdgeProps,
  type Node,
  type OnNodesChange,
  type OnReconnect,
  type NodeProps,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { useIsDark } from "@/components/use-is-dark";
import { patchAttribute } from "@/domain/attributes";
import { dataTypeLabel } from "@/domain/data-types";
import { autoLayout, withPosition, withRelationshipRoute } from "@/domain/diagram";
import {
  entitiesOf,
  type Attribute,
  type DiagramElement,
  type EntityElement,
  type RelationshipRoute,
  type RelationshipSide,
} from "@/domain/model";
import type { Project } from "@/domain/project";
import { useProjectsStore } from "@/store/projects-store";

type RelationshipSides = { sourceSide: RelationshipSide; targetSide: RelationshipSide };
type DiagramPositions = Record<string, { x: number; y: number }>;
type RelationshipEdgeData = {
  sourceCardinality: string;
  targetCardinality: string;
  sourceTitle: string;
  targetTitle: string;
  targetLabelOffset: number;
  laneOffset: number;
  route: RelationshipRoute;
  onRouteChange: (id: string, route: RelationshipRoute) => void;
};
type RelationshipEdge = Edge<RelationshipEdgeData>;
type RoutePoint = { x: number; y: number };
type RouteGeometry = {
  path: string;
  routePoint: RoutePoint;
  baseRouteX: number;
  baseRouteY: number;
};
type EntityNode = Node<
  {
    name: string;
    isStatic: boolean;
    relationshipBadge?: string;
    relationshipTitle?: string;
    rows: {
      id: string;
      name: string;
      type: string;
      source?: boolean;
      sourceSide?: RelationshipSide;
      target?: boolean;
      targetSides?: RelationshipSide[];
    }[];
  },
  "entity"
>;

function automaticSides(sourceEntityId: string, targetEntityId: string, positions: DiagramPositions): RelationshipSides {
  if (sourceEntityId === targetEntityId) return { sourceSide: "left", targetSide: "left" };
  const source = positions[sourceEntityId];
  const target = positions[targetEntityId];
  if (!source || !target) return { sourceSide: "right", targetSide: "left" };
  if (source.x === target.x) return { sourceSide: "left", targetSide: "left" };
  return source.x <= target.x
    ? { sourceSide: "right", targetSide: "left" }
    : { sourceSide: "left", targetSide: "right" };
}

function relationshipSides(
  sourceEntityId: string,
  targetEntityId: string,
  attribute: Attribute,
  positions: DiagramPositions,
): RelationshipSides {
  const automatic = automaticSides(sourceEntityId, targetEntityId, positions);
  if (attribute.relationshipSideMode !== "manual") return automatic;
  return {
    sourceSide: attribute.sourceSide ?? automatic.sourceSide,
    targetSide: attribute.targetSide ?? automatic.targetSide,
  };
}

function horizontalDirection(position: Position) {
  return position === Position.Left ? -1 : 1;
}

function roundOrthogonalPath(points: RoutePoint[], radius = 9) {
  const compact = points.filter((point, index) => {
    const previous = points[index - 1];
    return !previous || point.x !== previous.x || point.y !== previous.y;
  });
  if (compact.length < 2) return "";

  let path = `M${compact[0].x} ${compact[0].y}`;
  for (let index = 1; index < compact.length - 1; index++) {
    const previous = compact[index - 1];
    const corner = compact[index];
    const next = compact[index + 1];
    const firstLength = Math.abs(previous.x - corner.x) + Math.abs(previous.y - corner.y);
    const secondLength = Math.abs(next.x - corner.x) + Math.abs(next.y - corner.y);
    const bend = Math.min(radius, firstLength / 2, secondLength / 2);
    if (bend === 0 || (previous.x === corner.x && corner.x === next.x) || (previous.y === corner.y && corner.y === next.y)) {
      path += `L${corner.x} ${corner.y}`;
      continue;
    }
    const before = {
      x: corner.x + Math.sign(previous.x - corner.x) * bend,
      y: corner.y + Math.sign(previous.y - corner.y) * bend,
    };
    const after = {
      x: corner.x + Math.sign(next.x - corner.x) * bend,
      y: corner.y + Math.sign(next.y - corner.y) * bend,
    };
    path += `L${before.x} ${before.y}Q${corner.x} ${corner.y} ${after.x} ${after.y}`;
  }
  const last = compact[compact.length - 1];
  path += `L${last.x} ${last.y}`;
  return path;
}

function relationshipRouteGeometry({
  sourceX,
  sourceY,
  targetX,
  targetY,
  sourcePosition,
  targetPosition,
  route,
}: Pick<EdgeProps<RelationshipEdge>, "sourceX" | "sourceY" | "targetX" | "targetY" | "sourcePosition" | "targetPosition"> & {
  route: RelationshipRoute;
}): RouteGeometry {
  const sourceEscapeX = sourceX + horizontalDirection(sourcePosition) * 22;
  const targetEscapeX = targetX + horizontalDirection(targetPosition) * 22;
  const sourceDirection = horizontalDirection(sourcePosition);
  const targetDirection = horizontalDirection(targetPosition);
  const baseRouteX = sourceDirection === targetDirection
    ? sourceDirection < 0
      ? Math.min(sourceEscapeX, targetEscapeX) - 28
      : Math.max(sourceEscapeX, targetEscapeX) + 28
    : (sourceEscapeX + targetEscapeX) / 2;
  const baseRouteY = (sourceY + targetY) / 2;
  const routeX = baseRouteX + (route.axis === "x" ? route.offset : 0);
  const routeY = baseRouteY + (route.axis === "y" ? route.offset : 0);
  const points = route.axis === "x"
    ? [
        { x: sourceX, y: sourceY },
        { x: sourceEscapeX, y: sourceY },
        { x: routeX, y: sourceY },
        { x: routeX, y: targetY },
        { x: targetEscapeX, y: targetY },
        { x: targetX, y: targetY },
      ]
    : [
        { x: sourceX, y: sourceY },
        { x: sourceEscapeX, y: sourceY },
        { x: sourceEscapeX, y: routeY },
        { x: targetEscapeX, y: routeY },
        { x: targetEscapeX, y: targetY },
        { x: targetX, y: targetY },
      ];
  return {
    path: roundOrthogonalPath(points),
    routePoint: route.axis === "x"
      ? { x: routeX, y: baseRouteY }
      : { x: (sourceEscapeX + targetEscapeX) / 2, y: routeY },
    baseRouteX,
    baseRouteY,
  };
}

function RelationshipEdgeView({
  id,
  sourceX,
  sourceY,
  targetX,
  targetY,
  sourcePosition,
  targetPosition,
  markerEnd,
  style,
  interactionWidth,
  data,
}: EdgeProps<RelationshipEdge>) {
  const { screenToFlowPosition } = useReactFlow();
  const [previewRoute, setPreviewRoute] = useState<RelationshipRoute | null>(null);
  const activePointer = useRef<{ id: number; route: RelationshipRoute; start: RoutePoint; startPoint: RoutePoint; moved: boolean } | null>(null);
  if (!data) return <BaseEdge id={id} path="" markerEnd={markerEnd} style={style} interactionWidth={interactionWidth} />;
  const route = previewRoute ?? data.route;
  const routedPath = route.axis === "x"
    ? { ...route, offset: route.offset + data.laneOffset }
    : route;
  const geometry = relationshipRouteGeometry({
    sourceX,
    sourceY,
    targetX,
    targetY,
    sourcePosition,
    targetPosition,
    route: routedPath,
  });
  const endpointPoint = (x: number, y: number, position: Position) => {
    if (position === Position.Left) return { x: x - 17, y };
    if (position === Position.Right) return { x: x + 17, y };
    if (position === Position.Top) return { x, y: y - 17 };
    return { x, y: y + 17 };
  };
  const sourcePoint = endpointPoint(sourceX, sourceY, sourcePosition);
  const targetPoint = endpointPoint(targetX, targetY, targetPosition);
  targetPoint.y += data.targetLabelOffset;

  const onRoutePointerDown = (event: ReactPointerEvent<SVGPathElement>) => {
    event.preventDefault();
    event.stopPropagation();
    const point = screenToFlowPosition({ x: event.clientX, y: event.clientY });
    activePointer.current = { id: event.pointerId, route, start: point, startPoint: geometry.routePoint, moved: false };
    event.currentTarget.setPointerCapture(event.pointerId);
  };

  const onRoutePointerMove = (event: ReactPointerEvent<SVGPathElement>) => {
    const active = activePointer.current;
    if (!active || active.id !== event.pointerId) return;
    const point = screenToFlowPosition({ x: event.clientX, y: event.clientY });
    const dx = point.x - active.start.x;
    const dy = point.y - active.start.y;
    if (!active.moved && Math.hypot(dx, dy) < 4) return;
    active.moved = true;
    const axis = Math.abs(dx) >= Math.abs(dy) ? "x" : "y";
    const nextRoute: RelationshipRoute = {
      axis,
      offset: axis === "x"
        ? active.startPoint.x + dx - geometry.baseRouteX - data.laneOffset
        : active.startPoint.y + dy - geometry.baseRouteY,
    };
    active.route = nextRoute;
    setPreviewRoute(nextRoute);
  };

  const finishRouteDrag = (event: ReactPointerEvent<SVGPathElement>) => {
    const active = activePointer.current;
    if (!active || active.id !== event.pointerId) return;
    if (active.moved) data.onRouteChange(id, active.route);
    activePointer.current = null;
    setPreviewRoute(null);
  };

  const cancelRouteDrag = (event: ReactPointerEvent<SVGPathElement>) => {
    if (activePointer.current?.id !== event.pointerId) return;
    activePointer.current = null;
    setPreviewRoute(null);
  };

  return (
    <>
      <BaseEdge id={id} path={geometry.path} markerEnd={markerEnd} style={style} interactionWidth={interactionWidth} />
      <path
        d={geometry.path}
        fill="none"
        stroke="transparent"
        strokeWidth={20}
        className="nopan cursor-grab active:cursor-grabbing"
        style={{ pointerEvents: "stroke", touchAction: "none" }}
        aria-label="Drag relationship line to adjust its route"
        onPointerDown={onRoutePointerDown}
        onPointerMove={onRoutePointerMove}
        onPointerUp={finishRouteDrag}
        onPointerCancel={cancelRouteDrag}
      />
      <EdgeLabelRenderer>
        {[{ text: data.sourceCardinality, title: data.sourceTitle, point: sourcePoint }, { text: data.targetCardinality, title: data.targetTitle, point: targetPoint }].map((label, index) => (
          <div
            key={index}
            className="pointer-events-none absolute z-10 -translate-x-1/2 -translate-y-1/2 rounded border bg-background/95 px-1.5 py-0.5 text-[11px] font-semibold leading-none text-muted-foreground shadow-sm"
            style={{ transform: `translate(-50%, -50%) translate(${label.point.x}px, ${label.point.y}px)` }}
            title={label.title}
            aria-label={label.title}
          >
            {label.text}
          </div>
        ))}
      </EdgeLabelRenderer>
    </>
  );
}

function sourceEndpoint(handleId: string | null | undefined) {
  const match = handleId?.match(/^source-(.+)-(left|right)$/);
  return match ? { attributeId: match[1], side: match[2] as RelationshipSide } : null;
}

function targetEndpoint(handleId: string | null | undefined) {
  const match = handleId?.match(/^target-id-(left|right)$/);
  return match ? (match[1] as RelationshipSide) : null;
}

function EntityNodeView({ id, data }: NodeProps<EntityNode>) {
  const updateNodeInternals = useUpdateNodeInternals();
  useEffect(() => updateNodeInternals(id), [data.rows, id, updateNodeInternals]);

  const sideOptions: RelationshipSide[] = ["left", "right"];
  return (
    <div className="min-w-52 rounded-lg border bg-card text-card-foreground shadow-md">
      <div className="flex items-center gap-2 border-b px-3 py-2 text-sm font-semibold">
        <span>{data.name || "(unnamed)"}</span>
        {data.isStatic && <span className="ml-2 text-xs font-normal text-muted-foreground">static</span>}
        {data.relationshipBadge && (
          <span
            className="ml-auto rounded border bg-muted/50 px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground"
            title={data.relationshipTitle}
          >
            {data.relationshipBadge}
          </span>
        )}
      </div>
      <ul className="px-3 py-2 text-xs">
        {data.rows.map((row) => (
          <li key={row.id} className="group relative flex min-h-6 items-center justify-between gap-4">
            {row.source && sideOptions.map((side) => {
              const active = row.sourceSide === side;
              const onLeft = side === "left";
              const anchorClass = onLeft ? "!left-[-13px]" : "!right-[-13px]";
              return (
                <Handle
                  key={side}
                  id={`source-${row.id}-${side}`}
                  type="source"
                  position={onLeft ? Position.Left : Position.Right}
                  className={`${anchorClass} !top-1/2 !size-2.5 !border-2 !border-card !bg-muted-foreground ${active ? "!opacity-100" : "!opacity-0 group-hover:!opacity-100 group-focus-within:!opacity-100"}`}
                  title={`${active ? "Connected" : "Move"} ${row.name} connector to the ${side} side`}
                />
              );
            })}
            {row.target && sideOptions.map((side) => {
              const active = row.targetSides?.includes(side) ?? false;
              const onLeft = side === "left";
              const anchorClass = onLeft ? "!left-[-13px]" : "!right-[-13px]";
              return (
                <Handle
                  key={side}
                  id={`target-id-${side}`}
                  type="target"
                  position={onLeft ? Position.Left : Position.Right}
                  className={`${anchorClass} !top-1/2 !size-2.5 !border-2 !border-card !bg-muted-foreground ${active ? "!opacity-100" : "!opacity-0 group-hover:!opacity-100 group-focus-within:!opacity-100"}`}
                  title={`Drop or reconnect a reference to ${data.name}.Id on the ${side} side`}
                />
              );
            })}
            <span className={row.target || row.source ? "font-medium" : ""}>{row.name}</span>
            <span className="text-right text-muted-foreground">{row.type}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}

const NODE_TYPES = { entity: EntityNodeView };
const EDGE_TYPES = { relationship: RelationshipEdgeView };

export function DiagramEditor({ project, element }: { project: Project; element: DiagramElement }) {
  const dark = useIsDark();
  const updateElement = useProjectsStore((state) => state.updateElement);
  const entities = useMemo(() => entitiesOf(project.elements), [project.elements]);
  const layout = useMemo(() => autoLayout(entities), [entities]);
  const positions = useMemo<DiagramPositions>(
    () => Object.fromEntries(entities.map((entity) => [entity.id, element.positions[entity.id] ?? layout[entity.id]])),
    [entities, element.positions, layout],
  );
  const [activeEdge, setActiveEdge] = useState<string | null>(null);

  const nodes = useMemo<EntityNode[]>(
    () =>
      entities.map((entity) => {
        const referenceAttributes = entity.attributes.filter(
          (attribute) =>
            attribute.dataType === "identifier" &&
            attribute.refEntityId !== entity.id &&
            entities.some((target) => target.id === attribute.refEntityId),
        );
        const referenceTargets = [...new Set(referenceAttributes.map((attribute) => attribute.refEntityId as string))];
        const junctionTable =
          referenceAttributes.length === 2 &&
          referenceTargets.length === 2 &&
          referenceAttributes.every((attribute) => attribute.unique !== true) &&
          entity.attributes.filter((attribute) => !attribute.system && attribute.dataType !== "identifier").length <= 2;
        const linkedNames = referenceTargets
          .map((targetId) => entities.find((target) => target.id === targetId)?.name)
          .filter((name): name is string => Boolean(name));
        const targetSides = entities.flatMap((source) =>
          source.attributes
            .filter((attribute) => attribute.dataType === "identifier" && attribute.refEntityId === entity.id)
            .map((attribute) => relationshipSides(source.id, entity.id, attribute, positions).targetSide),
        );
        return {
          id: entity.id,
          type: "entity",
          position: positions[entity.id],
          data: {
            name: entity.name,
            isStatic: entity.isStatic,
            relationshipBadge: junctionTable ? "M:N link" : undefined,
            relationshipTitle: junctionTable ? `Many-to-many link between ${linkedNames.join(" and ")} through ${entity.name}` : undefined,
            rows: [
              { id: "id", name: "Id", type: `${entity.name} Identifier`, target: true, targetSides: targetSides },
              ...entity.attributes.map((attribute) => {
                const targetId = attribute.refEntityId;
                const isReference = attribute.dataType === "identifier" && entities.some((candidate) => candidate.id === targetId);
                const sides = isReference && targetId
                  ? relationshipSides(entity.id, targetId, attribute, positions)
                  : undefined;
                return {
                  id: attribute.id,
                  name: attribute.name,
                  type: dataTypeLabel(attribute.dataType, attribute.refEntityId, entities),
                  source: !attribute.system,
                  sourceSide: sides?.sourceSide,
                };
              }),
            ],
          },
        };
      }),
    [entities, positions],
  );

  const edges = useMemo<RelationshipEdge[]>(
    () => {
      const incoming = new Map<string, { id: string; sourceName: string; attributeName: string }[]>();
      const routeGroups = new Map<string, { id: string; sourceName: string; attributeName: string }[]>();
      for (const source of entities) {
        for (const attribute of source.attributes) {
          if (attribute.dataType !== "identifier" || !entities.some((target) => target.id === attribute.refEntityId)) continue;
          const list = incoming.get(attribute.refEntityId as string) ?? [];
          list.push({ id: attribute.id, sourceName: source.name, attributeName: attribute.name });
          incoming.set(attribute.refEntityId as string, list);

          const sides = relationshipSides(source.id, attribute.refEntityId as string, attribute, positions);
          const sourcePosition = positions[source.id];
          const targetPosition = positions[attribute.refEntityId as string];
          const routeGroup = `${sourcePosition?.x ?? 0}:${targetPosition?.x ?? 0}:${sides.sourceSide}:${sides.targetSide}`;
          const group = routeGroups.get(routeGroup) ?? [];
          group.push({ id: attribute.id, sourceName: source.name, attributeName: attribute.name });
          routeGroups.set(routeGroup, group);
        }
      }
      const targetLabelOffsets = new Map<string, number>();
      for (const list of incoming.values()) {
        list.sort((a, b) => a.sourceName.localeCompare(b.sourceName) || a.attributeName.localeCompare(b.attributeName));
        list.forEach((entry, index) => targetLabelOffsets.set(entry.id, (index - (list.length - 1) / 2) * 20));
      }
      const routeLaneOffsets = new Map<string, number>();
      for (const group of routeGroups.values()) {
        group.sort((a, b) => a.sourceName.localeCompare(b.sourceName) || a.attributeName.localeCompare(b.attributeName));
        group.forEach((entry, index) => routeLaneOffsets.set(entry.id, (index - (group.length - 1) / 2) * 30));
      }

      return entities.flatMap((entity) =>
        entity.attributes
          .filter(
            (attribute) =>
              attribute.dataType === "identifier" &&
              entities.some((target) => target.id === attribute.refEntityId),
          )
          .map((attribute) => {
            const target = entities.find((candidate) => candidate.id === attribute.refEntityId);
            const sides = relationshipSides(entity.id, attribute.refEntityId as string, attribute, positions);
            const targetPosition = positions[attribute.refEntityId as string];
            const sourcePosition = positions[entity.id];
            const highlighted = activeEdge === attribute.id;
            const sourceCardinality = attribute.unique === true ? "0..1" : "0..N";
            const targetCardinality = attribute.mandatory ? "1" : "0..1";
            const storedRoute = element.relationshipRoutes?.[attribute.id];
            const route: RelationshipRoute = storedRoute ?? {
              axis: Math.abs((sourcePosition?.y ?? 0) - (targetPosition?.y ?? 0)) < 64 ? "y" : "x",
              offset: 0,
            };
            return {
              id: attribute.id,
              source: entity.id,
              target: attribute.refEntityId as string,
              sourceHandle: `source-${attribute.id}-${sides.sourceSide}`,
              targetHandle: `target-id-${sides.targetSide}`,
              type: "relationship",
              reconnectable: true,
              ariaLabel: `${entity.name}.${attribute.name}: ${sourceCardinality} source rows per ${target?.name ?? "target"}; ${targetCardinality} target row per source row`,
              data: {
                sourceCardinality,
                targetCardinality,
                sourceTitle: `${sourceCardinality} ${entity.name} rows can point to one ${target?.name ?? "target"} row`,
                targetTitle: `Each ${entity.name} row points to ${targetCardinality === "1" ? "one" : "zero or one"} ${target?.name ?? "target"} row`,
                targetLabelOffset: targetLabelOffsets.get(attribute.id) ?? 0,
                laneOffset: routeLaneOffsets.get(attribute.id) ?? 0,
                route,
                onRouteChange: (id, nextRoute) => updateElement<DiagramElement>(project.id, element.id, (current) =>
                  withRelationshipRoute(current, id, nextRoute),
                ),
              },
              style: { stroke: highlighted ? (dark ? "#fbbf24" : "#d97706") : (dark ? "#71717a" : "#a1a1aa"), strokeWidth: highlighted ? 2 : 1.5 },
              markerEnd: { type: MarkerType.ArrowClosed, color: highlighted ? (dark ? "#fbbf24" : "#d97706") : (dark ? "#71717a" : "#a1a1aa"), width: 14, height: 14 },
              interactionWidth: 22,
            };
          }),
      );
    },
    [entities, positions, activeEdge, dark, element.id, element.relationshipRoutes, project.id, updateElement],
  );

  const onNodesChange: OnNodesChange<EntityNode> = (changes) => {
    for (const change of changes) {
      if (change.type === "position" && change.position) {
        const { id, position } = change;
        updateElement<DiagramElement>(project.id, element.id, (current) => withPosition(current, id, position));
      }
    }
  };

  const onReconnect: OnReconnect<Edge> = (edge, connection) => {
    const sourcePoint = sourceEndpoint(connection.sourceHandle);
    const targetSide = targetEndpoint(connection.targetHandle);
    if (
      !connection.source ||
      !connection.target ||
      connection.source !== edge.source ||
      connection.target !== edge.target ||
      !sourcePoint ||
      !targetSide
    ) return;
    if (sourcePoint.attributeId !== edge.id) return;
    const source = entities.find((entity) => entity.id === edge.source);
    const attribute = source?.attributes.find((entry) => entry.id === edge.id);
    if (!source || !attribute || attribute.system) return;
    updateElement<EntityElement>(project.id, source.id, (current) =>
      patchAttribute(current, attribute.id, {
        relationshipSideMode: "manual",
        sourceSide: sourcePoint.side,
        targetSide,
      }),
    );
    setActiveEdge(null);
  };

  if (entities.length === 0) {
    return (
      <p className="p-6 text-center text-sm text-muted-foreground">
        This diagram is empty. Add a table in the tree to see it here.
      </p>
    );
  }

  return (
    <div className="relative h-full">
      <ReactFlow
        nodes={nodes}
        edges={edges}
        nodeTypes={NODE_TYPES}
        edgeTypes={EDGE_TYPES}
        onNodesChange={onNodesChange}
        onReconnect={onReconnect}
        edgesReconnectable
        onEdgeMouseEnter={(_, edge) => setActiveEdge(edge.id)}
        onEdgeMouseLeave={(_, edge) => setActiveEdge((current) => current === edge.id ? null : current)}
        onPaneClick={() => setActiveEdge(null)}
        colorMode={dark ? "dark" : "light"}
        nodesConnectable
        proOptions={{ hideAttribution: true }}
        fitView
      >
        <Background gap={18} size={1} />
        <Controls showInteractive={false} />
      </ReactFlow>
    </div>
  );
}
