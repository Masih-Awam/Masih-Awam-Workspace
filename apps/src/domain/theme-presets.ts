import { DEFAULT_COLORS, DEFAULT_DARK_COLORS } from "./design-system";
import {
  DEFAULT_ICON_LIBRARY,
  DEFAULT_ICON_WEIGHT,
  normalizeIconLibrary,
  normalizeIconWeight,
  STYLE_DEFAULT_ICONS,
  type IconLibraryId,
  type IconWeightId,
} from "./icon-libraries";
import type { DesignTokensElement } from "./model";

export type PrimaryId =
  | "black"
  | "red"
  | "orange"
  | "amber"
  | "yellow"
  | "lime"
  | "green"
  | "emerald"
  | "teal"
  | "cyan"
  | "sky"
  | "blue"
  | "indigo"
  | "violet"
  | "purple"
  | "fuchsia"
  | "pink"
  | "rose";

export type NeutralId =
  | "slate"
  | "gray"
  | "zinc"
  | "neutral"
  | "stone"
  | "taupe"
  | "mauve"
  | "mist"
  | "olive"
  | "midnight";

export type RadiusId =
  | "0rem"
  | "0.125rem"
  | "0.25rem"
  | "0.375rem"
  | "0.5rem"
  | "0.625rem"
  | "0.75rem";

export type FontId =
  | "plus-jakarta-sans"
  | "public-sans"
  | "inter"
  | "dm-sans"
  | "geist"
  | "outfit"
  | "poppins"
  | "roboto"
  | "manrope"
  | "source-serif-4"
  | "lora"
  | "playfair-display"
  | "merriweather"
  | "instrument-serif"
  | "geist-mono"
  | "jetbrains-mono"
  | "fira-code"
  | "ibm-plex-mono"
  | "space-mono";

export type StyleId = "shadcn" | "fluent" | "material" | "apple" | "linear" | "brutalist" | "avalonia";

export interface StyleOption {
  id: StyleId;
  label: string;
  description: string;
  defaults: {
    primary: PrimaryId;
    neutral: NeutralId;
    font: FontId;
    radius: RadiusId;
    iconLibrary: IconLibraryId;
    iconWeight: IconWeightId;
  };
  structural: {
    borderWidth?: string;
    shadowCard?: string;
    shadowControl?: string;
    backdropBlur?: string;
    density?: string;
  };
}

export const STYLE_OPTIONS: readonly StyleOption[] = [
  {
    id: "shadcn",
    label: "shadcn/ui",
    description: "Minimal hairline borders & balanced spacing",
    defaults: { primary: "black", neutral: "neutral", font: "plus-jakarta-sans", radius: "0.5rem", ...STYLE_DEFAULT_ICONS.shadcn },
    structural: {
      borderWidth: "1px",
      shadowCard: "0 1px 2px rgb(0 0 0 / 0.05)",
      shadowControl: "0 1px 2px rgb(0 0 0 / 0.05)",
      density: "1",
    },
  },
  {
    id: "fluent",
    label: "Fluent UI 2",
    description: "Microsoft layered elevation, acrylic blur & compact controls",
    defaults: { primary: "blue", neutral: "slate", font: "public-sans", radius: "0.25rem", ...STYLE_DEFAULT_ICONS.fluent },
    structural: {
      borderWidth: "1px",
      shadowCard: "0 2px 4px rgb(0 0 0 / 0.08), 0 0 2px rgb(0 0 0 / 0.06)",
      shadowControl: "0 1px 2px rgb(0 0 0 / 0.06)",
      backdropBlur: "16px",
      density: "0.9",
    },
  },
  {
    id: "material",
    label: "Material 3",
    description: "Google tonal surfaces, soft elevation & roomy radii",
    defaults: { primary: "indigo", neutral: "mauve", font: "roboto", radius: "0.75rem", ...STYLE_DEFAULT_ICONS.material },
    structural: {
      borderWidth: "0px",
      shadowCard: "0 4px 12px rgb(0 0 0 / 0.08)",
      shadowControl: "0 1px 3px rgb(0 0 0 / 0.12)",
      density: "1.12",
    },
  },
  {
    id: "apple",
    label: "Apple HIG",
    description: "Frosted glass vibrancy, diffused shadows & smooth corners",
    defaults: { primary: "sky", neutral: "gray", font: "dm-sans", radius: "0.625rem", ...STYLE_DEFAULT_ICONS.apple },
    structural: {
      borderWidth: "1px",
      shadowCard: "0 8px 24px rgb(0 0 0 / 0.08)",
      shadowControl: "0 1px 2px rgb(0 0 0 / 0.05)",
      backdropBlur: "20px",
      density: "1.05",
    },
  },
  {
    id: "linear",
    label: "Linear",
    description: "High-density, flat crisp borders & zero drop shadows",
    defaults: { primary: "violet", neutral: "zinc", font: "inter", radius: "0.375rem", ...STYLE_DEFAULT_ICONS.linear },
    structural: {
      borderWidth: "1px",
      shadowCard: "none",
      shadowControl: "none",
      density: "0.85",
    },
  },
  {
    id: "brutalist",
    label: "Brutalist",
    description: "Sharp 0px corners, thick 2px borders & hard offset shadows",
    defaults: { primary: "amber", neutral: "stone", font: "jetbrains-mono", radius: "0rem", ...STYLE_DEFAULT_ICONS.brutalist },
    structural: {
      borderWidth: "2px",
      shadowCard: "4px 4px 0px currentColor",
      shadowControl: "2px 2px 0px currentColor",
      density: "1",
    },
  },
  {
    id: "avalonia",
    label: "Avalonia UI",
    description: "Cross-platform desktop precision, electric azure glow & midnight depth",
    defaults: { primary: "blue", neutral: "midnight", font: "inter", radius: "0.5rem", ...STYLE_DEFAULT_ICONS.avalonia },
    structural: {
      borderWidth: "1px",
      shadowCard: "0 8px 24px -6px rgb(0 0 0 / 0.14), 0 0 1px rgb(0 0 0 / 0.08)",
      shadowControl: "0 1px 2px rgb(0 0 0 / 0.06)",
      backdropBlur: "18px",
      density: "0.95",
    },
  },
];

export interface ThemePresetConfig {
  style: StyleId;
  primary: PrimaryId;
  neutral: NeutralId;
  font: FontId;
  radius: RadiusId;
  iconLibrary: IconLibraryId;
  iconWeight: IconWeightId;
}

export const DEFAULT_THEME_PRESET: ThemePresetConfig = {
  style: "shadcn",
  primary: "black",
  neutral: "neutral",
  font: "plus-jakarta-sans",
  radius: "0.5rem",
  iconLibrary: DEFAULT_ICON_LIBRARY,
  iconWeight: DEFAULT_ICON_WEIGHT,
};

export interface PrimaryOption {
  id: PrimaryId;
  label: string;
  swatch: string;
  light: string;
  lightFg: string;
  dark: string;
  darkFg: string;
}

export const PRIMARY_OPTIONS: readonly PrimaryOption[] = [
  { id: "black", label: "Black", swatch: "#1c1d21", light: "#18181b", lightFg: "#fafafa", dark: "#fafafa", darkFg: "#18181b" },
  { id: "red", label: "Red", swatch: "#ef4444", light: "#dc2626", lightFg: "#ffffff", dark: "#f87171", darkFg: "#1f0707" },
  { id: "orange", label: "Orange", swatch: "#f97316", light: "#ea580c", lightFg: "#ffffff", dark: "#fb923c", darkFg: "#1f0d02" },
  { id: "amber", label: "Amber", swatch: "#f59e0b", light: "#d97706", lightFg: "#ffffff", dark: "#fbbf24", darkFg: "#1c1304" },
  { id: "yellow", label: "Yellow", swatch: "#eab308", light: "#ca8a04", lightFg: "#ffffff", dark: "#facc15", darkFg: "#1a1402" },
  { id: "lime", label: "Lime", swatch: "#84cc16", light: "#65a30d", lightFg: "#ffffff", dark: "#a3e635", darkFg: "#101a03" },
  { id: "green", label: "Green", swatch: "#22c55e", light: "#16a34a", lightFg: "#ffffff", dark: "#4ade80", darkFg: "#052e16" },
  { id: "emerald", label: "Emerald", swatch: "#10b981", light: "#059669", lightFg: "#ffffff", dark: "#34d399", darkFg: "#052e16" },
  { id: "teal", label: "Teal", swatch: "#14b8a6", light: "#0d9488", lightFg: "#ffffff", dark: "#2dd4bf", darkFg: "#042f2e" },
  { id: "cyan", label: "Cyan", swatch: "#06b6d4", light: "#0891b2", lightFg: "#ffffff", dark: "#22d3ee", darkFg: "#083344" },
  { id: "sky", label: "Sky", swatch: "#0ea5e9", light: "#0284c7", lightFg: "#ffffff", dark: "#38bdf8", darkFg: "#082f49" },
  { id: "blue", label: "Blue", swatch: "#3b82f6", light: "#2563eb", lightFg: "#ffffff", dark: "#60a5fa", darkFg: "#0c1b3a" },
  { id: "indigo", label: "Indigo", swatch: "#6366f1", light: "#4f46e5", lightFg: "#ffffff", dark: "#818cf8", darkFg: "#0f1035" },
  { id: "violet", label: "Violet", swatch: "#8b5cf6", light: "#7c3aed", lightFg: "#ffffff", dark: "#a78bfa", darkFg: "#170b3b" },
  { id: "purple", label: "Purple", swatch: "#a855f7", light: "#9333ea", lightFg: "#ffffff", dark: "#c084fc", darkFg: "#1f0836" },
  { id: "fuchsia", label: "Fuchsia", swatch: "#d946ef", light: "#c026d3", lightFg: "#ffffff", dark: "#e879f9", darkFg: "#29062e" },
  { id: "pink", label: "Pink", swatch: "#ec4899", light: "#db2777", lightFg: "#ffffff", dark: "#f472b6", darkFg: "#2b0718" },
  { id: "rose", label: "Rose", swatch: "#f43f5e", light: "#e11d48", lightFg: "#ffffff", dark: "#fb7185", darkFg: "#290710" },
];

export interface NeutralSurface {
  background: string;
  foreground: string;
  card: string;
  "card-foreground": string;
  popover: string;
  "popover-foreground": string;
  secondary: string;
  "secondary-foreground": string;
  muted: string;
  "muted-foreground": string;
  accent: string;
  "accent-foreground": string;
  border: string;
  input: string;
}

export interface NeutralOption {
  id: NeutralId;
  label: string;
  swatch: string;
  light: NeutralSurface;
  dark: NeutralSurface;
}

function surface(
  background: string,
  foreground: string,
  card: string,
  muted: string,
  mutedForeground: string,
  border: string,
): NeutralSurface {
  return {
    background,
    foreground,
    card,
    "card-foreground": foreground,
    popover: card,
    "popover-foreground": foreground,
    secondary: muted,
    "secondary-foreground": foreground,
    muted,
    "muted-foreground": mutedForeground,
    accent: muted,
    "accent-foreground": foreground,
    border,
    input: border,
  };
}

export const NEUTRAL_OPTIONS: readonly NeutralOption[] = [
  {
    id: "slate",
    label: "Slate",
    swatch: "#64748b",
    light: surface("#ffffff", "#0f172a", "#ffffff", "#f1f5f9", "#64748b", "#e2e8f0"),
    dark: surface("#020617", "#f8fafc", "#0f172a", "#1e293b", "#94a3b8", "#1e293b"),
  },
  {
    id: "gray",
    label: "Gray",
    swatch: "#6b7280",
    light: surface("#ffffff", "#111827", "#ffffff", "#f3f4f6", "#6b7280", "#e5e7eb"),
    dark: surface("#030712", "#f9fafb", "#111827", "#1f2937", "#9ca3af", "#1f2937"),
  },
  {
    id: "zinc",
    label: "Zinc",
    swatch: "#71717a",
    light: surface("#ffffff", "#09090b", "#ffffff", "#f4f4f5", "#71717a", "#e4e4e7"),
    dark: surface("#09090b", "#fafafa", "#09090b", "#27272a", "#a1a1aa", "#27272a"),
  },
  {
    id: "neutral",
    label: "Neutral",
    swatch: "#737373",
    light: surface("#ffffff", "#0a0a0a", "#ffffff", "#f5f5f5", "#737373", "#e5e5e5"),
    dark: surface("#0a0a0a", "#fafafa", "#0a0a0a", "#262626", "#a3a3a3", "#262626"),
  },
  {
    id: "stone",
    label: "Stone",
    swatch: "#78716c",
    light: surface("#ffffff", "#1c1917", "#ffffff", "#f5f5f4", "#78716c", "#e7e5e4"),
    dark: surface("#0c0a09", "#fafaf9", "#1c1917", "#292524", "#a8a29e", "#292524"),
  },
  {
    id: "taupe",
    label: "Taupe",
    swatch: "#8b7e74",
    light: surface("#fcfbfa", "#1e1b18", "#ffffff", "#f4f1ee", "#7c7066", "#e6e0da"),
    dark: surface("#0d0b0a", "#faf8f6", "#171412", "#26211e", "#a89d95", "#292420"),
  },
  {
    id: "mauve",
    label: "Mauve",
    swatch: "#867589",
    light: surface("#fcfbfd", "#1d1720", "#ffffff", "#f4f0f6", "#78697c", "#e6dfea"),
    dark: surface("#0c0a0e", "#faf7fc", "#161219", "#251f29", "#a697ab", "#29222e"),
  },
  {
    id: "mist",
    label: "Mist",
    swatch: "#6b8085",
    light: surface("#fafcfd", "#141d20", "#ffffff", "#eef4f6", "#64787e", "#dce6e9"),
    dark: surface("#090d0e", "#f6fafb", "#10171a", "#1c262a", "#92a7ad", "#1f2a2e"),
  },
  {
    id: "olive",
    label: "Olive",
    swatch: "#7b8063",
    light: surface("#fcfdf9", "#1a1c14", "#ffffff", "#f3f5ec", "#72775b", "#e3e7d7"),
    dark: surface("#0b0c09", "#f8faef", "#141610", "#22251c", "#9ea487", "#25281e"),
  },
  {
    id: "midnight",
    label: "Midnight",
    swatch: "#22284a",
    light: surface("#ffffff", "#05051e", "#ffffff", "#f3f1f0", "#5a607a", "#dbd5d2"),
    dark: surface("#05051e", "#f8fafc", "#0f1330", "#22284a", "#9aa3c2", "#2b335c"),
  },
];

export const RADIUS_OPTIONS: readonly RadiusId[] = [
  "0rem",
  "0.125rem",
  "0.25rem",
  "0.375rem",
  "0.5rem",
  "0.625rem",
  "0.75rem",
];

export interface FontOption {
  id: FontId;
  label: string;
  group: "Sans" | "Serif" | "Mono";
  stack: string;
  googleFamily?: string;
}

export const FONT_OPTIONS: readonly FontOption[] = [
  { id: "plus-jakarta-sans", label: "Plus Jakarta Sans", group: "Sans", stack: '"Plus Jakarta Sans", -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif', googleFamily: "Plus+Jakarta+Sans:wght@400;500;600;700" },
  { id: "public-sans", label: "Public Sans", group: "Sans", stack: '"Public Sans", -apple-system, BlinkMacSystemFont, sans-serif', googleFamily: "Public+Sans:wght@400;500;600;700" },
  { id: "inter", label: "Inter", group: "Sans", stack: '"Inter", -apple-system, BlinkMacSystemFont, sans-serif', googleFamily: "Inter:wght@400;500;600;700" },
  { id: "dm-sans", label: "DM Sans", group: "Sans", stack: '"DM Sans", -apple-system, BlinkMacSystemFont, sans-serif', googleFamily: "DM+Sans:wght@400;500;600;700" },
  { id: "geist", label: "Geist", group: "Sans", stack: '"Geist", -apple-system, BlinkMacSystemFont, sans-serif', googleFamily: "Geist:wght@400;500;600;700" },
  { id: "outfit", label: "Outfit", group: "Sans", stack: '"Outfit", -apple-system, BlinkMacSystemFont, sans-serif', googleFamily: "Outfit:wght@400;500;600;700" },
  { id: "poppins", label: "Poppins", group: "Sans", stack: '"Poppins", -apple-system, BlinkMacSystemFont, sans-serif', googleFamily: "Poppins:wght@400;500;600;700" },
  { id: "roboto", label: "Roboto", group: "Sans", stack: '"Roboto", -apple-system, BlinkMacSystemFont, sans-serif', googleFamily: "Roboto:wght@400;500;700" },
  { id: "manrope", label: "Manrope", group: "Sans", stack: '"Manrope", -apple-system, BlinkMacSystemFont, sans-serif', googleFamily: "Manrope:wght@400;500;600;700" },
  { id: "source-serif-4", label: "Source Serif 4", group: "Serif", stack: '"Source Serif 4", Georgia, serif', googleFamily: "Source+Serif+4:wght@400;500;600;700" },
  { id: "lora", label: "Lora", group: "Serif", stack: '"Lora", Georgia, serif', googleFamily: "Lora:wght@400;500;600;700" },
  { id: "playfair-display", label: "Playfair Display", group: "Serif", stack: '"Playfair Display", Georgia, serif', googleFamily: "Playfair+Display:wght@400;500;600;700" },
  { id: "merriweather", label: "Merriweather", group: "Serif", stack: '"Merriweather", Georgia, serif', googleFamily: "Merriweather:wght@400;700" },
  { id: "instrument-serif", label: "Instrument Serif", group: "Serif", stack: '"Instrument Serif", Georgia, serif', googleFamily: "Instrument+Serif:wght@400" },
  { id: "geist-mono", label: "Geist Mono", group: "Mono", stack: '"Geist Mono", ui-monospace, monospace', googleFamily: "Geist+Mono:wght@400;500;600" },
  { id: "jetbrains-mono", label: "JetBrains Mono", group: "Mono", stack: '"JetBrains Mono", ui-monospace, monospace', googleFamily: "JetBrains+Mono:wght@400;500;600" },
  { id: "fira-code", label: "Fira Code", group: "Mono", stack: '"Fira Code", ui-monospace, monospace', googleFamily: "Fira+Code:wght@400;500;600" },
  { id: "ibm-plex-mono", label: "IBM Plex Mono", group: "Mono", stack: '"IBM Plex Mono", ui-monospace, monospace', googleFamily: "IBM+Plex+Mono:wght@400;500;600" },
  { id: "space-mono", label: "Space Mono", group: "Mono", stack: '"Space Mono", ui-monospace, monospace', googleFamily: "Space+Mono:wght@400;700" },
];

const STYLE_MAP = new Map<string, StyleOption>(STYLE_OPTIONS.map((o) => [o.id, o]));
const PRIMARY_MAP = new Map<string, PrimaryOption>(PRIMARY_OPTIONS.map((o) => [o.id, o]));
const NEUTRAL_MAP = new Map<string, NeutralOption>(NEUTRAL_OPTIONS.map((o) => [o.id, o]));
const FONT_MAP = new Map<string, FontOption>(FONT_OPTIONS.map((o) => [o.id, o]));
const RADIUS_SET = new Set<string>(RADIUS_OPTIONS);

export function getStyleOption(id: StyleId): StyleOption {
  return STYLE_MAP.get(id) ?? STYLE_OPTIONS[0];
}

export function getPrimaryOption(id: PrimaryId): PrimaryOption {
  return PRIMARY_MAP.get(id) ?? PRIMARY_OPTIONS[0];
}

export function getNeutralOption(id: NeutralId): NeutralOption {
  return NEUTRAL_MAP.get(id) ?? NEUTRAL_OPTIONS[3];
}

export function getFontOption(id: FontId): FontOption {
  return FONT_MAP.get(id) ?? FONT_OPTIONS[0];
}

/** Lazily injects a Google Fonts stylesheet into `targetDoc` (or `document`) for the selected curated font. */
export function loadPresetFont(fontId: FontId, targetDoc?: Document | null): void {
  const doc = targetDoc ?? (typeof document !== "undefined" ? document : null);
  if (!doc?.head) return;
  const opt = FONT_MAP.get(fontId);
  if (!opt?.googleFamily) return;
  if (doc.head.querySelector(`link[data-ma-font="${fontId}"]`)) return;
  const link = doc.createElement("link");
  link.rel = "stylesheet";
  link.dataset.maFont = fontId;
  link.href = `https://fonts.googleapis.com/css2?family=${opt.googleFamily}&display=swap`;
  doc.head.appendChild(link);
}

/** Applies a Style preset + Primary/Neutral/Font/Radius onto a `DesignTokensElement`. */
export function applyThemePreset(
  current: DesignTokensElement,
  next: Omit<ThemePresetConfig, "iconLibrary" | "iconWeight"> & Partial<Pick<ThemePresetConfig, "iconLibrary" | "iconWeight">>,
): DesignTokensElement {
  const style = getStyleOption(next.style);
  const primary = getPrimaryOption(next.primary);
  const neutral = getNeutralOption(next.neutral);
  const font = getFontOption(next.font);
  const radius = RADIUS_SET.has(next.radius) ? next.radius : DEFAULT_THEME_PRESET.radius;

  const colors: Record<string, string> = {
    ...DEFAULT_COLORS,
    ...neutral.light,
    primary: primary.light,
    "primary-foreground": primary.lightFg,
    ring: primary.light,
  };

  const darkColors: Record<string, string> = {
    ...DEFAULT_DARK_COLORS,
    ...neutral.dark,
    primary: primary.dark,
    "primary-foreground": primary.darkFg,
    ring: primary.dark,
  };

  const fonts = {
    ...current.fonts,
    sans: font.stack,
    ...(font.group === "Serif" ? { serif: font.stack } : {}),
    ...(font.group === "Mono" ? { mono: font.stack } : {}),
  };

  return {
    ...current,
    colors,
    darkColors,
    fonts,
    radius,
    stylePreset: style.id,
    borderWidth: style.structural.borderWidth,
    shadowCard: style.structural.shadowCard,
    shadowControl: style.structural.shadowControl,
    backdropBlur: style.structural.backdropBlur,
    density: style.structural.density,
    iconLibrary: normalizeIconLibrary(next.iconLibrary ?? current.iconLibrary),
    iconWeight: normalizeIconWeight(next.iconWeight ?? current.iconWeight),
  };
}

/** Switches the Design System's Style and applies that style's curated Primary, Neutral, Font, and Radius defaults. */
export function applyStylePreset(current: DesignTokensElement, styleId: StyleId): DesignTokensElement {
  const style = getStyleOption(styleId);
  return applyThemePreset(current, {
    style: style.id,
    ...style.defaults,
  });
}

/** Infers the closest `ThemePresetConfig` from an existing `DesignTokensElement`. */
export function inferThemePreset(tokens: Pick<DesignTokensElement, "colors" | "fonts" | "radius" | "stylePreset" | "iconLibrary" | "iconWeight">): ThemePresetConfig {
  const rawStyle = (tokens.stylePreset ?? "").trim().toLowerCase();
  const style = STYLE_MAP.get(rawStyle)?.id ?? DEFAULT_THEME_PRESET.style;

  const pHex = (tokens.colors.primary ?? "").trim().toLowerCase();
  const primary = PRIMARY_OPTIONS.find((o) => o.light.toLowerCase() === pHex || o.swatch.toLowerCase() === pHex)?.id ?? DEFAULT_THEME_PRESET.primary;

  const bgHex = (tokens.colors.background ?? "").trim().toLowerCase();
  const mutedHex = (tokens.colors.muted ?? "").trim().toLowerCase();
  const neutral =
    NEUTRAL_OPTIONS.find((o) => o.light.background.toLowerCase() === bgHex && o.light.muted.toLowerCase() === mutedHex)?.id ??
    NEUTRAL_OPTIONS.find((o) => o.light.muted.toLowerCase() === mutedHex)?.id ??
    DEFAULT_THEME_PRESET.neutral;

  const sans = (tokens.fonts?.sans ?? "").trim().toLowerCase();
  const font =
    FONT_OPTIONS.find((o) => sans.includes(o.label.toLowerCase()))?.id ??
    DEFAULT_THEME_PRESET.font;

  const rawRadius = (tokens.radius ?? "").trim() as RadiusId;
  const radius = RADIUS_SET.has(rawRadius) ? rawRadius : DEFAULT_THEME_PRESET.radius;

  const iconLibrary = normalizeIconLibrary(tokens.iconLibrary);
  const iconWeight = normalizeIconWeight(tokens.iconWeight);

  return { style, primary, neutral, font, radius, iconLibrary, iconWeight };
}

/** Returns true when all preset knobs match `DEFAULT_THEME_PRESET`. */
export function isDefaultThemePreset(preset: ThemePresetConfig): boolean {
  return (
    preset.style === DEFAULT_THEME_PRESET.style &&
    preset.primary === DEFAULT_THEME_PRESET.primary &&
    preset.neutral === DEFAULT_THEME_PRESET.neutral &&
    preset.font === DEFAULT_THEME_PRESET.font &&
    preset.radius === DEFAULT_THEME_PRESET.radius &&
    preset.iconLibrary === DEFAULT_THEME_PRESET.iconLibrary &&
    preset.iconWeight === DEFAULT_THEME_PRESET.iconWeight
  );
}
