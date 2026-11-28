import { ChevronUp, PanelLeftOpen, PanelRightOpen } from "lucide-react";
import { Button } from "@/components/ui/button";

type Edge = "left" | "right" | "bottom";

const ICONS = { left: PanelLeftOpen, right: PanelRightOpen, bottom: ChevronUp } as const;

/** What a collapsed panel shows: a slim strip with a button to bring it back. */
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
    <div
      className={
        horizontal
          ? "flex h-full items-center gap-2 px-3"
          : "flex h-full flex-col items-center gap-3 py-2"
      }
    >
      {horizontal ? (
        <>
          <span className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">{label}</span>
          <Button variant="ghost" size="icon-xs" className="ml-auto" aria-label={`Show ${label}`} onClick={onExpand}>
            <Icon className="size-4" />
          </Button>
        </>
      ) : (
        <>
          <Button variant="ghost" size="icon-xs" aria-label={`Show ${label}`} onClick={onExpand}>
            <Icon className="size-4" />
          </Button>
          <span
            className="text-xs font-semibold tracking-wide text-muted-foreground uppercase"
            style={{ writingMode: "vertical-rl" }}
          >
            {label}
          </span>
        </>
      )}
    </div>
  );
}
