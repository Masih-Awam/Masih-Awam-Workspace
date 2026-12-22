import {
  Box,
  FileText,
  FlaskConical,
  GitFork,
  HelpCircle,
  Layers,
  Plus,
  Settings,
  Terminal,
} from "lucide-react";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Separator } from "@/components/ui/separator";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";
import type { StudioTab } from "@/domain/tree";
import { StudioLayerSwitch } from "../../../frontend/StudioLayerSwitch";

export type DesignerDrawer = "add" | "navigator" | "components" | "pages" | "tests" | "dependencies" | null;

function RailButton({
  label,
  active,
  badge,
  onClick,
  children,
}: {
  label: string;
  active?: boolean;
  badge?: number;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <button
          type="button"
          aria-label={label}
          aria-pressed={active}
          onClick={onClick}
          className={cn(
            "relative grid size-8 place-items-center rounded-lg transition-colors focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring",
            active
              ? "bg-accent text-ring"
              : "text-muted-foreground hover:bg-accent/70 hover:text-foreground",
          )}
        >
          {children}
          {badge !== undefined && badge > 0 && (
            <span className="absolute top-0.5 right-0.5 size-2 rounded-full bg-destructive" />
          )}
        </button>
      </TooltipTrigger>
      <TooltipContent side="right">{label}</TooltipContent>
    </Tooltip>
  );
}

/**
 * Slim 44px far-left Webflow-style icon rail for switching between Add Item, Navigator,
 * Components, Pages, Tests, Logic/Data layers, and bottom utility panels.
 */
export function DesignerIconRail({
  drawer,
  tabs,
  bottomOpen,
  errorCount,
  onToggleDrawer,
  onSwitchLayer,
  onToggleBottom,
  onOpenTools,
}: {
  drawer: DesignerDrawer;
  tabs?: readonly StudioTab[];
  bottomOpen: boolean;
  errorCount: number;
  onToggleDrawer: (next: Exclude<DesignerDrawer, null>) => void;
  onSwitchLayer: (tab: StudioTab) => void;
  onToggleBottom: () => void;
  onOpenTools: () => void;
}) {
  return (
    <nav
      aria-label="Designer tools"
      className="flex h-full w-16 shrink-0 flex-col items-center border-r border-border bg-card py-2.5"
    >
      <StudioLayerSwitch active="interface" tabs={tabs} onChange={onSwitchLayer} />

      <Separator className="my-3 w-8" />

      {/* Primary Add Item circle button */}
      <Tooltip>
        <TooltipTrigger asChild>
          <button
            type="button"
            aria-label="Add item"
            aria-pressed={drawer === "add"}
            onClick={() => onToggleDrawer("add")}
            className={cn(
              "mb-1.5 grid size-8 place-items-center rounded-full bg-ring text-white shadow-sm transition-transform hover:scale-105 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-card dark:text-[#020202]",
              drawer === "add" && "ring-2 ring-ring/40",
            )}
          >
            <Plus className="size-4 stroke-[2.5]" />
          </button>
        </TooltipTrigger>
        <TooltipContent side="right">Add item</TooltipContent>
      </Tooltip>

      <div className="flex flex-col items-center gap-1.5">
        <RailButton label="Navigator" active={drawer === "navigator"} onClick={() => onToggleDrawer("navigator")}>
          <Layers className="size-4" />
        </RailButton>
        <RailButton label="Components & Blocks" active={drawer === "components"} onClick={() => onToggleDrawer("components")}>
          <Box className="size-4" />
        </RailButton>
        <RailButton label="Pages & Assets" active={drawer === "pages"} onClick={() => onToggleDrawer("pages")}>
          <FileText className="size-4" />
        </RailButton>
        <RailButton label="Interface Tests" active={drawer === "tests"} onClick={() => onToggleDrawer("tests")}>
          <FlaskConical className="size-4" />
        </RailButton>
      </div>

      <div className="mt-auto flex flex-col items-center gap-1.5">
        <RailButton label="Dependency Graph" active={drawer === "dependencies"} onClick={() => onToggleDrawer("dependencies")}>
          <GitFork className="size-4" />
        </RailButton>
        <RailButton label="Output & TrueChange" active={bottomOpen} badge={errorCount} onClick={onToggleBottom}>
          <Terminal className="size-4" />
        </RailButton>

        <Popover>
          <PopoverTrigger asChild>
            <button
              type="button"
              aria-label="Designer shortcuts"
              title="Designer shortcuts"
              className="grid size-8 place-items-center rounded-lg text-muted-foreground hover:bg-accent/70 hover:text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
            >
              <HelpCircle className="size-4" />
            </button>
          </PopoverTrigger>
          <PopoverContent side="right" align="end" className="w-60 border-border bg-popover p-3 text-xs">
            <p className="mb-2 font-semibold text-foreground">Designer Shortcuts</p>
            <ul className="grid gap-1.5 text-muted-foreground">
              <li className="flex justify-between"><span>Save project</span><kbd className="font-mono text-[11px] text-foreground">Ctrl + S</kbd></li>
              <li className="flex justify-between"><span>Undo / Redo</span><kbd className="font-mono text-[11px] text-foreground">Ctrl + Z / Y</kbd></li>
              <li className="flex justify-between"><span>Edit text</span><kbd className="font-mono text-[11px] text-foreground">Double-click</kbd></li>
              <li className="flex justify-between"><span>Step spacing</span><kbd className="font-mono text-[11px] text-foreground">↑ / ↓ (Shift ×10)</kbd></li>
            </ul>
          </PopoverContent>
        </Popover>

        <RailButton label="Sandbox Tools" onClick={onOpenTools}>
          <Settings className="size-4" />
        </RailButton>
      </div>
    </nav>
  );
}
