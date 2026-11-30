import { useEffect, useMemo, useRef, useState, type PointerEvent as ReactPointerEvent } from "react";
import { ArrowRight, CircleAlert, ExternalLink, Layers, LayoutGrid, RotateCcw, TriangleAlert } from "lucide-react";
import {
  BaseEdge,
  Background,
  EdgeLabelRenderer,
  Handle,
  MarkerType,
  Position,
  ReactFlow,
  SelectionMode,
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
import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { useIsDark } from "@/components/use-is-dark";
import { patchAttribute } from "@/domain/attributes";
import { snapToGridValue } from "@/domain/canvas-grid";
import { dataTypeLabel } from "@/domain/data-types";
import { entitySchema, projectSchemas, supportsSchemas } from "@/domain/database";
import { analyzeDatabaseCycles } from "@/domain/db-cycles";
import {
  OVERVIEW_SCOPE,
  autoLayout,
  autoLayoutOverview,
  autoLayoutSchema,
  buildSchemaOverview,
  buildSchemaSlice,
  clearSchemaPositions,
  withPositions,
  withRelationshipRoute,
  withRelationshipRoutes,
  withSchemaPositions,
} from "@/domain/diagram";
import {
  buildDiagramGeometry,
  computeAutoRoutes,
  detectOccludedEdges,
  diagramSizeKey,
  orthogonalRoutePoints,
  relationshipSides,
  roundOrthogonalPath,
  type RoutePoint,
} from "@/domain/diagram-routing";
import {
  entitiesOf,
  type DiagramElement,
  type EntityElement,
  type RelationshipRoute,
  type RelationshipSide,
} from "@/domain/model";
import type { Project } from "@/domain/project";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { CanvasControls } from "./CanvasControls";
import { CanvasGridControl } from "./CanvasGridControl";
import { useAltBypassSnap, useCtrlModifier } from "./use-alt-bypass-snap";

type DiagramPositions = Record<string, { x: number; y: number }>;
type RelationshipEdgeData = {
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
type RelationshipEdge = Edge<RelationshipEdgeData>;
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
type StubEntityNode = Node<
  {
    name: string;
    schema: string;
    targetSides?: RelationshipSide[];
    onJump: () => void;
  },
  "stub"
>;
type SchemaOverviewFlowNode = Node<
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
type AnyDiagramNode = EntityNode | StubEntityNode | SchemaOverviewFlowNode;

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

function sourceEndpoint(handleId: string | null | undefined) {
  const match = handleId?.match(/^source-(.+)-(left|right)$/);
  return match ? { attributeId: match[1], side: match[2] as RelationshipSide } : null;
}

function targetEndpoint(handleId: string | null | undefined) {
  const match = handleId?.match(/^target-id-(left|right)$/);
  return match ? (match[1] as RelationshipSide) : null;
}

function EntityNodeView({ id, data, selected }: NodeProps<EntityNode>) {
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

function StubEntityNodeView({ id, data, selected }: NodeProps<StubEntityNode>) {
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

function SchemaOverviewNodeView({ id, data, selected }: NodeProps<SchemaOverviewFlowNode>) {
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

function FitViewOnScope({ scope, showExternal }: { scope: string; showExternal: boolean }) {
  const { fitView } = useReactFlow();
  useEffect(() => {
    const timer = setTimeout(() => {
      void fitView({ padding: 0.15, duration: 180 });
    }, 30);
    return () => clearTimeout(timer);
  }, [scope, showExternal, fitView]);
  return null;
}

const NODE_TYPES = { entity: EntityNodeView, stub: StubEntityNodeView, schema: SchemaOverviewNodeView };
const EDGE_TYPES = { relationship: RelationshipEdgeView };

export function DiagramEditor({ project, element }: { project: Project; element: DiagramElement }) {
  const dark = useIsDark();
  const updateElement = useProjectsStore((state) => state.updateElement);
  const openElement = useStudioStore((state) => state.openElement);
  const diagramScope = useStudioStore((state) => state.diagramScope);
  const setDiagramScope = useStudioStore((state) => state.setDiagramScope);
  const measuredSizes = useStudioStore((state) => state.diagramNodeSizes);
  const setDiagramNodeSize = useStudioStore((state) => state.setDiagramNodeSize);
  const showBottom = useStudioStore((state) => state.showBottom);
  const gridSize = useStudioStore((state) => state.canvasGridSize);
  const bypassSnap = useAltBypassSnap();
  const canvasMode = useStudioStore((state) => state.canvasMode);
  const ctrlHeld = useCtrlModifier();
  const effectiveMode = ctrlHeld ? (canvasMode === "pan" ? "select" : "pan") : canvasMode;
  const isSelectMode = effectiveMode === "select";

  const cycleAnalysis = useMemo(() => analyzeDatabaseCycles(project), [project]);

  const hasSchemas = supportsSchemas(project);
  const schemas = useMemo(() => (hasSchemas ? projectSchemas(project) : []), [hasSchemas, project]);
  const [showExternal, setShowExternal] = useState(true);
  const [activeEdge, setActiveEdge] = useState<string | null>(null);
  const [selectedNodeIds, setSelectedNodeIds] = useState<ReadonlySet<string>>(new Set());

  const activeScope = useMemo(() => {
    if (!hasSchemas) return "";
    if (diagramScope === OVERVIEW_SCOPE) return OVERVIEW_SCOPE;
    if (diagramScope && schemas.includes(diagramScope)) return diagramScope;
    return schemas.length > 1 ? OVERVIEW_SCOPE : (schemas[0] ?? OVERVIEW_SCOPE);
  }, [hasSchemas, diagramScope, schemas]);

  const isOverview = hasSchemas && activeScope === OVERVIEW_SCOPE;
  const allEntities = useMemo(() => entitiesOf(project.elements), [project.elements]);

  const schemaSlice = useMemo(
    () =>
      hasSchemas && !isOverview
        ? buildSchemaSlice(allEntities, activeScope, (e) => entitySchema(e, project), showExternal)
        : { owned: allEntities, external: [] as EntityElement[], schemaByEntityId: new Map<string, string>() },
    [hasSchemas, isOverview, allEntities, activeScope, project, showExternal],
  );

  const externalCount = useMemo(() => {
    if (!hasSchemas || isOverview) return 0;
    return buildSchemaSlice(allEntities, activeScope, (e) => entitySchema(e, project), true).external.length;
  }, [hasSchemas, isOverview, allEntities, activeScope, project]);

  const overviewData = useMemo(
    () =>
      isOverview
        ? buildSchemaOverview(schemas, allEntities, (e) => entitySchema(e, project))
        : { nodes: [], edges: [] },
    [isOverview, schemas, allEntities, project],
  );

  const entities = useMemo(
    () => (isOverview ? [] : [...schemaSlice.owned, ...schemaSlice.external]),
    [isOverview, schemaSlice.owned, schemaSlice.external],
  );

  const layout = useMemo(() => {
    if (isOverview) return autoLayoutOverview(overviewData.nodes, overviewData.edges, gridSize);
    if (hasSchemas) return autoLayoutSchema(schemaSlice.owned, schemaSlice.external, gridSize);
    return autoLayout(allEntities, gridSize);
  }, [isOverview, overviewData.nodes, overviewData.edges, hasSchemas, schemaSlice.owned, schemaSlice.external, allEntities, gridSize]);

  const storedPositions = useMemo(
    () => (hasSchemas ? (element.schemaPositions?.[activeScope] ?? {}) : element.positions),
    [hasSchemas, element.schemaPositions, element.positions, activeScope],
  );

  const positions = useMemo<DiagramPositions>(() => {
    if (isOverview) {
      return Object.fromEntries(
        overviewData.nodes.map((node) => [node.schema, storedPositions[node.schema] ?? layout[node.schema] ?? { x: 40, y: 40 }]),
      );
    }
    return Object.fromEntries(
      entities.map((entity) => [
        entity.id,
        storedPositions[entity.id] ?? (!hasSchemas ? element.positions[entity.id] : undefined) ?? layout[entity.id] ?? { x: 40, y: 40 },
      ]),
    );
  }, [isOverview, overviewData.nodes, entities, storedPositions, hasSchemas, element.positions, layout]);

  const ownedIdSet = useMemo(() => new Set(schemaSlice.owned.map((e) => e.id)), [schemaSlice.owned]);

  const nodes = useMemo<AnyDiagramNode[]>(() => {
    if (isOverview) {
      return overviewData.nodes.map((node) => ({
        id: node.schema,
        type: "schema",
        selected: selectedNodeIds.has(node.schema),
        position: positions[node.schema],
        data: {
          schema: node.schema,
          tableCount: node.tableCount,
          staticCount: node.staticCount,
          outgoingDeps: node.outgoingDeps,
          incomingDeps: node.incomingDeps,
          inCycle: cycleAnalysis.cyclicSchemas.has(node.schema),
          onOpen: () => setDiagramScope(node.schema),
        },
      }));
    }

    const ownedNodes: EntityNode[] = schemaSlice.owned.map((entity) => {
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
      const targetSides = schemaSlice.owned.flatMap((source) =>
        source.attributes
          .filter((attribute) => attribute.dataType === "identifier" && attribute.refEntityId === entity.id)
          .map((attribute) => relationshipSides(source.id, entity.id, attribute, positions).targetSide),
      );
      return {
        id: entity.id,
        type: "entity",
        selected: selectedNodeIds.has(entity.id),
        position: positions[entity.id],
        data: {
          name: entity.name,
          isStatic: entity.isStatic,
          cycleSeverity: cycleAnalysis.entitySeverityById.get(entity.id),
          relationshipBadge: junctionTable ? "M:N link" : undefined,
          relationshipTitle: junctionTable ? `Many-to-many link between ${linkedNames.join(" and ")} through ${entity.name}` : undefined,
          rows: [
            { id: "id", name: "Id", type: `${entity.name} Identifier`, target: true, targetSides },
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
    });

    const stubNodes: StubEntityNode[] = schemaSlice.external.map((stub) => {
      const schemaName = schemaSlice.schemaByEntityId.get(stub.id) ?? "public";
      const targetSides = schemaSlice.owned.flatMap((source) =>
        source.attributes
          .filter((attribute) => attribute.dataType === "identifier" && attribute.refEntityId === stub.id)
          .map((attribute) => relationshipSides(source.id, stub.id, attribute, positions).targetSide),
      );
      return {
        id: stub.id,
        type: "stub",
        selected: selectedNodeIds.has(stub.id),
        position: positions[stub.id],
        data: {
          name: stub.name,
          schema: schemaName,
          targetSides,
          onJump: () => setDiagramScope(schemaName),
        },
      };
    });

    return [...ownedNodes, ...stubNodes];
  }, [isOverview, overviewData.nodes, positions, selectedNodeIds, setDiagramScope, schemaSlice.owned, schemaSlice.external, schemaSlice.schemaByEntityId, entities, cycleAnalysis]);

  const edgeLayoutContext = useMemo(
    () =>
      buildDiagramGeometry({
        owned: schemaSlice.owned,
        external: schemaSlice.external,
        schemaByEntityId: schemaSlice.schemaByEntityId,
        positions,
        relationshipRoutes: element.relationshipRoutes,
        measuredSizes,
      }),
    [schemaSlice.owned, schemaSlice.external, schemaSlice.schemaByEntityId, positions, element.relationshipRoutes, measuredSizes],
  );

  const occludedEdges = useMemo(
    () => (isOverview ? [] : detectOccludedEdges(edgeLayoutContext.routableEdges, edgeLayoutContext.nodeRects)),
    [isOverview, edgeLayoutContext],
  );
  const occludedById = useMemo(() => new Map(occludedEdges.map((o) => [o.edgeId, o])), [occludedEdges]);

  const edges = useMemo<Edge[]>(() => {
    if (isOverview) {
      const strokeColor = dark ? "#71717a" : "#a1a1aa";
      return overviewData.edges.map((edge) => {
        const isCyclic = cycleAnalysis.cyclicSchemaEdgeIds.has(edge.id);
        const color = isCyclic ? (dark ? "#f59e0b" : "#d97706") : strokeColor;
        return {
          id: edge.id,
          source: edge.sourceSchema,
          target: edge.targetSchema,
          sourceHandle: "out",
          targetHandle: "in",
          type: "smoothstep",
          label: `${edge.relationCount} ref${edge.relationCount === 1 ? "" : "s"}${isCyclic ? " · cycle" : ""}`,
          labelStyle: { fontSize: 11, fill: isCyclic ? color : (dark ? "#d4d4d8" : "#3f3f46"), fontWeight: isCyclic ? 600 : 400 },
          labelBgStyle: { fill: dark ? "#18181b" : "#ffffff", fillOpacity: 0.9 },
          ariaLabel: `${edge.sourceSchema} references ${edge.targetSchema} (${edge.examples.join(", ")})${isCyclic ? "; part of cross-schema cyclic dependency" : ""}`,
          markerEnd: { type: MarkerType.ArrowClosed, color, width: 14, height: 14 },
          style: { stroke: color, strokeWidth: isCyclic ? 2 : 1.5 },
        };
      });
    }

    const { targetLabelOffsets, routeLaneOffsets } = edgeLayoutContext;

    return schemaSlice.owned.flatMap((entity) =>
      entity.attributes
        .filter(
          (attribute) =>
            attribute.dataType === "identifier" &&
            entities.some((target) => target.id === attribute.refEntityId),
        )
        .map((attribute): RelationshipEdge => {
          const target = entities.find((candidate) => candidate.id === attribute.refEntityId);
          const isExternalTarget = target ? !ownedIdSet.has(target.id) : false;
          const targetSchema = target && isExternalTarget ? (schemaSlice.schemaByEntityId.get(target.id) ?? "public") : "";
          const targetLabel = targetSchema && target ? `${targetSchema}.${target.name}` : (target?.name ?? "target");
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
          const edgeCycle = cycleAnalysis.edgeSeverityByAttributeId.get(attribute.id);
          const blockedBy = occludedById.get(attribute.id)?.blockedBy;
          const isOccluded = Boolean(blockedBy && blockedBy.length > 0);
          const strokeColor =
            edgeCycle === "error"
              ? (dark ? "#f87171" : "#dc2626")
              : edgeCycle === "warning"
                ? (dark ? "#f59e0b" : "#d97706")
                : isOccluded
                  ? (dark ? "#fb923c" : "#ea580c")
                  : highlighted
                    ? (dark ? "#fbbf24" : "#d97706")
                    : (dark ? "#71717a" : "#a1a1aa");
          return {
            id: attribute.id,
            source: entity.id,
            target: attribute.refEntityId as string,
            sourceHandle: `source-${attribute.id}-${sides.sourceSide}`,
            targetHandle: `target-id-${sides.targetSide}`,
            type: "relationship",
            reconnectable: !isExternalTarget,
            ariaLabel: `${entity.name}.${attribute.name}: ${sourceCardinality} source rows per ${targetLabel}; ${targetCardinality} target row per source row${
              edgeCycle === "error"
                ? "; part of circular required reference"
                : edgeCycle === "warning"
                  ? "; part of circular dependency"
                  : ""
            }${isOccluded && blockedBy ? `; passes behind ${blockedBy.join(", ")}` : ""}`,
            data: {
              sourceCardinality,
              targetCardinality,
              sourceTitle: `${sourceCardinality} ${entity.name} rows can point to one ${targetLabel} row`,
              targetTitle: `Each ${entity.name} row points to ${targetCardinality === "1" ? "one" : "zero or one"} ${targetLabel} row`,
              targetLabelOffset: targetLabelOffsets.get(attribute.id) ?? 0,
              laneOffset: routeLaneOffsets.get(attribute.id) ?? 0,
              route,
              blockedBy,
              onRouteChange: (id, nextRoute) => updateElement<DiagramElement>(project.id, element.id, (current) =>
                withRelationshipRoute(current, id, nextRoute),
              ),
            },
            style: {
              stroke: strokeColor,
              strokeWidth: edgeCycle || isOccluded ? (highlighted ? 2.5 : 2) : (highlighted ? 2 : 1.5),
              ...(isExternalTarget ? { strokeDasharray: "5 4" } : {}),
            },
            markerEnd: { type: MarkerType.ArrowClosed, color: strokeColor, width: 14, height: 14 },
            interactionWidth: 22,
          };
        }),
    );
  }, [isOverview, dark, overviewData.edges, edgeLayoutContext, schemaSlice.owned, schemaSlice.schemaByEntityId, entities, positions, ownedIdSet, activeEdge, element.id, element.relationshipRoutes, project.id, updateElement, cycleAnalysis, occludedById]);

  const onNodesChange: OnNodesChange<AnyDiagramNode> = (changes) => {
    const positionUpdates: Record<string, { x: number; y: number }> = {};
    let hasPositionUpdates = false;
    const selectionAdds: string[] = [];
    const selectionRemoves: string[] = [];

    for (const change of changes) {
      if (change.type === "position" && change.position) {
        positionUpdates[change.id] = change.position;
        hasPositionUpdates = true;
      } else if (change.type === "select") {
        if (change.selected) selectionAdds.push(change.id);
        else selectionRemoves.push(change.id);
      } else if (change.type === "dimensions" && change.dimensions && !isOverview) {
        const kind = ownedIdSet.has(change.id) ? "entity" : "stub";
        setDiagramNodeSize(diagramSizeKey(kind, change.id), {
          width: change.dimensions.width,
          height: change.dimensions.height,
        });
      }
    }

    if (hasPositionUpdates) {
      updateElement<DiagramElement>(project.id, element.id, (current) =>
        hasSchemas ? withSchemaPositions(current, activeScope, positionUpdates) : withPositions(current, positionUpdates),
      );
    }

    if (selectionAdds.length > 0 || selectionRemoves.length > 0) {
      setSelectedNodeIds((prev) => {
        const next = new Set(prev);
        for (const id of selectionRemoves) next.delete(id);
        for (const id of selectionAdds) next.add(id);
        return next;
      });
    }
  };

  const onReconnect: OnReconnect<Edge> = (edge, connection) => {
    if (isOverview) return;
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
    const source = schemaSlice.owned.find((entity) => entity.id === edge.source);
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

  if (allEntities.length === 0 && !hasSchemas) {
    return (
      <p className="p-6 text-center text-sm text-muted-foreground">
        This diagram is empty. Add a table in the tree to see it here.
      </p>
    );
  }

  const mandatoryCycleCount = cycleAnalysis.mandatoryTableCycles.length;
  const warningCycleCount = cycleAnalysis.optionalTableCycles.length + cycleAnalysis.schemaCycles.length;
  const cycleBadges = (
    <>
      {mandatoryCycleCount > 0 && (
        <button
          type="button"
          onClick={() => showBottom("truechange")}
          className="inline-flex items-center gap-1 rounded-full border border-destructive/40 bg-destructive/10 px-2 py-0.5 text-[11px] font-medium text-destructive transition-colors hover:bg-destructive/20 focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
          title="View circular required reference errors in TrueChange"
        >
          <CircleAlert className="size-3 shrink-0" />
          {mandatoryCycleCount} required cycle{mandatoryCycleCount === 1 ? "" : "s"}
        </button>
      )}
      {warningCycleCount > 0 && (
        <button
          type="button"
          onClick={() => showBottom("truechange")}
          className="inline-flex items-center gap-1 rounded-full border border-amber-500/40 bg-amber-500/10 px-2 py-0.5 text-[11px] font-medium text-amber-600 transition-colors hover:bg-amber-500/20 focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring dark:text-amber-400"
          title="View cyclic dependency warnings in TrueChange"
        >
          <TriangleAlert className="size-3 shrink-0" />
          {warningCycleCount} cycle warning{warningCycleCount === 1 ? "" : "s"}
        </button>
      )}
    </>
  );

  const handleAutoLayout = () => {
    if (isOverview) {
      updateElement<DiagramElement>(project.id, element.id, (current) =>
        clearSchemaPositions(current, activeScope),
      );
      return;
    }
    const freshPositions = hasSchemas
      ? autoLayoutSchema(schemaSlice.owned, schemaSlice.external, gridSize)
      : autoLayout(allEntities, gridSize);
    const freshGeom = buildDiagramGeometry({
      owned: schemaSlice.owned,
      external: schemaSlice.external,
      schemaByEntityId: schemaSlice.schemaByEntityId,
      positions: freshPositions,
      measuredSizes,
    });
    const autoRoutes = computeAutoRoutes(freshGeom.routableEdges, freshGeom.nodeRects, gridSize);
    const scopeEdgeIds = new Set(freshGeom.routableEdges.map((edge) => edge.id));

    updateElement<DiagramElement>(project.id, element.id, (current) => {
      const reset = hasSchemas
        ? clearSchemaPositions(current, activeScope)
        : { ...current, positions: {} };
      const keptRoutes = Object.fromEntries(
        Object.entries(reset.relationshipRoutes ?? {}).filter(([id]) => !scopeEdgeIds.has(id)),
      );
      return withRelationshipRoutes({ ...reset, relationshipRoutes: keptRoutes }, autoRoutes);
    });
  };

  return (
    <div className="flex h-full min-h-0 flex-col">
      {!hasSchemas && (
        <div className="flex flex-wrap items-center gap-2 border-b bg-muted/20 px-3 py-1.5 text-xs">
          {cycleBadges}
          <div className="ml-auto flex items-center gap-1.5">
            <CanvasGridControl />
            <Button
              variant="ghost"
              size="xs"
              onClick={handleAutoLayout}
              title="Reset node positions and auto-route lines to the grid"
            >
              <RotateCcw className="size-3.5" /> Auto-layout
            </Button>
          </div>
        </div>
      )}
      {hasSchemas && (
        <div className="flex flex-wrap items-center gap-2 border-b bg-muted/20 px-3 py-1.5 text-xs">
          <div className="flex items-center gap-1.5">
            <Layers className="size-3.5 text-muted-foreground" />
            <span className="text-muted-foreground">Scope</span>
            <Select value={activeScope} onValueChange={(value) => setDiagramScope(value)}>
              <SelectTrigger aria-label="Diagram scope" size="sm" className="h-7 min-w-44 text-xs">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={OVERVIEW_SCOPE}>All Schemas (Overview)</SelectItem>
                {schemas.map((schemaName) => {
                  const count = allEntities.filter((e) => entitySchema(e, project) === schemaName).length;
                  return (
                    <SelectItem key={schemaName} value={schemaName}>
                      {schemaName} ({count})
                    </SelectItem>
                  );
                })}
              </SelectContent>
            </Select>
          </div>

          {!isOverview && schemas.length > 1 && (
            <Button variant="ghost" size="xs" onClick={() => setDiagramScope(OVERVIEW_SCOPE)}>
              <LayoutGrid className="size-3.5" /> Overview
            </Button>
          )}

          {!isOverview && externalCount > 0 && (
            <Button
              variant={showExternal ? "secondary" : "outline"}
              size="xs"
              onClick={() => setShowExternal((v) => !v)}
              title="Show referenced tables from other schemas as compact stub nodes"
            >
              External refs ({externalCount})
            </Button>
          )}

          {isOverview && (
            <span className="text-muted-foreground">
              {schemas.length} schemas &middot; {allEntities.length} tables &middot; {overviewData.edges.reduce((sum, e) => sum + e.relationCount, 0)} cross-schema refs
            </span>
          )}

          {cycleBadges}

          <div className="ml-auto flex items-center gap-1.5">
            <CanvasGridControl />
            <Button
              variant="ghost"
              size="xs"
              onClick={handleAutoLayout}
              title="Reset node positions and auto-route lines to the grid"
            >
              <RotateCcw className="size-3.5" /> Auto-layout
            </Button>
          </div>
        </div>
      )}

      <div className="relative min-h-0 flex-1">
        {!isOverview && schemaSlice.owned.length === 0 ? (
          <p className="p-6 text-center text-sm text-muted-foreground">
            {hasSchemas
              ? `Schema "${activeScope}" has no tables yet. Add a table under "${activeScope}" in the tree to see it here.`
              : "This diagram is empty. Add a table in the tree to see it here."}
          </p>
        ) : (
          <ReactFlow
            nodes={nodes}
            edges={edges}
            nodeTypes={NODE_TYPES}
            edgeTypes={EDGE_TYPES}
            onNodesChange={onNodesChange}
            onReconnect={onReconnect}
            edgesReconnectable={!isOverview}
            onNodeDoubleClick={(_, node) => {
              if (node.type === "entity") openElement(node.id);
              else if (node.type === "stub") setDiagramScope((node.data as StubEntityNode["data"]).schema);
              else if (node.type === "schema") setDiagramScope(node.id);
            }}
            onEdgeMouseEnter={(_, edge) => setActiveEdge(edge.id)}
            onEdgeMouseLeave={(_, edge) => setActiveEdge((current) => current === edge.id ? null : current)}
            onPaneClick={() => setActiveEdge(null)}
            colorMode={dark ? "dark" : "light"}
            nodesConnectable={!isOverview}
            snapToGrid={!bypassSnap}
            snapGrid={[gridSize, gridSize]}
            selectionKeyCode={null}
            selectionOnDrag={isSelectMode}
            panOnDrag={isSelectMode ? [1, 2] : true}
            multiSelectionKeyCode={["Control", "Meta", "Shift"]}
            selectionMode={SelectionMode.Partial}
            proOptions={{ hideAttribution: true }}
            fitView
          >
            <FitViewOnScope scope={activeScope} showExternal={showExternal} />
            <Background gap={gridSize} size={gridSize >= 24 ? 1.5 : 1.2} />
            <CanvasControls effectiveMode={effectiveMode} />
          </ReactFlow>
        )}
      </div>
    </div>
  );
}
