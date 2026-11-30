import { describe, expect, it } from "vitest";
import {
  CANVAS_GRID_SIZES,
  DEFAULT_CANVAS_GRID_SIZE,
  snapPoint,
  snapToGridValue,
} from "../../src/domain/canvas-grid";

describe("canvas-grid", () => {
  it("uses 24px as default and exposes expected preset sizes", () => {
    expect(DEFAULT_CANVAS_GRID_SIZE).toBe(24);
    expect(CANVAS_GRID_SIZES).toEqual([16, 20, 24, 32]);
  });

  it("snaps individual values to the nearest grid multiple", () => {
    expect(snapToGridValue(0, 24)).toBe(0);
    expect(snapToGridValue(11, 24)).toBe(0);
    expect(snapToGridValue(12, 24)).toBe(24);
    expect(snapToGridValue(35, 24)).toBe(24);
    expect(snapToGridValue(37, 24)).toBe(48);
    expect(snapToGridValue(-13, 24)).toBe(-24);
    expect(snapToGridValue(31, 0)).toBe(31);
  });

  it("snaps 2D coordinates uniformly across grid scales", () => {
    expect(snapPoint(38, 65, 24)).toEqual({ x: 48, y: 72 });
    expect(snapPoint(38, 65, 20)).toEqual({ x: 40, y: 60 });
    expect(snapPoint(38, 65, 16)).toEqual({ x: 32, y: 64 });
    expect(snapPoint(38, 65, 32)).toEqual({ x: 32, y: 64 });
  });
});
