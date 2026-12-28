import { X } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { IdeContentTab, IdeWorkspaceTab } from "./useIdeWorkspaceTabs";

interface Props {
  tabs: readonly string[];
  mountedTab: IdeContentTab;
  workspaceTab: IdeWorkspaceTab;
  lastContentTab: IdeContentTab;
  onOpenTab: (tab: IdeWorkspaceTab) => void;
}

/** Workspace strip for High-Code projects, including the local Dependencies tab. */
export function IdeWorkspaceSwitcher({ tabs, mountedTab, workspaceTab, lastContentTab, onOpenTab }: Props) {
  const uniqueTabs = Array.from(new Set(["code", ...tabs]));
  return (
    <div className="flex h-8 shrink-0 items-center gap-1 border-b border-border bg-card/70 px-2">
      {uniqueTabs.map((t) => (
        <Button
          key={t}
          type="button"
          size="xs"
          variant={mountedTab === t ? "secondary" : "ghost"}
          onClick={() => onOpenTab(t as IdeContentTab)}
        >
          {t.toUpperCase()}
        </Button>
      ))}
      <div className="ml-auto flex items-center gap-0.5">
        <Button
          type="button"
          size="xs"
          variant={workspaceTab === "dependencies" ? "secondary" : "ghost"}
          onClick={() => onOpenTab("dependencies")}
          aria-label="Dependencies tab"
        >
          DEPENDENCIES
        </Button>
        {workspaceTab === "dependencies" && (
          <button
            type="button"
            aria-label="Close Dependencies"
            title="Close Dependencies"
            onClick={() => onOpenTab(lastContentTab)}
            className="rounded p-0.5 text-muted-foreground hover:bg-accent hover:text-foreground"
          >
            <X className="size-3" />
          </button>
        )}
      </div>
    </div>
  );
}
