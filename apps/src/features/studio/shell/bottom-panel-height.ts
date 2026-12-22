export const DEFAULT_BOTTOM_HEIGHT = 220;
export const MIN_BOTTOM_HEIGHT = 120;

export function maxBottomHeight(): number {
  if (typeof window === "undefined") return 640;
  return Math.max(MIN_BOTTOM_HEIGHT, Math.min(640, Math.floor(window.innerHeight * 0.72)));
}

export function clampBottomHeight(value: number): number {
  return Math.min(maxBottomHeight(), Math.max(MIN_BOTTOM_HEIGHT, Math.round(value)));
}
