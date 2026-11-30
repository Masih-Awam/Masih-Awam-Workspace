import { DEFAULT_CANVAS_GRID_SIZE, snapToGridValue } from "./canvas-grid";
import { entitySchema, projectSchemas, supportsSchemas } from "./database";
import { autoLayout, autoLayoutSchema, buildSchemaSlice, type Position } from "./diagram";
import {
  entitiesOf,
  type Attribute,
  type DiagramElement,
  type EntityElement,
  type RelationshipRoute,
  type RelationshipSide,
} from "./model";
import type { Project } from "./project";

export interface Rect {
  id: string;
  label: string;
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface RoutePoint {
  x: number;
  y: number;
}

export interface OrthogonalRouteInput {
  sourceX: number;
  sourceY: number;
  targetX: number;
  targetY: number;
  sourceSide: RelationshipSide;
  targetSide: RelationshipSide;
  route: RelationshipRoute;
}

export interface OrthogonalRouteResult {
  points: RoutePoint[];
  routePoint: RoutePoint;
  baseRouteX: number;
  baseRouteY: number;
}

export interface RoutableEdge {
  id: string;
  sourceId: string;
  targetId: string;
  label: string;
  sourceX: number;
  sourceY: number;
  targetX: number;
  targetY: number;
  sourceSide: RelationshipSide;
  targetSide: RelationshipSide;
  laneOffset: number;
  route: RelationshipRoute;
}

export interface OccludedEdge {
  edgeId: string;
  sourceId: string;
  targetId: string;
  label: string;
  blockedBy: string[];
}

interface UsedCorridor {
  axis: "x" | "y";
  coord: number;
  minSpan: number;
  maxSpan: number;
}

function horizontalDirection(side: RelationshipSide): number {
  return side === "left" ? -1 : 1;
}

export function orthogonalRoutePoints({
  sourceX,
  sourceY,
  targetX,
  targetY,
  sourceSide,
  targetSide,
  route,
}: OrthogonalRouteInput): OrthogonalRouteResult {
  const sourceDirection = horizontalDirection(sourceSide);
  const targetDirection = horizontalDirection(targetSide);
  const sourceEscapeX = sourceX + sourceDirection * 22;
  const targetEscapeX = targetX + targetDirection * 22;
  const baseRouteX =
    sourceDirection === targetDirection
      ? sourceDirection < 0
        ? Math.min(sourceEscapeX, targetEscapeX) - 28
        : Math.max(sourceEscapeX, targetEscapeX) + 28
      : (sourceEscapeX + targetEscapeX) / 2;
  const baseRouteY = (sourceY + targetY) / 2;
  const routeX = baseRouteX + (route.axis === "x" ? route.offset : 0);
  const routeY = baseRouteY + (route.axis === "y" ? route.offset : 0);
  const points: RoutePoint[] =
    route.axis === "x"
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
    points,
    routePoint:
      route.axis === "x"
        ? { x: routeX, y: baseRouteY }
        : { x: (sourceEscapeX + targetEscapeX) / 2, y: routeY },
    baseRouteX,
    baseRouteY,
  };
}

export function roundOrthogonalPath(points: readonly RoutePoint[], radius = 9): string {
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
    if (
      bend === 0 ||
      (previous.x === corner.x && corner.x === next.x) ||
      (previous.y === corner.y && corner.y === next.y)
    ) {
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

function segmentIntersectsRect(a: RoutePoint, b: RoutePoint, rect: Rect, inset: number): boolean {
  if (a.x === b.x && a.y === b.y) return false;
  const left = rect.x + inset;
  const right = rect.x + rect.width - inset;
  const top = rect.y + inset;
  const bottom = rect.y + rect.height - inset;
  if (left >= right || top >= bottom) return false;

  const minX = Math.min(a.x, b.x);
  const maxX = Math.max(a.x, b.x);
  const minY = Math.min(a.y, b.y);
  const maxY = Math.max(a.y, b.y);

  if (a.y === b.y) {
    return a.y > top && a.y < bottom && maxX > left && minX < right;
  }
  if (a.x === b.x) {
    return a.x > left && a.x < right && maxY > top && minY < bottom;
  }
  return maxX > left && minX < right && maxY > top && minY < bottom;
}

export function blockedNodeLabels(
  points: readonly RoutePoint[],
  sourceId: string,
  targetId: string,
  rects: readonly Rect[],
): string[] {
  const blocked: string[] = [];
  const seen = new Set<string>();

  for (const rect of rects) {
    const isEndpoint = rect.id === sourceId || rect.id === targetId;
    const startIdx = isEndpoint ? 1 : 0;
    const endIdx = isEndpoint ? points.length - 2 : points.length - 1;
    const inset = 4;

    for (let i = startIdx; i < endIdx; i++) {
      if (segmentIntersectsRect(points[i], points[i + 1], rect, inset)) {
        if (!seen.has(rect.label)) {
          seen.add(rect.label);
          blocked.push(rect.label);
        }
        break;
      }
    }
  }

  return blocked;
}

function effectiveRoute(route: RelationshipRoute, laneOffset: number): RelationshipRoute {
  return route.axis === "x" ? { ...route, offset: route.offset + laneOffset } : route;
}

export function detectOccludedEdges(
  edges: readonly RoutableEdge[],
  rects: readonly Rect[],
): OccludedEdge[] {
  const occluded: OccludedEdge[] = [];
  for (const edge of edges) {
    const { points } = orthogonalRoutePoints({
      sourceX: edge.sourceX,
      sourceY: edge.sourceY,
      targetX: edge.targetX,
      targetY: edge.targetY,
      sourceSide: edge.sourceSide,
      targetSide: edge.targetSide,
      route: effectiveRoute(edge.route, edge.laneOffset),
    });
    const blockedBy = blockedNodeLabels(points, edge.sourceId, edge.targetId, rects);
    if (blockedBy.length > 0) {
      occluded.push({
        edgeId: edge.id,
        sourceId: edge.sourceId,
        targetId: edge.targetId,
        label: edge.label,
        blockedBy,
      });
    }
  }
  return occluded;
}

function pathLength(points: readonly RoutePoint[]): number {
  let len = 0;
  for (let i = 0; i < points.length - 1; i++) {
    len += Math.abs(points[i + 1].x - points[i].x) + Math.abs(points[i + 1].y - points[i].y);
  }
  return len;
}

function spanForCorridor(points: readonly RoutePoint[], axis: "x" | "y"): { min: number; max: number } {
  if (axis === "y") {
    const xs = points.slice(1, -1).map((p) => p.x);
    return { min: Math.min(...xs), max: Math.max(...xs) };
  }
  const ys = points.slice(1, -1).map((p) => p.y);
  return { min: Math.min(...ys), max: Math.max(...ys) };
}

function floorToGrid(value: number, gridSize: number): number {
  if (gridSize <= 0) return value;
  return Math.floor(value / gridSize) * gridSize;
}

function ceilToGrid(value: number, gridSize: number): number {
  if (gridSize <= 0) return value;
  return Math.ceil(value / gridSize) * gridSize;
}

export function computeAutoRoutes(
  edges: readonly RoutableEdge[],
  rects: readonly Rect[],
  gridSize: number = DEFAULT_CANVAS_GRID_SIZE,
): Record<string, RelationshipRoute> {
  const occludedIds = new Set(detectOccludedEdges(edges, rects).map((o) => o.edgeId));
  if (occludedIds.size === 0) return {};

  const usedCorridors: UsedCorridor[] = [];
  const updates: Record<string, RelationshipRoute> = {};
  const corridorSpacing = Math.max(14, gridSize * 0.75);

  for (const edge of edges) {
    if (!occludedIds.has(edge.id)) continue;

    const baseline = orthogonalRoutePoints({
      sourceX: edge.sourceX,
      sourceY: edge.sourceY,
      targetX: edge.targetX,
      targetY: edge.targetY,
      sourceSide: edge.sourceSide,
      targetSide: edge.targetSide,
      route: effectiveRoute(edge.route, edge.laneOffset),
    });
    const currentBlocked = blockedNodeLabels(baseline.points, edge.sourceId, edge.targetId, rects).length;
    if (currentBlocked === 0) continue;

    const minX = Math.min(edge.sourceX, edge.targetX) - 60;
    const maxX = Math.max(edge.sourceX, edge.targetX) + 60;
    const spanRects = rects.filter((r) => r.x + r.width >= minX && r.x <= maxX);
    const relevantRects = spanRects.length > 0 ? spanRects : rects;

    const candidateYs = new Set<number>();
    if (relevantRects.length > 0) {
      const topY = Math.min(...relevantRects.map((r) => r.y));
      const bottomY = Math.max(...relevantRects.map((r) => r.y + r.height));
      const topStart = floorToGrid(topY - 24, gridSize);
      const bottomStart = ceilToGrid(bottomY + 24, gridSize);
      for (let i = 0; i < 4; i++) {
        candidateYs.add(topStart - i * gridSize);
        candidateYs.add(bottomStart + i * gridSize);
      }
      for (const r of relevantRects) {
        candidateYs.add(floorToGrid(r.y - 22, gridSize));
        candidateYs.add(ceilToGrid(r.y + r.height + 22, gridSize));
      }
      const sortedY = [...relevantRects].sort((a, b) => a.y - b.y);
      for (let i = 0; i < sortedY.length - 1; i++) {
        const gapStart = sortedY[i].y + sortedY[i].height;
        const gapEnd = sortedY[i + 1].y;
        if (gapEnd - gapStart >= 24) {
          const snapped = snapToGridValue((gapStart + gapEnd) / 2, gridSize);
          if (snapped > gapStart + 4 && snapped < gapEnd - 4) {
            candidateYs.add(snapped);
          } else {
            candidateYs.add((gapStart + gapEnd) / 2);
          }
        }
      }
    }

    const candidateXs = new Set<number>();
    for (const r of relevantRects) {
      candidateXs.add(floorToGrid(r.x - 22, gridSize));
      candidateXs.add(ceilToGrid(r.x + r.width + 22, gridSize));
    }
    const sortedX = [...relevantRects].sort((a, b) => a.x - b.x);
    for (let i = 0; i < sortedX.length - 1; i++) {
      const gapStart = sortedX[i].x + sortedX[i].width;
      const gapEnd = sortedX[i + 1].x;
      if (gapEnd - gapStart >= 24) {
        const snapped = snapToGridValue((gapStart + gapEnd) / 2, gridSize);
        if (snapped > gapStart + 4 && snapped < gapEnd - 4) {
          candidateXs.add(snapped);
        } else {
          candidateXs.add((gapStart + gapEnd) / 2);
        }
      }
    }

    const candidates: RelationshipRoute[] = [
      ...[...candidateYs].map((y): RelationshipRoute => ({
        axis: "y",
        offset: Math.round((y - baseline.baseRouteY) * 10) / 10,
      })),
      ...[...candidateXs].map((x): RelationshipRoute => ({
        axis: "x",
        offset: Math.round((x - baseline.baseRouteX - edge.laneOffset) * 10) / 10,
      })),
    ];

    let bestRoute: RelationshipRoute | null = null;
    let bestScore = Number.POSITIVE_INFINITY;
    let bestBlocked = currentBlocked;
    let bestPoints = baseline.points;

    for (const candidate of candidates) {
      const geom = orthogonalRoutePoints({
        sourceX: edge.sourceX,
        sourceY: edge.sourceY,
        targetX: edge.targetX,
        targetY: edge.targetY,
        sourceSide: edge.sourceSide,
        targetSide: edge.targetSide,
        route: effectiveRoute(candidate, edge.laneOffset),
      });
      const blocked = blockedNodeLabels(geom.points, edge.sourceId, edge.targetId, rects).length;
      const coord = candidate.axis === "y" ? geom.routePoint.y : geom.routePoint.x;
      const span = spanForCorridor(geom.points, candidate.axis);
      let corridorPenalty = 0;
      for (const used of usedCorridors) {
        if (
          used.axis === candidate.axis &&
          Math.abs(used.coord - coord) < corridorSpacing &&
          span.max >= used.minSpan &&
          span.min <= used.maxSpan
        ) {
          corridorPenalty += 400;
        }
      }
      const score = blocked * 100_000 + corridorPenalty + pathLength(geom.points);
      if (score < bestScore) {
        bestScore = score;
        bestRoute = candidate;
        bestBlocked = blocked;
        bestPoints = geom.points;
      }
    }

    if (bestRoute && bestBlocked < currentBlocked) {
      updates[edge.id] = bestRoute;
      const bestGeom = orthogonalRoutePoints({
        sourceX: edge.sourceX,
        sourceY: edge.sourceY,
        targetX: edge.targetX,
        targetY: edge.targetY,
        sourceSide: edge.sourceSide,
        targetSide: edge.targetSide,
        route: effectiveRoute(bestRoute, edge.laneOffset),
      });
      const span = spanForCorridor(bestPoints, bestRoute.axis);
      usedCorridors.push({
        axis: bestRoute.axis,
        coord: bestRoute.axis === "y" ? bestGeom.routePoint.y : bestGeom.routePoint.x,
        minSpan: span.min,
        maxSpan: span.max,
      });
    }
  }

  return updates;
}

export function automaticSides(
  sourceEntityId: string,
  targetEntityId: string,
  positions: Readonly<Record<string, Position>>,
): { sourceSide: RelationshipSide; targetSide: RelationshipSide } {
  if (sourceEntityId === targetEntityId) return { sourceSide: "left", targetSide: "left" };
  const source = positions[sourceEntityId];
  const target = positions[targetEntityId];
  if (!source || !target) return { sourceSide: "right", targetSide: "left" };
  if (source.x === target.x) return { sourceSide: "left", targetSide: "left" };
  return source.x <= target.x
    ? { sourceSide: "right", targetSide: "left" }
    : { sourceSide: "left", targetSide: "right" };
}

export function relationshipSides(
  sourceEntityId: string,
  targetEntityId: string,
  attribute: Pick<Attribute, "relationshipSideMode" | "sourceSide" | "targetSide">,
  positions: Readonly<Record<string, Position>>,
): { sourceSide: RelationshipSide; targetSide: RelationshipSide } {
  const automatic = automaticSides(sourceEntityId, targetEntityId, positions);
  if (attribute.relationshipSideMode !== "manual") return automatic;
  return {
    sourceSide: attribute.sourceSide ?? automatic.sourceSide,
    targetSide: attribute.targetSide ?? automatic.targetSide,
  };
}

export function diagramSizeKey(kind: "entity" | "stub", id: string): string {
  return `${kind}:${id}`;
}

export interface DiagramGeometryInput {
  owned: readonly EntityElement[];
  external: readonly EntityElement[];
  schemaByEntityId: ReadonlyMap<string, string>;
  positions: Readonly<Record<string, Position>>;
  relationshipRoutes?: Readonly<Record<string, RelationshipRoute>>;
  measuredSizes?: Readonly<Record<string, { width: number; height: number }>>;
}

export interface DiagramGeometry {
  targetLabelOffsets: Map<string, number>;
  routeLaneOffsets: Map<string, number>;
  nodeRects: Rect[];
  routableEdges: RoutableEdge[];
}

export function buildDiagramGeometry({
  owned,
  external,
  schemaByEntityId,
  positions,
  relationshipRoutes,
  measuredSizes,
}: DiagramGeometryInput): DiagramGeometry {
  const visibleEntities = [...owned, ...external];
  const ownedIdSet = new Set(owned.map((e) => e.id));
  const incoming = new Map<string, { id: string; sourceName: string; attributeName: string }[]>();
  const routeGroups = new Map<string, { id: string; sourceName: string; attributeName: string }[]>();

  for (const source of owned) {
    for (const attribute of source.attributes) {
      if (attribute.dataType !== "identifier" || !visibleEntities.some((target) => target.id === attribute.refEntityId)) continue;
      const targetId = attribute.refEntityId as string;
      const list = incoming.get(targetId) ?? [];
      list.push({ id: attribute.id, sourceName: source.name, attributeName: attribute.name });
      incoming.set(targetId, list);

      const sides = relationshipSides(source.id, targetId, attribute, positions);
      const sourcePosition = positions[source.id];
      const targetPosition = positions[targetId];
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

  const rectById = new Map<string, Rect>();
  const nodeRects: Rect[] = [];
  for (const entity of owned) {
    const pos = positions[entity.id] ?? { x: 40, y: 40 };
    const measured = measuredSizes?.[diagramSizeKey("entity", entity.id)] ?? measuredSizes?.[entity.id];
    const width = measured?.width ?? 240;
    const height = measured?.height ?? (54.4 + 24 * (entity.attributes.length + 1));
    const rect: Rect = { id: entity.id, label: entity.name || "(unnamed)", x: pos.x, y: pos.y, width, height };
    rectById.set(entity.id, rect);
    nodeRects.push(rect);
  }
  for (const stub of external) {
    const pos = positions[stub.id] ?? { x: 40, y: 40 };
    const measured = measuredSizes?.[diagramSizeKey("stub", stub.id)];
    const width = measured?.width ?? 192;
    const height = measured?.height ?? 61.4;
    const schemaName = schemaByEntityId.get(stub.id) ?? "public";
    const rect: Rect = { id: stub.id, label: `${schemaName}.${stub.name}`, x: pos.x, y: pos.y, width, height };
    rectById.set(stub.id, rect);
    nodeRects.push(rect);
  }

  const routableEdges: RoutableEdge[] = [];
  for (const entity of owned) {
    const srcRect = rectById.get(entity.id);
    if (!srcRect) continue;
    entity.attributes.forEach((attribute, attrIndex) => {
      if (attribute.dataType !== "identifier" || !attribute.refEntityId) return;
      const target = visibleEntities.find((candidate) => candidate.id === attribute.refEntityId);
      if (!target) return;
      const tgtRect = rectById.get(target.id);
      if (!tgtRect) return;
      const isExternalTarget = !ownedIdSet.has(target.id);
      const sides = relationshipSides(entity.id, target.id, attribute, positions);
      const sourcePosition = positions[entity.id];
      const targetPosition = positions[target.id];
      const storedRoute = relationshipRoutes?.[attribute.id];
      const route: RelationshipRoute = storedRoute ?? {
        axis: Math.abs((sourcePosition?.y ?? 0) - (targetPosition?.y ?? 0)) < 64 ? "y" : "x",
        offset: 0,
      };
      const sourceX = sides.sourceSide === "left" ? srcRect.x : srcRect.x + srcRect.width;
      const rawSourceY = srcRect.y + 57.6 + (attrIndex + 1) * 24;
      const sourceY = Math.max(srcRect.y + 44, Math.min(srcRect.y + srcRect.height - 12, rawSourceY));
      const targetX = sides.targetSide === "left" ? tgtRect.x : tgtRect.x + tgtRect.width;
      const targetY = isExternalTarget ? tgtRect.y + tgtRect.height - 14.8 : tgtRect.y + 57.6;
      routableEdges.push({
        id: attribute.id,
        sourceId: entity.id,
        targetId: target.id,
        label: `${entity.name}.${attribute.name}`,
        sourceX,
        sourceY,
        targetX,
        targetY,
        sourceSide: sides.sourceSide,
        targetSide: sides.targetSide,
        laneOffset: routeLaneOffsets.get(attribute.id) ?? 0,
        route,
      });
    });
  }

  return { targetLabelOffsets, routeLaneOffsets, nodeRects, routableEdges };
}

export interface DiagramScopeOcclusion {
  diagramId: string;
  /** Schema name for PostgreSQL projects; null for single-schema/SQLite projects. */
  scope: string | null;
  occluded: OccludedEdge[];
}

export function findDiagramOcclusions(
  project: Project,
  measuredSizes?: Readonly<Record<string, { width: number; height: number }>>,
  gridSize: number = DEFAULT_CANVAS_GRID_SIZE,
): DiagramScopeOcclusion[] {
  const diagrams = project.elements.filter((el): el is DiagramElement => el.kind === "entityDiagram");
  if (diagrams.length === 0) return [];
  const allEntities = entitiesOf(project.elements);
  if (allEntities.length === 0) return [];

  const hasSchemas = supportsSchemas(project);
  const results: DiagramScopeOcclusion[] = [];

  for (const diagram of diagrams) {
    if (hasSchemas) {
      for (const schema of projectSchemas(project)) {
        const slice = buildSchemaSlice(allEntities, schema, (e) => entitySchema(e, project), true);
        if (slice.owned.length === 0) continue;
        const fallback = autoLayoutSchema(slice.owned, slice.external, gridSize);
        const stored = diagram.schemaPositions?.[schema] ?? {};
        const positions: Record<string, Position> = {};
        for (const e of [...slice.owned, ...slice.external]) {
          positions[e.id] = stored[e.id] ?? fallback[e.id] ?? { x: 40, y: 40 };
        }
        const geom = buildDiagramGeometry({
          owned: slice.owned,
          external: slice.external,
          schemaByEntityId: slice.schemaByEntityId,
          positions,
          relationshipRoutes: diagram.relationshipRoutes,
          measuredSizes,
        });
        const occluded = detectOccludedEdges(geom.routableEdges, geom.nodeRects);
        if (occluded.length > 0) {
          results.push({ diagramId: diagram.id, scope: schema, occluded });
        }
      }
    } else {
      const fallback = autoLayout(allEntities, gridSize);
      const positions: Record<string, Position> = {};
      for (const e of allEntities) {
        positions[e.id] = diagram.positions[e.id] ?? fallback[e.id] ?? { x: 40, y: 40 };
      }
      const geom = buildDiagramGeometry({
        owned: allEntities,
        external: [],
        schemaByEntityId: new Map(),
        positions,
        relationshipRoutes: diagram.relationshipRoutes,
        measuredSizes,
      });
      const occluded = detectOccludedEdges(geom.routableEdges, geom.nodeRects);
      if (occluded.length > 0) {
        results.push({ diagramId: diagram.id, scope: null, occluded });
      }
    }
  }

  return results;
}
