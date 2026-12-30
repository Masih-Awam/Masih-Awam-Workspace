import { useEffect,  useRef, useState, type PointerEvent as ReactPointerEvent } from "react";
import { ArrowRight, CircleAlert, ExternalLink, Layers,   TriangleAlert } from "lucide-react";
import {
  BaseEdge,
  EdgeLabelRenderer,
  Handle,
  Position,
  useReactFlow,
  useUpdateNodeInternals,
  type Edge,
  type EdgeProps,
  type Node,
  type NodeProps } from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { snapToGridValue } from "@/domain/canvas-grid";
import {
  orthogonalRoutePoints,
  roundOrthogonalPath,
  type RoutePoint } from "@/domain/diagram-routing";
import {
  type RelationshipRoute,
  type RelationshipSide } from "@/domain/model";
import { useStudioStore } from "@/features/studio/state/studio-store";

export type DiagramPositions = Record<string, { x: number; y: number }>;
export type RelationshipEdgeData = {
  sourceCardinality: string;
  targetCardinality: string;
  sourceTitle: string;
  targetTitle: string;
  targetLabelOffset: number;
  laneOffset: number;
  route: RelationshipRoute;
  blockedBy?: string[];
  onRouteChange: (id: string, route: RelationshipRoute) => void;
};
export type RelationshipEdge = Edge<RelationshipEdgeData>;
type RouteGeometry = {
  path: string;
  routePoint: RoutePoint;
  baseRouteX: number;
  baseRouteY: number;
};
export type EntityNode = Node<
  {
    name: string;
    isStatic: boolean;
    cycleSeverity?: "error" | "warning";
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
export type StubEntityNode = Node<
  {
    name: string;
    schema: string;
    targetSides?: RelationshipSide[];
    onJump: () => void;
  },
  "stub"
>;
export type SchemaOverviewFlowNode = Node<
  {
    schema: string;
    tableCount: number;
    staticCount: number;
    outgoingDeps: number;
    incomingDeps: number;
    inCycle?: boolean;
    onOpen: () => void;
  },
  "schema"
>;
export type AnyDiagramNode = EntityNode | StubEntityNode | SchemaOverviewFlowNode;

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
  const result = orthogonalRoutePoints({
    sourceX,
    sourceY,
    targetX,
    targetY,
    sourceSide: sourcePosition === Position.Left ? "left" : "right",
    targetSide: targetPosition === Position.Left ? "left" : "right",
    route,
  });
  return {
    path: roundOrthogonalPath(result.points),
    routePoint: result.routePoint,
    baseRouteX: result.baseRouteX,
    baseRouteY: result.baseRouteY,
  };
}

export function RelationshipEdgeView({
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
  const gridSize = useStudioStore((state) => state.canvasGridSize);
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
    const targetCoord = axis === "x" ? active.startPoint.x + dx : active.startPoint.y + dy;
    const coord = event.altKey ? targetCoord : snapToGridValue(targetCoord, gridSize);
    const nextRoute: RelationshipRoute = {
      axis,
      offset: axis === "x"
        ? coord - geometry.baseRouteX - data.laneOffset
        : coord - geometry.baseRouteY,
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
        {data.blockedBy && data.blockedBy.length > 0 && (
          <div
            className="pointer-events-none absolute z-20 -translate-x-1/2 -translate-y-1/2 rounded-full border border-orange-500/50 bg-background/95 p-1 text-orange-500 shadow-sm"
            style={{ transform: `translate(-50%, -50%) translate(${geometry.routePoint.x}px, ${geometry.routePoint.y}px)` }}
            title={`Line passes behind ${data.blockedBy.join(", ")} — drag line or click Auto-layout`}
          >
            <TriangleAlert className="size-3" />
          </div>
        )}
      </EdgeLabelRenderer>
    </>
  );
}

export function EntityNodeView({ id, data, selected }: NodeProps<EntityNode>) {
  const updateNodeInternals = useUpdateNodeInternals();
  useEffect(() => updateNodeInternals(id), [data.rows, id, updateNodeInternals]);

  const sideOptions: RelationshipSide[] = ["left", "right"];
  return (
    <div
      className={`min-w-52 rounded-lg border bg-card text-card-foreground shadow-md ${
        data.cycleSeverity === "error"
          ? "border-destructive"
          : data.cycleSeverity === "warning"
            ? "border-amber-500/70"
            : ""
      } ${selected ? "ring-2 ring-primary/70 border-primary" : ""}`}
    >
      <div className="flex items-center gap-2 border-b px-3 py-2 text-sm font-semibold">
        <span>{data.name || "(unnamed)"}</span>
        {data.cycleSeverity === "error" && (
          <span title="Part of a circular required reference (blocks publish)" className="inline-flex shrink-0 text-destructive">
            <CircleAlert className="size-3.5" aria-label="Part of a circular required reference" />
          </span>
        )}
        {data.cycleSeverity === "warning" && (
          <span title="Part of a circular table reference" className="inline-flex shrink-0 text-amber-500">
            <TriangleAlert className="size-3.5" aria-label="Part of a circular table reference" />
          </span>
        )}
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

export function StubEntityNodeView({ id, data, selected }: NodeProps<StubEntityNode>) {
  const updateNodeInternals = useUpdateNodeInternals();
  useEffect(() => updateNodeInternals(id), [id, updateNodeInternals]);

  const sideOptions: RelationshipSide[] = ["left", "right"];
  return (
    <div className={`min-w-48 rounded-lg border border-dashed border-border bg-muted/40 text-card-foreground shadow-sm ${selected ? "ring-2 ring-primary/70 border-primary" : ""}`}>
      <div className="flex items-center gap-1.5 border-b border-dashed px-3 py-1.5">
        <span className="inline-flex items-center gap-1 rounded bg-background/80 px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground">
          <Layers className="size-2.5" />
          {data.schema}
        </span>
        <span className="truncate text-xs font-semibold">{data.name || "(unnamed)"}</span>
        <button
          type="button"
          onClick={(event) => {
            event.stopPropagation();
            data.onJump();
          }}
          className="ml-auto rounded p-0.5 text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
          aria-label={`Open ${data.schema} diagram`}
          title={`Open ${data.schema} schema diagram`}
        >
          <ExternalLink className="size-3" />
        </button>
      </div>
      <div className="relative flex min-h-7 items-center justify-between gap-4 px-3 py-1.5 text-xs">
        {sideOptions.map((side) => {
          const active = data.targetSides?.includes(side) ?? false;
          const onLeft = side === "left";
          const anchorClass = onLeft ? "!left-[-5px]" : "!right-[-5px]";
          return (
            <Handle
              key={side}
              id={`target-id-${side}`}
              type="target"
              position={onLeft ? Position.Left : Position.Right}
              className={`${anchorClass} !top-1/2 !size-2.5 !border-2 !border-card !bg-muted-foreground ${active ? "!opacity-100" : "!opacity-0"}`}
            />
          );
        })}
        <span className="font-medium">Id</span>
        <span className="text-muted-foreground">External PK</span>
      </div>
    </div>
  );
}

export function SchemaOverviewNodeView({ id, data, selected }: NodeProps<SchemaOverviewFlowNode>) {
  const updateNodeInternals = useUpdateNodeInternals();
  useEffect(() => updateNodeInternals(id), [id, updateNodeInternals]);

  return (
    <div
      className={`w-[270px] rounded-lg border bg-card text-card-foreground shadow-sm transition-colors hover:border-ring/60 ${
        data.inCycle ? "border-amber-500/70" : ""
      } ${selected ? "ring-2 ring-primary/70 border-primary" : ""}`}
    >
      <Handle id="in" type="target" position={Position.Left} className="!size-2.5 !border-2 !border-card !bg-muted-foreground" />
      <Handle id="out" type="source" position={Position.Right} className="!size-2.5 !border-2 !border-card !bg-muted-foreground" />
      <div className="flex items-center gap-2 border-b px-3 py-2">
        <Layers className="size-4 shrink-0 text-primary" />
        <span className="min-w-0 flex-1 truncate text-sm font-semibold">{data.schema}</span>
        {data.inCycle && (
          <span title="Part of a cross-schema cyclic dependency" className="inline-flex shrink-0 text-amber-500">
            <TriangleAlert className="size-3.5" aria-label="Part of a cross-schema cyclic dependency" />
          </span>
        )}
        <button
          type="button"
          onClick={(event) => {
            event.stopPropagation();
            data.onOpen();
          }}
          className="inline-flex items-center gap-1 rounded border px-1.5 py-0.5 text-[11px] font-medium text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
        >
          Open <ArrowRight className="size-3" />
        </button>
      </div>
      <div className="flex items-center justify-between px-3 py-2.5 text-xs text-muted-foreground">
        <span>
          {data.tableCount} {data.tableCount === 1 ? "table" : "tables"}
          {data.staticCount > 0 ? ` (${data.staticCount} static)` : ""}
        </span>
        <span title="Outgoing → / Incoming ← cross-schema references">
          {data.outgoingDeps} out · {data.incomingDeps} in
        </span>
      </div>
    </div>
  );
}

export function FitViewOnScope({ scope, showExternal }: { scope: string; showExternal: boolean }) {
  const { fitView } = useReactFlow();
  useEffect(() => {
    const timer = setTimeout(() => {
      void fitView({ padding: 0.15, duration: 180 });
    }, 30);
    return () => clearTimeout(timer);
  }, [scope, showExternal, fitView]);
  return null;
}


