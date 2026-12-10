import { DEFAULT_CANVAS_GRID_SIZE, snapPoint, snapToGridValue } from "./canvas-grid";
import { layerFlowNodes } from "./flow-layering";
import { NODE_WIDTH, canFlip, edgeBends, nodeHeight, nodeWidth, portsOf, type Point } from "./flow";
import type { FlowElement, FlowNode } from "./model";
import {
  computeWorkflowEdgeRoutes,
  inferWorkflowDirection,
  workflowNodeRect,
  type WorkflowDirection,
  type WorkflowRect,
} from "./workflows";

type Flow = Pick<FlowElement, "nodes" | "edges">;
type FlowEdge = Flow["edges"][number];

export interface FlowRect {
  id: string;
  name: string;
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface FlowLayoutIssue {
  key: string;
  nodeId: string;
  message: string;
}

interface Segment {
  p1: Point;
  p2: Point;
}

/** Bounding box of a flow node in canvas coordinates, accounting for its centered column. */
export function flowNodeRect(node: FlowNode): FlowRect {
  const width = nodeWidth(node.type);
  const height = nodeHeight(node.type);
  return {
    id: node.id,
    name: node.name || node.type,
    x: node.x + (NODE_WIDTH - width) / 2,
    y: node.y,
    width,
    height,
  };
}

/** Bottom exit coordinate of a node port, matching FlowNodeView handle placement. */
export function flowExitPoint(node: FlowNode, port: string): Point {
  const ports = portsOf(node);
  const width = nodeWidth(node.type);
  const at = (Math.max(ports.indexOf(port), 0) + 1) / (ports.length + 1);
  return {
    x: node.x + (NODE_WIDTH - width) / 2 + at * width,
    y: node.y + nodeHeight(node.type),
  };
}

function reachableSet(action: Flow, startId: string): Set<string> {
  const visited = new Set<string>();
  const queue = [startId];
  while (queue.length > 0) {
    const id = queue.shift()!;
    if (visited.has(id)) continue;
    visited.add(id);
    for (const e of action.edges) {
      if (e.from === id && !visited.has(e.to)) queue.push(e.to);
    }
  }
  return visited;
}

/** Computes the outer vertical lane X coordinate for an upward/same-row edge so cycle back-edges clear loop bodies. */
export function backEdgeCenterX(
  action: Flow,
  edge: FlowEdge,
  rects: ReadonlyMap<string, FlowRect>,
): number | undefined {
  const source = action.nodes.find((node) => node.id === edge.from);
  const target = action.nodes.find((node) => node.id === edge.to);
  if (!source || !target) return undefined;
  const sourceRect = rects.get(source.id);
  const targetRect = rects.get(target.id);
  if (!sourceRect || !targetRect) return undefined;

  const start = flowExitPoint(source, edge.port);
  const end: Point = { x: target.x + NODE_WIDTH / 2, y: target.y };
  if (end.y >= start.y + 8) return undefined;

  const component = reachableSet(action, edge.to);
  if (!component.has(edge.from)) {
    // Non-cycle upward edge (e.g. side exception column): keep midpoint gap when separated, else swing right of both
    if (targetRect.x > sourceRect.x + sourceRect.width || sourceRect.x > targetRect.x + targetRect.width) {
      return undefined;
    }
    return Math.max(sourceRect.x + sourceRect.width, targetRect.x + targetRect.width) + 24;
  }

  const spanTop = Math.min(targetRect.y, sourceRect.y) - 24;
  const spanBottom = Math.max(targetRect.y + targetRect.height, sourceRect.y + sourceRect.height) + 24;
  let minLeft = Math.min(sourceRect.x, targetRect.x);
  let maxRight = Math.max(sourceRect.x + sourceRect.width, targetRect.x + targetRect.width);
  for (const id of component) {
    const rect = rects.get(id);
    if (!rect) continue;
    if (rect.y + rect.height >= spanTop && rect.y <= spanBottom) {
      if (rect.x < minLeft) minLeft = rect.x;
      if (rect.x + rect.width > maxRight) maxRight = rect.x + rect.width;
    }
  }

  const srcCenter = sourceRect.x + sourceRect.width / 2;
  const dstCenter = targetRect.x + targetRect.width / 2;
  // Straight above a loop, the way back goes round the body's side (where "each" leads), keeping the right side for "done".
  const routeLeft = srcCenter < dstCenter || (Math.abs(srcCenter - dstCenter) < 1 && (target.type === "forEach" || start.x < end.x));
  return routeLeft ? minLeft - 28 : maxRight + 28;
}

/** Returns custom centerX overrides for all upward/same-row back-edges in a flow. */
export function flowBackEdgeCenters(action: Flow): Map<string, number> {
  const rects = new Map<string, FlowRect>();
  for (const node of action.nodes) rects.set(node.id, flowNodeRect(node));
  const centers = new Map<string, number>();
  for (const edge of action.edges) {
    const cx = backEdgeCenterX(action, edge, rects);
    if (cx !== undefined) centers.set(edge.id, cx);
  }
  return centers;
}

/** Orthogonal polyline points approximating smoothstep edge routing between two flow nodes. */
export function flowEdgePoints(
  action: Flow,
  edge: FlowEdge,
  bends: ReadonlyMap<string, number>,
  rects: ReadonlyMap<string, FlowRect>,
): Point[] {
  const source = action.nodes.find((node) => node.id === edge.from);
  const target = action.nodes.find((node) => node.id === edge.to);
  if (!source || !target) return [];
  const sourceRect = rects.get(source.id);
  const targetRect = rects.get(target.id);
  if (!sourceRect || !targetRect) return [];

  const start = flowExitPoint(source, edge.port);
  const end: Point = { x: target.x + NODE_WIDTH / 2, y: target.y };

  if (end.y >= start.y + 8) {
    if (Math.abs(start.x - end.x) < 1) return [start, end];
    const ratio = bends.get(edge.id);
    const midY = ratio !== undefined ? start.y + ratio * (end.y - start.y) : (start.y + end.y) / 2;
    return [start, { x: start.x, y: midY }, { x: end.x, y: midY }, end];
  }

  const dropY = start.y + 20;
  const approachY = end.y - 20;
  const overrideX = backEdgeCenterX(action, edge, rects);
  let midX: number;
  if (overrideX !== undefined) {
    midX = overrideX;
  } else if (targetRect.x > sourceRect.x + sourceRect.width) {
    midX = (sourceRect.x + sourceRect.width + targetRect.x) / 2;
  } else if (sourceRect.x > targetRect.x + targetRect.width) {
    midX = (targetRect.x + targetRect.width + sourceRect.x) / 2;
  } else {
    midX = Math.max(sourceRect.x + sourceRect.width, targetRect.x + targetRect.width) + 24;
  }
  return [
    start,
    { x: start.x, y: dropY },
    { x: midX, y: dropY },
    { x: midX, y: approachY },
    { x: end.x, y: approachY },
    end,
  ];
}

function toSegments(points: readonly Point[]): Segment[] {
  const segs: Segment[] = [];
  for (let i = 0; i < points.length - 1; i += 1) {
    const p1 = points[i];
    const p2 = points[i + 1];
    if (Math.abs(p1.x - p2.x) < 0.5 && Math.abs(p1.y - p2.y) < 0.5) continue;
    segs.push({ p1, p2 });
  }
  return segs;
}

/**
 * How many trailing segments of an edge form the shared approach into its target. A forward edge shares its last
 * horizontal and the drop into the target; a back edge (loop return) also shares the vertical bus it climbs, so two
 * loop returns into the same node may run on one bus without that being a crossing.
 */
function sharedTailLength(segments: readonly Segment[]): number {
  const bus = segments[segments.length - 3];
  const isUpwardBus = bus !== undefined && Math.abs(bus.p1.x - bus.p2.x) < 1 && bus.p2.y < bus.p1.y;
  return isUpwardBus ? 3 : 2;
}

function segmentHitsRect(seg: Segment, rect: FlowRect): boolean {
  const inset = 2;
  const left = rect.x + inset;
  const right = rect.x + rect.width - inset;
  const top = rect.y + inset;
  const bottom = rect.y + rect.height - inset;
  if (left >= right || top >= bottom) return false;

  const isHorizontal = Math.abs(seg.p1.y - seg.p2.y) < 1;
  const isVertical = Math.abs(seg.p1.x - seg.p2.x) < 1;
  if (isHorizontal) {
    const y = seg.p1.y;
    if (y <= top || y >= bottom) return false;
    const minX = Math.min(seg.p1.x, seg.p2.x);
    const maxX = Math.max(seg.p1.x, seg.p2.x);
    return maxX > left && minX < right;
  }
  if (isVertical) {
    const x = seg.p1.x;
    if (x <= left || x >= right) return false;
    const minY = Math.min(seg.p1.y, seg.p2.y);
    const maxY = Math.max(seg.p1.y, seg.p2.y);
    return maxY > top && minY < bottom;
  }
  return false;
}

function segmentsCrossOrOverlap(s1: Segment, s2: Segment, allowSharedTargetBus: boolean): boolean {
  if (allowSharedTargetBus) return false;
  const h1 = Math.abs(s1.p1.y - s1.p2.y) < 1;
  const v1 = Math.abs(s1.p1.x - s1.p2.x) < 1;
  const h2 = Math.abs(s2.p1.y - s2.p2.y) < 1;
  const v2 = Math.abs(s2.p1.x - s2.p2.x) < 1;

  if (h1 && v2) {
    const hY = s1.p1.y;
    const hMin = Math.min(s1.p1.x, s1.p2.x);
    const hMax = Math.max(s1.p1.x, s1.p2.x);
    const vX = s2.p1.x;
    const vMin = Math.min(s2.p1.y, s2.p2.y);
    const vMax = Math.max(s2.p1.y, s2.p2.y);
    return vX > hMin + 2 && vX < hMax - 2 && hY > vMin + 2 && hY < vMax - 2;
  }
  if (v1 && h2) {
    const vX = s1.p1.x;
    const vMin = Math.min(s1.p1.y, s1.p2.y);
    const vMax = Math.max(s1.p1.y, s1.p2.y);
    const hY = s2.p1.y;
    const hMin = Math.min(s2.p1.x, s2.p2.x);
    const hMax = Math.max(s2.p1.x, s2.p2.x);
    return vX > hMin + 2 && vX < hMax - 2 && hY > vMin + 2 && hY < vMax - 2;
  }
  if (h1 && h2) {
    if (Math.abs(s1.p1.y - s2.p1.y) >= 4) return false;
    const overlap = Math.min(Math.max(s1.p1.x, s1.p2.x), Math.max(s2.p1.x, s2.p2.x)) - Math.max(Math.min(s1.p1.x, s1.p2.x), Math.min(s2.p1.x, s2.p2.x));
    return overlap > 4;
  }
  if (v1 && v2) {
    if (Math.abs(s1.p1.x - s2.p1.x) >= 4) return false;
    const overlap = Math.min(Math.max(s1.p1.y, s1.p2.y), Math.max(s2.p1.y, s2.p2.y)) - Math.max(Math.min(s1.p1.y, s1.p2.y), Math.min(s2.p1.y, s2.p2.y));
    return overlap > 4;
  }
  return false;
}

function findWorkflowLayoutIssues(
  action: Pick<FlowElement, "name" | "nodes" | "edges">,
  direction?: WorkflowDirection,
): FlowLayoutIssue[] {
  const issues: FlowLayoutIssue[] = [];
  const rects = new Map<string, WorkflowRect>();
  for (const node of action.nodes) rects.set(node.id, workflowNodeRect(node));

  const overlaps = (a: WorkflowRect, b: WorkflowRect, pad = 6) =>
    a.x < b.x + b.width + pad &&
    a.x + a.width + pad > b.x &&
    a.y < b.y + b.height + pad &&
    a.y + a.height + pad > b.y;

  // 1. Node-node overlaps
  for (let i = 0; i < action.nodes.length; i += 1) {
    const a = rects.get(action.nodes[i].id)!;
    for (let j = i + 1; j < action.nodes.length; j += 1) {
      const b = rects.get(action.nodes[j].id)!;
      if (overlaps(a, b, 6)) {
        issues.push({
          key: `layout:node:${a.id}:${b.id}`,
          nodeId: b.id,
          message: `${action.name}: "${a.name}" overlaps "${b.name}". Move a node or use Auto-layout.`,
        });
      }
    }
  }

  const resolvedDirection = direction ?? inferWorkflowDirection(action);
  const routes = computeWorkflowEdgeRoutes(action, resolvedDirection);
  const edgeSegments = action.edges.map((edge) => {
    const route = routes.get(edge.id);
    return {
      edge,
      src: rects.get(edge.from),
      dst: rects.get(edge.to),
      segments: route ? toSegments(route.points) : [],
      route,
    };
  });

  // 2. Edge-node occlusions
  for (const entry of edgeSegments) {
    if (entry.segments.length === 0 || !entry.src || !entry.dst) continue;
    const blockedBy: string[] = [];
    for (const node of action.nodes) {
      const rect = rects.get(node.id)!;
      const hit = entry.segments.some((seg, idx) => {
        if (idx === 0 && rect.id === entry.edge.from) return false;
        if (idx === entry.segments.length - 1 && rect.id === entry.edge.to) return false;
        return segmentHitsRect(seg, rect);
      });
      if (hit) blockedBy.push(rect.name);
    }
    if (blockedBy.length > 0) {
      issues.push({
        key: `layout:edge-node:${entry.edge.id}`,
        nodeId: entry.edge.from,
        message: `${action.name}: line from "${entry.src.name}" to "${entry.dst.name}" passes behind ${blockedBy.join(", ")}. Move a node or use Auto-layout.`,
      });
    }
  }

  // 3. Edge-edge crossings / overlaps
  for (let i = 0; i < edgeSegments.length; i += 1) {
    const e1 = edgeSegments[i];
    if (e1.segments.length === 0 || !e1.src || !e1.dst) continue;
    for (let j = i + 1; j < edgeSegments.length; j += 1) {
      const e2 = edgeSegments[j];
      if (e2.segments.length === 0 || !e2.src || !e2.dst) continue;

      let crossed = false;
      for (let s1Idx = 0; s1Idx < e1.segments.length && !crossed; s1Idx += 1) {
        const s1 = e1.segments[s1Idx];
        for (let s2Idx = 0; s2Idx < e2.segments.length; s2Idx += 1) {
          const s2 = e2.segments[s2Idx];
          const isSharedTargetBus =
            e1.edge.to === e2.edge.to &&
            s1Idx >= e1.segments.length - 2 &&
            s2Idx >= e2.segments.length - 2;
          if (segmentsCrossOrOverlap(s1, s2, isSharedTargetBus)) {
            crossed = true;
            break;
          }
        }
      }

      if (crossed) {
        issues.push({
          key: `layout:edge-cross:${e1.edge.id}:${e2.edge.id}`,
          nodeId: e1.edge.from,
          message: `${action.name}: lines "${e1.src.name} -> ${e1.dst.name}" and "${e2.src.name} -> ${e2.dst.name}" cross or overlap. Rearrange nodes or use Auto-layout.`,
        });
      }
    }
  }

  return issues;
}

/** Detects overlapping nodes, edges passing behind nodes, and crossing/overlapping flow lines. */
export function findFlowLayoutIssues(
  action: Pick<FlowElement, "name" | "nodes" | "edges"> & Partial<Pick<FlowElement, "kind">>,
  direction?: WorkflowDirection,
): FlowLayoutIssue[] {
  if (action.kind === "workflow") return findWorkflowLayoutIssues(action, direction);
  const issues: FlowLayoutIssue[] = [];
  const rects = new Map<string, FlowRect>();
  for (const node of action.nodes) {
    rects.set(node.id, flowNodeRect(node));
  }

  // 1. Node-node overlaps
  for (let i = 0; i < action.nodes.length; i += 1) {
    const a = rects.get(action.nodes[i].id)!;
    for (let j = i + 1; j < action.nodes.length; j += 1) {
      const b = rects.get(action.nodes[j].id)!;
      if (a.x < b.x + b.width && a.x + a.width > b.x && a.y < b.y + b.height && a.y + a.height > b.y) {
        issues.push({
          key: `layout:node:${a.id}:${b.id}`,
          nodeId: b.id,
          message: `${action.name}: "${a.name}" overlaps "${b.name}". Move a node or use Auto-layout.`,
        });
      }
    }
  }

  const bends = edgeBends(action);
  const edgeSegments = action.edges.map((edge) => ({
    edge,
    src: rects.get(edge.from),
    dst: rects.get(edge.to),
    segments: toSegments(flowEdgePoints(action, edge, bends, rects)),
  }));

  // 2. Edge-node occlusions
  for (const entry of edgeSegments) {
    if (entry.segments.length === 0 || !entry.src || !entry.dst) continue;
    const blockedBy: string[] = [];
    for (const node of action.nodes) {
      const rect = rects.get(node.id)!;
      const hit = entry.segments.some((seg, idx) => {
        if (idx === 0 && rect.id === entry.edge.from) return false;
        if (idx === entry.segments.length - 1 && rect.id === entry.edge.to) return false;
        return segmentHitsRect(seg, rect);
      });
      if (hit) blockedBy.push(rect.name);
    }
    if (blockedBy.length > 0) {
      issues.push({
        key: `layout:edge-node:${entry.edge.id}`,
        nodeId: entry.edge.from,
        message: `${action.name}: line from "${entry.src.name}" to "${entry.dst.name}" passes behind ${blockedBy.join(", ")}. Move a node or use Auto-layout.`,
      });
    }
  }

  // 3. Edge-edge crossings / overlaps
  for (let i = 0; i < edgeSegments.length; i += 1) {
    const e1 = edgeSegments[i];
    if (e1.segments.length === 0 || !e1.src || !e1.dst) continue;
    for (let j = i + 1; j < edgeSegments.length; j += 1) {
      const e2 = edgeSegments[j];
      if (e2.segments.length === 0 || !e2.src || !e2.dst) continue;

      let crossed = false;
      for (let s1Idx = 0; s1Idx < e1.segments.length && !crossed; s1Idx += 1) {
        const s1 = e1.segments[s1Idx];
        for (let s2Idx = 0; s2Idx < e2.segments.length; s2Idx += 1) {
          const s2 = e2.segments[s2Idx];
          const isSharedTargetBus =
            e1.edge.to === e2.edge.to &&
            s1Idx >= e1.segments.length - sharedTailLength(e1.segments) &&
            s2Idx >= e2.segments.length - sharedTailLength(e2.segments);
          if (segmentsCrossOrOverlap(s1, s2, isSharedTargetBus)) {
            crossed = true;
            break;
          }
        }
      }

      if (crossed) {
        const label1 = `${e1.src.name} -> ${e1.dst.name}`;
        const label2 = `${e2.src.name} -> ${e2.dst.name}`;
        issues.push({
          key: `layout:edge-cross:${e1.edge.id}:${e2.edge.id}`,
          nodeId: e1.edge.from,
          message: `${action.name}: lines "${label1}" and "${label2}" cross or overlap. Rearrange nodes or use Auto-layout.`,
        });
      }
    }
  }

  return issues;
}

const COL_PITCH = 240;
const VERTICAL_GAP = 64;
const ORIGIN_X = 72;
const ORIGIN_Y = 40;

/**
 * Arranges flow nodes into clean topological rows and port-ordered columns, keeping the main flow on a
 * vertical spine, placing exception handlers in a dedicated right column, and snapping to the canvas grid.
 */
export function autoLayoutFlow<T extends Pick<FlowElement, "nodes" | "edges">>(
  action: T,
  gridSize: number = DEFAULT_CANVAS_GRID_SIZE,
): T {
  if (action.nodes.length === 0) return action;

  const nodeById = new Map(action.nodes.map((n) => [n.id, n]));
  const outgoing = new Map<string, FlowEdge[]>();
  const incoming = new Map<string, FlowEdge[]>();
  for (const n of action.nodes) {
    outgoing.set(n.id, []);
    incoming.set(n.id, []);
  }
  for (const e of action.edges) {
    if (nodeById.has(e.from) && nodeById.has(e.to)) {
      outgoing.get(e.from)!.push(e);
      incoming.get(e.to)!.push(e);
    }
  }

  const reachableFrom = (roots: readonly string[]): Set<string> => {
    const visited = new Set<string>();
    const queue = [...roots];
    while (queue.length > 0) {
      const id = queue.shift()!;
      if (visited.has(id)) continue;
      visited.add(id);
      for (const e of outgoing.get(id) ?? []) {
        if (!visited.has(e.to)) queue.push(e.to);
      }
    }
    return visited;
  };

  const startNode = action.nodes.find((n) => n.type === "start");
  const mainRoots = startNode
    ? [startNode.id]
    : action.nodes
        .filter((n) => n.type !== "exceptionHandler" && n.type !== "comment" && incoming.get(n.id)!.length === 0)
        .map((n) => n.id);
  const mainIds = reachableFrom(mainRoots);

  const exceptionRoots = action.nodes.filter((n) => n.type === "exceptionHandler").map((n) => n.id);
  const exceptionReachable = reachableFrom(exceptionRoots);
  const exceptionIds = new Set([...exceptionReachable].filter((id) => !mainIds.has(id)));

  const extraNodes = action.nodes.filter((n) => !mainIds.has(n.id) && !exceptionIds.has(n.id));

  // Classify back-edges in main graph via DFS to stay cycle-safe
  const backEdges = new Set<string>();
  const dfsState = new Map<string, 1 | 2>();
  const dfs = (id: string) => {
    dfsState.set(id, 1);
    const node = nodeById.get(id)!;
    const ports = portsOf(node);
    const edges = [...(outgoing.get(id) ?? [])].sort((a, b) => ports.indexOf(a.port) - ports.indexOf(b.port));
    for (const e of edges) {
      if (!mainIds.has(e.to)) continue;
      const st = dfsState.get(e.to);
      if (st === 1) backEdges.add(e.id);
      else if (!st) dfs(e.to);
    }
    dfsState.set(id, 2);
  };
  for (const r of mainRoots) {
    if (!dfsState.has(r)) dfs(r);
  }

  const forwardOut = new Map<string, FlowEdge[]>();
  const forwardIn = new Map<string, FlowEdge[]>();
  for (const id of mainIds) {
    const node = nodeById.get(id)!;
    const ports = portsOf(node);
    const outs = (outgoing.get(id) ?? [])
      .filter((e) => mainIds.has(e.to) && !backEdges.has(e.id))
      .sort((a, b) => ports.indexOf(a.port) - ports.indexOf(b.port));
    forwardOut.set(id, outs);
    forwardIn.set(id, []);
  }
  for (const id of mainIds) {
    for (const e of forwardOut.get(id) ?? []) {
      forwardIn.get(e.to)!.push(e);
    }
  }

  const { layer, topoOrder, loopBodies } = layerFlowNodes(mainIds, nodeById, forwardOut);

  // Port-ordered column assignment
  const col = new Map<string, number>();
  for (const r of mainRoots) col.set(r, 0);

  const preferredCol = new Map<string, number[]>();
  const skipParentCol = new Map<string, number[]>();
  const addPref = (targetId: string, c: number) => {
    const list = preferredCol.get(targetId) ?? [];
    list.push(c);
    preferredCol.set(targetId, list);
  };
  const addSkipPref = (targetId: string, c: number) => {
    const list = skipParentCol.get(targetId) ?? [];
    list.push(c);
    skipParentCol.set(targetId, list);
  };

  const layersMap = new Map<number, string[]>();
  for (const id of topoOrder) {
    const l = layer.get(id) ?? 0;
    const list = layersMap.get(l) ?? [];
    list.push(id);
    layersMap.set(l, list);
  }
  const sortedLayers = [...layersMap.keys()].sort((a, b) => a - b);

  const isImmediateLeaf = (targetId: string, parentLayer: number): boolean =>
    (forwardOut.get(targetId)?.length ?? 0) === 0 &&
    (forwardIn.get(targetId)?.length ?? 0) === 1 &&
    (layer.get(targetId) ?? 0) === parentLayer + 1;

  for (const l of sortedLayers) {
    const nodesInLayer = layersMap.get(l)!;
    // Resolve column for nodes in this layer from parent preferences, keeping skip-layer spines straight
    for (const id of nodesInLayer) {
      if (!col.has(id)) {
        const skipCols = skipParentCol.get(id);
        const prefs = skipCols && skipCols.length > 0 ? skipCols : (preferredCol.get(id) ?? [0]);
        const avg = prefs.reduce((s, v) => s + v, 0) / prefs.length;
        col.set(id, Math.round(avg * 2) / 2);
        // The way out of a loop sits to the right of the loop's body, so its line never runs behind the body's nodes.
        const body = loopBodies.get(id);
        const rightmost = body ? Math.max(...[...body].map((b) => col.get(b) ?? Number.NEGATIVE_INFINITY)) : Number.NEGATIVE_INFINITY;
        if (Number.isFinite(rightmost) && col.get(id)! <= rightmost) col.set(id, rightmost + 1);
      }
    }
    // Collision resolution: keep minimum 1 column separation inside the same layer
    nodesInLayer.sort((a, b) => (col.get(a) ?? 0) - (col.get(b) ?? 0));
    for (let i = 1; i < nodesInLayer.length; i += 1) {
      const prevCol = col.get(nodesInLayer[i - 1])!;
      const currCol = col.get(nodesInLayer[i])!;
      if (currCol < prevCol + 1) col.set(nodesInLayer[i], prevCol + 1);
    }

    // Propagate column preferences to children
    for (const id of nodesInLayer) {
      const node = nodeById.get(id)!;
      const uCol = col.get(id)!;
      const outs = forwardOut.get(id) ?? [];
      if (outs.length === 1) {
        addPref(outs[0].to, uCol);
        if ((layer.get(outs[0].to) ?? 0) > l + 1) addSkipPref(outs[0].to, uCol);
      } else if (outs.length === 2) {
        const [leftEdge, rightEdge] = outs;
        if (node.type === "forEach") {
          const leftIsEach = leftEdge.port === "each";
          if (leftIsEach) {
            addPref(leftEdge.to, uCol - 1);
            addPref(rightEdge.to, uCol);
            if ((layer.get(rightEdge.to) ?? 0) > l + 1) addSkipPref(rightEdge.to, uCol);
          } else {
            addPref(leftEdge.to, uCol);
            addPref(rightEdge.to, uCol + 1);
            if ((layer.get(leftEdge.to) ?? 0) > l + 1) addSkipPref(leftEdge.to, uCol);
          }
          continue;
        }
        const leftIsLeaf = isImmediateLeaf(leftEdge.to, l);
        const rightIsLeaf = isImmediateLeaf(rightEdge.to, l);
        if (leftIsLeaf && !rightIsLeaf) {
          addPref(leftEdge.to, uCol - 1);
          addPref(rightEdge.to, uCol);
        } else if (rightIsLeaf && !leftIsLeaf) {
          addPref(leftEdge.to, uCol);
          addPref(rightEdge.to, uCol + 1);
        } else {
          addPref(leftEdge.to, uCol - 1);
          addPref(rightEdge.to, uCol + 1);
        }
        if ((layer.get(leftEdge.to) ?? 0) > l + 1) addSkipPref(leftEdge.to, uCol - 1);
        if ((layer.get(rightEdge.to) ?? 0) > l + 1) addSkipPref(rightEdge.to, uCol + 1);
      } else if (outs.length >= 3) {
        const half = (outs.length - 1) / 2;
        outs.forEach((e, idx) => addPref(e.to, uCol - half + idx));
      }
    }
  }

  // Planar loop flip pass: orient 2-port nodes so loop back-edges exit on the outer side of the loop body
  const flippedOverrides = new Map<string, boolean>();
  for (const id of mainIds) {
    const node = nodeById.get(id)!;
    if (!canFlip(node)) continue;
    const ports = portsOf(node);
    if (ports.length !== 2) continue;
    const backOut = (outgoing.get(id) ?? []).filter((e) => mainIds.has(e.to) && backEdges.has(e.id));
    const fwdOut = forwardOut.get(id) ?? [];
    if (backOut.length !== 1 || fwdOut.length !== 1) continue;
    const uCol = col.get(id) ?? 0;
    const targetCol = col.get(backOut[0].to) ?? 0;
    const portIdx = ports.indexOf(backOut[0].port);
    // Straight above a loop the way back goes round its left side, like a target further right.
    const backLeft = uCol < targetCol || (uCol === targetCol && nodeById.get(backOut[0].to)?.type === "forEach");
    if (backLeft && portIdx !== 0) {
      flippedOverrides.set(id, !node.flipped);
    } else if (!backLeft && uCol > targetCol && portIdx !== 1) {
      flippedOverrides.set(id, !node.flipped);
    }
  }

  // Row Y positions
  const rowY = new Map<number, number>();
  let currY = ORIGIN_Y;
  for (const l of sortedLayers) {
    rowY.set(l, currY);
    const maxH = Math.max(...layersMap.get(l)!.map((id) => nodeHeight(nodeById.get(id)!.type)));
    currY = snapToGridValue(currY + maxH + VERTICAL_GAP, gridSize);
  }

  const rawPos = new Map<string, Point>();
  let maxMainX = 0;
  for (const id of mainIds) {
    const x = (col.get(id) ?? 0) * COL_PITCH;
    const y = rowY.get(layer.get(id) ?? 0) ?? ORIGIN_Y;
    rawPos.set(id, { x, y });
    if (x > maxMainX) maxMainX = x;
  }

  // Place exception graph in a dedicated right column
  let nextRightX = mainIds.size > 0 ? maxMainX + COL_PITCH : 0;
  if (exceptionIds.size > 0) {
    const exOrdered: string[] = [];
    const seenEx = new Set<string>();
    const walkEx = (id: string) => {
      if (seenEx.has(id) || !exceptionIds.has(id)) return;
      seenEx.add(id);
      exOrdered.push(id);
      for (const e of outgoing.get(id) ?? []) walkEx(e.to);
    };
    for (const r of exceptionRoots) walkEx(r);
    for (const id of exceptionIds) walkEx(id);

    let exY = ORIGIN_Y;
    for (const id of exOrdered) {
      rawPos.set(id, { x: nextRightX, y: exY });
      exY = snapToGridValue(exY + nodeHeight(nodeById.get(id)!.type) + VERTICAL_GAP, gridSize);
    }
    nextRightX += COL_PITCH;
  }

  // Place orphan / comment nodes neatly in a right column
  if (extraNodes.length > 0) {
    let extraY = ORIGIN_Y;
    for (const extra of extraNodes) {
      rawPos.set(extra.id, { x: nextRightX, y: extraY });
      extraY = snapToGridValue(extraY + nodeHeight(extra.type) + VERTICAL_GAP, gridSize);
    }
  }

  // Shift so minX >= ORIGIN_X and snap to grid
  let minX = Infinity;
  for (const p of rawPos.values()) {
    if (p.x < minX) minX = p.x;
  }
  const shiftX = Number.isFinite(minX) ? ORIGIN_X - minX : 0;

  return {
    ...action,
    nodes: action.nodes.map((node) => {
      const pos = rawPos.get(node.id);
      const nextFlip = flippedOverrides.get(node.id);
      if (!pos && nextFlip === undefined) return node;
      const snapped = pos ? snapPoint(pos.x + shiftX, pos.y, gridSize) : { x: node.x, y: node.y };
      return {
        ...node,
        x: snapped.x,
        y: snapped.y,
        ...(nextFlip !== undefined ? { flipped: nextFlip } : {}),
      };
    }),
  };
}
