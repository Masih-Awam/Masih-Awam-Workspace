import { describe, expect, it } from "vitest";
import { buildDesignTokens } from "@/domain/design-system";
import {
  DEFAULT_ICON_LIBRARY,
  DEFAULT_ICON_WEIGHT,
  normalizeIconLibrary,
  normalizeIconWeight,
  resolveIconStrokeWidth,
  resolveIconifyName,
  STYLE_DEFAULT_ICONS,
} from "@/domain/icon-libraries";
import { applyStylePreset, applyThemePreset, inferThemePreset } from "@/domain/theme-presets";

describe("icon-libraries", () => {
  it("normalizes unknown library and weight values to defaults", () => {
    expect(normalizeIconLibrary("TABLER")).toBe("tabler");
    expect(normalizeIconLibrary("unknown")).toBe(DEFAULT_ICON_LIBRARY);
    expect(normalizeIconWeight("BOLD")).toBe("bold");
    expect(normalizeIconWeight("invalid")).toBe(DEFAULT_ICON_WEIGHT);
  });

  it("remaps semantic icon names across all 7 libraries and applies weight suffixes", () => {
    expect(resolveIconifyName("settings", "lucide", "regular")).toBe("lucide:settings");
    expect(resolveIconifyName("settings", "tabler", "regular")).toBe("tabler:settings");
    expect(resolveIconifyName("settings", "phosphor", "regular")).toBe("ph:gear-six");
    expect(resolveIconifyName("settings", "phosphor", "duotone")).toBe("ph:gear-six-duotone");
    expect(resolveIconifyName("settings", "phosphor", "fill")).toBe("ph:gear-six-fill");
    expect(resolveIconifyName("settings", "remix", "regular")).toBe("ri:settings-3-line");
    expect(resolveIconifyName("settings", "remix", "fill")).toBe("ri:settings-3-fill");
    expect(resolveIconifyName("settings", "hugeicons", "regular")).toBe("hugeicons:settings-01");
    expect(resolveIconifyName("settings", "heroicons", "regular")).toBe("heroicons:cog-6-tooth");
    expect(resolveIconifyName("settings", "heroicons", "fill")).toBe("heroicons:cog-6-tooth-solid");
    expect(resolveIconifyName("settings", "material-symbols", "regular")).toBe("material-symbols:settings-outline");
    expect(resolveIconifyName("settings", "material-symbols", "fill")).toBe("material-symbols:settings");
  });

  it("preserves explicit Iconify prefix strings and normalizes PascalCase names", () => {
    expect(resolveIconifyName("mdi:rocket", "phosphor", "fill")).toBe("mdi:rocket");
    expect(resolveIconifyName("BarChart3", "phosphor", "regular")).toBe("ph:chart-bar");
  });

  it("resolves strokeWidth only for stroke-based libraries and non-fill weights", () => {
    expect(resolveIconStrokeWidth("lucide", "light")).toBe(1.5);
    expect(resolveIconStrokeWidth("tabler", "bold")).toBe(2.25);
    expect(resolveIconStrokeWidth("phosphor", "bold")).toBeUndefined();
    expect(resolveIconStrokeWidth("heroicons", "fill")).toBeUndefined();
  });

  it("wires style defaults and theme preset persistence on DesignTokensElement", () => {
    const base = buildDesignTokens("dt-1", "Tokens");
    const material = applyStylePreset(base, "material");
    expect(material.iconLibrary).toBe(STYLE_DEFAULT_ICONS.material.iconLibrary);
    expect(material.iconWeight).toBe(STYLE_DEFAULT_ICONS.material.iconWeight);

    const custom = applyThemePreset(material, {
      ...inferThemePreset(material),
      iconLibrary: "phosphor",
      iconWeight: "duotone",
    });
    expect(inferThemePreset(custom).iconLibrary).toBe("phosphor");
    expect(inferThemePreset(custom).iconWeight).toBe("duotone");
  });
});
