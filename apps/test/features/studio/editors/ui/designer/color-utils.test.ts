import { describe, expect, it } from "vitest";
import {
  computeContrastInfo,
  contrastGrade,
  formatColorWithAlpha,
  hexToHsb,
  hsbToHex,
  parseColor,
  rgbToHsb,
} from "../../../../../../src/features/studio/editors/ui/designer/color-utils";

describe("designer color-utils", () => {
  it("parses hex and rgba strings and formats with alpha", () => {
    expect(parseColor("#292D32")).toEqual({ r: 41, g: 45, b: 50, a: 100 });
    expect(parseColor("#fff")).toEqual({ r: 255, g: 255, b: 255, a: 100 });
    expect(parseColor("rgba(16, 185, 129, 0.5)")).toEqual({ r: 16, g: 185, b: 129, a: 50 });
    expect(parseColor("var(--foreground)")).toBeNull();

    expect(formatColorWithAlpha("#292D32", 100)).toBe("#292d32");
    expect(formatColorWithAlpha("#292D32", 50)).toBe("rgba(41, 45, 50, 0.5)");
  });

  it("round-trips HSB and RGB conversions", () => {
    const hsb = hexToHsb("#292D32");
    expect(hsb).toEqual({ h: 213, s: 18, b: 20 });
    expect(hsbToHex(hsb.h, hsb.s, hsb.b)).toBe("#2a2e33");
    expect(hsbToHex(0, 100, 100)).toBe("#ff0000");
    expect(rgbToHsb(255, 0, 0)).toEqual({ h: 0, s: 100, b: 100 });
  });

  it("computes WCAG contrast grade and ratio", () => {
    expect(contrastGrade(11.77)).toBe("AAA");
    expect(contrastGrade(5.0)).toBe("AA");
    expect(contrastGrade(3.5)).toBe("AA Large");
    expect(contrastGrade(2.0)).toBe("Fail");

    const info = computeContrastInfo("#292d32", "#ffffff");
    expect(info?.grade).toBe("AAA");
    expect(info?.ratio).toBeGreaterThan(11);
  });
});
