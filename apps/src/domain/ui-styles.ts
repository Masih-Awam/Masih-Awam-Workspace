import type { BlockStyle, StyleSides, StyleValue, Viewport, WidgetType } from "./model";
import type { Project } from "./project";

export const VIEWPORTS: readonly { id: Viewport; label: string; width: number }[] = [
  { id: "desktop", label: "Desktop", width: 1200 },
  { id: "tablet", label: "Tablet", width: 768 },
  { id: "mobile", label: "Mobile", width: 390 },
];

export const DEFAULT_DESIGN = {
  palette: ["#111827", "#374151", "#6b7280", "#ffffff", "#f3f4f6", "#2563eb", "#16a34a", "#e11d48"],
  spacingScale: ["0px", "4px", "8px", "12px", "16px", "24px", "32px", "48px", "64px"],
  contentWidth: "720px",
  wideWidth: "1200px",
  defaults: {
    container: { padding: { desktop: { top: "4px", right: "4px", bottom: "4px", left: "4px" } }, gap: { desktop: "12px" }, display: { desktop: "flex" } },
    form: { padding: { desktop: { top: "12px", right: "12px", bottom: "12px", left: "12px" } }, gap: { desktop: "12px" }, borderWidth: { desktop: "1px" }, borderColor: { desktop: "var(--border)" }, borderStyle: { desktop: "solid" }, borderRadius: { desktop: "8px" } },
    list: { padding: { desktop: { top: "8px", right: "8px", bottom: "8px", left: "8px" } }, gap: { desktop: "8px" }, borderWidth: { desktop: "1px" }, borderColor: { desktop: "var(--border)" }, borderStyle: { desktop: "dashed" }, borderRadius: { desktop: "6px" } },
    if: { padding: { desktop: { top: "8px", right: "8px", bottom: "8px", left: "8px" } }, borderWidth: { desktop: "1px" }, borderColor: { desktop: "var(--border)" }, borderStyle: { desktop: "dashed" }, borderRadius: { desktop: "6px" } },
    image: { borderRadius: { desktop: "6px" }, maxWidth: { desktop: "100%" }, maxHeight: { desktop: "160px" }, objectFit: { desktop: "cover" } },
  },
} as const;

export function createDefaultDesign() {
  return {
    ...DEFAULT_DESIGN,
    palette: [...DEFAULT_DESIGN.palette],
    spacingScale: [...DEFAULT_DESIGN.spacingScale],
    defaults: { ...DEFAULT_DESIGN.defaults },
  };
}

const VIEWPORT_CHAIN: Record<Viewport, Viewport[]> = {
  desktop: ["desktop"],
  tablet: ["desktop", "tablet"],
  mobile: ["desktop", "tablet", "mobile"],
};

export function designOf(project: Project) {
  return {
    ...DEFAULT_DESIGN,
    ...project.design,
    palette: project.design?.palette ?? [...DEFAULT_DESIGN.palette],
    spacingScale: project.design?.spacingScale ?? [...DEFAULT_DESIGN.spacingScale],
    defaults: project.design?.defaults ?? {},
  };
}

export function responsiveValue(value: StyleValue | undefined, viewport: Viewport): string | undefined {
  for (const candidate of [...VIEWPORT_CHAIN[viewport]].reverse()) {
    if (value?.[candidate] !== undefined) return value[candidate];
  }
  return undefined;
}

export function responsiveSides(value: Partial<Record<Viewport, StyleSides>> | undefined, viewport: Viewport): StyleSides {
  const resolved: StyleSides = {};
  for (const candidate of VIEWPORT_CHAIN[viewport]) Object.assign(resolved, value?.[candidate]);
  return resolved;
}

export function setResponsiveValue(value: StyleValue | undefined, viewport: Viewport, next: string): StyleValue | undefined {
  const updated = { ...(value ?? {}) };
  if (next === "") delete updated[viewport];
  else updated[viewport] = next;
  return Object.keys(updated).length ? updated : undefined;
}

export function setResponsiveSides(
  value: Partial<Record<Viewport, StyleSides>> | undefined,
  viewport: Viewport,
  next: StyleSides,
): Partial<Record<Viewport, StyleSides>> | undefined {
  const updated = { ...(value ?? {}) };
  const sides = { ...(updated[viewport] ?? {}), ...next };
  for (const [side, amount] of Object.entries(sides)) if (amount === "") delete sides[side as keyof StyleSides];
  if (Object.keys(sides).length) updated[viewport] = sides;
  else delete updated[viewport];
  return Object.keys(updated).length ? updated : undefined;
}

export function styleForViewport(style: BlockStyle | undefined, viewport: Viewport): Record<string, string | number> {
  if (!style) return {};
  const css: Record<string, string | number> = {};
  for (const key of ["gap", "width", "height", "minWidth", "minHeight", "maxWidth", "maxHeight", "overflow", "display", "flexDirection", "columns", "wrap", "alignItems", "justifyContent", "color", "background", "fontFamily", "fontSize", "fontWeight", "lineHeight", "letterSpacing", "textAlign", "borderColor", "borderWidth", "borderStyle", "borderRadius", "objectFit", "aspectRatio"] as const) {
    const value = responsiveValue(style[key], viewport);
    if (value === undefined) continue;
    const cssKey = key === "background" ? "backgroundColor" : key === "wrap" ? "flexWrap" : key === "columns" ? "gridTemplateColumns" : key;
    if (key === "width" && (value === "content" || value === "wide" || value === "full")) {
      css.width = "100%";
      css.maxWidth = value === "content" ? "var(--ma-content-width)" : value === "wide" ? "var(--ma-wide-width)" : "none";
    } else {
      css[cssKey] = key === "columns" ? `repeat(${Math.max(1, Math.min(12, Number(value) || 1))}, minmax(0, 1fr))` : value;
    }
  }
  const layout = responsiveValue(style.layout, viewport);
  if (layout === "grid") css.display = "grid";
  if (layout === "stack") { css.display = "flex"; css.flexDirection = "column"; }
  if (layout === "row") { css.display = "flex"; css.flexDirection = "row"; }
  const padding = responsiveSides(style.padding, viewport);
  const margin = responsiveSides(style.margin, viewport);
  for (const side of ["top", "right", "bottom", "left"] as const) {
    if (padding[side] !== undefined) css[`padding${side[0].toUpperCase()}${side.slice(1)}`] = padding[side]!;
    if (margin[side] !== undefined) css[`margin${side[0].toUpperCase()}${side.slice(1)}`] = margin[side]!;
  }
  return css;
}

export function mergeStyles(...styles: (BlockStyle | undefined)[]): BlockStyle {
  const result: BlockStyle = {};
  for (const style of styles) {
    if (!style) continue;
    for (const [key, value] of Object.entries(style)) {
      if (key === "padding" || key === "margin") {
        const target: Partial<Record<Viewport, StyleSides>> = result[key] ?? {};
        for (const [viewport, sides] of Object.entries(value ?? {})) {
          target[viewport as Viewport] = {
            ...(target[viewport as Viewport] as StyleSides | undefined),
            ...(sides as StyleSides),
          };
        }
        result[key] = target;
      } else {
        result[key as keyof BlockStyle] = {
          ...(result[key as keyof BlockStyle] as StyleValue | undefined),
          ...(value as StyleValue),
        } as never;
      }
    }
  }
  return result;
}

export function effectiveStyle(project: Project, type: WidgetType | undefined, root?: BlockStyle, local?: BlockStyle): BlockStyle {
  return mergeStyles(type ? project.design?.defaults?.[type] : undefined, root, local);
}

export function spacingPresets(project: Project): string[] {
  return designOf(project).spacingScale;
}
