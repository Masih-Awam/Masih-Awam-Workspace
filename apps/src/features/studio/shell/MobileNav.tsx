import { ListTree, SlidersHorizontal, SquarePen, Terminal, Wrench, type LucideIcon } from "lucide-react";
import { cn } from "@/lib/utils";
import { useStudioStore, type MobilePane } from "@/features/studio/state/studio-store";

const PANES: readonly { id: MobilePane; label: string; icon: LucideIcon }[] = [
  { id: "elements", label: "Elements", icon: ListTree },
  { id: "editor", label: "Editor", icon: SquarePen },
  { id: "properties", label: "Properties", icon: SlidersHorizontal },
  { id: "toolbox", label: "Toolbox", icon: Wrench },
  { id: "output", label: "Output", icon: Terminal },
];

/** The bottom bar that switches between the Studio panes on a phone. */
export function MobileNav({ issueCount }: { issueCount: number }) {
  const pane = useStudioStore((state) => state.mobilePane);
  const setPane = useStudioStore((state) => state.setMobilePane);
  return (
    <nav
      aria-label="Studio panes"
      className="grid shrink-0 grid-cols-5 border-t border-border bg-card pb-[env(safe-area-inset-bottom)]"
    >
      {PANES.map(({ id, label, icon: Icon }) => (
        <button
          key={id}
          type="button"
          aria-current={pane === id ? "page" : undefined}
          onClick={() => setPane(id)}
          className={cn(
            "relative flex min-h-14 flex-col items-center justify-center gap-0.5 text-[11px] focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none",
            pane === id ? "font-medium text-ring shadow-[inset_0_2px_0_0_var(--ring)]" : "text-muted-foreground",
          )}
        >
          <Icon className="size-5" />
          {label}
          {id === "output" && issueCount > 0 && (
            <span className="absolute top-1.5 right-[calc(50%-1.5rem)] rounded-full bg-destructive-solid px-1.5 text-[10px] font-semibold text-destructive-solid-foreground">
              {issueCount}
            </span>
          )}
        </button>
      ))}
    </nav>
  );
}
