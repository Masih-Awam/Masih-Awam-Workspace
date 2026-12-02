import { snapPoint, snapToGridValue } from "./canvas-grid";
import { addNode, connect, portLabel, portsOf, type Point } from "./flow";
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

function segmentHitsWorkflowRect(p1: Point, p2: Point, rect: WorkflowRect, pad = 4): boolean {
  const left = rect.x - pad;
  const right = rect.x + rect.width + pad;
  const top = rect.y - pad;
  const bottom = rect.y + rect.height + pad;
  if (Math.abs(p1.y - p2.y) < 1) {
    const y = p1.y;
    if (y <= top || y >= bottom) return false;
    return Math.max(p1.x, p2.x) > left && Math.min(p1.x, p2.x) < right;
  }
  if (Math.abs(p1.x - p2.x) < 1) {
    const x = p1.x;
    if (x <= left || x >= right) return false;
    return Math.max(p1.y, p2.y) > top && Math.min(p1.y, p2.y) < bottom;
  }
  return false;
}

function polylineHitsAnyRect(
  points: readonly Point[],
  rects: readonly WorkflowRect[],
  sourceId: string,
  targetId: string,
): boolean {
  for (let i = 0; i < points.length - 1; i += 1) {
    const p1 = points[i];
    const p2 = points[i + 1];
    for (const rect of rects) {
      if (i === 0 && rect.id === sourceId) continue;
      if (i === points.length - 2 && rect.id === targetId) continue;
      if (segmentHitsWorkflowRect(p1, p2, rect, 4)) return true;
    }
  }
  return false;
}

export function workflowLabelBox(label: string, x: number, y: number): WorkflowRect {
  const w = Math.max(54, label.length * 7 + 18);
  const h = 22;
  return { id: "", name: label, x: x - w / 2, y: y - h / 2, width: w, height: h };
}

function rectsOverlap(a: WorkflowRect, b: WorkflowRect, pad = 4): boolean {
  return (
    a.x < b.x + b.width + pad &&
    a.x + a.width + pad > b.x &&
    a.y < b.y + b.height + pad &&
    a.y + a.height + pad > b.y
  );
}

/** Infers whether a workflow's nodes are arranged vertically (top-to-bottom) or horizontally (left-to-right). */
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
export function computeWorkflowEdgeRoutes(
  workflow: Pick<WorkflowElement, "nodes" | "edges">,
  direction: WorkflowDirection = "vertical",
): Map<string, WorkflowEdgeRoute> {
  const routes = new Map<string, WorkflowEdgeRoute>();
  const nodeById = new Map(workflow.nodes.map((node) => [node.id, node]));
  const allRects = workflow.nodes.map(workflowNodeRect);
  const rectById = new Map(allRects.map((rect) => [rect.id, rect]));

  interface EdgeGeom {
    edge: WorkflowElement["edges"][number];
    src: FlowNode;
    dst: FlowNode;
    start: Point;
    end: Point;
    isForward: boolean;
    spanMin: number;
    spanMax: number;
    channelMin: number;
    channelMax: number;
    label: string;
  }

  const forwardGeoms: EdgeGeom[] = [];
  const backwardGeoms: EdgeGeom[] = [];

  for (const edge of workflow.edges) {
    const src = nodeById.get(edge.from);
    const dst = nodeById.get(edge.to);
    if (!src || !dst) continue;
    const start = workflowExitPoint(src, edge.port, direction);
    const end = workflowEntryPoint(dst, direction);
    const isForward = direction === "vertical" ? end.y >= start.y + 8 : end.x >= start.x + 8;
    const label = portLabel(src, edge.port);
    const geom: EdgeGeom = {
      edge,
      src,
      dst,
      start,
      end,
      isForward,
      spanMin: direction === "vertical" ? Math.min(start.x, end.x) : Math.min(start.y, end.y),
      spanMax: direction === "vertical" ? Math.max(start.x, end.x) : Math.max(start.y, end.y),
      channelMin: direction === "vertical" ? start.y : start.x,
      channelMax: direction === "vertical" ? end.y : end.x,
      label,
    };
    if (isForward) forwardGeoms.push(geom);
    else backwardGeoms.push(geom);
  }

  // Assign staggered stepPosition tracks for forward edges that share an inter-layer channel
  const stepPositions = new Map<string, number>();
  for (let i = 0; i < forwardGeoms.length; i += 1) {
    const g = forwardGeoms[i];
    if (direction === "vertical" && Math.abs(g.start.x - g.end.x) < 2) {
      stepPositions.set(g.edge.id, 0.5);
      continue;
    }
    if (direction === "horizontal" && Math.abs(g.start.y - g.end.y) < 2) {
      stepPositions.set(g.edge.id, 0.5);
      continue;
    }
    const peers = forwardGeoms.filter(
      (other) =>
        Math.min(g.channelMax, other.channelMax) - Math.max(g.channelMin, other.channelMin) > 12 &&
        g.spanMin < other.spanMax + 16 &&
        other.spanMin < g.spanMax + 16,
    );
    peers.sort((a, b) => {
      const aDir = direction === "vertical" ? a.end.x - a.start.x : a.end.y - a.start.y;
      const bDir = direction === "vertical" ? b.end.x - b.start.x : b.end.y - b.start.y;
      const aPos = direction === "vertical" ? a.start.x : a.start.y;
      const bPos = direction === "vertical" ? b.start.x : b.start.y;
      // Same-direction edges in the same channel: outer start turns highest (smallest stepPosition)
      // so inner edges can pass underneath without crossing the outer drop-down.
      if (aDir > 0 && bDir > 0 && Math.abs(aPos - bPos) > 1) return bPos - aPos;
      if (aDir < 0 && bDir < 0 && Math.abs(aPos - bPos) > 1) return aPos - bPos;
      if (a.dst.id === b.dst.id) {
        const distA = direction === "vertical" ? Math.abs(a.start.x - a.end.x) : Math.abs(a.start.y - a.end.y);
        const distB = direction === "vertical" ? Math.abs(b.start.x - b.end.x) : Math.abs(b.start.y - b.end.y);
        if (Math.abs(distA - distB) > 1) return distA - distB;
      }
      return (a.spanMin - b.spanMin) || (a.edge.id < b.edge.id ? -1 : 1);
    });
    const idx = peers.findIndex((p) => p.edge.id === g.edge.id);
    const count = peers.length;
    const step = count <= 1 ? 0.5 : 0.24 + (idx / (count - 1)) * 0.52;
    stepPositions.set(g.edge.id, step);
  }

  // Build points for forward edges; reroute around obstacles via open interior corridors or staggered outer lanes
  let outerLaneIndex = 0;
  const usedCorridors: number[] = [];
  const usedCorridorsY: number[] = [];

  const findOpenCorridorX = (yTop: number, yBot: number, startX: number, endX: number): number | undefined => {
    const blocking = allRects.filter((r) => r.y + r.height > yTop + 4 && r.y < yBot - 4);
    if (blocking.length === 0) return undefined;
    const sorted = [...blocking].sort((a, b) => a.x - b.x);
    const candidates: number[] = [];
    for (let i = 0; i < sorted.length - 1; i += 1) {
      const gapLeft = sorted[i].x + sorted[i].width;
      const gapRight = sorted[i + 1].x;
      if (gapRight - gapLeft >= 48) {
        const mid = (gapLeft + gapRight) / 2;
        if (!usedCorridors.some((c) => Math.abs(c - mid) < 22)) candidates.push(mid);
      }
    }
    if (candidates.length === 0) return undefined;
    const minSpan = Math.min(startX, endX) - 24;
    const maxSpan = Math.max(startX, endX) + 24;
    const inSpan = candidates.filter((c) => c >= minSpan && c <= maxSpan);
    const pool = inSpan.length > 0 ? inSpan : candidates;
    pool.sort((a, b) => Math.abs(a - startX) - Math.abs(b - startX));
    return pool[0];
  };

  const findOpenCorridorY = (xLeft: number, xRight: number, startY: number, endY: number): number | undefined => {
    const blocking = allRects.filter((r) => r.x + r.width > xLeft + 4 && r.x < xRight - 4);
    if (blocking.length === 0) return undefined;
    const sorted = [...blocking].sort((a, b) => a.y - b.y);
    const candidates: number[] = [];
    for (let i = 0; i < sorted.length - 1; i += 1) {
      const gapTop = sorted[i].y + sorted[i].height;
      const gapBot = sorted[i + 1].y;
      if (gapBot - gapTop >= 44) {
        const mid = (gapTop + gapBot) / 2;
        if (!usedCorridorsY.some((c) => Math.abs(c - mid) < 22)) candidates.push(mid);
      }
    }
    if (candidates.length === 0) return undefined;
    const minSpan = Math.min(startY, endY) - 24;
    const maxSpan = Math.max(startY, endY) + 24;
    const inSpan = candidates.filter((c) => c >= minSpan && c <= maxSpan);
    const pool = inSpan.length > 0 ? inSpan : candidates;
    pool.sort((a, b) => Math.abs(a - startY) - Math.abs(b - startY));
    return pool[0];
  };

  for (const g of forwardGeoms) {
    const stepPos = stepPositions.get(g.edge.id) ?? 0.5;
    let points: Point[];
    let centerX: number | undefined;
    let centerY: number | undefined;

    if (direction === "vertical") {
      const midY = g.start.y + stepPos * (g.end.y - g.start.y);
      points =
        Math.abs(g.start.x - g.end.x) < 2
          ? [g.start, g.end]
          : [g.start, { x: g.start.x, y: midY }, { x: g.end.x, y: midY }, g.end];
      if (polylineHitsAnyRect(points, allRects, g.src.id, g.dst.id)) {
        const slot = outerLaneIndex;
        outerLaneIndex += 1;
        const sameRowBottom = Math.max(
          g.start.y,
          ...allRects
            .filter((r) => r.id !== g.dst.id && r.y <= g.start.y && r.y + r.height >= g.start.y - 40)
            .map((r) => r.y + r.height),
        );
        const dropY = sameRowBottom + 18 + (slot % 4) * 12;
        const approachY = g.end.y - 22 - (slot % 4) * 14;
        const blocking = allRects.filter(
          (r) =>
            r.id !== g.src.id &&
            r.id !== g.dst.id &&
            r.y + r.height > g.start.y - 16 &&
            r.y < g.end.y + 16,
        );
        const srcRect = rectById.get(g.src.id)!;
        const dstRect = rectById.get(g.dst.id)!;
        const minLeft = Math.min(srcRect.x, dstRect.x, ...blocking.map((r) => r.x));
        const maxRight = Math.max(srcRect.x + srcRect.width, dstRect.x + dstRect.width, ...blocking.map((r) => r.x + r.width));
        const ports = portsOf(g.src);
        const portIdx = Math.max(0, ports.indexOf(g.edge.port));
        const isOuterLeft =
          blocking.length > 0 &&
          (g.start.x <= Math.min(...blocking.map((r) => r.x)) + 24 ||
            !blocking.some((r) => r.x + r.width < g.start.x) ||
            (ports.length >= 2 && portIdx === 0 && dstRect.x + dstRect.width / 2 <= srcRect.x + srcRect.width / 2));
        const isOuterRight =
          blocking.length > 0 &&
          (g.start.x >= Math.max(...blocking.map((r) => r.x + r.width)) - 24 ||
            !blocking.some((r) => r.x > g.start.x));
        const corridor =
          isOuterLeft || isOuterRight
            ? undefined
            : findOpenCorridorX(dropY, approachY, g.start.x, g.end.x);
        if (corridor !== undefined) {
          centerX = corridor;
          usedCorridors.push(corridor);
        } else {
          const preferLeft = isOuterLeft
            ? true
            : isOuterRight
              ? false
              : portIdx < (ports.length - 1) / 2 ||
                (portIdx === (ports.length - 1) / 2 && dstRect.x + dstRect.width / 2 < srcRect.x + srcRect.width / 2);
          const laneOffset = 34 + (slot % 5) * 28;
          centerX = preferLeft ? minLeft - laneOffset : maxRight + laneOffset;
        }
        points = [
          g.start,
          { x: g.start.x, y: dropY },
          { x: centerX, y: dropY },
          { x: centerX, y: approachY },
          { x: g.end.x, y: approachY },
          g.end,
        ];
      }
      const labelX = centerX !== undefined ? centerX : (g.start.x + g.end.x) / 2;
      const labelY = centerX !== undefined ? (g.start.y + g.end.y) / 2 : g.start.y + stepPos * (g.end.y - g.start.y);
      routes.set(g.edge.id, { stepPosition: stepPos, centerX, labelX, labelY, points });
    } else {
      const midX = g.start.x + stepPos * (g.end.x - g.start.x);
      points =
        Math.abs(g.start.y - g.end.y) < 2
          ? [g.start, g.end]
          : [g.start, { x: midX, y: g.start.y }, { x: midX, y: g.end.y }, g.end];
      if (polylineHitsAnyRect(points, allRects, g.src.id, g.dst.id)) {
        const slot = outerLaneIndex;
        outerLaneIndex += 1;
        const sameColRight = Math.max(
          g.start.x,
          ...allRects
            .filter((r) => r.id !== g.dst.id && r.x <= g.start.x && r.x + r.width >= g.start.x - 40)
            .map((r) => r.x + r.width),
        );
        const pushX = sameColRight + 18 + (slot % 4) * 12;
        const approachX = g.end.x - 22 - (slot % 4) * 14;
        const blocking = allRects.filter(
          (r) =>
            r.id !== g.src.id &&
            r.id !== g.dst.id &&
            r.x + r.width > g.start.x - 16 &&
            r.x < g.end.x + 16,
        );
        const srcRect = rectById.get(g.src.id)!;
        const dstRect = rectById.get(g.dst.id)!;
        const minTop = Math.min(srcRect.y, dstRect.y, ...blocking.map((r) => r.y));
        const maxBottom = Math.max(srcRect.y + srcRect.height, dstRect.y + dstRect.height, ...blocking.map((r) => r.y + r.height));
        const ports = portsOf(g.src);
        const portIdx = Math.max(0, ports.indexOf(g.edge.port));
        const isOuterTop =
          blocking.length > 0 &&
          (g.start.y <= Math.min(...blocking.map((r) => r.y)) + 24 ||
            !blocking.some((r) => r.y + r.height < g.start.y) ||
            (ports.length >= 2 && portIdx === 0 && dstRect.y + dstRect.height / 2 <= Math.max(...blocking.map((r) => r.y + r.height / 2))));
        const isOuterBottom =
          blocking.length > 0 &&
          (g.start.y >= Math.max(...blocking.map((r) => r.y + r.height)) - 24 ||
            !blocking.some((r) => r.y > g.start.y));
        const corridorY =
          isOuterTop || isOuterBottom
            ? undefined
            : findOpenCorridorY(pushX, approachX, g.start.y, g.end.y);
        if (corridorY !== undefined) {
          centerY = corridorY;
          usedCorridorsY.push(corridorY);
        } else {
          const preferTop = isOuterTop
            ? true
            : isOuterBottom
              ? false
              : portIdx < (ports.length - 1) / 2 ||
                (portIdx === (ports.length - 1) / 2 && dstRect.y + dstRect.height / 2 < srcRect.y + srcRect.height / 2);
          const laneOffset = 34 + (slot % 5) * 28;
          centerY = preferTop ? minTop - laneOffset : maxBottom + laneOffset;
        }
        points = [
          g.start,
          { x: pushX, y: g.start.y },
          { x: pushX, y: centerY },
          { x: approachX, y: centerY },
          { x: approachX, y: g.end.y },
          g.end,
        ];
      }
      const labelX = centerY !== undefined ? (g.start.x + g.end.x) / 2 : g.start.x + stepPos * (g.end.x - g.start.x);
      const labelY = centerY !== undefined ? centerY : (g.start.y + g.end.y) / 2;
      routes.set(g.edge.id, { stepPosition: stepPos, centerY, labelX, labelY, points });
    }
  }

  // Backward / same-row edges get dedicated outer lanes
  for (const g of backwardGeoms) {
    const laneOffset = 36 + (outerLaneIndex % 5) * 28;
    outerLaneIndex += 1;
    const srcRect = rectById.get(g.src.id)!;
    const dstRect = rectById.get(g.dst.id)!;
    if (direction === "vertical") {
      const spanTop = Math.min(srcRect.y, dstRect.y) - 24;
      const spanBot = Math.max(srcRect.y + srcRect.height, dstRect.y + dstRect.height) + 24;
      const inSpan = allRects.filter((r) => r.y + r.height >= spanTop && r.y <= spanBot);
      const minLeft = Math.min(srcRect.x, dstRect.x, ...inSpan.map((r) => r.x));
      const maxRight = Math.max(srcRect.x + srcRect.width, dstRect.x + dstRect.width, ...inSpan.map((r) => r.x + r.width));
      const goLeft = srcRect.x + srcRect.width / 2 < dstRect.x + dstRect.width / 2;
      const cx = goLeft ? minLeft - laneOffset : maxRight + laneOffset;
      const dropY = g.start.y + 24;
      const approachY = g.end.y - 24;
      const points: Point[] = [
        g.start,
        { x: g.start.x, y: dropY },
        { x: cx, y: dropY },
        { x: cx, y: approachY },
        { x: g.end.x, y: approachY },
        g.end,
      ];
      routes.set(g.edge.id, {
        stepPosition: 0.5,
        centerX: cx,
        labelX: cx,
        labelY: (g.start.y + g.end.y) / 2,
        points,
      });
    } else {
      const spanLeft = Math.min(srcRect.x, dstRect.x) - 24;
      const spanRight = Math.max(srcRect.x + srcRect.width, dstRect.x + dstRect.width) + 24;
      const inSpan = allRects.filter((r) => r.x + r.width >= spanLeft && r.x <= spanRight);
      const minTop = Math.min(srcRect.y, dstRect.y, ...inSpan.map((r) => r.y));
      const maxBot = Math.max(srcRect.y + srcRect.height, dstRect.y + dstRect.height, ...inSpan.map((r) => r.y + r.height));
      const goTop = srcRect.y + srcRect.height / 2 < dstRect.y + dstRect.height / 2;
      const cy = goTop ? minTop - laneOffset : maxBot + laneOffset;
      const pushX = g.start.x + 24;
      const approachX = g.end.x - 24;
      const points: Point[] = [
        g.start,
        { x: pushX, y: g.start.y },
        { x: pushX, y: cy },
        { x: approachX, y: cy },
        { x: approachX, y: g.end.y },
        g.end,
      ];
      routes.set(g.edge.id, {
        stepPosition: 0.5,
        centerY: cy,
        labelX: (g.start.x + g.end.x) / 2,
        labelY: cy,
        points,
      });
    }
  }

  // Symmetric orthogonal bus merge: all edges converging into the same target share
  // one clean horizontal (vertical mode) or vertical (horizontal mode) merge bus and enter as 1 stem.
  if (direction === "vertical") {
    const byTarget = new Map<
      string,
      { edgeId: string; srcId: string; route: WorkflowEdgeRoute; endX: number; endY: number; turnX: number }[]
    >();
    for (const g of [...forwardGeoms, ...backwardGeoms]) {
      const route = routes.get(g.edge.id);
      if (!route || route.points.length < 2) continue;
      const turnX = route.points.length >= 4 ? route.points[route.points.length - 3].x : g.start.x;
      const list = byTarget.get(g.dst.id) ?? [];
      list.push({ edgeId: g.edge.id, srcId: g.src.id, route, endX: g.end.x, endY: g.end.y, turnX });
      byTarget.set(g.dst.id, list);
    }
    for (const [dstId, group] of byTarget.entries()) {
      if (group.length < 2) continue;
      const fourPoint = group.filter((it) => it.route.points.length === 4);
      const sixPoint = group.filter((it) => it.route.points.length === 6);
      if (fourPoint.length === 0 && sixPoint.length === 0) continue;

      const endX = group[0].endX;
      const endY = group[0].endY;
      const maxStartY = fourPoint.length > 0 ? Math.max(...fourPoint.map((it) => it.route.points[0].y)) : -Infinity;
      const maxDropY = sixPoint.length > 0 ? Math.max(...sixPoint.map((it) => it.route.points[2].y)) : -Infinity;
      const minTurnX = Math.min(endX, ...group.map((it) => it.turnX));
      const maxTurnX = Math.max(endX, ...group.map((it) => it.turnX));

      let mergeY = Math.max(maxStartY + 18, endY - 32);
      for (const offset of [36, 28, 44, 22, 52]) {
        const candY = endY - offset;
        if (fourPoint.length > 0 && candY < maxStartY + 20) continue;
        if (sixPoint.length > 0 && candY < maxDropY + 12) continue;
        const blocked = allRects.some(
          (r) =>
            r.id !== dstId &&
            candY > r.y - 4 &&
            candY < r.y + r.height + 4 &&
            maxTurnX > r.x - 4 &&
            minTurnX < r.x + r.width + 4,
        );
        if (!blocked) {
          mergeY = candY;
          break;
        }
      }

      const sameSrcCount = new Map<string, number>();
      for (const it of fourPoint) {
        sameSrcCount.set(it.srcId, (sameSrcCount.get(it.srcId) ?? 0) + 1);
      }

      for (const item of group) {
        const pts = item.route.points;
        if (pts.length === 4) {
          pts[1] = { x: pts[1].x, y: mergeY };
          pts[2] = { x: endX, y: mergeY };
          item.route.stepPosition = (mergeY - pts[0].y) / Math.max(1, endY - pts[0].y);
          const srcRect = rectById.get(item.srcId);
          const dstRect = rectById.get(dstId);
          if (srcRect && dstRect && polylineHitsAnyRect(pts, allRects, item.srcId, dstId)) {
            const slot = outerLaneIndex;
            outerLaneIndex += 1;
            const blocking = allRects.filter(
              (r) =>
                r.id !== item.srcId &&
                r.id !== dstId &&
                r.y + r.height > pts[0].y - 16 &&
                r.y < endY + 16,
            );
            const minLeft = Math.min(srcRect.x, dstRect.x, ...blocking.map((r) => r.x));
            const maxRight = Math.max(srcRect.x + srcRect.width, dstRect.x + dstRect.width, ...blocking.map((r) => r.x + r.width));
            const goLeft = srcRect.x + srcRect.width / 2 <= dstRect.x + dstRect.width / 2;
            const laneOffset = 34 + (slot % 5) * 28;
            const cx = goLeft ? minLeft - laneOffset : maxRight + laneOffset;
            const dropY = pts[0].y + 18 + (slot % 4) * 12;
            item.route.centerX = cx;
            item.route.points = [
              pts[0],
              { x: pts[0].x, y: dropY },
              { x: cx, y: dropY },
              { x: cx, y: mergeY },
              { x: endX, y: mergeY },
              pts[3],
            ];
            continue;
          }
          if (item.route.centerX === undefined) {
            if ((sameSrcCount.get(item.srcId) ?? 0) >= 2) {
              item.route.labelX = pts[0].x;
              item.route.labelY = (pts[0].y + mergeY) / 2;
            } else {
              item.route.labelY = mergeY;
            }
          }
        } else if (pts.length === 6) {
          pts[3] = { x: pts[3].x, y: mergeY };
          pts[4] = { x: endX, y: mergeY };
        }
      }
    }
  } else {
    const byTarget = new Map<
      string,
      { edgeId: string; srcId: string; route: WorkflowEdgeRoute; endX: number; endY: number; turnY: number }[]
    >();
    for (const g of [...forwardGeoms, ...backwardGeoms]) {
      const route = routes.get(g.edge.id);
      if (!route || route.points.length < 2) continue;
      const turnY = route.points.length >= 4 ? route.points[route.points.length - 3].y : g.start.y;
      const list = byTarget.get(g.dst.id) ?? [];
      list.push({ edgeId: g.edge.id, srcId: g.src.id, route, endX: g.end.x, endY: g.end.y, turnY });
      byTarget.set(g.dst.id, list);
    }
    for (const [dstId, group] of byTarget.entries()) {
      if (group.length < 2) continue;
      const fourPoint = group.filter((it) => it.route.points.length === 4);
      const sixPoint = group.filter((it) => it.route.points.length === 6);
      if (fourPoint.length === 0 && sixPoint.length === 0) continue;

      const endX = group[0].endX;
      const endY = group[0].endY;
      const maxStartX = fourPoint.length > 0 ? Math.max(...fourPoint.map((it) => it.route.points[0].x)) : -Infinity;
      const maxPushX = sixPoint.length > 0 ? Math.max(...sixPoint.map((it) => it.route.points[2].x)) : -Infinity;
      const minTurnY = Math.min(endY, ...group.map((it) => it.turnY));
      const maxTurnY = Math.max(endY, ...group.map((it) => it.turnY));

      let mergeX = Math.max(maxStartX + 18, endX - 32);
      for (const offset of [36, 28, 44, 22, 52]) {
        const candX = endX - offset;
        if (fourPoint.length > 0 && candX < maxStartX + 20) continue;
        if (sixPoint.length > 0 && candX < maxPushX + 12) continue;
        const blocked = allRects.some(
          (r) =>
            r.id !== dstId &&
            candX > r.x - 4 &&
            candX < r.x + r.width + 4 &&
            maxTurnY > r.y - 4 &&
            minTurnY < r.y + r.height + 4,
        );
        if (!blocked) {
          mergeX = candX;
          break;
        }
      }

      const sameSrcCount = new Map<string, number>();
      for (const it of fourPoint) {
        sameSrcCount.set(it.srcId, (sameSrcCount.get(it.srcId) ?? 0) + 1);
      }

      for (const item of group) {
        const pts = item.route.points;
        if (pts.length === 4) {
          pts[1] = { x: mergeX, y: pts[1].y };
          pts[2] = { x: mergeX, y: endY };
          item.route.stepPosition = (mergeX - pts[0].x) / Math.max(1, endX - pts[0].x);
          const srcRect = rectById.get(item.srcId);
          const dstRect = rectById.get(dstId);
          if (srcRect && dstRect && polylineHitsAnyRect(pts, allRects, item.srcId, dstId)) {
            const slot = outerLaneIndex;
            outerLaneIndex += 1;
            const blocking = allRects.filter(
              (r) =>
                r.id !== item.srcId &&
                r.id !== dstId &&
                r.x + r.width > pts[0].x - 16 &&
                r.x < endX + 16,
            );
            const minTop = Math.min(srcRect.y, dstRect.y, ...blocking.map((r) => r.y));
            const maxBottom = Math.max(srcRect.y + srcRect.height, dstRect.y + dstRect.height, ...blocking.map((r) => r.y + r.height));
            const goTop = srcRect.y + srcRect.height / 2 <= dstRect.y + dstRect.height / 2;
            const laneOffset = 34 + (slot % 5) * 28;
            const cy = goTop ? minTop - laneOffset : maxBottom + laneOffset;
            const pushX = pts[0].x + 18 + (slot % 4) * 12;
            item.route.centerY = cy;
            item.route.points = [
              pts[0],
              { x: pushX, y: pts[0].y },
              { x: pushX, y: cy },
              { x: mergeX, y: cy },
              { x: mergeX, y: endY },
              pts[3],
            ];
            continue;
          }
          if (item.route.centerY === undefined) {
            if ((sameSrcCount.get(item.srcId) ?? 0) >= 2) {
              item.route.labelX = (pts[0].x + mergeX) / 2;
              item.route.labelY = pts[0].y;
            } else {
              item.route.labelX = mergeX;
            }
          }
        } else if (pts.length === 6) {
          pts[3] = { x: mergeX, y: pts[3].y };
          pts[4] = { x: mergeX, y: endY };
        }
      }
    }
  }

  // Nudge colliding edge labels along their own edge segment so labels never overlap each other or nodes
  const placedLabels: WorkflowRect[] = [];
  for (const edge of workflow.edges) {
    const src = nodeById.get(edge.from);
    if (!src) continue;
    const label = portLabel(src, edge.port);
    if (!label) continue;
    const route = routes.get(edge.id);
    if (!route) continue;

    let lx = route.labelX;
    let ly = route.labelY;
    for (let attempt = 0; attempt < 8; attempt += 1) {
      const box = workflowLabelBox(label, lx, ly);
      const hitsLabel = placedLabels.some((other) => rectsOverlap(box, other, 4));
      const hitsNode = allRects.some((rect) => rectsOverlap(box, rect, 2));
      if (!hitsLabel && !hitsNode) break;
      const delta = (attempt % 2 === 0 ? 1 : -1) * Math.ceil((attempt + 1) / 2) * 24;
      if (direction === "vertical") {
        if (route.centerX !== undefined) ly = route.labelY + delta;
        else lx = route.labelX + delta;
      } else {
        if (route.centerY !== undefined) lx = route.labelX + delta;
        else ly = route.labelY + delta;
      }
    }
    route.labelX = lx;
    route.labelY = ly;
    placedLabels.push(workflowLabelBox(label, lx, ly));
  }

  return routes;
}

/**
 * Adds a new workflow step downstream from an existing node's exit port and wires the edge.
 * Positions the new card relative to the source port so branches spread without overlapping.
 */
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
