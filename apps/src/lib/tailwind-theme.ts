import theme from "tailwindcss/theme.css?raw";
import { STUDIO_COLORS } from "@/domain/design-system";
import type { TailwindTheme } from "@/domain/tailwind-style";

/** An OKLCH color as the hex a color field can show. */
export function oklchToHex(lightness: number, chroma: number, hue: number): string {
  const a = chroma * Math.cos((hue * Math.PI) / 180);
  const b = chroma * Math.sin((hue * Math.PI) / 180);
  const l = (lightness + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m = (lightness - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s = (lightness - 0.0894841775 * a - 1.291485548 * b) ** 3;
  const linear = [4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s, -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s, -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s];
  return `#${linear
    .map((value) => {
      const clamped = Math.min(1, Math.max(0, value));
      const encoded = clamped <= 0.0031308 ? 12.92 * clamped : 1.055 * clamped ** (1 / 2.4) - 0.055;
      return Math.round(encoded * 255).toString(16).padStart(2, "0");
    })
    .join("")}`;
}

const rem = (value: string) => `${Math.round(Number(value) * 16 * 100) / 100}px`;

function collect(source: string, pattern: RegExp, convert: (value: string) => string | undefined): Record<string, string> {
  const found: Record<string, string> = {};
  for (const [, name, value] of source.matchAll(pattern)) {
    const converted = convert(value.trim());
    if (converted !== undefined) found[name] = converted;
  }
  return found;
}

/** What Tailwind's names mean, read out of Tailwind's own theme, so the controls and the classes always agree. */
export function parseTheme(source: string): TailwindTheme {
  const spacing = /--spacing:\s*([\d.]+)rem/.exec(source);
  return {
    spacing: spacing ? Number(spacing[1]) * 16 : 4,
    colors: {
      ...collect(source, /--color-([a-z0-9-]+):\s*([^;]+);/g, (value) => {
        const oklch = /^oklch\(\s*([\d.]+)%\s+([\d.]+)\s+([\d.]+)/.exec(value);
        if (oklch) return oklchToHex(Number(oklch[1]) / 100, Number(oklch[2]), Number(oklch[3]));
        return value.startsWith("#") ? value : undefined;
      }),
      transparent: "transparent",
      current: "currentColor",
      ...Object.fromEntries(STUDIO_COLORS.map((name) => [name, `var(--${name})`])),
    },
    radius: collect(source, /--radius-([a-z0-9]+):\s*([\d.]+)rem/g, rem),
    fontSize: collect(source, /--text-([a-z0-9]+):\s*([\d.]+)rem/g, rem),
    fontWeight: collect(source, /--font-weight-([a-z]+):\s*(\d+)/g, (value) => value),
    leading: collect(source, /--leading-([a-z]+):\s*([\d.]+)\s*;/g, (value) => value),
    tracking: collect(source, /--tracking-([a-z]+):\s*(-?[\d.]+em)/g, (value) => value),
    fontFamily: collect(source, /--font-(sans|serif|mono):\s*([^;]+);/g, (value) => value.replace(/\s+/g, " ")),
  };
}

export const tailwindTheme: TailwindTheme = parseTheme(theme);
