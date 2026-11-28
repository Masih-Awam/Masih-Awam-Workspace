export type Layout = "mobile" | "tablet" | "desktop";

/** Same widths as Tailwind's `md` and `lg`, so classes and the Studio structure switch together. */
const TABLET_MIN = 768;
const DESKTOP_MIN = 1024;

export function layoutFor(width: number): Layout {
  if (width >= DESKTOP_MIN) return "desktop";
  return width >= TABLET_MIN ? "tablet" : "mobile";
}
