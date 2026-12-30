import { Files, GitBranch, History, Network, Search } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { AuthoringMode } from "@/domain/project";
import type { IdeSidebarTab } from "@/features/ide/state/ide-store";

interface Props {
  sidebarTab: IdeSidebarTab;
  mode: AuthoringMode;
  changeCount?: number;
  onSelectTab: (tab: IdeSidebarTab) => void;
}

export function IdeActivityBar({ sidebarTab, mode, changeCount = 0, onSelectTab }: Props) {
  return (
    <nav
      aria-label="IDE sidebar sections"
      className="flex w-11 shrink-0 flex-col items-center gap-1 border-r border-border bg-card py-2"
    >
      <Button
        type="button"
        variant={sidebarTab === "explorer" ? "secondary" : "ghost"}
        size="icon-sm"
        aria-label="Explorer"
        title="Explorer"
        onClick={() => onSelectTab("explorer")}
      >
        <Files className="size-4" />
      </Button>
      <Button
        type="button"
        variant={sidebarTab === "search" ? "secondary" : "ghost"}
        size="icon-sm"
        aria-label="Search"
        title="Search (Ctrl+Shift+F)"
        onClick={() => onSelectTab("search")}
      >
        <Search className="size-4" />
      </Button>
      <Button
        type="button"
        variant={sidebarTab === "source-control" ? "secondary" : "ghost"}
        size="icon-sm"
        aria-label="Source Control"
        title="Source Control (Ctrl+Shift+G)"
        onClick={() => onSelectTab("source-control")}
        className="relative"
      >
        <GitBranch className="size-4" />
        {changeCount > 0 && (
          <span className="absolute -right-0.5 -top-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-primary px-1 text-[9px] font-semibold text-primary-foreground">
            {changeCount > 99 ? "99+" : changeCount}
          </span>
        )}
      </Button>
      <Button
        type="button"
        variant={sidebarTab === "history" ? "secondary" : "ghost"}
        size="icon-sm"
        aria-label={mode === "highcode" ? "Revision History" : "Snapshots"}
        title={mode === "highcode" ? "Revision History" : "Snapshots"}
        onClick={() => onSelectTab("history")}
      >
        <History className="size-4" />
      </Button>
      {mode === "highcode" && (
        <Button
          type="button"
          variant={sidebarTab === "dependencies" ? "secondary" : "ghost"}
          size="icon-sm"
          aria-label="Dependencies"
          title="Dependencies"
          onClick={() => onSelectTab("dependencies")}
        >
          <Network className="size-4" />
        </Button>
      )}
    </nav>
  );
}
