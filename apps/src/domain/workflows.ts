import { snapPoint, snapToGridValue } from "./canvas-grid";
import { addNode, connect,  portsOf, type Point } from "./flow";
import type { FlowNode, NodeType, WorkflowElement } from "./model";

export type WorkflowDirection = "vertical" | "horizontal";

export const WORKFLOW_CARD_WIDTH = 248;
export const WORKFLOW_CARD_HEIGHT = 112;

export const WORKFLOW_WAIT_UNITS = [
  { id: "seconds", label: "seconds", seconds: 1 },
  { id: "minutes", label: "minutes", seconds: 60 },
  { id: "hours", label: "hours", seconds: 3600 },
  { id: "days", label: "days", seconds: 86400 },
] as const;

export type WorkflowWaitUnit = (typeof WORKFLOW_WAIT_UNITS)[number]["id"];

export const WAIT_MODES = ["duration", "event"] as const;
export type WaitMode = (typeof WAIT_MODES)[number];

export const WAIT_EVENT_OUTCOMES = ["received", "timeout"] as const;
export type WaitEventOutcome = (typeof WAIT_EVENT_OUTCOMES)[number];

export const APPROVAL_OUTCOMES = ["approved", "rejected", "timeout"] as const;
export type ApprovalOutcome = (typeof APPROVAL_OUTCOMES)[number];

export const WAIT_DEFAULTS = {
  mode: "duration",
  wait: "1",
  waitUnit: "hours",
  eventName: "",
  timeout: "24",
  timeoutUnit: "hours",
  testOutcome: "received",
} as const;

export const APPROVAL_DEFAULTS = {
  useTimeout: "false",
  timeout: "3",
  timeoutUnit: "days",
  testOutcome: "approved",
} as const;

const MAX_WAIT_SECONDS = 365 * 86400;

export function waitModeOf(props: Readonly<Record<string, string>>): WaitMode {
  return props.mode === "event" ? "event" : "duration";
}

export function workflowUnitSeconds(unit: string | undefined): number {
  return WORKFLOW_WAIT_UNITS.find((entry) => entry.id === unit)?.seconds ?? 3600;
}

function unitOf(value: string | undefined, fallback: WorkflowWaitUnit): WorkflowWaitUnit {
  return WORKFLOW_WAIT_UNITS.find((entry) => entry.id === value)?.id ?? fallback;
}

export function formatWorkflowDuration(totalSeconds: number): string {
  const days = Math.floor(totalSeconds / 86400);
  const hours = Math.floor((totalSeconds % 86400) / 3600);
  const minutes = Math.floor((totalSeconds % 3600) / 60);
  const seconds = Math.round(totalSeconds % 60);
  return [
    days ? `${days}d` : "",
    hours ? `${hours}h` : "",
    minutes ? `${minutes}m` : "",
    seconds || (!days && !hours && !minutes) ? `${seconds}s` : "",
  ]
    .filter(Boolean)
    .join(" ");
}

function durationProblem(amount: number, unit: WorkflowWaitUnit, label: string): string | null {
  if (!Number.isInteger(amount) || amount < 1) {
    return `${label}: enter a whole number of 1 or more.`;
  }
  if (amount * workflowUnitSeconds(unit) > MAX_WAIT_SECONDS) {
    return `${label}: wait at most 365 days.`;
  }
  return null;
}

export interface WaitSettings {
  mode: WaitMode;
  wait: number;
  waitUnit: WorkflowWaitUnit;
  eventName: string;
  timeout: number;
  timeoutUnit: WorkflowWaitUnit;
  testOutcome: WaitEventOutcome;
}

export function readWait(props: Readonly<Record<string, string>>): WaitSettings {
  return {
    mode: waitModeOf(props),
    wait: Number(props.wait ?? WAIT_DEFAULTS.wait),
    waitUnit: unitOf(props.waitUnit, WAIT_DEFAULTS.waitUnit),
    eventName: (props.eventName ?? WAIT_DEFAULTS.eventName).trim(),
    timeout: Number(props.timeout ?? WAIT_DEFAULTS.timeout),
    timeoutUnit: unitOf(props.timeoutUnit, WAIT_DEFAULTS.timeoutUnit),
    testOutcome: props.testOutcome === "timeout" ? "timeout" : "received",
  };
}

export function waitProblems(props: Readonly<Record<string, string>>): string[] {
  const settings = readWait(props);
  const problems: string[] = [];
  if (settings.mode === "duration") {
    const waitErr = durationProblem(settings.wait, settings.waitUnit, "Wait");
    if (waitErr) problems.push(waitErr);
  } else {
    if (!settings.eventName) problems.push("Enter an event name to wait for.");
    const timeoutErr = durationProblem(settings.timeout, settings.timeoutUnit, "Timeout");
    if (timeoutErr) problems.push(timeoutErr);
  }
  return problems;
}

export function describeWait(props: Readonly<Record<string, string>>): string {
  const settings = readWait(props);
  if (settings.mode === "duration") {
    if (!Number.isInteger(settings.wait) || settings.wait < 1) return "Wait";
    return `Wait ${formatWorkflowDuration(settings.wait * workflowUnitSeconds(settings.waitUnit))}`;
  }
  const eventLabel = settings.eventName || "event";
  const timeoutLabel =
    Number.isInteger(settings.timeout) && settings.timeout >= 1
      ? ` (${formatWorkflowDuration(settings.timeout * workflowUnitSeconds(settings.timeoutUnit))} timeout)`
      : "";
  return `Wait for ${eventLabel}${timeoutLabel}`;
}

export interface ApprovalSettings {
  useTimeout: boolean;
  timeout: number;
  timeoutUnit: WorkflowWaitUnit;
  testOutcome: ApprovalOutcome;
}

export function readApproval(props: Readonly<Record<string, string>>): ApprovalSettings {
  const useTimeout = props.useTimeout === "true";
  const rawOutcome = props.testOutcome;
  const testOutcome: ApprovalOutcome =
    useTimeout && rawOutcome === "timeout"
      ? "timeout"
      : rawOutcome === "rejected"
        ? "rejected"
        : "approved";
  return {
    useTimeout,
    timeout: Number(props.timeout ?? APPROVAL_DEFAULTS.timeout),
    timeoutUnit: unitOf(props.timeoutUnit, APPROVAL_DEFAULTS.timeoutUnit),
    testOutcome,
  };
}

export function approvalProblems(props: Readonly<Record<string, string>>): string[] {
  const settings = readApproval(props);
  if (!settings.useTimeout) return [];
  const timeoutErr = durationProblem(settings.timeout, settings.timeoutUnit, "Timeout");
  return timeoutErr ? [timeoutErr] : [];
}

export function describeApproval(props: Readonly<Record<string, string>>, roleName?: string): string {
  if (!roleName) return "Choose approver role";
  const settings = readApproval(props);
  if (settings.useTimeout && Number.isInteger(settings.timeout) && settings.timeout >= 1) {
    return `${roleName} · ${formatWorkflowDuration(settings.timeout * workflowUnitSeconds(settings.timeoutUnit))} timeout`;
  }
  return `${roleName} approval`;
}

export interface WorkflowRect {
  id: string;
  name: string;
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface WorkflowEdgeRoute {
  stepPosition: number;
  centerX?: number;
  centerY?: number;
  labelX: number;
  labelY: number;
  points: Point[];
}

export function workflowNodeSize(node: Pick<FlowNode, "type" | "props">): { width: number; height: number } {
  switch (node.type) {
    case "end":
      return { width: 116, height: 38 };
    case "comment":
      return { width: 220, height: 76 };
    case "start":
      return { width: 248, height: 116 };
    case "humanApproval":
      return { width: 248, height: 136 };
    case "wait":
      return waitModeOf(node.props) === "event"
        ? { width: 248, height: 128 }
        : { width: 248, height: 120 };
    default:
      return { width: 248, height: 132 };
  }
}

export function workflowNodeRect(node: FlowNode): WorkflowRect {
  const { width, height } = workflowNodeSize(node);
  return {
    id: node.id,
    name: node.name || node.type,
    x: node.x,
    y: node.y,
    width,
    height,
  };
}

export function workflowExitPoint(
  node: FlowNode,
  port: string,
  direction: WorkflowDirection = "vertical",
): Point {
  const { width, height } = workflowNodeSize(node);
  const ports = portsOf(node);
  const idx = Math.max(0, ports.indexOf(port));
  const at = (idx + 1) / (ports.length + 1);
  if (direction === "horizontal") {
    return { x: node.x + width, y: node.y + at * height };
  }
  return { x: node.x + at * width, y: node.y + height };
}

export function workflowEntryPoint(
  node: FlowNode,
  direction: WorkflowDirection = "vertical",
): Point {
  const { width, height } = workflowNodeSize(node);
  if (direction === "horizontal") {
    return { x: node.x, y: node.y + height / 2 };
  }
  return { x: node.x + width / 2, y: node.y };
}

export function inferWorkflowDirection(
  workflow: Pick<WorkflowElement, "nodes" | "edges">,
): WorkflowDirection {
  const nodeById = new Map(workflow.nodes.map((node) => [node.id, node]));
  let dx = 0;
  let dy = 0;
  for (const edge of workflow.edges) {
    const src = nodeById.get(edge.from);
    const dst = nodeById.get(edge.to);
    if (!src || !dst) continue;
    dx += Math.max(0, dst.x - src.x);
    dy += Math.max(0, dst.y - src.y);
  }
  return dx > dy ? "horizontal" : "vertical";
}

/**
 * Computes staggered orthogonal routes and non-overlapping label coordinates for every edge
 * in a workflow, avoiding node bounding boxes and parallel segment overlaps.
 */

export { computeWorkflowEdgeRoutes, workflowLabelBox } from "./workflows-routing";

export function appendWorkflowStep(
  workflow: WorkflowElement,
  fromNodeId: string,
  fromPort: string,
  nextType: NodeType,
  direction: WorkflowDirection = "vertical",
  gridSize = 20,
): { workflow: WorkflowElement; nodeId: string } {
  const fromNode = workflow.nodes.find((node) => node.id === fromNodeId);
  if (!fromNode) {
    const added = addNode(workflow, nextType, 200, 200);
    const nodeId = added.nodes[added.nodes.length - 1].id;
    return { workflow: added, nodeId };
  }
  const ports = portsOf(fromNode);
  const portIndex = Math.max(0, ports.indexOf(fromPort));
  const portCount = Math.max(1, ports.length);
  const spread = direction === "vertical" ? 300 : 210;
  const branchOffset = (portIndex - (portCount - 1) / 2) * spread;
  const srcSize = workflowNodeSize(fromNode);
  const rawX = direction === "vertical" ? fromNode.x + branchOffset : fromNode.x + srcSize.width + 128;
  const rawY = direction === "vertical" ? fromNode.y + srcSize.height + 112 : fromNode.y + branchOffset;
  const { x, y } = snapPoint(rawX, rawY, gridSize);
  const added = addNode(workflow, nextType, x, y);
  const nodeId = added.nodes[added.nodes.length - 1].id;
  return {
    workflow: connect(added, fromNodeId, fromPort, nodeId),
    nodeId,
  };
}

/**
 * Sugiyama-based layered workflow layout:
 * 1. DFS back-edge classification (cycle-safe)
 * 2. Longest-path topological layering
 * 3. Virtual dummy-node lane reservation for skip-layer edges
 * 4. Port-ordered barycenter + adjacent-transpose crossing minimization
 * 5. Dynamic card-size-aware row/column spacing with generous routing channels
 */
export function autoLayoutWorkflow(
  workflow: WorkflowElement,
  direction: WorkflowDirection = "vertical",
  gridSize = 20,
): WorkflowElement {
  if (workflow.nodes.length === 0) return workflow;

  const nodeById = new Map(workflow.nodes.map((node) => [node.id, node]));
  const outgoing = new Map<string, WorkflowElement["edges"][number][]>();
  const incoming = new Map<string, WorkflowElement["edges"][number][]>();
  for (const n of workflow.nodes) {
    outgoing.set(n.id, []);
    incoming.set(n.id, []);
  }
  for (const e of workflow.edges) {
    if (nodeById.has(e.from) && nodeById.has(e.to)) {
      outgoing.get(e.from)!.push(e);
      incoming.get(e.to)!.push(e);
    }
  }

  const startNode = workflow.nodes.find((n) => n.type === "start");
  const roots = startNode
    ? [startNode.id]
    : workflow.nodes
        .filter((n) => n.type !== "comment" && incoming.get(n.id)!.length === 0)
        .map((n) => n.id);

  // Reachable main component
  const mainIds = new Set<string>();
  const reachQueue = [...roots];
  while (reachQueue.length > 0) {
    const id = reachQueue.shift()!;
    if (mainIds.has(id)) continue;
    mainIds.add(id);
    for (const e of outgoing.get(id) ?? []) {
      if (!mainIds.has(e.to)) reachQueue.push(e.to);
    }
  }

  // 1. Classify back-edges via DFS
  const backEdges = new Set<string>();
  const dfsState = new Map<string, 1 | 2>();
  const dfs = (id: string) => {
    dfsState.set(id, 1);
    const node = nodeById.get(id)!;
    const ports = portsOf(node);
    const sorted = [...(outgoing.get(id) ?? [])].sort(
      (a, b) => ports.indexOf(a.port) - ports.indexOf(b.port),
    );
    for (const e of sorted) {
      if (!mainIds.has(e.to)) continue;
      const st = dfsState.get(e.to);
      if (st === 1) backEdges.add(e.id);
      else if (!st) dfs(e.to);
    }
    dfsState.set(id, 2);
  };
  for (const r of roots) {
    if (!dfsState.has(r)) dfs(r);
  }

  // 2. Longest-path topological layering
  const fwdOut = new Map<string, WorkflowElement["edges"][number][]>();
  const fwdIn = new Map<string, WorkflowElement["edges"][number][]>();
  for (const id of mainIds) {
    const node = nodeById.get(id)!;
    const ports = portsOf(node);
    fwdOut.set(
      id,
      (outgoing.get(id) ?? [])
        .filter((e) => mainIds.has(e.to) && !backEdges.has(e.id))
        .sort((a, b) => ports.indexOf(a.port) - ports.indexOf(b.port)),
    );
    fwdIn.set(id, []);
  }
  for (const id of mainIds) {
    for (const e of fwdOut.get(id) ?? []) fwdIn.get(e.to)!.push(e);
  }

  const layer = new Map<string, number>();
  const inDeg = new Map<string, number>();
  for (const id of mainIds) {
    layer.set(id, 0);
    inDeg.set(id, fwdIn.get(id)!.length);
  }
  const topoQueue = [...mainIds].filter((id) => inDeg.get(id) === 0);
  while (topoQueue.length > 0) {
    const u = topoQueue.shift()!;
    const lu = layer.get(u)!;
    for (const e of fwdOut.get(u) ?? []) {
      layer.set(e.to, Math.max(layer.get(e.to)!, lu + 1));
      const rem = inDeg.get(e.to)! - 1;
      inDeg.set(e.to, rem);
      if (rem === 0) topoQueue.push(e.to);
    }
  }

  // 3. Insert dummy nodes for skip-layer edges so parallel/skip corridors stay clear
  interface LayoutItem {
    id: string;
    isDummy: boolean;
    layer: number;
    parents: { id: string; portBias: number }[];
    children: string[];
  }

  const items = new Map<string, LayoutItem>();
  for (const id of mainIds) {
    items.set(id, { id, isDummy: false, layer: layer.get(id) ?? 0, parents: [], children: [] });
  }

  let dummySeq = 0;
  for (const id of mainIds) {
    const node = nodeById.get(id)!;
    const ports = portsOf(node);
    const lFrom = layer.get(id) ?? 0;
    for (const e of fwdOut.get(id) ?? []) {
      const lTo = layer.get(e.to) ?? 0;
      const portIdx = Math.max(0, ports.indexOf(e.port));
      const portBias = portIdx - (ports.length - 1) / 2;
      if (lTo <= lFrom + 1) {
        items.get(id)!.children.push(e.to);
        items.get(e.to)!.parents.push({ id, portBias });
      } else {
        let prevId = id;
        let prevBias = portBias;
        for (let l = lFrom + 1; l < lTo; l += 1) {
          const dId = `__dummy_${++dummySeq}`;
          items.set(dId, { id: dId, isDummy: true, layer: l, parents: [{ id: prevId, portBias: prevBias }], children: [] });
          items.get(prevId)!.children.push(dId);
          prevId = dId;
          prevBias = 0;
        }
        items.get(prevId)!.children.push(e.to);
        items.get(e.to)!.parents.push({ id: prevId, portBias: 0 });
      }
    }
  }

  // Group into layers
  const layerBuckets = new Map<number, LayoutItem[]>();
  for (const item of items.values()) {
    const list = layerBuckets.get(item.layer) ?? [];
    list.push(item);
    layerBuckets.set(item.layer, list);
  }
  const sortedLayers = [...layerBuckets.keys()].sort((a, b) => a - b);

  // 4. Port-ordered barycenter + transpose sweeps
  const orderIndex = new Map<string, number>();
  for (const l of sortedLayers) {
    const bucket = layerBuckets.get(l)!;
    if (l === sortedLayers[0]) {
      bucket.forEach((item, idx) => orderIndex.set(item.id, idx));
      continue;
    }
    bucket.sort((a, b) => {
      const bary = (it: LayoutItem) => {
        if (it.parents.length === 0) return 0;
        const sum = it.parents.reduce((acc, p) => acc + (orderIndex.get(p.id) ?? 0) + p.portBias * 0.35, 0);
        return sum / it.parents.length;
      };
      return bary(a) - bary(b);
    });
    bucket.forEach((item, idx) => orderIndex.set(item.id, idx));
  }

  // Bottom-up + top-down barycenter refinement + exact adjacent transpose crossing minimization
  const countLayerCrossings = (upper: LayoutItem[], lower: LayoutItem[]): number => {
    const lowerPos = new Map(lower.map((it, idx) => [it.id, idx]));
    const edges: { uPos: number; vPos: number }[] = [];
    upper.forEach((it, uIdx) => {
      it.children.forEach((cid, cIdx) => {
        const vIdx = lowerPos.get(cid);
        if (vIdx !== undefined) {
          edges.push({ uPos: uIdx + cIdx * 0.01, vPos: vIdx });
        }
      });
    });
    let crossings = 0;
    for (let i = 0; i < edges.length; i += 1) {
      for (let j = i + 1; j < edges.length; j += 1) {
        const a = edges[i];
        const b = edges[j];
        if ((a.uPos < b.uPos && a.vPos > b.vPos) || (a.uPos > b.uPos && a.vPos < b.vPos)) {
          crossings += 1;
        }
      }
    }
    return crossings;
  };

  for (let sweep = 0; sweep < 3; sweep += 1) {
    for (const l of [...sortedLayers].reverse()) {
      const bucket = layerBuckets.get(l)!;
      bucket.sort((a, b) => {
        const bary = (it: LayoutItem) => {
          if (it.children.length === 0) return orderIndex.get(it.id) ?? 0;
          const sum = it.children.reduce((acc, cid) => acc + (orderIndex.get(cid) ?? 0), 0);
          return sum / it.children.length;
        };
        return bary(a) - bary(b);
      });
      bucket.forEach((item, idx) => orderIndex.set(item.id, idx));
    }
    for (const l of sortedLayers) {
      const bucket = layerBuckets.get(l)!;
      bucket.sort((a, b) => {
        const bary = (it: LayoutItem) => {
          if (it.parents.length === 0) return orderIndex.get(it.id) ?? 0;
          const sum = it.parents.reduce((acc, p) => acc + (orderIndex.get(p.id) ?? 0) + p.portBias * 0.35, 0);
          return sum / it.parents.length;
        };
        return bary(a) - bary(b);
      });
      bucket.forEach((item, idx) => orderIndex.set(item.id, idx));
    }
    // Adjacent transpose pass
    for (let li = 0; li < sortedLayers.length; li += 1) {
      const l = sortedLayers[li];
      const bucket = layerBuckets.get(l)!;
      const prev = li > 0 ? layerBuckets.get(sortedLayers[li - 1])! : null;
      const next = li < sortedLayers.length - 1 ? layerBuckets.get(sortedLayers[li + 1])! : null;
      let improved = true;
      while (improved) {
        improved = false;
        for (let i = 0; i < bucket.length - 1; i += 1) {
          const before =
            (prev ? countLayerCrossings(prev, bucket) : 0) +
            (next ? countLayerCrossings(bucket, next) : 0);
          [bucket[i], bucket[i + 1]] = [bucket[i + 1], bucket[i]];
          const after =
            (prev ? countLayerCrossings(prev, bucket) : 0) +
            (next ? countLayerCrossings(bucket, next) : 0);
          if (after < before) {
            improved = true;
          } else {
            [bucket[i], bucket[i + 1]] = [bucket[i + 1], bucket[i]];
          }
        }
      }
      bucket.forEach((item, idx) => orderIndex.set(item.id, idx));
    }
  }

  // 5. Coordinate assignment with dynamic card-size-aware row/column gaps
  const flippedOverrides = new Map<string, boolean>();
  for (const id of mainIds) {
    const node = nodeById.get(id)!;
    if (node.type !== "if") continue;
    const outs = fwdOut.get(id) ?? [];
    if (outs.length !== 2) continue;
    const leftId = outs[0].to;
    const rightId = outs[1].to;
    const lLayer = layer.get(leftId) ?? 0;
    const rLayer = layer.get(rightId) ?? 0;
    const leftPos = orderIndex.get(leftId) ?? 0;
    const rightPos = orderIndex.get(rightId) ?? 0;
    // If transpose placed the second branch to the left of the first branch on the same/next layer, flip the If ports
    if (lLayer === rLayer && leftPos > rightPos) {
      flippedOverrides.set(id, !node.flipped);
    }
  }

  const positions = new Map<string, Point>();
  const REAL_CROSS_GAP = direction === "vertical" ? 300 : 220;
  const DUMMY_CROSS_GAP = direction === "vertical" ? 130 : 120;
  const LAYER_GAP = direction === "vertical" ? 112 : 128;

  // Compute layer primary-axis offsets (Y for vertical, X for horizontal)
  const layerPrimary = new Map<number, number>();
  let cursor = direction === "vertical" ? 60 : 80;
  for (const l of sortedLayers) {
    layerPrimary.set(l, cursor);
    const realNodes = layerBuckets.get(l)!.filter((it) => !it.isDummy).map((it) => nodeById.get(it.id)!);
    const maxDim =
      realNodes.length > 0
        ? Math.max(
            ...realNodes.map((n) =>
              direction === "vertical" ? workflowNodeSize(n).height : workflowNodeSize(n).width,
            ),
          )
        : 120;
    cursor = snapToGridValue(cursor + maxDim + LAYER_GAP, gridSize);
  }

  // Compute initial cross-axis centers around a clean spine
  const spineCenter = direction === "vertical" ? 400 : 320;
  const itemCenter = new Map<string, number>();
  for (const l of sortedLayers) {
    const bucket = layerBuckets.get(l)!;
    const widths = bucket.map((it) => (it.isDummy ? DUMMY_CROSS_GAP : REAL_CROSS_GAP));
    const totalSpan = widths.reduce((a, b) => a + b, 0);
    let crossCursor = -totalSpan / 2;
    bucket.forEach((it, idx) => {
      const slot = widths[idx];
      const center = crossCursor + slot / 2;
      crossCursor += slot;
      itemCenter.set(it.id, spineCenter + center);
    });
  }

  // Top-down straight-spine alignment pass: align 1-to-1 chains, middle approval branches,
  // and symmetric multi-parent merges directly to their parent centers while preserving order.
  for (let li = 0; li < sortedLayers.length; li += 1) {
    const l = sortedLayers[li];
    const bucket = layerBuckets.get(l)!;
    if (li > 0) {
      const slots = bucket.map((it) => {
        if (it.isDummy) return DUMMY_CROSS_GAP;
        if (nodeById.get(it.id)?.type === "end") return direction === "vertical" ? 160 : 96;
        return REAL_CROSS_GAP - 16;
      });
      const desired = bucket.map((it) => {
        if (!it.isDummy && it.parents.length === 1) {
          const p = items.get(it.parents[0].id);
          if (p && p.children.length === 1) return itemCenter.get(p.id)!;
          if (p && !p.isDummy && it.parents[0].portBias === 0) return itemCenter.get(p.id)!;
          return itemCenter.get(it.id)!;
        }
        if (!it.isDummy && it.parents.length >= 2) {
          const pCenters = it.parents.map((p) => itemCenter.get(p.id)!);
          return (Math.min(...pCenters) + Math.max(...pCenters)) / 2;
        }
        if (it.isDummy && it.parents.length === 1) {
          return itemCenter.get(it.parents[0].id)!;
        }
        return itemCenter.get(it.id)!;
      });

      const blocks: { sum: number; count: number }[] = [];
      let offset = 0;
      for (let i = 0; i < bucket.length; i += 1) {
        if (i > 0) offset += (slots[i - 1] + slots[i]) / 2;
        blocks.push({ sum: desired[i] - offset, count: 1 });
        while (blocks.length >= 2) {
          const last = blocks[blocks.length - 1];
          const prev = blocks[blocks.length - 2];
          if (prev.sum / prev.count <= last.sum / last.count) break;
          prev.sum += last.sum;
          prev.count += last.count;
          blocks.pop();
        }
      }
      const resolvedZ: number[] = [];
      for (const b of blocks) {
        const avg = b.sum / b.count;
        for (let k = 0; k < b.count; k += 1) resolvedZ.push(avg);
      }
      offset = 0;
      for (let i = 0; i < bucket.length; i += 1) {
        if (i > 0) offset += (slots[i - 1] + slots[i]) / 2;
        itemCenter.set(bucket[i].id, resolvedZ[i] + offset);
      }
    }

    for (const it of bucket) {
      if (it.isDummy) continue;
      const n = nodeById.get(it.id)!;
      const size = workflowNodeSize(n);
      const primary = layerPrimary.get(l) ?? 60;
      const center = itemCenter.get(it.id)!;
      if (direction === "vertical") {
        const rawX = center - size.width / 2;
        const x = size.width === 248 ? snapToGridValue(rawX, gridSize) : Math.round(rawX);
        const y = snapToGridValue(primary, gridSize);
        positions.set(it.id, { x, y });
        itemCenter.set(it.id, x + size.width / 2);
      } else {
        const rawY = center - size.height / 2;
        const x = snapToGridValue(primary, gridSize);
        const y = n.type !== "end" ? snapToGridValue(rawY, gridSize) : Math.round(rawY);
        positions.set(it.id, { x, y });
        itemCenter.set(it.id, y + size.height / 2);
      }
    }
  }

  // Place disconnected / comment nodes in a clean side column
  const extras = workflow.nodes.filter((n) => !mainIds.has(n.id));
  if (extras.length > 0) {
    const maxX = Math.max(400, ...[...positions.values()].map((p) => p.x + 260));
    let extraY = 60;
    for (const extra of extras) {
      positions.set(extra.id, snapPoint(maxX + 80, extraY, gridSize));
      extraY = snapToGridValue(extraY + workflowNodeSize(extra).height + 48, gridSize);
    }
  }

  // Normalize minX / minY to comfortable canvas margin (shift by whole grid steps to preserve End centering)
  let minX = Infinity;
  let minY = Infinity;
  for (const p of positions.values()) {
    if (p.x < minX) minX = p.x;
    if (p.y < minY) minY = p.y;
  }
  const shiftX = Number.isFinite(minX) && minX < 80 ? Math.ceil((80 - minX) / gridSize) * gridSize : 0;
  const shiftY = Number.isFinite(minY) && minY < 60 ? Math.ceil((60 - minY) / gridSize) * gridSize : 0;

  return {
    ...workflow,
    nodes: workflow.nodes.map((node) => {
      const pos = positions.get(node.id);
      const nextFlip = flippedOverrides.get(node.id);
      if (!pos && nextFlip === undefined) return node;
      return {
        ...node,
        x: pos ? pos.x + shiftX : node.x,
        y: pos ? pos.y + shiftY : node.y,
        ...(nextFlip !== undefined ? { flipped: nextFlip } : {}),
      };
    }),
  };
}
