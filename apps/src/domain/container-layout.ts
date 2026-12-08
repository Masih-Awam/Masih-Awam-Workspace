export type ContainerDirection = "vertical" | "horizontal";

export const CONTAINER_DIRECTIONS = [
  { id: "vertical", label: "Vertical" },
  { id: "horizontal", label: "Horizontal" },
] as const;

export const CONTAINER_GAP_PRESETS = [0, 4, 8, 12, 16, 24, 32] as const;

export const CONTAINER_ALIGNS = [
  { id: "start", label: "Start" },
  { id: "center", label: "Center" },
  { id: "end", label: "End" },
  { id: "stretch", label: "Stretch" },
] as const;

const STANDARD_TAILWIND_STEPS = new Set([0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 14, 16]);

const ALIGN_TOKENS: Record<string, string> = {
  start: "items-start",
  center: "items-center",
  end: "items-end",
  stretch: "items-stretch",
};

const DIRECTION_TOKEN_RE = /^(flex|grid|flex-col|flex-row|flex-wrap|(?:sm:|md:|lg:|xl:)?flex-(?:col|row)|(?:sm:|md:|lg:|xl:)?grid-cols-\S+)$/;
const GAP_TOKEN_RE = /^gap-\S+$/;
const ALIGN_TOKEN_RE = /^items-\S+$/;

/** Converts a pixel gap value to a standard Tailwind `gap-*` token or arbitrary `gap-[Npx]`. */
export function gapClassForPx(px: number): string {
  const n = Number.isFinite(px) ? Math.max(0, Math.round(px)) : 16;
  if (n % 4 === 0 && STANDARD_TAILWIND_STEPS.has(n / 4)) {
    return `gap-${n / 4}`;
  }
  return `gap-[${n}px]`;
}

/** Reads Figma/Framer-style Direction (vertical/horizontal), Gap (px), and Align from a container's classes. */
export function readContainerLayout(
  classes: string,
  props?: Record<string, string>,
): { direction: ContainerDirection; gapPx: number; align: string } {
  const tokens = classes.split(/\s+/).filter(Boolean);
  const has = (t: string) => tokens.includes(t);

  const isHorizontal =
    has("flex-row") ||
    has("md:flex-row") ||
    has("lg:flex-row") ||
    tokens.some((t) => /^(?:sm:|md:|lg:|xl:)?grid-cols-[2-9]/.test(t)) ||
    (!has("flex-col") && props?.layout === "row");
  const direction: ContainerDirection = isHorizontal ? "horizontal" : "vertical";

  let gapPx = 16;
  for (const t of tokens) {
    const arb = /^gap-\[(\d+)px\]$/.exec(t);
    if (arb) {
      gapPx = Number(arb[1]);
      continue;
    }
    const tw = /^gap-(\d+(?:\.\d+)?)$/.exec(t);
    if (tw) {
      gapPx = Math.round(Number(tw[1]) * 4);
    }
  }

  let align = "stretch";
  if (has("items-start")) align = "start";
  else if (has("items-center")) align = "center";
  else if (has("items-end")) align = "end";

  return { direction, gapPx, align };
}

/** Applies Direction (vertical/horizontal), Gap (px), or Align updates while preserving unrelated classes. */
export function applyContainerLayout(
  classes: string,
  change: { direction?: ContainerDirection; gapPx?: number; align?: string },
): { classes: string; layoutProp?: string } {
  let tokens = classes.split(/\s+/).filter(Boolean);
  let layoutProp: string | undefined;

  if (change.direction !== undefined) {
    tokens = tokens.filter((t) => !DIRECTION_TOKEN_RE.test(t));
    const dirTokens = change.direction === "horizontal" ? ["flex", "flex-row", "flex-wrap"] : ["flex", "flex-col"];
    tokens = [...dirTokens, ...tokens];
    layoutProp = change.direction === "horizontal" ? "row" : "column";
  }

  if (change.gapPx !== undefined) {
    tokens = tokens.filter((t) => !GAP_TOKEN_RE.test(t));
    tokens.push(gapClassForPx(change.gapPx));
  }

  if (change.align !== undefined && ALIGN_TOKENS[change.align]) {
    tokens = tokens.filter((t) => !ALIGN_TOKEN_RE.test(t));
    tokens.push(ALIGN_TOKENS[change.align]);
  }

  return { classes: tokens.join(" "), ...(layoutProp ? { layoutProp } : {}) };
}
