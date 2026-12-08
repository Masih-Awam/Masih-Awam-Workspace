import { twMerge } from "tailwind-merge";
import { buildDesignTokens, STUDIO_COLORS } from "./design-system";
import { createId } from "./ids";
import type { DesignTokensSpec } from "./frontend-model-types";
import { identifier } from "./frontend-model-types";
import type { ModelElement, UiComponentElement, Widget } from "./model";
import { LAYOUT_PATTERNS } from "./shadcn-patterns";

const normKey = (value: string): string => value.trim().toLowerCase().replace(/[^a-z0-9]+/g, "");

/**
 * Merges Tailwind class overrides (`classes`, `addClasses`, `removeClasses`) onto a base class string,
 * mirroring `cn()` override semantics while preserving deterministic token deduplication.
 */
export function mergeClassOverrides(
  base: string | undefined,
  classes?: string,
  addClasses?: string,
  removeClasses?: string,
): string | undefined {
  const hasExplicitOverride = classes !== undefined || addClasses !== undefined || removeClasses !== undefined;
  if (!hasExplicitOverride) return undefined;

  const initial = classes !== undefined ? classes : (base ?? "");
  const removeSet = new Set(
    String(removeClasses ?? "")
      .split(/\s+/)
      .map((s) => s.trim())
      .filter(Boolean),
  );
  const filtered = initial
    .split(/\s+/)
    .map((s) => s.trim())
    .filter((s) => s.length > 0 && !removeSet.has(s))
    .join(" ");

  const added = String(addClasses ?? "").trim();
  return added ? twMerge(filtered, added) : filtered;
}

const BUTTON_VARIANTS: Readonly<Record<string, string>> = {
  outline: "border border-input bg-background text-foreground shadow-xs hover:bg-accent hover:text-accent-foreground",
  ghost: "bg-transparent text-foreground shadow-none hover:bg-accent hover:text-accent-foreground",
  secondary: "bg-secondary text-secondary-foreground shadow-xs hover:bg-secondary/80",
  destructive: "bg-destructive text-destructive-foreground shadow-xs hover:bg-destructive/90",
  link: "bg-transparent text-primary underline-offset-4 shadow-none hover:underline",
};

const BADGE_VARIANTS: Readonly<Record<string, string>> = {
  secondary: "bg-secondary text-secondary-foreground",
  outline: "border-border bg-transparent text-foreground",
  destructive: "bg-destructive text-destructive-foreground",
};

/** Applies shadcn `variant` Tailwind token classes onto a Toolbox component's base classes via `twMerge`. */
export function resolveToolboxVariantClasses(
  slug: string,
  baseClasses: string | undefined,
  rawVariant?: string,
): string | undefined {
  const variant = String(rawVariant ?? "")
    .trim()
    .replace(/^["']|["']$/g, "")
    .toLowerCase();
  if (!variant || variant === "default") return baseClasses;
  const map = slug === "button" ? BUTTON_VARIANTS : slug === "badge" ? BADGE_VARIANTS : undefined;
  const override = map?.[variant];
  return override ? twMerge(baseClasses ?? "", override) : baseClasses;
}

const STUDIO_COLOR_SET = new Set<string>(STUDIO_COLORS);

/** Applies `spec.tokens` overrides onto the project's `designTokens` element (or creates one). */
export function applyDesignTokensSpec(
  elements: ModelElement[],
  spec: DesignTokensSpec | undefined,
  problems: string[],
): ModelElement[] {
  if (!spec) return elements;
  const existing = elements.find((e) => e.kind === "designTokens");
  const base = existing ?? buildDesignTokens(createId(), "Tokens");
  const nextColors = { ...base.colors };
  for (const [k, v] of Object.entries(spec.colors ?? {})) {
    if (!STUDIO_COLOR_SET.has(k)) {
      problems.push(`Design Tokens: unknown color token "${k}". Valid tokens: ${STUDIO_COLORS.join(", ")}.`);
      continue;
    }
    if (typeof v === "string" && v.trim()) nextColors[k] = v.trim();
  }
  const updated = {
    ...base,
    colors: nextColors,
    fonts: {
      sans: spec.fonts?.sans?.trim() || base.fonts.sans,
      serif: spec.fonts?.serif?.trim() || base.fonts.serif,
      mono: spec.fonts?.mono?.trim() || base.fonts.mono,
    },
    radius: spec.radius?.trim() || base.radius,
    contentWidth: spec.contentWidth?.trim() || base.contentWidth,
    wideWidth: spec.wideWidth?.trim() || base.wideWidth,
  };
  return existing ? elements.map((e) => (e.id === existing.id ? updated : e)) : [...elements, updated];
}

const HARDCODED_PALETTE_RE =
  /\b(?:bg|text|border|ring|from|via|to)-(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)-\d{2,3}(?:\/\d+)?\b/g;
const HARDCODED_HEX_RE = /\b(?:bg|text|border|ring)-\[#[0-9a-fA-F]{3,8}\]/g;

/** Finds hardcoded palette or hex color Tailwind classes that bypass Design Tokens. */
export function findHardcodedColorClasses(raw?: string): string[] {
  if (!raw) return [];
  const matches = [...(raw.match(HARDCODED_PALETTE_RE) ?? []), ...(raw.match(HARDCODED_HEX_RE) ?? [])];
  return [...new Set(matches)];
}

/** Resolves final `props` and `classes` for a compiled widget, enforcing variants and token checks. */
export function resolveCompiledWidgetStyle(opts: {
  toolboxComp?: UiComponentElement;
  defaults: Readonly<Record<string, string>>;
  rawProps?: Record<string, string>;
  classes?: string;
  addClasses?: string;
  removeClasses?: string;
  enforceTokens: boolean;
  ownerName: string;
  widgetName: string;
  problems: string[];
}): { props: Record<string, string>; classes?: string } {
  const normProps = normalizeExpressionProps(opts.rawProps) ?? {};
  if (opts.toolboxComp?.shadcn === "badge" && normProps.label && !normProps.text) {
    normProps.text = normProps.label;
  }
  const props: Record<string, string> = {
    ...opts.defaults,
    ...(opts.toolboxComp?.props ?? {}),
    ...normProps,
  };
  const variantBase = opts.toolboxComp
    ? resolveToolboxVariantClasses(opts.toolboxComp.shadcn ?? "", opts.toolboxComp.classes, opts.rawProps?.variant)
    : undefined;
  const merged = mergeClassOverrides(variantBase, opts.classes, opts.addClasses, opts.removeClasses) ?? variantBase;
  if (opts.enforceTokens) {
    const bad = findHardcodedColorClasses(`${opts.classes ?? ""} ${opts.addClasses ?? ""}`);
    if (bad.length > 0) {
      opts.problems.push(
        `${opts.ownerName}: ${opts.widgetName} uses hardcoded color classes (${bad.join(", ")}). Use semantic Design Token classes (bg-primary, bg-card, text-foreground, text-muted-foreground, border-border) and set brand colors in "tokens".`,
      );
    }
  }
  return { props, classes: merged };
}

/** Compiles a Toolbox `w.pattern` widget and injects optional compiled children. */
export function compilePatternWidget(
  patternId: string,
  overrides: { name?: string; classes?: string; addClasses?: string; removeClasses?: string; props?: Record<string, string> },
  customChildren: Widget[],
  ownerName: string,
  problems: string[],
): Widget[] {
  const builtPattern = buildToolboxPattern(patternId, [], overrides);
  if (!builtPattern) {
    problems.push(
      `${ownerName}: unknown Toolbox pattern "${patternId}". Available patterns: ${LAYOUT_PATTERNS.map((p) => p.id).join(", ")}.`,
    );
    return [];
  }
  return [customChildren.length > 0 ? injectPatternChildren(builtPattern, customChildren) : builtPattern];
}

/** Resolves a Toolbox `uiComponent` by normalized `shadcn` slug or `name`. */
export function resolveToolboxComponent(
  components: readonly UiComponentElement[],
  ref: string,
): UiComponentElement | undefined {
  const target = normKey(ref);
  if (!target) return undefined;
  return (
    components.find((c) => c.shadcn && normKey(c.shadcn) === target) ??
    components.find((c) => normKey(c.name) === target)
  );
}

/** Instantiates a Toolbox `LAYOUT_PATTERNS` entry and applies optional root name, props, and Tailwind overrides. */
export function buildToolboxPattern(
  patternId: string,
  takenNames: readonly string[],
  overrides: {
    name?: string;
    classes?: string;
    addClasses?: string;
    removeClasses?: string;
    props?: Record<string, string>;
  } = {},
): Widget | null {
  const normalizedId = patternId.trim().toLowerCase() === "app-shell" ? "dashboard-page" : patternId.trim().toLowerCase();
  const spec = LAYOUT_PATTERNS.find((p) => p.id.toLowerCase() === normalizedId);
  if (!spec) return null;

  const built = spec.build([...takenNames]);
  const p = overrides.props ?? {};
  const customizeNode = (node: Widget): Widget => {
    const props = { ...node.props };
    if (props.shellRole === "brand") {
      if (p.brand ?? p.brandTitle) props.title = p.brand ?? p.brandTitle!;
      if (p.brandSubtitle !== undefined) props.subtitle = p.brandSubtitle;
    }
    if (props.shellRole === "user-menu") {
      if (p.userName) props.name = p.userName;
      if (p.userEmail) props.email = p.userEmail;
    }
    if (p.pageTitle && node.type === "text" && /PageTitle|HeaderTitle/i.test(node.name)) {
      props.text = p.pageTitle;
    }
    if (p.ctaLabel && node.type === "button" && /NewItem|GetStarted|PrimaryCta/i.test(node.name)) {
      props.label = p.ctaLabel;
    }
    return { ...node, props, children: (node.children ?? []).map(customizeNode) };
  };
  const customized = customizeNode(built);
  const mergedClasses = mergeClassOverrides(
    customized.classes,
    overrides.classes,
    overrides.addClasses,
    overrides.removeClasses,
  );

  return {
    ...customized,
    ...(overrides.name ? { name: identifier(overrides.name) } : {}),
    ...(mergedClasses !== undefined ? { classes: mergedClasses } : {}),
    ...(overrides.props ? { props: { ...customized.props, ...overrides.props } } : {}),
  };
}

/** Injects custom compiled child widgets into a Toolbox pattern's main content slot (or root children). */
export function injectPatternChildren(builtPattern: Widget, customChildren: Widget[]): Widget {
  if (customChildren.length === 0) return builtPattern;
  const injectIntoSlot = (node: Widget): { widget: Widget; injected: boolean } => {
    const hasDropHint = (node.children ?? []).some(
      (c) => c.type === "text" && /drop\s+kpi|placeholder/i.test(String(c.props?.text ?? "")),
    );
    if (node.type === "container" && (/maincontent|placeholder|slot|droparea/i.test(node.name) || hasDropHint)) {
      return { widget: { ...node, children: customChildren }, injected: true };
    }
    const kids = node.children ?? [];
    for (let i = 0; i < kids.length; i++) {
      const res = injectIntoSlot(kids[i]!);
      if (res.injected) {
        const next = [...kids];
        next[i] = res.widget;
        return { widget: { ...node, children: next }, injected: true };
      }
    }
    return { widget: node, injected: false };
  };
  const res = injectIntoSlot(builtPattern);
  return res.injected
    ? res.widget
    : { ...builtPattern, children: [...(builtPattern.children ?? []), ...customChildren] };
}

const EXPR_PROP_KEYS = new Set(["text", "label", "placeholder", "title"]);
const EXPR_SYNTAX_RE = /["'()+\-*/=<>?:]|^\d+(?:\.\d+)?$|\b(?:and|or|not)\b/i;

/** Auto-quotes unquoted multi-word literal phrases in expression props so they never evaluate to blank. */
export function normalizeExpressionProps(props?: Record<string, string>): Record<string, string> | undefined {
  if (!props) return undefined;
  const out: Record<string, string> = {};
  for (const [key, raw] of Object.entries(props)) {
    if (typeof raw === "string" && EXPR_PROP_KEYS.has(key)) {
      const trimmed = raw.trim();
      if (trimmed.length > 0 && /\s/.test(trimmed) && !EXPR_SYNTAX_RE.test(trimmed)) {
        out[key] = JSON.stringify(trimmed);
        continue;
      }
    }
    out[key] = raw;
  }
  return out;
}
