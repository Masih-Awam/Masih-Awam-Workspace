import { BaseEdge, Position, getSmoothStepPath, type Edge, type EdgeProps } from "@xyflow/react";
import type { Point } from "@/domain/flow";

export type WorkflowCanvasEdge = Edge<
  {
    port?: string;
    stepPosition?: number;
    centerX?: number;
    centerY?: number;
    points?: Point[];
  },
  "workflow"
>;

function roundedPolylinePath(points: readonly Point[], radius = 14): string {
  if (points.length < 2) return "";
  let d = `M ${points[0].x} ${points[0].y}`;
  for (let i = 1; i < points.length - 1; i += 1) {
    const prev = points[i - 1];
    const curr = points[i];
    const next = points[i + 1];
    const v1x = curr.x - prev.x;
    const v1y = curr.y - prev.y;
    const v2x = next.x - curr.x;
    const v2y = next.y - curr.y;
    const len1 = Math.hypot(v1x, v1y);
    const len2 = Math.hypot(v2x, v2y);
    if (len1 < 1 || len2 < 1) {
      d += ` L ${curr.x} ${curr.y}`;
      continue;
    }
    const r = Math.min(radius, len1 / 2, len2 / 2);
    const p1x = curr.x - (v1x / len1) * r;
    const p1y = curr.y - (v1y / len1) * r;
    const p2x = curr.x + (v2x / len2) * r;
    const p2y = curr.y + (v2y / len2) * r;
    d += ` L ${p1x} ${p1y} Q ${curr.x} ${curr.y} ${p2x} ${p2y}`;
  }
  const last = points[points.length - 1];
  d += ` L ${last.x} ${last.y}`;
  return d;
}

/**
 * Smooth rounded connector for K2/OutSystems-style workflow cards with an opaque, non-overlapping outcome pill.
 */
export function WorkflowEdgeView({
  id,
  sourceX,
  sourceY,
  sourcePosition,
  targetX,
  targetY,
  targetPosition,
  markerEnd,
  style,
  selected,
  data,
}: EdgeProps<WorkflowCanvasEdge>) {
  const [smoothPath] = getSmoothStepPath({
    sourceX,
    sourceY,
    sourcePosition,
    targetX,
    targetY,
    targetPosition,
    borderRadius: 16,
    stepPosition: data?.stepPosition,
    centerX: data?.centerX,
  });

  const useCustomPolyline = Boolean(data?.points && data.points.length >= 2);
  let pathPoints: Point[] | null = null;
  if (useCustomPolyline) {
    const isVertical = sourcePosition === Position.Bottom || sourcePosition === Position.Top;
    const pts = data!.points!.map((p) => ({ ...p }));
    if (pts.length === 2) {
      if (isVertical) {
        if (Math.abs(sourceX - targetX) > 1) {
          const midY = (sourceY + targetY) / 2;
          pathPoints = [
            { x: sourceX, y: sourceY },
            { x: sourceX, y: midY },
            { x: targetX, y: midY },
            { x: targetX, y: targetY },
          ];
        } else {
          pathPoints = [
            { x: sourceX, y: sourceY },
            { x: targetX, y: targetY },
          ];
        }
      } else if (Math.abs(sourceY - targetY) > 1) {
        const midX = (sourceX + targetX) / 2;
        pathPoints = [
          { x: sourceX, y: sourceY },
          { x: midX, y: sourceY },
          { x: midX, y: targetY },
          { x: targetX, y: targetY },
        ];
      } else {
        pathPoints = [
          { x: sourceX, y: sourceY },
          { x: targetX, y: targetY },
        ];
      }
    } else {
      pts[0] = { x: sourceX, y: sourceY };
      pts[pts.length - 1] = { x: targetX, y: targetY };
      if (isVertical) {
        pts[1] = { x: sourceX, y: pts[1].y };
        pts[pts.length - 2] = { x: targetX, y: pts[pts.length - 2].y };
      } else {
        pts[1] = { x: pts[1].x, y: sourceY };
        pts[pts.length - 2] = { x: pts[pts.length - 2].x, y: targetY };
      }
      pathPoints = pts;
    }
  }

  const path = pathPoints ? roundedPolylinePath(pathPoints, 14) : smoothPath;

  return (
    <BaseEdge
      id={id}
      path={path}
      markerEnd={markerEnd}
      style={{
        ...style,
        strokeWidth: selected ? 2.25 : 1.5,
      }}
    />
  );
}
