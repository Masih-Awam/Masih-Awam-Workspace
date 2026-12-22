import { contrastRatio } from "@/domain/contrast";

export interface RgbaColor {
  r: number;
  g: number;
  b: number;
  a: number;
}

export interface HsbColor {
  h: number;
  s: number;
  b: number;
}

export const clamp = (n: number, min: number, max: number): number => Math.min(max, Math.max(min, n));

export function rgbToHex(r: number, g: number, b: number): string {
  const hex = (v: number) => clamp(Math.round(v), 0, 255).toString(16).padStart(2, "0");
  return `#${hex(r)}${hex(g)}${hex(b)}`;
}

export function hexToRgb(raw: string): { r: number; g: number; b: number } | null {
  const clean = raw.trim().replace(/^#/, "");
  const full =
    clean.length === 3 || clean.length === 4
      ? [...clean.slice(0, 3)].map((c) => c + c).join("")
      : clean.length === 6 || clean.length === 8
        ? clean.slice(0, 6)
        : "";
  if (!/^[0-9a-f]{6}$/i.test(full)) return null;
  return {
    r: Number.parseInt(full.slice(0, 2), 16),
    g: Number.parseInt(full.slice(2, 4), 16),
    b: Number.parseInt(full.slice(4, 6), 16),
  };
}

export function rgbToHsb(r: number, g: number, b: number): HsbColor {
  const rn = clamp(r, 0, 255) / 255;
  const gn = clamp(g, 0, 255) / 255;
  const bn = clamp(b, 0, 255) / 255;
  const max = Math.max(rn, gn, bn);
  const min = Math.min(rn, gn, bn);
  const delta = max - min;
  let h = 0;
  if (delta !== 0) {
    if (max === rn) h = 60 * (((gn - bn) / delta) % 6);
    else if (max === gn) h = 60 * ((bn - rn) / delta + 2);
    else h = 60 * ((rn - gn) / delta + 4);
  }
  if (h < 0) h += 360;
  const s = max === 0 ? 0 : (delta / max) * 100;
  return { h: Math.round(h), s: Math.round(s), b: Math.round(max * 100) };
}

export function hsbToRgb(h: number, s: number, b: number): { r: number; g: number; b: number } {
  const hue = ((h % 360) + 360) % 360;
  const sat = clamp(s, 0, 100) / 100;
  const val = clamp(b, 0, 100) / 100;
  const c = val * sat;
  const x = c * (1 - Math.abs(((hue / 60) % 2) - 1));
  const m = val - c;
  let rn: number;
  let gn: number;
  let bn: number;
  if (hue < 60) [rn, gn, bn] = [c, x, 0];
  else if (hue < 120) [rn, gn, bn] = [x, c, 0];
  else if (hue < 180) [rn, gn, bn] = [0, c, x];
  else if (hue < 240) [rn, gn, bn] = [0, x, c];
  else if (hue < 300) [rn, gn, bn] = [x, 0, c];
  else [rn, gn, bn] = [c, 0, x];
  return {
    r: Math.round((rn + m) * 255),
    g: Math.round((gn + m) * 255),
    b: Math.round((bn + m) * 255),
  };
}

export function hexToHsb(hex: string): HsbColor {
  const rgb = hexToRgb(hex) ?? { r: 41, g: 45, b: 50 };
  return rgbToHsb(rgb.r, rgb.g, rgb.b);
}

export function hsbToHex(h: number, s: number, b: number): string {
  const { r, g, b: blue } = hsbToRgb(h, s, b);
  return rgbToHex(r, g, blue);
}

/** Parses `#rgb`, `#rrggbb`, `#rrggbbaa`, `rgb(...)`, or `rgba(...)`. Returns null for CSS vars or keywords. */
export function parseColor(raw: string | undefined): RgbaColor | null {
  const value = (raw ?? "").trim();
  if (!value) return null;
  if (value.startsWith("#")) {
    const rgb = hexToRgb(value);
    if (!rgb) return null;
    const clean = value.slice(1);
    let a = 100;
    if (clean.length === 4) a = Math.round((Number.parseInt(clean[3] + clean[3], 16) / 255) * 100);
    else if (clean.length === 8) a = Math.round((Number.parseInt(clean.slice(6, 8), 16) / 255) * 100);
    return { ...rgb, a };
  }
  const rgba = /^rgba?\(\s*([\d.]+)\s*[,\s]\s*([\d.]+)\s*[,\s]\s*([\d.]+)(?:\s*[,/]\s*([\d.]+%?))?\s*\)$/i.exec(value);
  if (!rgba) return null;
  let a = 100;
  if (rgba[4] !== undefined) {
    a = rgba[4].endsWith("%") ? clamp(Math.round(Number.parseFloat(rgba[4])), 0, 100) : clamp(Math.round(Number.parseFloat(rgba[4]) * 100), 0, 100);
  }
  return {
    r: clamp(Math.round(Number.parseFloat(rgba[1])), 0, 255),
    g: clamp(Math.round(Number.parseFloat(rgba[2])), 0, 255),
    b: clamp(Math.round(Number.parseFloat(rgba[3])), 0, 255),
    a,
  };
}

export function formatColorWithAlpha(hex: string, alphaPercent: number): string {
  const rgb = hexToRgb(hex) ?? { r: 41, g: 45, b: 50 };
  const alpha = clamp(Math.round(alphaPercent), 0, 100);
  if (alpha >= 100) return rgbToHex(rgb.r, rgb.g, rgb.b);
  return `rgba(${rgb.r}, ${rgb.g}, ${rgb.b}, ${Number((alpha / 100).toFixed(2))})`;
}

export type ContrastGrade = "AAA" | "AA" | "AA Large" | "Fail";

export function contrastGrade(ratio: number | null): ContrastGrade | null {
  if (ratio === null) return null;
  if (ratio >= 7) return "AAA";
  if (ratio >= 4.5) return "AA";
  if (ratio >= 3) return "AA Large";
  return "Fail";
}

export function computeContrastInfo(foregroundHex: string, backgroundRaw: string | undefined): { ratio: number; grade: ContrastGrade } | null {
  const bg = parseColor(backgroundRaw) ?? { r: 255, g: 255, b: 255, a: 100 };
  const bgHex = rgbToHex(bg.r, bg.g, bg.b);
  const ratio = contrastRatio(foregroundHex, bgHex);
  if (ratio === null) return null;
  return { ratio, grade: contrastGrade(ratio) ?? "Fail" };
}
