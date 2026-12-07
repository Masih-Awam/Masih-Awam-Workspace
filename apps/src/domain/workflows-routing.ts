import { portLabel, portsOf, type Point } from "./flow";
import type { FlowNode, WorkflowElement } from "./model";
import {
  workflowEntryPoint, workflowExitPoint, workflowNodeRect, 
  type WorkflowDirection, type WorkflowEdgeRoute, type WorkflowRect } from "./workflows";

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
