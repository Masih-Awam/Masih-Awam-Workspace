import type { DesignTokensElement, ModelElement, UiComponentElement } from "./model";
import type { Project, ProjectKind } from "./project";

/** The colors a widget can name, as `bg-primary` or `text-muted-foreground`. A Design System gives each one a value. */
export const STUDIO_COLORS = [
  "background", "foreground", "card", "card-foreground", "popover", "popover-foreground", "primary", "primary-foreground",
  "secondary", "secondary-foreground", "muted", "muted-foreground", "accent", "accent-foreground", "destructive", "destructive-foreground", "border",
  "input", "ring", "success", "warning",
] as const;

/** What a new Design System starts with: the shadcn/ui Neutral light palette. */
export const DEFAULT_COLORS: Readonly<Record<string, string>> = {
  background: "#ffffff",
  foreground: "#09090b",
  card: "#ffffff",
  "card-foreground": "#09090b",
  popover: "#ffffff",
  "popover-foreground": "#09090b",
  primary: "#18181b",
  "primary-foreground": "#fafafa",
  secondary: "#f4f4f5",
  "secondary-foreground": "#18181b",
  muted: "#f4f4f5",
  "muted-foreground": "#71717a",
  accent: "#f4f4f5",
  "accent-foreground": "#18181b",
  destructive: "#ef4444",
  "destructive-foreground": "#fafafa",
  border: "#e4e4e7",
  input: "#e4e4e7",
  ring: "#18181b",
  success: "#15803d",
  warning: "#b45309",
};

/**
 * What dark mode is when a Design System sets no dark colors. `success` and `warning` are not here: they keep their light
 * values in dark mode unless the Design System sets them.
 */
export const DEFAULT_DARK_COLORS: Readonly<Record<string, string>> = {
  background: "#09090b",
  foreground: "#fafafa",
  card: "#09090b",
  "card-foreground": "#fafafa",
  popover: "#09090b",
  "popover-foreground": "#fafafa",
  primary: "#fafafa",
  "primary-foreground": "#18181b",
  secondary: "#27272a",
  "secondary-foreground": "#fafafa",
  muted: "#27272a",
  "muted-foreground": "#a1a1aa",
  accent: "#27272a",
  "accent-foreground": "#fafafa",
  destructive: "#7f1d1d",
  "destructive-foreground": "#fafafa",
  border: "#27272a",
  input: "#27272a",
  ring: "#d4d4d8",
};

/** The five structural tokens besides the style name, in the order they are written, with the CSS variable each one sets. */
export const STRUCTURAL_TOKENS = [
  { key: "borderWidth", variable: "--ds-border-width" },
  { key: "shadowCard", variable: "--ds-shadow-card" },
  { key: "shadowControl", variable: "--ds-shadow-control" },
  { key: "backdropBlur", variable: "--ds-backdrop-blur" },
  { key: "density", variable: "--ds-density" },
] as const;

export type StructuralKey = (typeof STRUCTURAL_TOKENS)[number]["key"];

// What a length or a shadow may be made of: numbers, units, colors, functions and separators. No braces, semicolons, quotes,
// at-signs or backslashes, so a value cannot close the rule it is written into.
const CSS_VALUE = /^[a-z0-9#%.,()\s/+*-]{1,200}$/i;
const CSS_FORBIDDEN = /url\s*\(|expression\s*\(|\/\*|\*\//i;

/** A structural value that is safe to write into CSS, trimmed, or null when it is empty or not safe. */
export function safeStructuralValue(key: StructuralKey, raw: string | undefined): string | null {
  const value = raw?.trim() ?? "";
  if (value === "") return null;
  if (key === "density") {
    const n = Number(value);
    return /^\d+(\.\d+)?$/.test(value) && n >= 0.5 && n <= 2 ? String(n) : null;
  }
  if (!CSS_VALUE.test(value) || CSS_FORBIDDEN.test(value)) return null;
  return value;
}

/** The style name as `data-style` carries it, or null when it is empty or not made of lowercase letters, digits and dashes. */
export function safeStylePreset(raw: string | undefined): string | null {
  const value = raw?.trim() ?? "";
  return /^[a-z0-9][a-z0-9-]{0,39}$/.test(value) ? value : null;
}

/** The structural variables a Design System sets, by CSS variable name. Only the ones it sets, and only safe values. */
export function structuralVariables(tokens: Partial<Pick<DesignTokensElement, StructuralKey>> | undefined): Record<string, string> {
  const out: Record<string, string> = {};
  if (!tokens) return out;
  for (const { key, variable } of STRUCTURAL_TOKENS) {
    const value = safeStructuralValue(key, tokens[key]);
    if (value !== null) out[variable] = value;
  }
  return out;
}

/**
 * The rules that make the `data-slot` hooks follow the structural variables. A rule is written only for a token the
 * Design System sets, so one that sets none produces no CSS at all. They are not in a layer, so they win over the
 * utility classes a component carries, which is what lets one set of components be drawn in different styles.
 */
export function structuralCss(tokens: Partial<Pick<DesignTokensElement, StructuralKey>> | undefined): string {
  const set = structuralVariables(tokens);
  const has = (variable: string) => variable in set;
  const rules: string[] = [];
  const rule = (selector: string, declarations: string[]) => {
    if (declarations.length > 0) rules.push(`${selector} {\n${declarations.map((d) => `  ${d}\n`).join("")}}`);
  };
  if (has("--ds-border-width")) rule('[data-slot="card"], [data-slot="button"], [data-slot="input"], [data-slot="table"], [data-slot="badge"]', ["border-width: var(--ds-border-width);"]);
  if (has("--ds-shadow-card")) rule('[data-slot="card"]', ["box-shadow: var(--ds-shadow-card);"]);
  if (has("--ds-shadow-control")) rule('[data-slot="button"], [data-slot="input"]', ["box-shadow: var(--ds-shadow-control);"]);
  if (has("--ds-backdrop-blur")) {
    rule('[data-slot="card"], [data-slot="sidebar"], [data-slot="nav"]', ["-webkit-backdrop-filter: blur(var(--ds-backdrop-blur));", "backdrop-filter: blur(var(--ds-backdrop-blur));"]);
  }
  if (has("--ds-density")) {
    rule('[data-slot="input"]:not(textarea), [data-slot="button"]:not(:has(> svg:only-child))', ["height: calc(2.25rem * var(--ds-density));"]);
    rule('[data-slot="table"] :is(th, td)', ["padding-block: calc(0.5rem * var(--ds-density));"]);
  }
  return rules.length > 0 ? `/* Structural tokens (Design Tokens): the data-slot hooks. */\n${rules.join("\n")}\n` : "";
}

/** The mode a page is drawn in: the Design System's starting mode, light unless it says dark. */
export function startingMode(tokens: Pick<DesignTokensElement, "defaultMode"> | undefined): "light" | "dark" {
  return tokens?.defaultMode === "dark" ? "dark" : "light";
}

/** The colors a brand color is made of: if the Design System changed them from the neutral ones, dark mode keeps them. */
const BRAND_COLORS = ["primary", "primary-foreground", "ring"] as const;

/**
 * The dark colors of a Design System, by name: the neutral dark ones, with a custom brand primary (and its foreground and
 * ring) carried over from the light colors so dark mode does not turn the brand color back into white, and then what the
 * Design System sets for dark mode itself. The same rule the generated app's CSS follows.
 */
export function darkPalette(tokens: Pick<DesignTokensElement, "colors" | "darkColors">): Record<string, string> {
  const dark: Record<string, string> = { ...DEFAULT_DARK_COLORS };
  for (const name of BRAND_COLORS) {
    const value = tokens.colors[name]?.trim();
    if (value && value.toLowerCase() !== DEFAULT_COLORS[name]) dark[name] = tokens.colors[name]!;
  }
  // Only the colors a class can name, like the generated app's CSS.
  for (const name of STUDIO_COLORS) {
    const value = tokens.darkColors?.[name];
    if (value !== undefined && value.trim() !== "") dark[name] = value;
  }
  return dark;
}

export function buildDesignTokens(id: string, name: string): DesignTokensElement {
  return {
    id,
    name,
    kind: "designTokens",
    colors: { ...DEFAULT_COLORS },
    fonts: { sans: "Inter, ui-sans-serif, system-ui, sans-serif", serif: "ui-serif, Georgia, serif", mono: "JetBrains Mono, ui-monospace, Menlo, monospace" },
    radius: "0.5rem",
    contentWidth: "720px",
    wideWidth: "1200px",
  };
}

/** Only a Design System can be used, and only by a project that has screens. */
export function canImportDesignSystem(source: ProjectKind, target: ProjectKind): boolean {
  return source === "design" && (target === "frontend" || target === "fullstack");
}

/** The Design System a project uses, when it still exists and may be used. */
export function designSystemOf(project: Project, projects: readonly Project[]): Project | undefined {
  const system = project.designSystemId ? projects.find((entry) => entry.id === project.designSystemId) : undefined;
  return system && system.id !== project.id && canImportDesignSystem(system.kind, project.kind) ? system : undefined;
}

export const tokensOf = (system: Project | undefined): DesignTokensElement | undefined =>
  system?.elements.find((element): element is DesignTokensElement => element.kind === "designTokens");

const componentsIn = (elements: readonly ModelElement[]): UiComponentElement[] => elements.filter((element): element is UiComponentElement => element.kind === "uiComponent");

/**
 * The project as its screens see it: its elements, and the UI Components of its Design System as if they were its
 * own. For reading only, so a use of a component of the system finds it. Nothing made from this is saved.
 */
export function withDesignSystem(project: Project, projects: readonly Project[]): Project {
  const system = designSystemOf(project, projects);
  return system ? { ...project, elements: [...project.elements, ...componentsIn(system.elements)] } : project;
}

/**
 * The CSS variables a page of the project is drawn with, so that its colors, fonts, corners and widths are the Design
 * System's. They are set on the page itself, so nothing of the studio around it changes.
 */
export function pageVariables(tokens: DesignTokensElement | undefined, mode: "light" | "dark" = "light"): Record<string, string> {
  if (!tokens) return {};
  const colors = mode === "dark" ? { ...tokens.colors, ...darkPalette(tokens) } : tokens.colors;
  return {
    ...Object.fromEntries(Object.entries(colors).map(([name, value]) => [`--${name}`, value])),
    ...structuralVariables(tokens),
    "--ds-radius": tokens.radius,
    "--ds-font-sans": tokens.fonts.sans,
    "--ds-font-serif": tokens.fonts.serif,
    "--ds-font-mono": tokens.fonts.mono,
    "--ma-content-width": tokens.contentWidth,
    "--ma-wide-width": tokens.wideWidth,
  };
}
