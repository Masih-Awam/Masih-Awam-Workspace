import { useEffect, useState } from "react";
import { Check, ChevronRight, Contrast, Layers, Moon, Paintbrush, RotateCcw, SlidersHorizontal, Sparkles, SquareRoundCorner, Sun, Type } from "lucide-react";
import { DesignSystemIcon } from "@/components/DesignSystemIcon";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  getIconLibraryOption,
  getIconWeightOption,
  ICON_LIBRARY_OPTIONS,
  ICON_WEIGHT_OPTIONS,
  type IconLibraryId,
  type IconWeightId,
} from "@/domain/icon-libraries";
import type { DesignTokensElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { importersOfProject } from "@/domain/sharing";
import {
  applyStylePreset,
  applyThemePreset,
  DEFAULT_THEME_PRESET,
  FONT_OPTIONS,
  getFontOption,
  getNeutralOption,
  getPrimaryOption,
  getStyleOption,
  inferThemePreset,
  isDefaultThemePreset,
  loadPresetFont,
  NEUTRAL_OPTIONS,
  PRIMARY_OPTIONS,
  RADIUS_OPTIONS,
  STYLE_OPTIONS,
  type StyleId,
  type ThemePresetConfig,
} from "@/domain/theme-presets";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";
import { DesignTokensPreview } from "./DesignTokensPreview";
import { EditableTitle } from "./EditableTitle";

const FONT_GROUPS: readonly ("Sans" | "Serif" | "Mono")[] = ["Sans", "Serif", "Mono"];

/**
 * Focused Design System editor matching Nexus's 4-knob theme model:
 * Primary, Neutral, Font, Radius, Light/Dark preview, and Reset.
 */
export function DesignTokensEditor({ project, element }: { project: Project; element: DesignTokensElement }) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const projects = useProjectsStore((state) => state.projects);
  const users = importersOfProject(projects, project.id);
  const [previewMode, setPreviewMode] = useState<"light" | "dark">("light");

  const active = inferThemePreset(element);
  const activeStyle = getStyleOption(active.style);
  const rawPrimary = (element.colors.primary ?? "").trim();
  const matchedPrimary = PRIMARY_OPTIONS.find(
    (opt) => opt.light.toLowerCase() === rawPrimary.toLowerCase() || opt.swatch.toLowerCase() === rawPrimary.toLowerCase(),
  );
  const activePrimary = matchedPrimary ?? getPrimaryOption(active.primary);
  const displayPrimarySwatch = rawPrimary && !matchedPrimary ? rawPrimary : activePrimary.swatch;
  const displayPrimaryLabel = rawPrimary && !matchedPrimary ? rawPrimary.toUpperCase() : activePrimary.label;
  const activeNeutral = getNeutralOption(active.neutral);
  const activeFont = getFontOption(active.font);
  const activeIconLibrary = getIconLibraryOption(active.iconLibrary);
  const activeIconWeight = getIconWeightOption(active.iconWeight);
  const availableIconWeights = ICON_WEIGHT_OPTIONS.filter((w) => activeIconLibrary.supportedWeights.includes(w.id));
  const isDefault = isDefaultThemePreset(active);

  useEffect(() => {
    loadPresetFont(active.font);
  }, [active.font]);

  const updateStyle = (styleId: StyleId) => {
    updateElement<DesignTokensElement>(project.id, element.id, (current) => applyStylePreset(current, styleId));
  };

  const updatePreset = (patch: Partial<ThemePresetConfig>) => {
    const next: ThemePresetConfig = { ...active, ...patch };
    updateElement<DesignTokensElement>(project.id, element.id, (current) => applyThemePreset(current, next));
  };

  const updateIconLibrary = (iconLibrary: IconLibraryId) => {
    const lib = getIconLibraryOption(iconLibrary);
    const nextWeight: IconWeightId = lib.supportedWeights.includes(active.iconWeight) ? active.iconWeight : "regular";
    updatePreset({ iconLibrary, iconWeight: nextWeight });
  };

  const resetTheme = () => {
    updateElement<DesignTokensElement>(project.id, element.id, (current) => applyThemePreset(current, DEFAULT_THEME_PRESET));
  };

  return (
    <div className="relative h-full overflow-y-auto">
      <div className="mx-auto grid max-w-6xl gap-6 px-6 py-8 lg:grid-cols-[320px_minmax(0,1fr)] lg:items-start xl:grid-cols-[340px_minmax(0,1fr)]">
        <div className="grid gap-5 lg:sticky lg:top-6">
          <header className="grid gap-2">
            <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-3xl font-bold tracking-tight" />
            <p className="text-sm text-muted-foreground">
              {users.length === 0 ? "Project-wide theme tokens." : `Used by ${users.map((user) => user.name).join(", ")}.`}
            </p>
          </header>

          <div className="divide-y rounded-xl border border-border bg-card text-card-foreground shadow-xs">
          {/* Style */}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                type="button"
                className="flex w-full items-center gap-3 px-4 py-3 text-left text-sm transition-colors hover:bg-accent/50"
              >
                <Layers className="size-4 text-muted-foreground" aria-hidden="true" />
                <span className="font-medium">Style</span>
                <span className="ml-auto flex items-center gap-2 text-xs text-muted-foreground">
                  <span>{activeStyle.label}</span>
                  <ChevronRight className="size-3.5" aria-hidden="true" />
                </span>
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-64">
              {STYLE_OPTIONS.map((opt) => (
                <DropdownMenuItem key={opt.id} onSelect={() => updateStyle(opt.id)} className="items-start py-2">
                  <div className="grid flex-1 gap-0.5">
                    <span className="font-medium">{opt.label}</span>
                    <span className="text-[11px] text-muted-foreground">{opt.description}</span>
                  </div>
                  {active.style === opt.id && <Check className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>

          {/* Primary */}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                type="button"
                className="flex w-full items-center gap-3 px-4 py-3 text-left text-sm transition-colors hover:bg-accent/50"
              >
                <Paintbrush className="size-4 text-muted-foreground" aria-hidden="true" />
                <span className="font-medium">Primary</span>
                <span className="ml-auto flex items-center gap-2 text-xs text-muted-foreground">
                  <span className="size-2.5 rounded-full ring-1 ring-border" style={{ backgroundColor: displayPrimarySwatch }} aria-hidden="true" />
                  <span>{displayPrimaryLabel}</span>
                  <ChevronRight className="size-3.5" aria-hidden="true" />
                </span>
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="max-h-72 w-48 overflow-y-auto">
              {PRIMARY_OPTIONS.map((opt) => (
                <DropdownMenuItem key={opt.id} onSelect={() => updatePreset({ primary: opt.id })}>
                  <span className="size-2.5 shrink-0 rounded-full ring-1 ring-border" style={{ backgroundColor: opt.swatch }} aria-hidden="true" />
                  <span className="flex-1">{opt.label}</span>
                  {matchedPrimary?.id === opt.id && <Check className="size-3.5" aria-hidden="true" />}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>

          {/* Neutral */}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                type="button"
                className="flex w-full items-center gap-3 px-4 py-3 text-left text-sm transition-colors hover:bg-accent/50"
              >
                <Contrast className="size-4 text-muted-foreground" aria-hidden="true" />
                <span className="font-medium">Neutral</span>
                <span className="ml-auto flex items-center gap-2 text-xs text-muted-foreground">
                  <span className="size-2.5 rounded-full ring-1 ring-border" style={{ backgroundColor: activeNeutral.swatch }} aria-hidden="true" />
                  <span>{activeNeutral.label}</span>
                  <ChevronRight className="size-3.5" aria-hidden="true" />
                </span>
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-44">
              {NEUTRAL_OPTIONS.map((opt) => (
                <DropdownMenuItem key={opt.id} onSelect={() => updatePreset({ neutral: opt.id })}>
                  <span className="size-2.5 shrink-0 rounded-full ring-1 ring-border" style={{ backgroundColor: opt.swatch }} aria-hidden="true" />
                  <span className="flex-1">{opt.label}</span>
                  {active.neutral === opt.id && <Check className="size-3.5" aria-hidden="true" />}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>

          {/* Font */}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                type="button"
                className="flex w-full items-center gap-3 px-4 py-3 text-left text-sm transition-colors hover:bg-accent/50"
              >
                <Type className="size-4 text-muted-foreground" aria-hidden="true" />
                <span className="font-medium">Font</span>
                <span className="ml-auto flex items-center gap-2 text-xs text-muted-foreground">
                  <span className="max-w-[140px] truncate">{activeFont.label}</span>
                  <ChevronRight className="size-3.5" aria-hidden="true" />
                </span>
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="max-h-72 w-52 overflow-y-auto">
              {FONT_GROUPS.map((group, idx) => (
                <div key={group}>
                  {idx > 0 && <DropdownMenuSeparator />}
                  {FONT_OPTIONS.filter((f) => f.group === group).map((opt) => (
                    <DropdownMenuItem key={opt.id} onSelect={() => updatePreset({ font: opt.id })}>
                      <span className="flex-1 truncate">{opt.label}</span>
                      {active.font === opt.id && <Check className="size-3.5" aria-hidden="true" />}
                    </DropdownMenuItem>
                  ))}
                </div>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>

          {/* Radius */}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                type="button"
                className="flex w-full items-center gap-3 px-4 py-3 text-left text-sm transition-colors hover:bg-accent/50"
              >
                <SquareRoundCorner className="size-4 text-muted-foreground" aria-hidden="true" />
                <span className="font-medium">Radius</span>
                <span className="ml-auto flex items-center gap-2 text-xs text-muted-foreground">
                  <span className="font-mono">{active.radius}</span>
                  <ChevronRight className="size-3.5" aria-hidden="true" />
                </span>
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-40">
              {RADIUS_OPTIONS.map((rad) => (
                <DropdownMenuItem key={rad} onSelect={() => updatePreset({ radius: rad })}>
                  <span className="size-3 shrink-0 border border-foreground/40 bg-muted" style={{ borderRadius: rad }} aria-hidden="true" />
                  <span className="flex-1 font-mono text-xs">{rad}</span>
                  {active.radius === rad && <Check className="size-3.5" aria-hidden="true" />}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>

          {/* Icons */}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                type="button"
                className="flex w-full items-center gap-3 px-4 py-3 text-left text-sm transition-colors hover:bg-accent/50"
              >
                <Sparkles className="size-4 text-muted-foreground" aria-hidden="true" />
                <span className="font-medium">Icons</span>
                <span className="ml-auto flex items-center gap-2 text-xs text-muted-foreground">
                  <span>{activeIconLibrary.label}</span>
                  <ChevronRight className="size-3.5" aria-hidden="true" />
                </span>
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-64">
              {ICON_LIBRARY_OPTIONS.map((opt) => (
                <DropdownMenuItem key={opt.id} onSelect={() => updateIconLibrary(opt.id)} className="items-start gap-2.5 py-2">
                  <DesignSystemIcon name="sparkles" library={opt.id} weight="regular" className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
                  <div className="grid flex-1 gap-0.5">
                    <span className="font-medium">{opt.label}</span>
                    <span className="text-[11px] text-muted-foreground">{opt.description}</span>
                  </div>
                  {active.iconLibrary === opt.id && <Check className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>

          {/* Icon Weight */}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                type="button"
                className="flex w-full items-center gap-3 px-4 py-3 text-left text-sm transition-colors hover:bg-accent/50"
              >
                <SlidersHorizontal className="size-4 text-muted-foreground" aria-hidden="true" />
                <span className="font-medium">Icon Weight</span>
                <span className="ml-auto flex items-center gap-2 text-xs text-muted-foreground">
                  <span>{activeIconWeight.label}</span>
                  <ChevronRight className="size-3.5" aria-hidden="true" />
                </span>
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-44">
              {availableIconWeights.map((opt) => (
                <DropdownMenuItem key={opt.id} onSelect={() => updatePreset({ iconWeight: opt.id })}>
                  <DesignSystemIcon name="star" library={active.iconLibrary} weight={opt.id} className="size-4 shrink-0 text-muted-foreground" />
                  <span className="flex-1">{opt.label}</span>
                  {active.iconWeight === opt.id && <Check className="size-3.5" aria-hidden="true" />}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>

          {/* Light / Dark preview mode */}
          <div className="flex items-center justify-between gap-3 px-4 py-3 text-sm">
            <div className="flex items-center gap-3">
              {previewMode === "light" ? (
                <Sun className="size-4 text-muted-foreground" aria-hidden="true" />
              ) : (
                <Moon className="size-4 text-muted-foreground" aria-hidden="true" />
              )}
              <span className="font-medium capitalize">{previewMode}</span>
            </div>
            <div role="group" aria-label="Preview color mode" className="inline-flex items-center gap-0.5 rounded-lg border border-border bg-muted/50 p-0.5">
              {(
                [
                  { id: "light", label: "Light mode", Icon: Sun },
                  { id: "dark", label: "Dark mode", Icon: Moon },
                ] as const
              ).map(({ id, label, Icon }) => {
                const selected = previewMode === id;
                return (
                  <Button
                    key={id}
                    type="button"
                    variant="ghost"
                    size="icon-xs"
                    aria-label={label}
                    aria-pressed={selected}
                    onClick={() => setPreviewMode(id)}
                    className={cn("size-7 rounded-md", selected ? "bg-background text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground")}
                  >
                    <Icon className="size-3.5" aria-hidden="true" />
                  </Button>
                );
              })}
            </div>
          </div>

          {/* Reset theme */}
          <div className="px-2 py-1.5">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={isDefault}
              onClick={resetTheme}
              className="w-full justify-start gap-2.5 text-sm font-normal"
            >
              <RotateCcw className="size-4" aria-hidden="true" />
              <span>Reset theme</span>
            </Button>
          </div>
          </div>
        </div>

        {/* Live 3-mode token preview */}
        <DesignTokensPreview
          element={element}
          previewMode={previewMode}
          styleId={active.style}
          activeStyleLabel={activeStyle.label}
          activePrimaryLabel={displayPrimaryLabel}
          activeFontLabel={activeFont.label}
          activeIconLibraryLabel={activeIconLibrary.label}
        />
      </div>
    </div>
  );
}
