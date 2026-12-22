import { useState, type CSSProperties } from "react";
import { IconThemeProvider } from "@/components/DesignSystemIcon";
import { darkPalette, pageVariables, scopedMicroInteractionCss, scopedStructuralCss } from "@/domain/design-system";
import { normalizeIconLibrary, normalizeIconWeight } from "@/domain/icon-libraries";
import type { DesignTokensElement } from "@/domain/model";
import type { StyleId } from "@/domain/theme-presets";
import { cn } from "@/lib/utils";
import { ComponentsPreviewView, DashboardPreviewView, LandingPreviewView } from "./DesignTokensPreviewViews";

export type PreviewTemplate = "dashboard" | "landing" | "components";

const PREVIEW_TEMPLATES: readonly { id: PreviewTemplate; label: string }[] = [
  { id: "dashboard", label: "Dashboard" },
  { id: "landing", label: "Landing" },
  { id: "components", label: "Components" },
];

const PREVIEW_MOTION_CSS = `
[data-testid="design-system-preview"] .ma-preview-enter {
  animation: maPreviewEnter 260ms cubic-bezier(0.22, 1, 0.36, 1) both;
}
@keyframes maPreviewEnter {
  from { opacity: 0; transform: translateY(6px) scale(0.992); }
  to { opacity: 1; transform: translateY(0) scale(1); }
}
@media (prefers-reduced-motion: reduce) {
  [data-testid="design-system-preview"] .ma-preview-enter { animation: none; }
}
`;

interface DesignTokensPreviewProps {
  element: DesignTokensElement;
  previewMode: "light" | "dark";
  styleId: StyleId;
  activeStyleLabel: string;
  activePrimaryLabel: string;
  activeFontLabel: string;
  activeIconLibraryLabel: string;
}

/**
 * Interactive 3-mode live preview (Dashboard, Landing, Components) showing how the active Design System Style,
 * palette, typography, radius, imagery, and structural tokens look across real UI components.
 */
export function DesignTokensPreview({
  element,
  previewMode,
  styleId,
  activeStyleLabel,
  activePrimaryLabel,
  activeFontLabel,
  activeIconLibraryLabel,
}: DesignTokensPreviewProps) {
  const [template, setTemplate] = useState<PreviewTemplate>("dashboard");

  const previewPalette = previewMode === "dark" ? { ...element.colors, ...darkPalette(element) } : element.colors;
  const previewVars = pageVariables(element, previewMode) as CSSProperties;
  const scopedCss = scopedStructuralCss(element, '[data-testid="design-system-preview"]');

  return (
    <div className="grid min-w-0 gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div role="group" aria-label="Preview template" className="inline-flex items-center gap-0.5 rounded-lg border border-border bg-muted/50 p-0.5">
          {PREVIEW_TEMPLATES.map(({ id, label }) => {
            const selected = template === id;
            return (
              <button
                key={id}
                type="button"
                aria-pressed={selected}
                onClick={() => setTemplate(id)}
                className={cn(
                  "rounded-md px-2.5 py-1 text-xs font-medium transition-colors",
                  selected ? "bg-background text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground",
                )}
              >
                {label}
              </button>
            );
          })}
        </div>
        <span className="truncate text-xs text-muted-foreground">
          {activeStyleLabel} · {activePrimaryLabel} · {activeFontLabel} · {activeIconLibraryLabel} · {element.radius}
        </span>
      </div>

      <div
        data-testid="design-system-preview"
        data-preview-mode={previewMode}
        data-style={styleId}
        data-preview-template={template}
        className="min-w-0 rounded-xl border border-border p-5 transition-all"
        style={{
          ...previewVars,
          backgroundColor: previewPalette.background,
          color: previewPalette.foreground,
          fontFamily: element.fonts.sans,
        }}
      >
        <style>{`${PREVIEW_MOTION_CSS}\n${scopedMicroInteractionCss('[data-testid="design-system-preview"]')}\n${scopedCss}`}</style>
        <IconThemeProvider library={normalizeIconLibrary(element.iconLibrary)} weight={normalizeIconWeight(element.iconWeight)}>
          <div key={template} className="ma-preview-enter">
            {template === "dashboard" && <DashboardPreviewView />}
            {template === "landing" && <LandingPreviewView />}
            {template === "components" && <ComponentsPreviewView activeStyleLabel={activeStyleLabel} />}
          </div>
        </IconThemeProvider>
      </div>
    </div>
  );
}
