import { Database, LayoutTemplate, Server, Webhook, Zap } from "lucide-react";
import type { StudioTab } from "@/domain/tree";
import { cn } from "@/lib/utils";

const LAYERS: readonly { id: StudioTab; label: string; ariaLabel: string; icon: typeof LayoutTemplate }[] = [
  { id: "handlers", label: "Handlers", ariaLabel: "Handlers", icon: Webhook },
  { id: "interface", label: "Interface", ariaLabel: "Interface", icon: LayoutTemplate },
  { id: "logic", label: "Logic", ariaLabel: "Logic", icon: Zap },
  { id: "repository", label: "Repo", ariaLabel: "Repository", icon: Server },
  { id: "data", label: "Data", ariaLabel: "Data", icon: Database },
];

const DEFAULT_TABS: readonly StudioTab[] = ["interface", "logic", "data"];

/**
 * Shared vertical Activity Bar layer switcher placed at the top of the far-left sidebar rail
 * across Frontend, Backend, Fullstack, Database, and Design Studio modes.
 */
export function StudioLayerSwitch({
  active,
  tabs = DEFAULT_TABS,
  onChange,
}: {
  active: StudioTab | null;
  tabs?: readonly StudioTab[];
  onChange: (tab: StudioTab) => void;
}) {
  const allowed = new Set(tabs);
  const visible = LAYERS.filter((layer) => allowed.has(layer.id));

  return (
    <div
      role="tablist"
      aria-label="Studio layers"
      aria-orientation="vertical"
      className="flex w-full flex-col items-center gap-1.5 px-1.5"
    >
      {visible.map((layer) => {
        const Icon = layer.icon;
        const selected = active === layer.id;
        return (
          <button
            key={layer.id}
            type="button"
            role="tab"
            title={layer.ariaLabel}
            aria-label={layer.ariaLabel}
            aria-selected={selected}
            onClick={() => onChange(layer.id)}
            className={cn(
              "relative flex w-full flex-col items-center justify-center gap-1.5 rounded-lg py-2 text-[10px] leading-none font-medium transition-colors focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring",
              selected
                ? "bg-ring/15 text-ring"
                : "text-muted-foreground hover:bg-accent/70 hover:text-foreground",
            )}
          >
            {selected && (
              <span
                aria-hidden="true"
                className="absolute top-1.5 bottom-1.5 -left-1.5 w-[2.5px] rounded-r-full bg-ring"
              />
            )}
            <Icon className="size-4" aria-hidden="true" />
            <span>{layer.label}</span>
          </button>
        );
      })}
    </div>
  );
}
