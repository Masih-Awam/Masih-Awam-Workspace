import { describe, expect, it } from "vitest";
import { contrastRatio } from "../../src/domain/contrast";
import { deriveBrandColors, hexToOklch, oklchToHex, readableOn } from "../../src/domain/oklch";

// A small fixed-seed generator, so the broad checks below always run on the same colors.
function colors(count: number): string[] {
  let seed = 123456789;
  const next = () => {
    seed = (seed * 1664525 + 1013904223) % 4294967296;
    return seed / 4294967296;
  };
  return Array.from({ length: count }, () => `#${[next(), next(), next()].map((v) => Math.floor(v * 256).toString(16).padStart(2, "0")).join("")}`);
}

describe("hexToOklch", () => {
  it("knows black, white and a mid gray", () => {
    expect(hexToOklch("#000000")).toMatchObject({ l: 0, c: 0 });
    expect(hexToOklch("#ffffff")!.l).toBeCloseTo(1, 3);
    expect(hexToOklch("#ffffff")!.c).toBeLessThan(0.001);
    expect(hexToOklch("#777777")!.l).toBeCloseTo(0.569, 2);
  });

  it("matches the reference values of pure red and blue", () => {
    const red = hexToOklch("#ff0000")!;
    expect(red.l).toBeCloseTo(0.628, 2);
    expect(red.c).toBeCloseTo(0.258, 2);
    expect(red.h).toBeCloseTo(29.2, 0);
    const blue = hexToOklch("#0000ff")!;
    expect(blue.l).toBeCloseTo(0.452, 2);
    expect(blue.h).toBeCloseTo(264.1, 0);
  });

  it("reads the shorthand form and rejects what is not a hex color", () => {
    expect(hexToOklch("#fff")!.l).toBeCloseTo(1, 3);
    for (const bad of ["red", "rgb(0,0,0)", "", "#12", "#gggggg", "#1234567"]) expect(hexToOklch(bad), bad).toBeNull();
  });
});

describe("oklchToHex", () => {
  it("round-trips ordinary colors to within a unit per channel", () => {
    for (const hex of colors(60)) {
      const back = oklchToHex(hexToOklch(hex)!);
      for (const i of [1, 3, 5]) expect(Math.abs(parseInt(back.slice(i, i + 2), 16) - parseInt(hex.slice(i, i + 2), 16)), `${hex} -> ${back}`).toBeLessThanOrEqual(1);
    }
  });

  it("gives up chroma, not lightness, for a color sRGB cannot show", () => {
    const out = oklchToHex({ l: 0.7, c: 0.4, h: 140 });
    expect(out).toMatch(/^#[0-9a-f]{6}$/);
    expect(hexToOklch(out)!.l).toBeCloseTo(0.7, 1);
  });
});

describe("readableOn", () => {
  it("is white on a dark color and near-black on a light one", () => {
    expect(readableOn("#18181b")).toBe("#ffffff");
    expect(readableOn("#fde047")).toBe("#09090b");
    expect(readableOn("nope")).toBeNull();
  });
});

describe("deriveBrandColors", () => {
  it("always gives text that meets 4.5:1 on the primary, its hover and its pressed shade", () => {
    for (const hex of [...colors(300), "#0f766e", "#777777", "#767676", "#ff0000", "#00ff00", "#0000ff", "#ffff00", "#000000", "#ffffff"]) {
      const brand = deriveBrandColors(hex)!;
      for (const shade of [brand.primary, brand.hover, brand.active]) {
        expect(contrastRatio(brand.primaryForeground, shade) ?? 0, `${hex}: ${brand.primaryForeground} on ${shade}`).toBeGreaterThanOrEqual(4.5);
      }
    }
  });

  it("gives a focus ring that meets 3:1 against a light and against a dark background", () => {
    for (const hex of [...colors(200), "#fde047", "#e5e5e5", "#0f766e"]) {
      expect(contrastRatio(deriveBrandColors(hex)!.ring, "#ffffff") ?? 0, `${hex} on white`).toBeGreaterThanOrEqual(3);
      expect(contrastRatio(deriveBrandColors(hex, { background: "#09090b" })!.ring, "#09090b") ?? 0, `${hex} on dark`).toBeGreaterThanOrEqual(3);
    }
  });

  it("keeps the brand color itself, and moves the shades away from the text so they step the same way each time", () => {
    const dark = deriveBrandColors("#0f766e")!;
    expect(dark.primary).toBe("#0f766e");
    expect(dark.primaryForeground).toBe("#ffffff");
    expect(hexToOklch(dark.hover)!.l).toBeLessThan(hexToOklch(dark.primary)!.l);
    expect(hexToOklch(dark.active)!.l).toBeLessThan(hexToOklch(dark.hover)!.l);
    const blue = deriveBrandColors("#1d4ed8")!;
    expect(blue.primaryForeground).toBe("#ffffff");
    expect(hexToOklch(blue.active)!.l).toBeLessThan(hexToOklch(blue.hover)!.l);
    const sky = deriveBrandColors("#3b82f6")!;
    expect(sky.primaryForeground).toBe("#09090b");
    expect(hexToOklch(sky.hover)!.l).toBeGreaterThan(hexToOklch(sky.primary)!.l);
    expect(hexToOklch(sky.active)!.l).toBeGreaterThan(hexToOklch(sky.hover)!.l);
    // Dark text sits on a light color, which gets lighter when there is room, and darker when there is not.
    const roomy = deriveBrandColors("#a3e635")!;
    expect(roomy.primaryForeground).toBe("#09090b");
    expect(hexToOklch(roomy.hover)!.l).toBeGreaterThan(hexToOklch(roomy.primary)!.l);
    const yellow = deriveBrandColors("#fde047")!;
    expect(hexToOklch(yellow.hover)!.l).toBeLessThan(hexToOklch(yellow.primary)!.l);
  });

  it("finds readable text for the mid-tone colors where white and near-black both fall just short", () => {
    expect(contrastRatio("#09090b", "#538521")).toBeLessThan(4.5);
    expect(contrastRatio("#ffffff", "#538521")).toBeLessThan(4.5);
    const brand = deriveBrandColors("#538521")!;
    expect(brand.primaryForeground).toBe("#000000");
    expect(contrastRatio(brand.primaryForeground, brand.primary)).toBeGreaterThanOrEqual(4.5);
  });

  it("is null for something that is not a hex color, in the primary or the background", () => {
    expect(deriveBrandColors("teal")).toBeNull();
    expect(deriveBrandColors("#0f766e", { background: "white" })).toBeNull();
  });
});
