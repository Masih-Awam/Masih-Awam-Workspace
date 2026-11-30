export const CANVAS_GRID_SIZES = [16, 20, 24, 32] as const;
export type CanvasGridSize = (typeof CANVAS_GRID_SIZES)[number];
export const DEFAULT_CANVAS_GRID_SIZE: CanvasGridSize = 24;

export function snapToGridValue(value: number, gridSize: number): number {
  if (gridSize <= 0) return value;
  return Math.round(value / gridSize) * gridSize;
}

export function snapPoint(x: number, y: number, gridSize: number): { x: number; y: number } {
  return {
    x: snapToGridValue(x, gridSize),
    y: snapToGridValue(y, gridSize),
  };
}
