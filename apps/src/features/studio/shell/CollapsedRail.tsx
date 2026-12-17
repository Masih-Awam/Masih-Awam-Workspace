import { ChevronUp, PanelLeftOpen, PanelRightOpen } from "lucide-react";

type Edge = "left" | "right" | "bottom";

const ICONS = { left: PanelLeftOpen, right: PanelRightOpen, bottom: ChevronUp } as const;

/** What a collapsed panel shows: a slim strip that expands when clicked. */
export function CollapsedRail({
  label,
  edge,
  onExpand,
}: {
  label: string;
  edge: Edge;
  onExpand: () => void;
}) {
  const Icon = ICONS[edge];
  const horizontal = edge === "bottom";
  return (
    <button
      type="button"
      aria-label={`Show ${label}`}
      onClick={onExpand}
      className={
        horizontal
          ? "flex h-full w-full cursor-pointer items-center gap-2 bg-card px-3 text-muted-foreground transition-colors hover:bg-accent/60 hover:text-foreground focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
          : "flex h-full w-full cursor-pointer flex-col items-center gap-3 bg-card py-2 text-muted-foreground transition-colors hover:bg-accent/60 hover:text-foreground focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
      }
    >
      {horizontal ? (
        <>
          <span className="text-xs font-semibold tracking-wide uppercase">{label}</span>
          <Icon className="ml-auto size-4" aria-hidden="true" />
        </>
      ) : (
        <>
          <Icon className="size-4 shrink-0" aria-hidden="true" />
          <span
            className="text-xs font-semibold tracking-wide uppercase"
            style={{ writingMode: "vertical-rl" }}
          >
            {label}
          </span>
        </>
      )}
    </button>
  );
}
