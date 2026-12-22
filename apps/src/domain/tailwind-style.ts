import type { BlockStyle, StyleSides, StyleValue, Viewport } from "./model";

/**
 * Tailwind classes and the visual controls are two ways to look at one style. This reads the classes into the
 * controls' form, and writes a change made with the controls back into the classes. Classes it does not
 * recognise, such as `hover:underline`, are never touched.
 *
 * The screen sizes are variants: nothing in front is the desktop, `tablet:` and `mobile:` come on top of it, in
 * that order, as the controls already do.
 */

/** What Tailwind says its names mean, read from Tailwind itself. Every length is in px. */
export interface TailwindTheme {
  /** One step of the spacing scale. */
  spacing: number;
  colors: Readonly<Record<string, string>>;
  radius: Readonly<Record<string, string>>;
  fontSize: Readonly<Record<string, string>>;
  fontWeight: Readonly<Record<string, string>>;
  /** Unitless, as `leading-tight` is. */
  leading: Readonly<Record<string, string>>;
  tracking: Readonly<Record<string, string>>;
  fontFamily: Readonly<Record<string, string>>;
}

type Side = "top" | "right" | "bottom" | "left";
const SIDES: readonly Side[] = ["top", "right", "bottom", "left"];
const VIEWPORTS: readonly Viewport[] = ["desktop", "tablet", "mobile"];
const VARIANT: Record<Viewport, string> = { desktop: "", tablet: "tablet:", mobile: "mobile:" };

/** A thing a class sets. Padding and margin are one per side. */
type Prop =
  | "gap" | "width" | "height" | "minWidth" | "minHeight" | "maxWidth" | "maxHeight" | "overflow" | "aspectRatio" | "display" | "flexDirection" | "columns" | "wrap" | "alignItems" | "justifyContent"
  | "color" | "background" | "fontFamily" | "fontSize" | "fontWeight" | "lineHeight" | "letterSpacing" | "textAlign"
  | "borderColor" | "borderWidth" | "borderStyle" | "borderRadius" | "objectFit"
  | `padding.${Side}` | `margin.${Side}`;

interface Setting {
  prop: Prop;
  value: string;
  /** Shorthands come first so a class for one side wins over the one for all of them, as it does in the page. */
  rank: number;
}

const num = (value: number) => String(Math.round(value * 100) / 100);
const arbitrary = (value: string) => /^\[(.+)\]$/.exec(value)?.[1]?.replace(/_/g, " ");
const isLength = (value: string) => /^-?[\d.]+(px|rem|em|%|vw|vh|ch)?$/.test(value) || /^(calc|min|max|clamp)\(/.test(value);
const isColor = (value: string) => /^(#|rgb|hsl|oklch|oklab|color\(|var\(|[a-z]+$)/.test(value);
const hex = (value: string) => {
  const short = /^#([0-9a-f])([0-9a-f])([0-9a-f])$/i.exec(value);
  return (short ? `#${short[1]}${short[1]}${short[2]}${short[2]}${short[3]}${short[3]}` : value).toLowerCase();
};

/** A length as a class names it: a step of the scale, a fraction, `px`, `full`, or one in brackets. */
function lengthOf(token: string, theme: TailwindTheme): string | undefined {
  if (token === "px") return "1px";
  if (token === "full") return "100%";
  if (token === "auto") return "auto";
  const written = arbitrary(token);
  if (written !== undefined) return written.replace(/^length:/, "");
  if (/^\d+(\.\d+)?$/.test(token)) return `${num(Number(token) * theme.spacing)}px`;
  const fraction = /^(\d+)\/(\d+)$/.exec(token);
  return fraction ? `${num((100 * Number(fraction[1])) / Number(fraction[2]))}%` : undefined;
}

function colorOf(token: string, theme: TailwindTheme): string | undefined {
  const written = arbitrary(token);
  if (written !== undefined) {
    const value = written.replace(/^color:/, "");
    return isColor(value) || written.startsWith("color:") ? hex(value) : undefined;
  }
  return theme.colors[token] === undefined ? undefined : hex(theme.colors[token]);
}

const ALIGN: Record<string, string> = { start: "start", center: "center", end: "end", stretch: "stretch" };
const JUSTIFY: Record<string, string> = { start: "start", center: "center", end: "end", between: "space-between", around: "space-around" };

/** What one class (with no variant in front) sets, or null for a class that is not one of the controls'. */
function settingsOf(utility: string, theme: TailwindTheme): Setting[] | null {
  const set = (prop: Prop, value: string | undefined, rank = 0): Setting[] | null => (value === undefined ? null : [{ prop, value, rank }]);

  const spacing = /^(p|m)(x|y|t|r|b|l)?-(.+)$/.exec(utility);
  if (spacing) {
    const value = lengthOf(spacing[3], theme);
    if (value === undefined) return null;
    const area = spacing[1] === "p" ? "padding" : "margin";
    const sides: readonly Side[] = { x: ["left", "right"], y: ["top", "bottom"], t: ["top"], r: ["right"], b: ["bottom"], l: ["left"] }[spacing[2] ?? ""] as Side[] ?? SIDES;
    return sides.map((side) => ({ prop: `${area}.${side}` as Prop, value, rank: spacing[2] ? (spacing[2] === "x" || spacing[2] === "y" ? 1 : 2) : 0 }));
  }

  let match: RegExpExecArray | null;
  if ((match = /^gap-(.+)$/.exec(utility))) return set("gap", lengthOf(match[1], theme));
  if ((match = /^w-(.+)$/.exec(utility))) return set("width", lengthOf(match[1], theme));
  if ((match = /^h-(.+)$/.exec(utility))) return set("height", lengthOf(match[1], theme));
  if ((match = /^min-w-(.+)$/.exec(utility))) return set("minWidth", lengthOf(match[1], theme));
  if ((match = /^min-h-(.+)$/.exec(utility))) return set("minHeight", lengthOf(match[1], theme));
  if ((match = /^max-w-(.+)$/.exec(utility))) return set("maxWidth", lengthOf(match[1], theme));
  if ((match = /^max-h-(.+)$/.exec(utility))) return set("maxHeight", lengthOf(match[1], theme));
  if ((match = /^overflow-(visible|hidden|scroll|auto)$/.exec(utility))) return set("overflow", match[1]);
  if (utility === "aspect-square") return set("aspectRatio", "1 / 1");
  if (utility === "aspect-video") return set("aspectRatio", "16 / 9");
  if ((match = /^aspect-(.+)$/.exec(utility))) return set("aspectRatio", arbitrary(match[1])?.replace(/\s*\/\s*/, " / "));

  if (utility === "flex" || utility === "inline-flex") return set("display", "flex");
  if (utility === "grid" || utility === "inline-grid") return set("display", "grid");
  if (utility === "block" || utility === "inline-block" || utility === "hidden" || utility === "contents") return set("display", utility === "hidden" ? "none" : utility);
  if (utility === "flex-col" || utility === "flex-col-reverse") return set("flexDirection", "column");
  if (utility === "flex-row" || utility === "flex-row-reverse") return set("flexDirection", "row");
  if ((match = /^grid-cols-(\d+)$/.exec(utility))) return set("columns", match[1]);
  if (utility === "flex-wrap" || utility === "flex-nowrap") return set("wrap", utility.slice(5));
  if ((match = /^items-(.+)$/.exec(utility))) return set("alignItems", ALIGN[match[1]]);
  if ((match = /^justify-(.+)$/.exec(utility))) return set("justifyContent", JUSTIFY[match[1]]);

  if ((match = /^text-(.+)$/.exec(utility))) {
    const token = match[1];
    if (["left", "center", "right", "justify"].includes(token)) return set("textAlign", token);
    if (theme.fontSize[token] !== undefined) return set("fontSize", theme.fontSize[token]);
    const written = arbitrary(token);
    if (written !== undefined && (written.startsWith("length:") || (isLength(written) && !written.startsWith("var(")))) return set("fontSize", written.replace(/^length:/, ""));
    return set("color", colorOf(token, theme));
  }
  if ((match = /^bg-(.+)$/.exec(utility))) return set("background", colorOf(match[1], theme));

  if (utility === "border") return set("borderWidth", "1px");
  if ((match = /^border-(.+)$/.exec(utility))) {
    const token = match[1];
    if (["solid", "dashed", "dotted", "none"].includes(token)) return set("borderStyle", token);
    if (/^(0|2|4|8)$/.test(token)) return set("borderWidth", `${token}px`);
    const written = arbitrary(token);
    if (written !== undefined && (written.startsWith("length:") || isLength(written))) return set("borderWidth", written.replace(/^length:/, ""));
    return set("borderColor", colorOf(token, theme));
  }
  if (utility === "rounded") return set("borderRadius", "4px");
  if (utility === "rounded-none") return set("borderRadius", "0px");
  if (utility === "rounded-full") return set("borderRadius", "9999px");
  if ((match = /^rounded-(.+)$/.exec(utility))) return set("borderRadius", theme.radius[match[1]] ?? arbitrary(match[1]));

  if ((match = /^font-(.+)$/.exec(utility))) {
    const token = match[1];
    if (theme.fontWeight[token] !== undefined) return set("fontWeight", theme.fontWeight[token]);
    if (theme.fontFamily[token] !== undefined) return set("fontFamily", theme.fontFamily[token]);
    const written = arbitrary(token);
    if (written === undefined) return null;
    return /^\d+$/.test(written) ? set("fontWeight", written) : set("fontFamily", written.replace(/^family-name:/, ""));
  }
  if ((match = /^leading-(.+)$/.exec(utility))) {
    const token = match[1];
    if (token === "none") return set("lineHeight", "1");
    if (theme.leading[token] !== undefined) return set("lineHeight", theme.leading[token]);
    return set("lineHeight", /^\d+$/.test(token) ? `${num(Number(token) * theme.spacing)}px` : arbitrary(token));
  }
  if ((match = /^tracking-(.+)$/.exec(utility))) return set("letterSpacing", theme.tracking[match[1]] ?? arbitrary(match[1]));
  if ((match = /^object-(cover|contain|fill|none|scale-down)$/.exec(utility))) return set("objectFit", match[1]);
  return null;
}

/** Splits at the colons that are not inside brackets, so `text-[color:red]` stays whole. */
function splitVariants(token: string): { variants: string[]; utility: string } {
  const parts: string[] = [];
  let depth = 0;
  let start = 0;
  for (let index = 0; index < token.length; index++) {
    const char = token[index];
    if (char === "[" || char === "(") depth++;
    else if (char === "]" || char === ")") depth--;
    else if (char === ":" && depth === 0) {
      parts.push(token.slice(start, index));
      start = index + 1;
    }
  }
  return { variants: parts, utility: token.slice(start) };
}

const tokensOf = (classes: string): string[] => classes.split(/\s+/).filter(Boolean);

/** The screen size a class is for, or null for a class that has some other variant (hover, a breakpoint, ...). */
function viewportOf(variants: readonly string[]): Viewport | null {
  if (variants.length === 0) return "desktop";
  if (variants.length === 1 && (variants[0] === "tablet" || variants[0] === "mobile")) return variants[0];
  return null;
}

/** The settings of one token, and the screen size they are for. */
function readToken(token: string, theme: TailwindTheme): { viewport: Viewport; settings: Setting[] } | null {
  const { variants, utility } = splitVariants(token);
  const viewport = viewportOf(variants);
  const settings = viewport ? settingsOf(utility, theme) : null;
  return viewport && settings ? { viewport, settings } : null;
}

/** The controls' view of these classes: what each screen size sets itself, nothing inherited. */
export function styleFromClasses(classes: string, theme: TailwindTheme): BlockStyle {
  const found: (Setting & { viewport: Viewport })[] = [];
  for (const token of tokensOf(classes)) {
    const read = readToken(token, theme);
    if (read) found.push(...read.settings.map((setting) => ({ ...setting, viewport: read.viewport })));
  }
  found.sort((a, b) => a.rank - b.rank);
  const style: Record<string, Partial<Record<Viewport, unknown>>> = {};
  for (const { viewport, prop, value } of found) {
    const sides = /^(padding|margin)\.(top|right|bottom|left)$/.exec(prop);
    if (sides) {
      const area = (style[sides[1]] ??= {});
      area[viewport] = { ...(area[viewport] as StyleSides | undefined), [sides[2]]: value };
    } else {
      const entry = (style[prop] ??= {});
      entry[viewport] = value;
    }
  }
  for (const viewport of VIEWPORTS) {
    const display = (style.display as StyleValue | undefined)?.[viewport];
    const direction = (style.flexDirection as StyleValue | undefined)?.[viewport];
    const layout = display === "grid" ? "grid" : display === "flex" ? (direction === "column" ? "stack" : "row") : undefined;
    if (layout) (style.layout ??= {})[viewport] = layout;
    // A width that comes with a maximum from the project is one of the named widths.
    const maxWidth = (style.maxWidth as StyleValue | undefined)?.[viewport];
    const width = (style.width as StyleValue | undefined)?.[viewport];
    if (width === "100%") {
      const named = maxWidth === "var(--ma-content-width)" ? "content" : maxWidth === "var(--ma-wide-width)" ? "wide" : "full";
      (style.width as StyleValue)[viewport] = named;
      if (named !== "full") {
        delete (style.maxWidth as StyleValue)[viewport];
        if (Object.keys(style.maxWidth as StyleValue).length === 0) delete style.maxWidth;
      }
    }
  }
  delete style.display;
  delete style.flexDirection;
  return style as BlockStyle;
}

// ---- Writing

const quote = (value: string) => value.trim().replace(/\s+/g, "_");
const px = (value: string) => /^(-?[\d.]+)px$/.exec(value)?.[1];
const named = (map: Readonly<Record<string, string>>, value: string): string | undefined =>
  Object.entries(map).find(([, candidate]) => hex(candidate) === hex(value) || candidate === value)?.[0];

/** A length as a class: a step of the scale when it is one, otherwise in brackets. */
function lengthToken(prefix: string, value: string, theme: TailwindTheme): string {
  if (value === "100%") return `${prefix}-full`;
  if (value === "auto") return `${prefix}-auto`;
  if (value === "1px") return `${prefix}-px`;
  const pixels = px(value);
  if (pixels !== undefined && Number(pixels) >= 0 && Number(pixels) <= 384 && (Number(pixels) / theme.spacing) % 0.5 === 0) return `${prefix}-${num(Number(pixels) / theme.spacing)}`;
  return `${prefix}-[${quote(value)}]`;
}

function colorToken(prefix: string, value: string, theme: TailwindTheme): string {
  const name = named(theme.colors, value);
  if (name) return `${prefix}-${name}`;
  return `${prefix}-[${/^(#|rgb|hsl|oklch|oklab)/.test(value) ? "" : "color:"}${quote(value)}]`;
}

function spacingTokens(area: "p" | "m", sides: StyleSides, theme: TailwindTheme): string[] {
  const [top, right, bottom, left] = SIDES.map((side) => sides[side]);
  if (top !== undefined && top === right && top === bottom && top === left) return [lengthToken(area, top, theme)];
  const tokens: string[] = [];
  if (left !== undefined && left === right) tokens.push(lengthToken(`${area}x`, left, theme));
  else {
    if (left !== undefined) tokens.push(lengthToken(`${area}l`, left, theme));
    if (right !== undefined) tokens.push(lengthToken(`${area}r`, right, theme));
  }
  if (top !== undefined && top === bottom) tokens.push(lengthToken(`${area}y`, top, theme));
  else {
    if (top !== undefined) tokens.push(lengthToken(`${area}t`, top, theme));
    if (bottom !== undefined) tokens.push(lengthToken(`${area}b`, bottom, theme));
  }
  return tokens;
}

/** One group of controls: what it sets, how to read it from a style, and the classes that say it. */
interface Group {
  props: readonly Prop[];
  /** Settings that must go too for this change, when they are more than `props`. */
  alsoFor?: (was: unknown, now: unknown) => readonly Prop[];
  read: (style: BlockStyle, viewport: Viewport) => unknown;
  write: (value: never, theme: TailwindTheme) => string[];
}

const single = (key: keyof BlockStyle, props: readonly Prop[], write: (value: string, theme: TailwindTheme) => string): Group => ({
  props,
  read: (style, viewport) => (style[key] as StyleValue | undefined)?.[viewport],
  write: ((value: string | undefined, theme: TailwindTheme) => (value ? [write(value, theme)] : [])) as Group["write"],
});

const side = (area: "padding" | "margin"): Group => ({
  props: SIDES.map((name) => `${area}.${name}` as Prop),
  read: (style, viewport) => style[area]?.[viewport],
  write: ((value: StyleSides | undefined, theme: TailwindTheme) => (value ? spacingTokens(area === "padding" ? "p" : "m", value, theme) : [])) as Group["write"],
});

const GROUPS: Group[] = [
  side("padding"),
  side("margin"),
  single("gap", ["gap"], (value, theme) => lengthToken("gap", value, theme)),
  {
    props: ["width"],
    // A named width brings a maximum with it, so changing from or to one changes that maximum too.
    alsoFor: (was, now) => ([was, now].some((value) => value === "content" || value === "wide") ? ["maxWidth"] : []),
    read: (style, viewport) => style.width?.[viewport],
    write: ((value: string | undefined, theme: TailwindTheme) => {
      if (!value) return [];
      if (value === "content" || value === "wide") return ["w-full", `max-w-[var(--ma-${value}-width)]`];
      return [value === "full" ? "w-full" : lengthToken("w", value, theme)];
    }) as Group["write"],
  },
  single("height", ["height"], (value, theme) => lengthToken("h", value, theme)),
  single("minWidth", ["minWidth"], (value, theme) => lengthToken("min-w", value, theme)),
  single("minHeight", ["minHeight"], (value, theme) => lengthToken("min-h", value, theme)),
  single("maxWidth", ["maxWidth"], (value, theme) => lengthToken("max-w", value, theme)),
  single("maxHeight", ["maxHeight"], (value, theme) => lengthToken("max-h", value, theme)),
  single("overflow", ["overflow"], (value) => `overflow-${value}`),
  single("aspectRatio", ["aspectRatio"], (value) => `aspect-[${quote(value.replace(/\s*\/\s*/, "/"))}]`),
  {
    props: ["display", "flexDirection"],
    read: (style, viewport) => style.layout?.[viewport],
    write: ((value: string | undefined) => (value === "grid" ? ["grid"] : value === "row" ? ["flex", "flex-row"] : value === "stack" ? ["flex", "flex-col"] : [])) as Group["write"],
  },
  single("columns", ["columns"], (value) => `grid-cols-${Math.max(1, Math.min(12, Number(value) || 1))}`),
  single("wrap", ["wrap"], (value) => (value === "wrap" ? "flex-wrap" : "flex-nowrap")),
  single("alignItems", ["alignItems"], (value) => `items-${value}`),
  single("justifyContent", ["justifyContent"], (value) => `justify-${value.replace("space-", "")}`),
  single("color", ["color"], (value, theme) => colorToken("text", value, theme)),
  single("background", ["background"], (value, theme) => colorToken("bg", value, theme)),
  single("fontFamily", ["fontFamily"], (value, theme) => {
    const name = named(theme.fontFamily, value);
    return name ? `font-${name}` : `font-[family-name:${quote(value)}]`;
  }),
  single("fontSize", ["fontSize"], (value, theme) => {
    const name = named(theme.fontSize, value);
    return name ? `text-${name}` : `text-[${isLength(value) ? "" : "length:"}${quote(value)}]`;
  }),
  single("fontWeight", ["fontWeight"], (value, theme) => {
    const name = named(theme.fontWeight, value);
    return name ? `font-${name}` : `font-[${quote(value)}]`;
  }),
  single("lineHeight", ["lineHeight"], (value, theme) => {
    const name = named(theme.leading, value);
    return name ? `leading-${name}` : `leading-[${quote(value)}]`;
  }),
  single("letterSpacing", ["letterSpacing"], (value, theme) => {
    const name = named(theme.tracking, value);
    return name ? `tracking-${name}` : `tracking-[${quote(value)}]`;
  }),
  single("textAlign", ["textAlign"], (value) => `text-${value}`),
  single("borderColor", ["borderColor"], (value, theme) => colorToken("border", value, theme)),
  single("borderWidth", ["borderWidth"], (value) => (value === "1px" ? "border" : ["0px", "2px", "4px", "8px"].includes(value) ? `border-${px(value)}` : `border-[${quote(value)}]`)),
  single("borderStyle", ["borderStyle"], (value) => `border-${value}`),
  single("borderRadius", ["borderRadius"], (value, theme) => {
    if (value === "0px") return "rounded-none";
    if (value === "9999px") return "rounded-full";
    const name = named(theme.radius, value);
    return name ? `rounded-${name}` : `rounded-[${quote(value)}]`;
  }),
  single("objectFit", ["objectFit"], (value) => `object-${value}`),
];

/** Equal as values, whatever order the keys of an object were written in. */
const same = (a: unknown, b: unknown) => {
  const plain = (value: unknown): unknown =>
    value && typeof value === "object" ? Object.fromEntries(Object.entries(value).sort(([x], [y]) => x.localeCompare(y)).map(([key, inner]) => [key, plain(inner)])) : value;
  return JSON.stringify(plain(a) ?? null) === JSON.stringify(plain(b) ?? null);
};

/**
 * The classes with the changes between the style they read as and `next` made: a group of controls that changed has
 * its old classes for that screen size taken out and its new ones put at the end. The rest are left as they are.
 */
export function applyStyleToClasses(classes: string, next: BlockStyle, theme: TailwindTheme): string {
  const before = styleFromClasses(classes, theme);
  let tokens = tokensOf(classes);
  for (const viewport of VIEWPORTS) {
    for (const group of GROUPS) {
      const was = group.read(before, viewport);
      const now = group.read(next, viewport);
      if (same(was, now)) continue;
      const touched = [...group.props, ...(group.alsoFor?.(was, now) ?? [])];
      tokens = tokens.filter((token) => {
        const read = readToken(token, theme);
        return !(read && read.viewport === viewport && read.settings.some((setting) => touched.includes(setting.prop)));
      });
      tokens.push(...(group.write as (value: unknown, theme: TailwindTheme) => string[])(now, theme).map((token) => `${VARIANT[viewport]}${token}`));
    }
  }
  return tokens.join(" ");
}
