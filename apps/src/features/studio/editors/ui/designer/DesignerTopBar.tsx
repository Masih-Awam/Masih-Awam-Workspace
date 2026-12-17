import {
  ArrowLeft,
  ChevronDown,
  Crosshair,
  Eye,
  Monitor,
  Pencil,
  Redo2,
  Smartphone,
  Tablet,
  TabletSmartphone,
  Undo2,
  ZoomOut,
} from "lucide-react";
import { Link } from "react-router-dom";
import { useStore } from "zustand";
import { ThemeToggle } from "@/components/theme-toggle";
import { UserMenu } from "@/components/user-menu";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import type { UiElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import type { PublishButtonState } from "@/domain/publish-state";
import { cn } from "@/lib/utils";
import { useAnnotationStore } from "@/store/annotation-store";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { StudioPublishChip } from "../../../frontend/StudioPublishChip";
import { DESIGNER_BREAKPOINTS, type BreakpointPreset, type ZoomMode } from "./breakpoints";

const ZOOM_OPTIONS: readonly ZoomMode[] = ["fit", 50, 75, 100, 125];

/**
 * Compact 44px Webflow-style top bar with hamburger menu, screen switcher,
 * 4 responsive breakpoints + live width/zoom readout, undo/redo, annotate, publish, theme & user menu.
 */
export function DesignerTopBar({
  project,
  activeUi,
  mode,
  macroMode,
  breakpoint,
  zoomMode,
  effectiveZoom,
  annotationCount,
  publishState,
  onToggleMode,
  onToggleMacroMode,
  onSelectBreakpoint,
  onSelectZoom,
  onPublish,
}: {
  project: Project;
  activeUi: UiElement | null;
  mode: "edit" | "preview";
  macroMode: boolean;
  breakpoint: BreakpointPreset;
  zoomMode: ZoomMode;
  effectiveZoom: number;
  annotationCount: number;
  publishState: PublishButtonState;
  onToggleMode: () => void;
  onToggleMacroMode: () => void;
  onSelectBreakpoint: (bp: BreakpointPreset) => void;
  onSelectZoom: (zoom: ZoomMode) => void;
  onPublish: () => void;
}) {
  const openElement = useStudioStore((s) => s.openElement);
  const temporal = useProjectsStore.temporal;
  const canUndo = useStore(temporal, (s) => s.pastStates.length > 0);
  const canRedo = useStore(temporal, (s) => s.futureStates.length > 0);
  const annotateMode = useAnnotationStore((s) => s.annotateMode);
  const setAnnotateMode = useAnnotationStore((s) => s.setAnnotateMode);

  const screens = project.elements.filter((el): el is UiElement => el.kind === "screen" || el.kind === "block");
  const activeBp = DESIGNER_BREAKPOINTS.find((b) => b.id === breakpoint) ?? DESIGNER_BREAKPOINTS[0];

  return (
    <header className="relative flex h-12 shrink-0 items-center gap-3 border-b border-border bg-card px-3">
      {/* Left: Back to Projects + Project / Page switcher */}
      <div className="flex min-w-0 items-center gap-2">
        <Button asChild variant="ghost" size="icon-xs" className="size-7 text-muted-foreground hover:text-foreground">
          <Link to="/projects" aria-label="Back to Projects" title="Back to Projects">
            <ArrowLeft className="size-4" />
          </Link>
        </Button>

        <span className="hidden max-w-44 truncate text-xs font-semibold text-foreground xl:inline" title={project.name}>
          {project.name}
        </span>

        <span aria-hidden="true" className="mx-0.5 hidden h-4 w-px bg-border/80 xl:inline-block" />

        {screens.length > 0 && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                type="button"
                aria-label="Switch page or block"
                className="inline-flex h-7 max-w-32 items-center gap-1 rounded-md border border-border bg-secondary/60 px-2 text-xs font-medium text-foreground hover:bg-accent sm:max-w-44"
              >
                <span className="truncate">{activeUi?.name ?? "Select page"}</span>
                <ChevronDown className="size-3 shrink-0 text-muted-foreground" />
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start" className="w-56">
              {screens.map((sc) => (
                <DropdownMenuItem key={sc.id} onSelect={() => openElement(sc.id)} className="flex items-center justify-between">
                  <span className="truncate">{sc.name}</span>
                  <span className="text-[10px] text-muted-foreground">{sc.kind === "screen" ? sc.route : "Block"}</span>
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </div>

      {/* Center: 4 Breakpoints + Live px + Zoom */}
      <div className="mx-auto flex items-center gap-2.5">
        <div role="group" aria-label="Canvas breakpoints" className="flex items-center gap-0.5 rounded-md border border-border bg-secondary/50 p-1">
          {DESIGNER_BREAKPOINTS.map((bp) => {
            const active = bp.id === breakpoint;
            const Icon =
              bp.id === "desktop"
                ? Monitor
                : bp.id === "tablet"
                  ? Tablet
                  : bp.id === "mobileLandscape"
                    ? TabletSmartphone
                    : Smartphone;
            return (
              <button
                key={bp.id}
                type="button"
                title={bp.label}
                aria-label={bp.label}
                aria-pressed={active}
                onClick={() => onSelectBreakpoint(bp.id)}
                className={cn(
                  "grid size-6.5 place-items-center rounded transition-colors",
                  active
                    ? "bg-ring text-white dark:text-[#020202]"
                    : "text-muted-foreground hover:bg-accent hover:text-foreground",
                )}
              >
                <Icon className="size-3.5" />
              </button>
            );
          })}
        </div>

        <span className="hidden font-mono text-[11px] tabular-nums text-muted-foreground lg:inline">
          {activeBp.width} px
        </span>

        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <button
              type="button"
              aria-label="Canvas zoom"
              className="hidden items-center gap-0.5 rounded px-1.5 py-0.5 font-mono text-[11px] tabular-nums text-muted-foreground hover:bg-accent hover:text-foreground lg:inline-flex"
            >
              {zoomMode === "fit" ? `Fit · ${effectiveZoom}%` : `${effectiveZoom} %`}
              <ChevronDown className="size-3" />
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="center" className="w-28">
            {ZOOM_OPTIONS.map((z) => (
              <DropdownMenuItem key={String(z)} onSelect={() => onSelectZoom(z)} className="font-mono text-xs tabular-nums">
                {z === "fit" ? `Fit (${effectiveZoom}%)` : `${z} %`}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>

        <Button
          type="button"
          variant={macroMode ? "default" : "ghost"}
          size="icon-xs"
          aria-label="Toggle Macro Zoom Out"
          aria-pressed={macroMode}
          title={macroMode ? "Exit Macro Zoom Out (Esc)" : "Macro Zoom Out (reorder sections)"}
          onClick={onToggleMacroMode}
          className={cn("size-6.5", macroMode ? "bg-ring text-white dark:text-[#020202]" : "text-muted-foreground hover:text-foreground")}
        >
          <ZoomOut className="size-3.5" />
        </Button>
      </div>

      {/* Right: Undo/Redo, Annotate, Publish, Theme, User */}
      <div className="ml-auto flex shrink-0 items-center gap-1.5">
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          aria-label="Undo"
          title="Undo"
          disabled={!canUndo}
          onClick={() => temporal.getState().undo()}
          className="hidden size-7 text-muted-foreground hover:text-foreground lg:inline-flex"
        >
          <Undo2 className="size-3.5" />
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          aria-label="Redo"
          title="Redo"
          disabled={!canRedo}
          onClick={() => temporal.getState().redo()}
          className="hidden size-7 text-muted-foreground hover:text-foreground lg:inline-flex"
        >
          <Redo2 className="size-3.5" />
        </Button>
        <Button
          type="button"
          variant={mode === "preview" ? "default" : "outline"}
          size="xs"
          aria-label="Toggle preview"
          aria-pressed={mode === "preview"}
          title={mode === "preview" ? "Back to Edit mode (Esc)" : "Preview clean UI"}
          onClick={onToggleMode}
          className={cn("h-7 gap-1.5 px-2.5 text-xs", mode === "preview" && "bg-ring text-white dark:text-[#020202]")}
        >
          {mode === "preview" ? <Pencil className="size-3" /> : <Eye className="size-3" />}
          <span className="hidden lg:inline">{mode === "preview" ? "Edit" : "Preview"}</span>
        </Button>
        <Button
          type="button"
          variant={annotateMode ? "default" : "outline"}
          size="xs"
          aria-pressed={annotateMode}
          title={annotateMode ? "Exit Annotate mode (Esc)" : "Annotate UI elements"}
          onClick={() => setAnnotateMode(!annotateMode)}
          className={cn("h-7 gap-1.5 px-2.5 text-xs", annotateMode && "bg-ring text-white dark:text-[#020202]")}
        >
          <Crosshair className="size-3" />
          <span className="hidden lg:inline">{annotateMode ? "Annotating" : "Annotate"}</span>
          {annotationCount > 0 && (
            <span className="ml-0.5 rounded-full bg-background/20 px-1 text-[10px] font-semibold">
              {annotationCount}
            </span>
          )}
        </Button>
        <StudioPublishChip project={project} publishState={publishState} onPublish={onPublish} />
        <ThemeToggle />
        <UserMenu />
      </div>
    </header>
  );
}
