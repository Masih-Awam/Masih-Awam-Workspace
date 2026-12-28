import { Button } from "@/components/ui/button";
import type { IdeContentTab } from "./useIdeWorkspaceTabs";

interface Props {
  tabs: readonly string[];
  workspaceTab: IdeContentTab;
  onOpenTab: (tab: IdeContentTab) => void;
}

/** Workspace strip for High-Code projects with the normal content tabs. */
export function IdeWorkspaceSwitcher({ tabs, workspaceTab, onOpenTab }: Props) {
  const uniqueTabs = Array.from(new Set(["code", ...tabs]));
  return (
    <div className="flex h-8 shrink-0 items-center gap-1 border-b border-border bg-card/70 px-2">
      {uniqueTabs.map((t) => (
        <Button
          key={t}
          type="button"
          size="xs"
          variant={workspaceTab === t ? "secondary" : "ghost"}
          onClick={() => onOpenTab(t as IdeContentTab)}
        >
          {t.toUpperCase()}
        </Button>
      ))}
    </div>
  );
}
