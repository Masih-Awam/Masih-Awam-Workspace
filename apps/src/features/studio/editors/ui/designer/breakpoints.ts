import type { Viewport } from "@/domain/model";

export type BreakpointPreset = "desktop" | "tablet" | "mobileLandscape" | "mobile";
export type ZoomMode = "fit" | 50 | 75 | 100 | 125;

export const DESIGNER_BREAKPOINTS: readonly {
  id: BreakpointPreset;
  viewport: Viewport;
  width: number;
  label: string;
}[] = [
  { id: "desktop", viewport: "desktop", width: 1200, label: "Desktop (1200px)" },
  { id: "tablet", viewport: "tablet", width: 768, label: "Tablet (768px)" },
  { id: "mobileLandscape", viewport: "mobile", width: 568, label: "Mobile Landscape (568px)" },
  { id: "mobile", viewport: "mobile", width: 390, label: "Mobile Portrait (390px)" },
];
