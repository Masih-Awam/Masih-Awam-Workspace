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

function formatCssRule(selector: string, declarations: readonly string[]): string {
  return `${selector} {\n${declarations.map((d) => `  ${d}\n`).join("")}}`;
}

const STYLE_SIGNATURE_RULES: Readonly<Record<string, readonly (readonly [string, readonly string[]])[]>> = {
  fluent: [
    ['[data-style="fluent"] :is([data-slot="button"], [data-slot="input"], [data-slot="select-trigger"], [data-slot="tabs-trigger"], [data-slot="checkbox"], [data-slot="switch"], [data-slot="radio-item"])', ["transition-duration: 150ms;", "transition-timing-function: cubic-bezier(0.33, 0, 0.67, 1);"]],
    ['[data-style="fluent"] :is([data-slot="input"], [data-slot="select-trigger"], [data-slot="input-group"])', ["border-radius: 0.25rem;", "border-bottom-color: color-mix(in srgb, var(--foreground) 38%, transparent);"]],
    ['[data-style="fluent"] :is([data-slot="input"], [data-slot="select-trigger"]):focus-visible', ["border-top-color: var(--input);", "border-left-color: var(--input);", "border-right-color: var(--input);", "border-bottom-width: 2px;", "border-bottom-color: var(--primary);", "box-shadow: none;", "outline: none;"]],
    ['[data-style="fluent"] :is([data-slot="card"], [data-slot="tabs-content"], [data-slot="table-wrapper"], [data-slot="empty"])', ["border-radius: 0.5rem;", "box-shadow: 0 2px 4px rgb(0 0 0 / 0.06), 0 0 2px rgb(0 0 0 / 0.05);"]],
    ['[data-style="fluent"] [data-slot="tabs-list"]', ["background-color: transparent;", "border-bottom: 1px solid var(--border);", "border-radius: 0px;", "padding: 0px;"]],
    ['[data-style="fluent"] [data-slot="tabs-trigger"]', ["border-radius: 0px;", "border-bottom: 2px solid transparent;"]],
    ['[data-style="fluent"] [data-slot="tabs-trigger"][data-state="active"]', ["background-color: transparent;", "box-shadow: none;", "border-bottom-color: var(--primary);", "color: var(--foreground);"]],
    ['[data-style="fluent"] [data-slot="tabs-trigger"][data-state="inactive"]:hover', ["background-color: color-mix(in srgb, var(--foreground) 4%, transparent);"]],
    ['[data-style="fluent"] [data-slot="badge"]', ["border-radius: 9999px;"]],
    ['[data-style="fluent"] [data-slot="button"]', ["border-radius: 0.25rem;", "border-bottom-color: color-mix(in srgb, var(--foreground) 20%, transparent);"]],
    ['[data-style="fluent"] [data-slot="button"]:is([data-variant="ghost"], [data-variant="link"])', ["border-width: 0px;", "border-color: transparent;", "box-shadow: none;"]],
    ['[data-style="fluent"] [data-slot="button"]:not([data-variant="ghost"]):not([data-variant="link"]):hover', ["filter: brightness(0.97);"]],
    ['[data-style="fluent"] [data-slot="button"]:active', ["transform: scale(0.98);"]],
    ['[data-style="fluent"] :is([data-slot="button"], [data-slot="tabs-trigger"], [data-slot="checkbox"], [data-slot="switch"], [data-slot="radio-item"], [data-slot="slider"]):focus-visible', ["outline: 2px solid var(--foreground);", "outline-offset: 2px;", "box-shadow: none;"]],
    ['[data-style="fluent"] :is([data-slot="popover"], [data-slot="dialog"])', ["border-radius: 0.5rem;", "background-color: color-mix(in srgb, var(--popover) 86%, transparent);", "-webkit-backdrop-filter: blur(20px) saturate(1.25);", "backdrop-filter: blur(20px) saturate(1.25);", "box-shadow: 0 8px 16px rgb(0 0 0 / 0.14), 0 0 2px rgb(0 0 0 / 0.12);"]],
    ['[data-style="fluent"] [data-slot="table"] tbody tr:hover', ["background-color: color-mix(in srgb, var(--foreground) 4%, transparent);"]],
    ['[data-style="fluent"] [data-slot="checkbox"]', ["border-radius: 0.1875rem;", "border-color: color-mix(in srgb, var(--foreground) 45%, transparent);"]],
    ['[data-style="fluent"] [data-slot="switch"][data-state="unchecked"]', ["border: 1px solid color-mix(in srgb, var(--foreground) 50%, transparent);", "background-color: transparent;"]],
    ['[data-style="fluent"] :is([data-slot="sidebar"], [data-slot="nav"])', ["background-color: color-mix(in srgb, var(--muted) 65%, var(--background));"]],
    ['[data-style="fluent"] [data-slot="slider-track"]', ["height: 0.25rem;"]],
    ['[data-style="fluent"] [data-slot="slider-thumb"]', ["border-width: 2px;", "box-shadow: 0 1px 3px rgb(0 0 0 / 0.16);"]],
    ['[data-style="fluent"] [data-slot="progress"]', ["height: 0.25rem;"]],
  ],
  material: [
    ['[data-style="material"] :is([data-slot="button"], [data-slot="card"], [data-slot="input"], [data-slot="select-trigger"], [data-slot="tabs-trigger"], [data-slot="checkbox"], [data-slot="switch"], [data-slot="radio-item"])', ["transition-duration: 200ms;", "transition-timing-function: cubic-bezier(0.2, 0, 0, 1);"]],
    ['[data-style="material"] :is([data-slot="button"], [data-slot="badge"])', ["border-radius: 9999px;"]],
    ['[data-style="material"] [data-slot="button"]:is([data-variant="ghost"], [data-variant="link"])', ["border-width: 0px;", "border-color: transparent;", "box-shadow: none;"]],
    ['[data-style="material"] [data-slot="button"]:not([data-variant="ghost"]):not([data-variant="link"]):hover', ["box-shadow: 0 2px 6px 2px rgb(0 0 0 / 0.12), 0 1px 2px rgb(0 0 0 / 0.18);", "filter: brightness(0.96);"]],
    ['[data-style="material"] [data-slot="button"]:active', ["border-radius: 0.75rem;", "transform: scale(0.98);"]],
    ['[data-style="material"] :is([data-slot="input"], [data-slot="select-trigger"], [data-slot="input-group"])', ["border-radius: 0.5rem;"]],
    ['[data-style="material"] :is([data-slot="input"], [data-slot="select-trigger"]):focus-visible', ["border-width: 2px;", "border-color: var(--primary);", "box-shadow: none;", "outline: none;"]],
    ['[data-style="material"] :is([data-slot="card"], [data-slot="tabs-content"], [data-slot="table-wrapper"], [data-slot="code-block"], [data-slot="empty"], [data-slot="item"], [data-slot="attachment"], [data-slot="bubble"], [data-slot="trace"])', ["border-width: 0px;", "border-radius: 1rem;", "background-color: color-mix(in srgb, var(--primary) 5%, var(--card));"]],
    ['[data-style="material"] :is([data-slot="popover"], [data-slot="dialog"])', ["border-width: 0px;", "border-radius: 1.75rem;", "background-color: color-mix(in srgb, var(--primary) 7%, var(--popover));", "box-shadow: 0 6px 20px 4px rgb(0 0 0 / 0.12), 0 2px 6px rgb(0 0 0 / 0.16);"]],
    ['[data-style="material"] [data-slot="tabs-list"]', ["background-color: transparent;", "border-bottom: 1px solid var(--border);", "border-radius: 0px;", "padding: 0px;"]],
    ['[data-style="material"] [data-slot="tabs-trigger"]', ["border-radius: 0px;", "border-bottom: 3px solid transparent;"]],
    ['[data-style="material"] [data-slot="tabs-trigger"][data-state="active"]', ["background-color: transparent;", "box-shadow: none;", "border-bottom-color: var(--primary);", "color: var(--primary);"]],
    ['[data-style="material"] :is([data-slot="button"], [data-slot="checkbox"], [data-slot="switch"], [data-slot="radio-item"], [data-slot="slider"]):focus-visible', ["outline: 3px solid color-mix(in srgb, var(--primary) 35%, transparent);", "outline-offset: 2px;"]],
    ['[data-style="material"] [data-slot="checkbox"]', ["border-radius: 0.125rem;", "border-width: 2px;"]],
    ['[data-style="material"] [data-slot="switch"][data-state="unchecked"]', ["border-width: 2px;", "border-color: color-mix(in srgb, var(--foreground) 45%, transparent);"]],
    ['[data-style="material"] [data-slot="slider-track"]', ["height: 0.375rem;"]],
    ['[data-style="material"] [data-slot="slider-thumb"]', ["box-shadow: 0 2px 4px rgb(0 0 0 / 0.2);"]],
    ['[data-style="material"] [data-slot="progress"]', ["height: 0.25rem;"]],
  ],
  apple: [
    ['[data-style="apple"] :is([data-slot="button"], [data-slot="card"], [data-slot="input"], [data-slot="select-trigger"], [data-slot="tabs-trigger"], [data-slot="switch"])', ["transition-duration: 220ms;", "transition-timing-function: cubic-bezier(0.34, 1.56, 0.64, 1);"]],
    ['[data-style="apple"] :is([data-slot="card"], [data-slot="tabs-content"], [data-slot="table-wrapper"], [data-slot="code-block"], [data-slot="empty"], [data-slot="item"], [data-slot="attachment"], [data-slot="bubble"], [data-slot="trace"], [data-slot="sidebar"], [data-slot="nav"], [data-slot="popover"], [data-slot="dialog"])', ["border-radius: 1rem;", "background-color: color-mix(in srgb, var(--card) 78%, transparent);", "-webkit-backdrop-filter: blur(20px) saturate(1.8);", "backdrop-filter: blur(20px) saturate(1.8);", "box-shadow: inset 0 1px 0 color-mix(in srgb, #ffffff 35%, transparent), 0 8px 28px rgb(0 0 0 / 0.1);"]],
    ['[data-style="apple"] :is([data-slot="input"], [data-slot="select-trigger"], [data-slot="input-group"])', ["border-radius: 0.625rem;", "background-color: color-mix(in srgb, var(--muted) 72%, transparent);", "border-color: transparent;"]],
    ['[data-style="apple"] [data-slot="button"]', ["border-radius: 0.625rem;"]],
    ['[data-style="apple"] [data-slot="button"]:is([data-variant="ghost"], [data-variant="link"])', ["border-width: 0px;", "border-color: transparent;", "box-shadow: none;"]],
    ['[data-style="apple"] [data-slot="button"]:active', ["transform: scale(0.96);"]],
    ['[data-style="apple"] :is([data-slot="button"], [data-slot="input"], [data-slot="select-trigger"], [data-slot="checkbox"], [data-slot="switch"], [data-slot="radio-item"], [data-slot="slider"]):focus-visible', ["outline: none;", "box-shadow: 0 0 0 3.5px color-mix(in srgb, var(--primary) 42%, transparent);"]],
    ['[data-style="apple"] [data-slot="progress"]', ["height: 0.375rem;"]],
    ['[data-style="apple"] [data-slot="tabs-list"]', ["background-color: color-mix(in srgb, var(--muted) 72%, transparent);", "border-radius: 0.625rem;", "padding: 0.1875rem;", "border-bottom: 0px;"]],
    ['[data-style="apple"] [data-slot="tabs-trigger"]', ["border-radius: 0.5rem;", "border-bottom: 0px;"]],
    ['[data-style="apple"] [data-slot="tabs-trigger"][data-state="active"]', ["background-color: var(--background);", "color: var(--foreground);", "box-shadow: 0 1px 3px rgb(0 0 0 / 0.12), 0 0 1px rgb(0 0 0 / 0.06);"]],
    ['[data-style="apple"] [data-slot="badge"]', ["border-radius: 9999px;"]],
    ['[data-style="apple"] [data-slot="checkbox"]', ["border-radius: 0.3125rem;"]],
    ['[data-style="apple"] [data-slot="slider-track"]', ["height: 0.25rem;"]],
    ['[data-style="apple"] [data-slot="slider-thumb"]', ["background-color: #ffffff;", "border-color: color-mix(in srgb, #000000 12%, transparent);", "box-shadow: 0 2px 6px rgb(0 0 0 / 0.22);"]],
  ],
  linear: [
    ['[data-style="linear"] :is([data-slot="button"], [data-slot="input"], [data-slot="select-trigger"], [data-slot="card"], [data-slot="tabs-trigger"])', ["transition-duration: 120ms;", "transition-timing-function: cubic-bezier(0.16, 1, 0.3, 1);"]],
    ['[data-style="linear"] :is([data-slot="card"], [data-slot="tabs-content"], [data-slot="table-wrapper"], [data-slot="code-block"], [data-slot="empty"], [data-slot="item"], [data-slot="attachment"], [data-slot="bubble"], [data-slot="trace"], [data-slot="popover"], [data-slot="dialog"])', ["border-radius: 0.5rem;", "box-shadow: inset 0 1px 0 color-mix(in srgb, var(--foreground) 9%, transparent);"]],
    ['[data-style="linear"] :is([data-slot="button"], [data-slot="input"], [data-slot="select-trigger"], [data-slot="input-group"])', ["border-radius: 0.375rem;", "box-shadow: none;"]],
    ['[data-style="linear"] [data-slot="button"]:is([data-variant="ghost"], [data-variant="link"])', ["border-width: 0px;", "border-color: transparent;", "box-shadow: none;"]],
    ['[data-style="linear"] :is([data-slot="button"][data-variant="outline"], [data-slot="input"], [data-slot="select-trigger"], [data-slot="input-group"]):hover', ["border-color: color-mix(in srgb, var(--foreground) 28%, transparent);"]],
    ['[data-style="linear"] [data-slot="button"]:active', ["transform: scale(0.985);"]],
    ['[data-style="linear"] :is([data-slot="button"], [data-slot="input"], [data-slot="select-trigger"], [data-slot="input-group"]):focus-visible', ["outline: 1.5px solid var(--primary);", "outline-offset: 1px;", "box-shadow: none;"]],
    ['[data-style="linear"] [data-slot="tabs-list"]', ["background-color: transparent;", "border-bottom: 1px solid var(--border);", "border-radius: 0px;", "padding: 0px 0px 0.25rem 0px;", "gap: 0.25rem;"]],
    ['[data-style="linear"] [data-slot="tabs-trigger"]', ["border-radius: 0.375rem;", "border: 1px solid transparent;"]],
    ['[data-style="linear"] [data-slot="tabs-trigger"][data-state="active"]', ["background-color: color-mix(in srgb, var(--foreground) 8%, transparent);", "border-color: var(--border);", "color: var(--foreground);", "box-shadow: none;"]],
    ['[data-style="linear"] :is([data-slot="badge"], [data-slot="checkbox"])', ["border-radius: 0.25rem;"]],
    ['[data-style="linear"] [data-slot="slider-track"]', ["height: 0.1875rem;"]],
    ['[data-style="linear"] [data-slot="slider-thumb"]', ["box-shadow: none;"]],
  ],
  brutalist: [
    ['[data-style="brutalist"] :is([data-slot="button"], [data-slot="card"], [data-slot="input"], [data-slot="select-trigger"], [data-slot="tabs-trigger"])', ["transition-duration: 50ms;", "transition-timing-function: linear;"]],
    ['[data-style="brutalist"] :is([data-slot="card"], [data-slot="tabs-content"], [data-slot="table-wrapper"], [data-slot="code-block"], [data-slot="empty"], [data-slot="item"], [data-slot="attachment"], [data-slot="bubble"], [data-slot="trace"], [data-slot="button"], [data-slot="input"], [data-slot="select-trigger"], [data-slot="input-group"], [data-slot="table"], [data-slot="badge"], [data-slot="kbd"], [data-slot="progress"], [data-slot="popover"], [data-slot="dialog"], [data-slot="checkbox"], [data-slot="radio-item"], [data-slot="avatar"], [data-slot="skeleton"])', ["border-color: var(--foreground);", "border-radius: 0px;"]],
    ['[data-style="brutalist"] :is([data-slot="card"], [data-slot="tabs-content"], [data-slot="table-wrapper"], [data-slot="code-block"], [data-slot="empty"])', ["border-width: 2px;", "box-shadow: 4px 4px 0px var(--foreground);"]],
    ['[data-style="brutalist"] :is([data-slot="input"], [data-slot="select-trigger"], [data-slot="input-group"], [data-slot="badge"])', ["border-width: 2px;"]],
    ['[data-style="brutalist"] :is([data-slot="popover"], [data-slot="dialog"])', ["border-width: 2px;", "box-shadow: 6px 6px 0px var(--foreground);"]],
    ['[data-style="brutalist"] [data-slot="button"]', ["border-width: 2px;", "box-shadow: 3px 3px 0px var(--foreground);", "text-transform: uppercase;", "letter-spacing: 0.04em;", "font-weight: 700;"]],
    ['[data-style="brutalist"] [data-slot="button"]:is([data-variant="ghost"], [data-variant="link"])', ["border-width: 0px;", "border-color: transparent;", "box-shadow: none;"]],
    ['[data-style="brutalist"] [data-slot="button"]:hover', ["transform: translate(-1px, -1px);", "box-shadow: 5px 5px 0px var(--foreground);"]],
    ['[data-style="brutalist"] [data-slot="button"]:is([data-variant="ghost"], [data-variant="link"]):hover', ["transform: none;", "box-shadow: none;"]],
    ['[data-style="brutalist"] [data-slot="button"]:active', ["transform: translate(3px, 3px);", "box-shadow: none;"]],
    ['[data-style="brutalist"] [data-slot="tabs-list"]', ["background-color: var(--background);", "border: 2px solid var(--foreground);", "border-radius: 0px;", "padding: 0px;"]],
    ['[data-style="brutalist"] [data-slot="tabs-trigger"]', ["border-radius: 0px;", "font-weight: 700;", "text-transform: uppercase;", "letter-spacing: 0.03em;"]],
    ['[data-style="brutalist"] [data-slot="tabs-trigger"][data-state="active"]', ["background-color: var(--foreground);", "color: var(--background);", "box-shadow: none;"]],
    ['[data-style="brutalist"] [data-slot="switch"]', ["border-radius: 0px;", "border: 2px solid var(--foreground);"]],
    ['[data-style="brutalist"] [data-slot="switch"] > span', ["border-radius: 0px;"]],
    ['[data-style="brutalist"] :is([data-slot="checkbox"], [data-slot="radio-item"])', ["border-width: 2px;"]],
    ['[data-style="brutalist"] [data-slot="badge"]', ["text-transform: uppercase;", "font-weight: 700;", "letter-spacing: 0.03em;"]],
    ['[data-style="brutalist"] [data-slot="slider-track"]', ["border-radius: 0px;", "border: 2px solid var(--foreground);"]],
    ['[data-style="brutalist"] [data-slot="slider-thumb"]', ["border-radius: 0px;", "border: 2px solid var(--foreground);", "box-shadow: 2px 2px 0px var(--foreground);"]],
    ['[data-style="brutalist"] :is([data-slot="button"], [data-slot="input"], [data-slot="select-trigger"], [data-slot="checkbox"], [data-slot="radio-item"], [data-slot="slider"]):focus-visible', ["outline: 3px solid var(--primary);", "outline-offset: 2px;", "box-shadow: none;"]],
  ],
  avalonia: [
    ['[data-style="avalonia"] :is([data-slot="button"], [data-slot="card"], [data-slot="input"], [data-slot="select-trigger"], [data-slot="tabs-trigger"], [data-slot="checkbox"], [data-slot="switch"], [data-slot="radio-item"])', ["transition-duration: 160ms;", "transition-timing-function: cubic-bezier(0.2, 0.8, 0.2, 1);"]],
    ['[data-style="avalonia"] :is([data-slot="card"], [data-slot="tabs-content"], [data-slot="table-wrapper"], [data-slot="code-block"], [data-slot="empty"], [data-slot="item"], [data-slot="attachment"], [data-slot="bubble"], [data-slot="trace"])', ["border-radius: 0.75rem;", "border-color: color-mix(in srgb, var(--primary) 16%, var(--border));", "box-shadow: inset 0 1px 0 color-mix(in srgb, #ffffff 14%, transparent), 0 8px 24px -6px color-mix(in srgb, var(--primary) 14%, rgb(0 0 0 / 0.14));"]],
    ['[data-style="avalonia"] :is([data-slot="popover"], [data-slot="dialog"])', ["border-radius: 0.875rem;", "border-color: color-mix(in srgb, var(--primary) 22%, var(--border));", "background-color: color-mix(in srgb, var(--popover) 90%, transparent);", "-webkit-backdrop-filter: blur(18px) saturate(1.4);", "backdrop-filter: blur(18px) saturate(1.4);", "box-shadow: 0 16px 40px -8px color-mix(in srgb, var(--primary) 18%, rgb(0 0 0 / 0.22));"]],
    ['[data-style="avalonia"] :is([data-slot="input"], [data-slot="select-trigger"], [data-slot="input-group"])', ["border-radius: 0.5rem;", "background-color: color-mix(in srgb, var(--muted) 45%, var(--background));"]],
    ['[data-style="avalonia"] :is([data-slot="input"], [data-slot="select-trigger"]):focus-visible', ["border-color: var(--primary);", "box-shadow: 0 0 0 3px color-mix(in srgb, var(--primary) 24%, transparent);", "outline: none;"]],
    ['[data-style="avalonia"] [data-slot="button"]', ["border-radius: 0.5rem;"]],
    ['[data-style="avalonia"] [data-slot="button"]:is([data-variant="default"], [data-variant="primary"]):hover', ["box-shadow: 0 4px 16px -2px color-mix(in srgb, var(--primary) 45%, transparent);"]],
    ['[data-style="avalonia"] [data-slot="button"]:is([data-variant="ghost"], [data-variant="link"])', ["border-width: 0px;", "border-color: transparent;", "box-shadow: none;"]],
    ['[data-style="avalonia"] [data-slot="button"]:active', ["transform: scale(0.98);"]],
    ['[data-style="avalonia"] [data-slot="tabs-list"]', ["background-color: color-mix(in srgb, var(--muted) 55%, transparent);", "border-radius: 0.5rem;", "padding: 0.25rem;", "border-bottom: 0px;"]],
    ['[data-style="avalonia"] [data-slot="tabs-trigger"]', ["border-radius: 0.375rem;", "border: 1px solid transparent;"]],
    ['[data-style="avalonia"] [data-slot="tabs-trigger"][data-state="active"]', ["background-color: color-mix(in srgb, var(--primary) 14%, var(--background));", "border-color: color-mix(in srgb, var(--primary) 30%, transparent);", "color: var(--primary);", "box-shadow: none;"]],
    ['[data-style="avalonia"] [data-slot="badge"]', ["border-radius: 9999px;"]],
    ['[data-style="avalonia"] [data-slot="checkbox"]', ["border-radius: 0.3125rem;"]],
    ['[data-style="avalonia"] [data-slot="switch"][data-state="checked"]', ["box-shadow: 0 0 12px color-mix(in srgb, var(--primary) 45%, transparent);"]],
    ['[data-style="avalonia"] :is([data-slot="button"], [data-slot="tabs-trigger"], [data-slot="checkbox"], [data-slot="switch"], [data-slot="radio-item"], [data-slot="slider"]):focus-visible', ["outline: 2px solid var(--primary);", "outline-offset: 2px;", "box-shadow: none;"]],
    ['[data-style="avalonia"] [data-slot="button"][data-variant="outline"]:hover', ["border-color: color-mix(in srgb, var(--primary) 45%, var(--border));"]],
    ['[data-style="avalonia"] [data-slot="table"] tbody tr:hover', ["background-color: color-mix(in srgb, var(--primary) 6%, transparent);"]],
    ['[data-style="avalonia"] [data-slot="slider-track"]', ["height: 0.25rem;"]],
    ['[data-style="avalonia"] [data-slot="slider-thumb"]', ["box-shadow: 0 0 0 2px color-mix(in srgb, var(--primary) 28%, transparent);"]],
    ['[data-style="avalonia"] [data-slot="progress"]', ["height: 0.3125rem;"]],
  ],
};

/**
 * Per-style `[data-style="<preset>"]` CSS signature rules for the 5 non-default styles, or empty string for `shadcn`
 * or unknown/empty presets.
 */
export function stylePresetCss(rawPreset: string | undefined): string {
  const preset = safeStylePreset(rawPreset);
  if (!preset) return "";
  const entries = STYLE_SIGNATURE_RULES[preset];
  if (!entries || entries.length === 0) return "";
  return entries.map(([selector, declarations]) => formatCssRule(selector, declarations)).join("\n");
}

function structuralRuleEntries(tokens: Partial<Pick<DesignTokensElement, StructuralKey | "stylePreset">> | undefined): Array<[string, string[]]> {
  const set = structuralVariables(tokens);
  const has = (variable: string) => variable in set;
  const entries: Array<[string, string[]]> = [];
  if (has("--ds-border-width")) {
    entries.push(['[data-slot="card"], [data-slot="button"], [data-slot="input"], [data-slot="table"], [data-slot="badge"]', ["border-width: var(--ds-border-width);"]]);
  }
  if (has("--ds-shadow-card")) entries.push(['[data-slot="card"]', ["box-shadow: var(--ds-shadow-card);"]]);
  if (has("--ds-shadow-control")) entries.push(['[data-slot="button"], [data-slot="input"]', ["box-shadow: var(--ds-shadow-control);"]]);
  if (has("--ds-backdrop-blur")) {
    entries.push(['[data-slot="card"], [data-slot="sidebar"], [data-slot="nav"]', ["-webkit-backdrop-filter: blur(var(--ds-backdrop-blur));", "backdrop-filter: blur(var(--ds-backdrop-blur));"]]);
  }
  if (has("--ds-density")) {
    entries.push(['[data-slot="input"]:not(textarea), [data-slot="button"]:not(:has(> svg:only-child))', ["height: calc(2.25rem * var(--ds-density));"]]);
    entries.push(['[data-slot="table"] :is(th, td)', ["padding-block: calc(0.5rem * var(--ds-density));"]]);
  }
  return entries;
}

function prefixSelector(selector: string, scopeSelector: string): string {
  const parts: string[] = [];
  let depth = 0;
  let start = 0;
  for (let i = 0; i < selector.length; i += 1) {
    const ch = selector[i];
    if (ch === "(") depth += 1;
    else if (ch === ")" && depth > 0) depth -= 1;
    else if (ch === "," && depth === 0) {
      parts.push(`${scopeSelector} ${selector.slice(start, i).trim()}`);
      start = i + 1;
    }
  }
  parts.push(`${scopeSelector} ${selector.slice(start).trim()}`);
  return parts.join(", ");
}

export const DECLARATIVE_MOTION_CSS = `/* Declarative CSS motion presets (data-motion) */
@keyframes ma-fade-up { from { opacity: 0; transform: translate3d(0, 16px, 0); } to { opacity: 1; transform: translate3d(0, 0, 0); } }
@keyframes ma-fade-in { from { opacity: 0; } to { opacity: 1; } }
@keyframes ma-scale-in { from { opacity: 0; transform: scale(0.96); } to { opacity: 1; transform: scale(1); } }
@keyframes ma-slide-left { from { opacity: 0; transform: translate3d(20px, 0, 0); } to { opacity: 1; transform: translate3d(0, 0, 0); } }
@keyframes ma-slide-right { from { opacity: 0; transform: translate3d(-20px, 0, 0); } to { opacity: 1; transform: translate3d(0, 0, 0); } }
[data-motion] { animation-duration: var(--ma-motion-duration, 420ms); animation-delay: var(--ma-motion-delay, 0ms); animation-timing-function: cubic-bezier(0.16, 1, 0.3, 1); animation-fill-mode: both; }
[data-motion][data-motion-state="pending"] { opacity: 0; animation: none !important; }
[data-motion="fade-up"][data-motion-state="pending"] { transform: translate3d(0, 16px, 0); }
[data-motion="scale-in"][data-motion-state="pending"] { transform: scale(0.96); }
[data-motion="slide-left"][data-motion-state="pending"] { transform: translate3d(20px, 0, 0); }
[data-motion="slide-right"][data-motion-state="pending"] { transform: translate3d(-20px, 0, 0); }
[data-motion="fade-up"] { animation-name: ma-fade-up; }
[data-motion="fade-in"] { animation-name: ma-fade-in; }
[data-motion="scale-in"] { animation-name: ma-scale-in; }
[data-motion="slide-left"] { animation-name: ma-slide-left; }
[data-motion="slide-right"] { animation-name: ma-slide-right; }
@media (prefers-reduced-motion: reduce) { [data-motion], [data-motion][data-motion-state="pending"] { animation: none !important; opacity: 1 !important; transform: none !important; } }`;

export const DEFAULT_MICRO_INTERACTION_CSS = `/* Default design-system-governed micro-interactions & Radix open/close animations */
@keyframes maOverlayIn { from { opacity: 0; transform: scale(0.96) translateY(-2px); } to { opacity: 1; transform: scale(1) translateY(0); } }
@keyframes maFadeIn { from { opacity: 0; } to { opacity: 1; } }
@keyframes maAccordionIn { from { opacity: 0; transform: translateY(-4px); } to { opacity: 1; transform: translateY(0); } }
@keyframes maCheckIn { from { opacity: 0; transform: scale(0.6); } to { opacity: 1; transform: scale(1); } }
[data-slot="button"] { cursor: pointer; transition: background-color 150ms ease-out, color 150ms ease-out, border-color 150ms ease-out, box-shadow 150ms ease-out, transform 120ms ease-out, opacity 150ms ease-out; }
[data-slot="button"]:active:not(:disabled) { transform: scale(0.98); }
[data-slot="button"]:is([data-variant="default"], [data-variant="primary"]):hover:not(:disabled) { background-color: color-mix(in srgb, var(--primary) 86%, var(--primary-foreground)); }
[data-slot="button"]:not([data-variant]):hover:not(:disabled) { background-color: var(--accent); color: var(--accent-foreground); }
[data-slot="button"][data-variant="destructive"]:hover:not(:disabled) { background-color: color-mix(in srgb, var(--destructive) 86%, black); }
[data-slot="button"][data-variant="outline"]:hover:not(:disabled) { border-color: color-mix(in srgb, var(--foreground) 22%, transparent); background-color: var(--accent); color: var(--accent-foreground); }
[data-slot="button"][data-variant="secondary"]:hover:not(:disabled) { background-color: color-mix(in srgb, var(--secondary) 82%, var(--foreground)); }
[data-slot="button"][data-variant="ghost"]:hover:not(:disabled) { background-color: color-mix(in srgb, var(--accent) 75%, transparent); color: var(--foreground); }
[data-slot="button"][data-variant="link"]:hover:not(:disabled) { text-decoration: underline; text-underline-offset: 4px; opacity: 0.85; }
[data-slot="button"][data-variant="link"]:active:not(:disabled) { transform: none; }
:is([data-slot="input"], [data-slot="select-trigger"]) { transition: border-color 150ms ease-out, box-shadow 150ms ease-out, background-color 150ms ease-out; }
:is([data-slot="input"], [data-slot="select-trigger"]):hover:not(:disabled) { border-color: color-mix(in srgb, var(--foreground) 30%, transparent); }
:is([data-slot="input"], [data-slot="select-trigger"]):focus-visible { border-color: var(--ring); box-shadow: 0 0 0 3px color-mix(in srgb, var(--ring) 25%, transparent); }
:is([data-slot="checkbox"], [data-slot="radio-item"], [data-slot="switch"]) { transition: background-color 150ms ease-out, border-color 150ms ease-out, transform 120ms ease-out; }
:is([data-slot="checkbox"], [data-slot="radio-item"], [data-slot="switch"]):hover:not(:disabled) { border-color: color-mix(in srgb, var(--primary) 65%, transparent); }
:is([data-slot="checkbox"], [data-slot="radio-item"], [data-slot="switch"]):active:not(:disabled) { transform: scale(0.94); }
:is([data-slot="checkbox"], [data-slot="radio-item"])[data-state="checked"] > * { animation: maCheckIn 140ms cubic-bezier(0.16, 1, 0.3, 1); }
[data-slot="tabs-trigger"] { transition: color 150ms ease-out, background-color 150ms ease-out, border-color 150ms ease-out, box-shadow 150ms ease-out; }
[data-slot="tabs-trigger"][data-state="inactive"]:hover:not(:disabled) { color: var(--foreground); }
[data-slot="card"] { transition: border-color 160ms ease-out, box-shadow 160ms ease-out, background-color 160ms ease-out, transform 160ms ease-out; }
[data-slot="card"][data-interactive="true"] { cursor: pointer; }
[data-slot="card"][data-interactive="true"]:hover { border-color: color-mix(in srgb, var(--foreground) 24%, transparent); box-shadow: 0 8px 24px -8px rgb(0 0 0 / 0.18); transform: translateY(-2px); }
[data-slot="card"][data-interactive="true"]:active { transform: translateY(0) scale(0.99); }
[data-slot="card"][data-interactive="true"]:focus-visible { outline: 2px solid var(--ring); outline-offset: 2px; }
[data-slot="table"] tbody tr { transition: background-color 120ms ease-out; }
[data-slot="table"] tbody tr:hover { background-color: color-mix(in srgb, var(--muted) 55%, transparent); }
:is([data-slot="dialog"], [data-slot="popover"])[data-state="open"] { animation: maOverlayIn 160ms cubic-bezier(0.16, 1, 0.3, 1); }
[data-slot="dialog-overlay"][data-state="open"] { animation: maFadeIn 150ms ease-out; }
:is([data-slot="accordion-content"], [data-slot="collapsible-content"])[data-state="open"] { animation: maAccordionIn 180ms ease-out; }
@media (prefers-reduced-motion: reduce) {
  [data-slot="button"], [data-slot="input"], [data-slot="select-trigger"], [data-slot="checkbox"], [data-slot="radio-item"], [data-slot="switch"], [data-slot="tabs-trigger"], [data-slot="card"], [data-slot="table"] tbody tr { transition: none !important; }
  :is([data-slot="dialog"], [data-slot="popover"], [data-slot="dialog-overlay"], [data-slot="accordion-content"], [data-slot="collapsible-content"])[data-state="open"], :is([data-slot="checkbox"], [data-slot="radio-item"])[data-state="checked"] > * { animation: none !important; }
}`;

/** Scopes `DEFAULT_MICRO_INTERACTION_CSS` under `scopeSelector` so inline previews match Studio Canvas without leaking to outer chrome. */
export function scopedMicroInteractionCss(scopeSelector: string): string {
  return DEFAULT_MICRO_INTERACTION_CSS
    .split("\n")
    .map((line) => {
      if (line.startsWith("[data-slot=") || line.startsWith(":is([data-slot=")) {
        return `${scopeSelector} ${line}`;
      }
      if (line.startsWith("  [data-slot=") || line.startsWith("  :is([data-slot=")) {
        return `  ${scopeSelector} ${line.slice(2)}`;
      }
      return line;
    })
    .join("\n");
}

/**
 * The rules that make the `data-slot` hooks follow the structural variables. A rule is written only for a token the
 * Design System sets, so one that sets none produces no CSS at all. They are not in a layer, so they win over the
 * utility classes a component carries, which is what lets one set of components be drawn in different styles.
 */
export function structuralCss(tokens: Partial<Pick<DesignTokensElement, StructuralKey | "stylePreset">> | undefined): string {
  const rules = structuralRuleEntries(tokens).map(([selector, declarations]) => formatCssRule(selector, declarations));
  const presetCss = stylePresetCss(tokens?.stylePreset);
  if (presetCss) rules.push(presetCss);
  return rules.length > 0 ? `/* Structural tokens (Design Tokens): the data-slot hooks. */\n${rules.join("\n")}\n` : "";
}

/**
 * Same structural + per-style rules as `structuralCss`, with every structural selector prefixed by `scopeSelector` so
 * an inline preview container renders 1:1 with the real app without leaking into surrounding Studio chrome.
 */
export function scopedStructuralCss(tokens: Partial<Pick<DesignTokensElement, StructuralKey | "stylePreset">> | undefined, scopeSelector: string): string {
  const rules = structuralRuleEntries(tokens).map(([selector, declarations]) => formatCssRule(prefixSelector(selector, scopeSelector), declarations));
  const presetCss = stylePresetCss(tokens?.stylePreset);
  if (presetCss) rules.push(presetCss);
  return rules.join("\n");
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
    "--radius": tokens.radius,
    "--ds-radius": tokens.radius,
    "--ds-font-sans": tokens.fonts.sans,
    "--ds-font-serif": tokens.fonts.serif,
    "--ds-font-mono": tokens.fonts.mono,
    "--ma-content-width": tokens.contentWidth,
    "--ma-wide-width": tokens.wideWidth,
  };
}
