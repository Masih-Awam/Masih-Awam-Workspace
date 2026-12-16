import { describe, expect, it } from "vitest";
import { oklchToHex, parseTheme, tailwindTheme } from "../../src/lib/tailwind-theme";

describe("what Tailwind's names mean", () => {
  it("turns OKLCH into the hex a color field shows", () => {
    expect(oklchToHex(1, 0, 0)).toBe("#ffffff");
    expect(oklchToHex(0, 0, 0)).toBe("#000000");
    // Tailwind's blue-600.
    expect(oklchToHex(0.546, 0.245, 262.881)).toBe("#155dfc");
  });

  it("reads the scale and the named values out of Tailwind's theme", () => {
    expect(tailwindTheme.spacing).toBe(4);
    expect(tailwindTheme.colors["blue-600"]).toBe("#155dfc");
    expect(tailwindTheme.colors.white).toBe("#fff");
    expect(tailwindTheme.radius.md).toBe("6px");
    expect(tailwindTheme.fontSize.sm).toBe("14px");
    expect(tailwindTheme.fontWeight.medium).toBe("500");
    expect(tailwindTheme.leading.tight).toBe("1.25");
    expect(tailwindTheme.tracking.tight).toBe("-0.025em");
    expect(tailwindTheme.fontFamily.sans).toContain("Segoe UI");
    // The studio's own colors can be used by name too.
    expect(tailwindTheme.colors.primary).toBe("var(--primary)");
    // Falls back to 4px spacing when --spacing is absent.
    expect(parseTheme("").spacing).toBe(4);
  });
});
