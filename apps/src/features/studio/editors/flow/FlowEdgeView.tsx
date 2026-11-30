import { BaseEdge, getSmoothStepPath, type Edge, type EdgeProps } from "@xyflow/react";

export type FlowCanvasEdge = Edge<{ stepPosition?: number; centerX?: number }, "flow">;

/**
 * Renders a smoothstep flowchart edge with optional lane stepPosition and outer back-edge centerX
 * so loop back-edges route cleanly around the outside of the loop body without crossing forward edges.
 */
export function FlowEdgeView({
  id,
  sourceX,
  sourceY,
  sourcePosition,
  targetX,
  targetY,
  targetPosition,
  markerEnd,
  style,
  data,
}: EdgeProps<FlowCanvasEdge>) {
  const [path] = getSmoothStepPath({
    sourceX,
    sourceY,
    sourcePosition,
    targetX,
    targetY,
    targetPosition,
    stepPosition: data?.stepPosition,
    centerX: data?.centerX,
  });

  return <BaseEdge id={id} path={path} markerEnd={markerEnd} style={style} />;
}
