import { ChevronDown, X } from "lucide-react";
import { VARIABLE_TITLES, isVariableKind, type ModelElement } from "@/domain/model";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { isDataTab } from "@/features/studio/state/studio-store";
import { ElementIcon } from "./ElementIcon";

interface OpenTab {
  id: string;
  element: ModelElement;
}

const title = (tab: OpenTab) =>
  `${isVariableKind(tab.element.kind) ? VARIABLE_TITLES[tab.element.kind] : tab.element.name || "(unnamed)"}${isDataTab(tab.id) ? " · Data" : ""}`;

/**
 * The open editors on a phone: one menu instead of a strip to swipe through. It shows the active editor,
 * lists every open one with a dot on those with unsaved changes, and closes the active one.
 */
export function OpenTabsMenu({
  tabs,
  activeId,
  isDirty,
  getTitle = title,
  onActivate,
  onClose,
}: {
  tabs: readonly OpenTab[];
  activeId: string | null;
  isDirty: (tab: OpenTab) => boolean;
  getTitle?: (tab: OpenTab) => string;
  onActivate: (id: string) => void;
  onClose: (id: string) => void;
}) {
  const active = tabs.find((tab) => tab.id === activeId) ?? null;
  return (
    <div className="flex min-h-11 shrink-0 items-center gap-1 border-b bg-muted/40 px-2 py-1">
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            variant="ghost"
            aria-label="Open editors"
            disabled={tabs.length === 0}
            className="h-auto min-h-9 min-w-0 flex-1 justify-between gap-2 py-1.5 whitespace-normal"
          >
            <span className="flex min-w-0 items-center gap-1.5 text-left break-words">
              {active && <ElementIcon element={active.element} className="size-4 shrink-0" />}
              {active ? getTitle(active) : "No editor open"}
              {active && isDirty(active) && (
                <span role="img" aria-label="Unsaved changes" className="size-2 shrink-0 rounded-full bg-warning" />
              )}
            </span>
            <span className="flex shrink-0 items-center gap-1 text-xs text-muted-foreground">
              {tabs.length}
              <ChevronDown className="size-4" />
            </span>
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="w-[var(--radix-dropdown-menu-trigger-width)]">
          {tabs.map((tab) => (
            <DropdownMenuItem key={tab.id} onSelect={() => onActivate(tab.id)} className="gap-2 py-2.5">
              <ElementIcon element={tab.element} className="size-4 shrink-0" />
              <span className="min-w-0 break-words">{getTitle(tab)}</span>
              {isDirty(tab) && (
                <span role="img" aria-label="Unsaved changes" className="ml-auto size-2 shrink-0 rounded-full bg-warning" />
              )}
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
      {active && (
        <Button variant="ghost" size="icon-sm" aria-label={`Close ${getTitle(active)}`} onClick={() => onClose(active.id)}>
          <X className="size-4" />
        </Button>
      )}
    </div>
  );
}
