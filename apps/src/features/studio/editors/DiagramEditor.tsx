import {  useMemo,  useState } from "react";
import {  CircleAlert,  Layers, LayoutGrid, RotateCcw, TriangleAlert } from "lucide-react";
import {
  Background,
  MarkerType,
  ReactFlow,
  SelectionMode,
  type Edge,
  type OnNodesChange,
  type OnReconnect } from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue } from "@/components/ui/select";
import { useIsDark } from "@/components/use-is-dark";
import { patchAttribute } from "@/domain/attributes";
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
  withSchemaPositions } from "@/domain/diagram";
import {
  buildDiagramGeometry,
  computeAutoRoutes,
  detectOccludedEdges,
  diagramSizeKey,
  relationshipSides } from "@/domain/diagram-routing";
import {
  entitiesOf,
  type DiagramElement,
  type EntityElement,
  type RelationshipRoute,
  type RelationshipSide,
} from "@/domain/model";
import type { Project } from "@/domain/project";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { CanvasControls } from "./CanvasControls";
import { CanvasGridControl } from "./CanvasGridControl";
import { useAltBypassSnap, useCtrlModifier } from "./use-alt-bypass-snap";

import {
  EntityNodeView,
  FitViewOnScope,
  RelationshipEdgeView,
  SchemaOverviewNodeView,
  StubEntityNodeView,
  type AnyDiagramNode,
  type DiagramPositions,
  type EntityNode,
  type RelationshipEdge,
  type StubEntityNode,
} from "./DiagramNodes";

function sourceEndpoint(handleId: string | null | undefined) {
  const match = handleId?.match(/^source-(.+)-(left|right)$/);
  return match ? { attributeId: match[1], side: match[2] as RelationshipSide } : null;
}

function targetEndpoint(handleId: string | null | undefined) {
  const match = handleId?.match(/^target-id-(left|right)$/);
  return match ? (match[1] as RelationshipSide) : null;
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
      const strokeColor = dark ? "#84948d" : "#63756d";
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
          labelStyle: { fontSize: 11, fill: isCyclic ? color : (dark ? "#a6b4ae" : "#4a5d55"), fontWeight: isCyclic ? 600 : 400 },
          labelBgStyle: { fill: dark ? "#080d0b" : "#ffffff", fillOpacity: 0.94 },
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
                    ? (dark ? "#75e3b7" : "#0d7a56")
                    : (dark ? "#84948d" : "#63756d");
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
            <Background
              gap={gridSize}
              size={gridSize >= 24 ? 1.5 : 1.2}
              color={dark ? "rgba(117, 227, 183, 0.2)" : "rgba(13, 122, 86, 0.2)"}
            />
            <CanvasControls effectiveMode={effectiveMode} />
          </ReactFlow>
        )}
      </div>
    </div>
  );
}
