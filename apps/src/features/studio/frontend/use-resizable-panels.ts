import { useCallback, useEffect, useState } from "react";

export const DEFAULT_LEFT_WIDTH = 268;
export const MIN_LEFT_WIDTH = 220;
export const MAX_LEFT_WIDTH = 440;

export const DEFAULT_RIGHT_WIDTH = 304;
export const MIN_RIGHT_WIDTH = 264;
export const MAX_RIGHT_WIDTH = 460;

const MIN_CANVAS_WIDTH = 320;
const ACTIVITY_BAR_WIDTH = 64;

export function clampPanelWidth(width: number, min: number, max: number): number {
  const rounded = Math.round(width);
  let effectiveMax = max;
  if (typeof window !== "undefined" && window.innerWidth > 0) {
    effectiveMax = Math.min(max, Math.max(min, window.innerWidth - MIN_CANVAS_WIDTH - ACTIVITY_BAR_WIDTH));
  }
  return Math.max(min, Math.min(effectiveMax, rounded));
}

function fitPanelPair(left: number, right: number): [number, number] {
  if (typeof window === "undefined" || window.innerWidth <= 0) {
    return [left, right];
  }
  const budget = Math.max(0, window.innerWidth - MIN_CANVAS_WIDTH - ACTIVITY_BAR_WIDTH);
  if (left + right <= budget) {
    return [left, right];
  }
  const excess = left + right - budget;
  const leftSlack = Math.max(0, left - MIN_LEFT_WIDTH);
  const rightSlack = Math.max(0, right - MIN_RIGHT_WIDTH);
  const totalSlack = leftSlack + rightSlack;
  if (totalSlack === 0) {
    return [MIN_LEFT_WIDTH, MIN_RIGHT_WIDTH];
  }
  const takeLeft = Math.min(leftSlack, Math.round((excess * leftSlack) / totalSlack));
  const takeRight = Math.min(rightSlack, excess - takeLeft);
  return [
    Math.max(MIN_LEFT_WIDTH, left - takeLeft),
    Math.max(MIN_RIGHT_WIDTH, right - takeRight),
  ];
}

function readStoredWidth(key: string, fallback: number, min: number, max: number): number {
  if (typeof window === "undefined") return fallback;
  try {
    const raw = window.localStorage.getItem(key);
    if (!raw) return clampPanelWidth(fallback, min, max);
    const parsed = Number(raw);
    if (!Number.isFinite(parsed)) return clampPanelWidth(fallback, min, max);
    return clampPanelWidth(parsed, min, max);
  } catch {
    return clampPanelWidth(fallback, min, max);
  }
}

function writeStoredWidth(key: string, width: number): void {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.setItem(key, String(Math.round(width)));
  } catch {
    // Ignore storage quota or private-mode errors.
  }
}

/**
 * Manages persisted, viewport-clamped pixel widths for left and right studio panels.
 */
export function useResizablePanels(storageKeyPrefix = "mawam.studio.panel") {
  const leftKey = `${storageKeyPrefix}.left`;
  const rightKey = `${storageKeyPrefix}.right`;

  const [leftWidth, setLeftWidthState] = useState<number>(() =>
    readStoredWidth(leftKey, DEFAULT_LEFT_WIDTH, MIN_LEFT_WIDTH, MAX_LEFT_WIDTH),
  );
  const [rightWidth, setRightWidthState] = useState<number>(() =>
    readStoredWidth(rightKey, DEFAULT_RIGHT_WIDTH, MIN_RIGHT_WIDTH, MAX_RIGHT_WIDTH),
  );

  useEffect(() => {
    if (typeof window === "undefined") return;
    const onResize = () => {
      const clampedLeft = clampPanelWidth(leftWidth, MIN_LEFT_WIDTH, MAX_LEFT_WIDTH);
      const clampedRight = clampPanelWidth(rightWidth, MIN_RIGHT_WIDTH, MAX_RIGHT_WIDTH);
      const [fittedLeft, fittedRight] = fitPanelPair(clampedLeft, clampedRight);
      if (fittedLeft !== leftWidth) setLeftWidthState(fittedLeft);
      if (fittedRight !== rightWidth) setRightWidthState(fittedRight);
    };
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, [leftWidth, rightWidth]);

  const setLeftWidth = useCallback((next: number) => {
    setLeftWidthState(clampPanelWidth(next, MIN_LEFT_WIDTH, MAX_LEFT_WIDTH));
  }, []);

  const setRightWidth = useCallback((next: number) => {
    setRightWidthState(clampPanelWidth(next, MIN_RIGHT_WIDTH, MAX_RIGHT_WIDTH));
  }, []);

  const commitLeftWidth = useCallback(
    (finalWidth: number) => {
      const clamped = clampPanelWidth(finalWidth, MIN_LEFT_WIDTH, MAX_LEFT_WIDTH);
      setLeftWidthState(clamped);
      writeStoredWidth(leftKey, clamped);
    },
    [leftKey],
  );

  const commitRightWidth = useCallback(
    (finalWidth: number) => {
      const clamped = clampPanelWidth(finalWidth, MIN_RIGHT_WIDTH, MAX_RIGHT_WIDTH);
      setRightWidthState(clamped);
      writeStoredWidth(rightKey, clamped);
    },
    [rightKey],
  );

  const resetLeftWidth = useCallback(() => {
    const fitted = clampPanelWidth(DEFAULT_LEFT_WIDTH, MIN_LEFT_WIDTH, MAX_LEFT_WIDTH);
    setLeftWidthState(fitted);
    writeStoredWidth(leftKey, fitted);
  }, [leftKey]);

  const resetRightWidth = useCallback(() => {
    const fitted = clampPanelWidth(DEFAULT_RIGHT_WIDTH, MIN_RIGHT_WIDTH, MAX_RIGHT_WIDTH);
    setRightWidthState(fitted);
    writeStoredWidth(rightKey, fitted);
  }, [rightKey]);

  return {
    leftWidth,
    rightWidth,
    setLeftWidth,
    setRightWidth,
    commitLeftWidth,
    commitRightWidth,
    resetLeftWidth,
    resetRightWidth,
  };
}
