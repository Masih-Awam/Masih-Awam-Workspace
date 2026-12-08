import { ArrowDown, ArrowRight } from "lucide-react";
import { Input } from "@/components/ui/input";
import {
  CONTAINER_ALIGNS,
  CONTAINER_DIRECTIONS,
  CONTAINER_GAP_PRESETS,
  applyContainerLayout,
  readContainerLayout,
  type ContainerDirection,
} from "@/domain/container-layout";
import { cn } from "@/lib/utils";

/**
 * Figma Auto Layout / Framer-style Settings controls for Container & Column patterns:
 * segmented Vertical/Horizontal Direction, numeric px + 4pt Tailwind Gap chips, and Align toggle.
 */
export function ContainerLayoutControls({
  classes,
  props,
  onChange,
}: {
  classes: string;
  props: Record<string, string>;
  onChange: (next: { classes: string; layoutProp?: string }) => void;
}) {
  const layoutState = readContainerLayout(classes, props);
  const update = (change: { direction?: ContainerDirection; gapPx?: number; align?: string }) => {
    onChange(applyContainerLayout(classes, change));
  };

  return (
    <>
      <div className="grid grid-cols-[6rem_minmax(0,1fr)] items-center gap-2 border-b px-3 py-1.5 text-sm">
        <span className="text-muted-foreground">Direction</span>
        <div role="group" aria-label="Direction" className="grid grid-cols-2 gap-0.5 rounded-md bg-muted p-0.5">
          {CONTAINER_DIRECTIONS.map((opt) => {
            const active = layoutState.direction === opt.id;
            const Icon = opt.id === "vertical" ? ArrowDown : ArrowRight;
            return (
              <button
                key={opt.id}
                type="button"
                aria-pressed={active}
                onClick={() => update({ direction: opt.id })}
                className={cn(
                  "inline-flex h-6 items-center justify-center gap-1 rounded-sm px-2 text-xs font-medium transition-colors",
                  active ? "bg-background text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground",
                )}
              >
                <Icon className="size-3.5" aria-hidden="true" />
                {opt.label}
              </button>
            );
          })}
        </div>
      </div>

      <div className="grid grid-cols-[6rem_minmax(0,1fr)] items-start gap-2 border-b px-3 py-1.5 text-sm">
        <span className="pt-1 text-muted-foreground">Gap</span>
        <div className="grid gap-1.5">
          <div className="relative flex items-center">
            <Input
              type="number"
              min={0}
              step={4}
              aria-label="Gap"
              className="h-7 pr-7 text-xs"
              value={String(layoutState.gapPx)}
              onChange={(event) => {
                const raw = event.target.value;
                if (raw === "") return;
                const parsed = Number(raw);
                if (Number.isFinite(parsed) && parsed >= 0) update({ gapPx: parsed });
              }}
            />
            <span className="pointer-events-none absolute right-2 text-[11px] text-muted-foreground">px</span>
          </div>
          <div className="flex flex-wrap gap-1" role="group" aria-label="Gap presets">
            {CONTAINER_GAP_PRESETS.map((px) => {
              const active = layoutState.gapPx === px;
              return (
                <button
                  key={px}
                  type="button"
                  aria-pressed={active}
                  onClick={() => update({ gapPx: px })}
                  className={cn(
                    "h-5 rounded border px-1.5 text-[11px] font-medium transition-colors",
                    active
                      ? "border-primary bg-primary text-primary-foreground"
                      : "border-border bg-background text-muted-foreground hover:bg-accent hover:text-foreground",
                  )}
                >
                  {px}
                </button>
              );
            })}
          </div>
        </div>
      </div>

      <div className="grid grid-cols-[6rem_minmax(0,1fr)] items-center gap-2 border-b px-3 py-1.5 text-sm">
        <span className="text-muted-foreground">Align</span>
        <div role="group" aria-label="Align" className="grid grid-cols-4 gap-0.5 rounded-md bg-muted p-0.5">
          {CONTAINER_ALIGNS.map((opt) => {
            const active = layoutState.align === opt.id;
            return (
              <button
                key={opt.id}
                type="button"
                aria-pressed={active}
                onClick={() => update({ align: opt.id })}
                className={cn(
                  "inline-flex h-6 items-center justify-center rounded-sm px-1 text-[11px] font-medium transition-colors",
                  active ? "bg-background text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground",
                )}
              >
                {opt.label}
              </button>
            );
          })}
        </div>
      </div>
    </>
  );
}
