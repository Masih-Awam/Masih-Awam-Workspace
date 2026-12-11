import { contrastRatio } from "./contrast";

/**
 * OKLCH helpers for a brand color: the colors that go with a primary (its text, its hover and pressed shades, its focus
 * ring), derived in a perceptual space so any color a person picks ends up with text that meets WCAG 2.2 AA.
 * Pure functions on `#rrggbb` strings; nothing here touches the page.
 */

export interface Oklch {
  /** Lightness, 0 (black) to 1 (white). */
  l: number;
  /** Chroma, 0 (gray) up to about 0.37. */
  c: number;
  /** Hue in degrees, 0 to 360. */
  h: number;
}

type Rgb = [number, number, number];

function parseHex(hex: string): Rgb | null {
  const v = hex.trim().replace(/^#/, "");
  const full = v.length === 3 ? [...v].map((c) => c + c).join("") : v;
  if (!/^[0-9a-f]{6}$/i.test(full)) return null;
  return [0, 2, 4].map((i) => parseInt(full.slice(i, i + 2), 16) / 255) as Rgb;
}

const toLinear = (c: number) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
const fromLinear = (c: number) => (c <= 0.0031308 ? c * 12.92 : 1.055 * c ** (1 / 2.4) - 0.055);

function toHex([r, g, b]: Rgb): string {
  const byte = (c: number) => Math.round(Math.min(1, Math.max(0, c)) * 255).toString(16).padStart(2, "0");
  return `#${byte(r)}${byte(g)}${byte(b)}`;
}

/** A `#rrggbb` (or `#rgb`) color in OKLCH, or null when it is not one. */
export function hexToOklch(hex: string): Oklch | null {
  const rgb = parseHex(hex);
  if (!rgb) return null;
  const [r, g, b] = rgb.map(toLinear) as Rgb;
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  const L = 0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s;
  const a = 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s;
  const bb = 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s;
  const c = Math.hypot(a, bb);
  const h = c < 1e-6 ? 0 : ((Math.atan2(bb, a) * 180) / Math.PI + 360) % 360;
  return { l: L, c, h };
}

function oklchToLinear({ l, c, h }: Oklch): Rgb {
  const a = c * Math.cos((h * Math.PI) / 180);
  const b = c * Math.sin((h * Math.PI) / 180);
  const l_ = (l + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m_ = (l - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s_ = (l - 0.0894841775 * a - 1.291485548 * b) ** 3;
  return [
    4.0767416621 * l_ - 3.3077115913 * m_ + 0.2309699292 * s_,
    -1.2684380046 * l_ + 2.6097574011 * m_ - 0.3413193965 * s_,
    -0.0041960863 * l_ - 0.7034186147 * m_ + 1.707614701 * s_,
  ];
}

const inGamut = (rgb: Rgb) => rgb.every((c) => c >= -1e-6 && c <= 1 + 1e-6);

/** An OKLCH color as `#rrggbb`. One that sRGB cannot show keeps its lightness and hue and gives up chroma until it fits. */
export function oklchToHex(color: Oklch): string {
  const l = Math.min(1, Math.max(0, color.l));
  let lo = 0;
  let hi = Math.max(0, color.c);
  let rgb = oklchToLinear({ l, c: hi, h: color.h });
  if (!inGamut(rgb)) {
    for (let i = 0; i < 24; i++) {
      const mid = (lo + hi) / 2;
      if (inGamut(oklchToLinear({ l, c: mid, h: color.h }))) lo = mid;
      else hi = mid;
    }
    rgb = oklchToLinear({ l, c: lo, h: color.h });
  }
  return toHex(rgb.map(fromLinear) as Rgb);
}

export interface BrandColors {
  primary: string;
  /** The text on the primary color: white or near-black, whichever reads better. */
  primaryForeground: string;
  /** The primary color under the pointer. */
  hover: string;
  /** The primary color while pressed. */
  active: string;
  /** The focus ring, at least 3:1 against the background. */
  ring: string;
}

const TEXT_AA = 4.5;
const LIGHT_TEXT = "#ffffff";
const DARK_TEXT = "#09090b";
const BLACK = "#000000";
const UI_AA = 3;

/**
 * White or near-black text on a color, whichever has more contrast. For the few mid-tone colors where neither reaches
 * 4.5:1, pure black does (white or black always reaches at least 4.58:1).
 */
export function readableOn(background: string): string | null {
  const light = contrastRatio(LIGHT_TEXT, background);
  const dark = contrastRatio(DARK_TEXT, background);
  if (light === null || dark === null) return null;
  const best = light >= dark ? LIGHT_TEXT : DARK_TEXT;
  if (Math.max(light, dark) >= TEXT_AA) return best;
  return (contrastRatio(BLACK, background) ?? 0) >= (contrastRatio(LIGHT_TEXT, background) ?? 0) ? BLACK : LIGHT_TEXT;
}

/** Moves a color's lightness by `delta`, but not so far that `text` stops being readable on it. */
function shade(base: Oklch, delta: number, text: string): string {
  for (let step = 1; step >= 0; step -= 0.25) {
    const color = oklchToHex({ ...base, l: base.l + delta * step });
    if ((contrastRatio(text, color) ?? 0) >= TEXT_AA) return color;
  }
  return oklchToHex(base);
}

/**
 * The colors that go with a brand primary: text that meets 4.5:1 on it, hover and pressed shades that keep that text
 * readable, and a focus ring that meets 3:1 against `background` (white unless told). Null when `primary` is not a hex color.
 */
export function deriveBrandColors(primary: string, options: { background?: string } = {}): BrandColors | null {
  const base = hexToOklch(primary);
  const text = readableOn(primary);
  if (!base || !text) return null;
  const background = options.background ?? "#ffffff";
  const backgroundLightness = hexToOklch(background)?.l;
  if (backgroundLightness === undefined) return null;

  // The shades move away from the text color, so the text only gets easier to read: under light text the color gets darker,
  // under dark text lighter. A color too light to get lighter goes the other way, and keeps its text readable by checking.
  const awayFromText = text === LIGHT_TEXT ? -1 : 1;
  const direction = awayFromText === 1 && base.l + 0.1 > 0.97 ? -1 : awayFromText;
  const hover = shade(base, direction * 0.05, text);
  const active = shade(base, direction * 0.1, text);

  // The ring is the primary, pushed away from the background until it can be seen.
  let ring = oklchToHex(base);
  const away = backgroundLightness > 0.5 ? -1 : 1;
  for (let i = 0; i < 40 && (contrastRatio(ring, background) ?? 0) < UI_AA; i++) {
    ring = oklchToHex({ ...base, l: base.l + away * 0.025 * (i + 1) });
  }
  return { primary: oklchToHex(base), primaryForeground: text, hover, active, ring };
}
