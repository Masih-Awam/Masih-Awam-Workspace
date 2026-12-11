/** WCAG 2.2 contrast between colors given as `#rrggbb` (or `#rgb`). Anything else has no ratio. */

function channels(hex: string): [number, number, number] | null {
  const v = hex.trim().replace(/^#/, "");
  const full = v.length === 3 ? [...v].map((c) => c + c).join("") : v;
  if (!/^[0-9a-f]{6}$/i.test(full)) return null;
  return [0, 2, 4].map((i) => parseInt(full.slice(i, i + 2), 16)) as [number, number, number];
}

function luminance([r, g, b]: [number, number, number]): number {
  const lin = (c: number) => {
    const s = c / 255;
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
}

/** The contrast ratio of two colors, 1 to 21, or null when either is not a hex color. */
export function contrastRatio(a: string, b: string): number | null {
  const ca = channels(a);
  const cb = channels(b);
  if (!ca || !cb) return null;
  const [hi, lo] = [luminance(ca), luminance(cb)].sort((x, y) => y - x) as [number, number];
  return (hi + 0.05) / (lo + 0.05);
}

export interface ContrastCheck {
  label: string;
  foreground: string;
  background: string;
  /** What the pair must reach: 4.5 for text, 3 for a control or a focus ring. */
  required: number;
  ratio: number | null;
  pass: boolean;
}

const TEXT_PAIRS: readonly [string, string, string][] = [
  ["Text on background", "foreground", "background"],
  ["Text on card", "card-foreground", "card"],
  ["Text on popover", "popover-foreground", "popover"],
  ["Text on primary", "primary-foreground", "primary"],
  ["Text on secondary", "secondary-foreground", "secondary"],
  ["Muted text on background", "muted-foreground", "background"],
  ["Text on accent", "accent-foreground", "accent"],
  ["Text on destructive", "destructive-foreground", "destructive"],
];

const UI_PAIRS: readonly [string, string, string][] = [
  ["Primary against background", "primary", "background"],
  ["Focus ring against background", "ring", "background"],
];

/** The pairs of a palette that WCAG 2.2 AA asks for: 4.5:1 for text, 3:1 for a control and a focus ring. */
export function contrastChecks(palette: Readonly<Record<string, string>>): ContrastCheck[] {
  const check = ([label, fg, bg]: readonly [string, string, string], required: number): ContrastCheck => {
    const foreground = palette[fg] ?? "";
    const background = palette[bg] ?? "";
    const ratio = contrastRatio(foreground, background);
    return { label, foreground, background, required, ratio, pass: ratio !== null && ratio >= required };
  };
  return [...TEXT_PAIRS.map((p) => check(p, 4.5)), ...UI_PAIRS.map((p) => check(p, 3))];
}
