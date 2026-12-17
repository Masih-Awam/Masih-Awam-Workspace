import { MousePointerClick } from "lucide-react";
import { ContextMenu, ContextMenuContent, ContextMenuItem, ContextMenuTrigger } from "@/components/ui/context-menu";
import { DropdownMenuItem } from "@/components/ui/dropdown-menu";
import type { UiElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { actionsOf } from "@/domain/ui";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { useAddOwnedAction } from "./use-add-owned-action";

/** The actions that belong to a screen or block, listed under it in the tree. */
export function OwnedActions({ project, owner }: { project: Project; owner: UiElement }) {
  const openElement = useStudioStore((state) => state.openElement);
  const closeElement = useStudioStore((state) => state.closeElement);
  const activeId = useStudioStore((state) => state.activeId);
  const deleteElement = useProjectsStore((state) => state.deleteElement);
  const add = useAddOwnedAction(project, owner);
  const actions = actionsOf(project.elements, owner.id);
  const noun = owner.kind === "screen" ? "Screen Action" : "Block Action";
  return (
    <ul className="mt-0.5 ml-8 grid gap-0.5 border-l border-border/70 pl-2" aria-label={`${noun}s of ${owner.name}`}>
      {actions.map((action) => (
        <li key={action.id}>
          <ContextMenu>
            <ContextMenuTrigger asChild>
              <button
                type="button"
                title={noun}
                onClick={() => openElement(action.id)}
                className={cn(
                  "flex w-full min-w-0 items-center gap-2 rounded-md px-2 py-1 text-left text-xs text-muted-foreground transition-colors hover:bg-accent/70 hover:text-foreground focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none",
                  activeId === action.id && "bg-accent font-medium text-foreground",
                )}
              >
                <MousePointerClick className="size-3.5 shrink-0 text-muted-foreground" />
                <span className="min-w-0 flex-1 truncate">{action.name}</span>
              </button>
            </ContextMenuTrigger>
            <ContextMenuContent>
              <ContextMenuItem onSelect={() => openElement(action.id)}>Open</ContextMenuItem>
              <ContextMenuItem
                variant="destructive"
                onSelect={() => {
                  closeElement(action.id);
                  deleteElement(project.id, action.id);
                }}
              >
                Delete
              </ContextMenuItem>
            </ContextMenuContent>
          </ContextMenu>
        </li>
      ))}
      <li>
        <button type="button" onClick={add} className="w-full rounded px-2 py-1 text-left text-xs text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none">
          + Add {noun}
        </button>
      </li>
    </ul>
  );
}

/** The same "Add Screen Action" in the + menu of a screen or block, and in its right-click menu. */
export function AddOwnedActionDropdownItem({ project, owner }: { project: Project; owner: UiElement }) {
  const add = useAddOwnedAction(project, owner);
  return (
    <DropdownMenuItem onSelect={add}>
      <MousePointerClick className="size-4 text-muted-foreground" /> Add {owner.kind === "screen" ? "Screen" : "Block"} Action
    </DropdownMenuItem>
  );
}

export function AddOwnedActionMenuItem({ project, owner }: { project: Project; owner: UiElement }) {
  const add = useAddOwnedAction(project, owner);
  return (
    <ContextMenuItem onSelect={add}>
      <MousePointerClick className="size-4 text-muted-foreground" /> Add {owner.kind === "screen" ? "Screen" : "Block"} Action
    </ContextMenuItem>
  );
}
