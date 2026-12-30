import { useState } from "react";
import { ChevronRight, MousePointerClick } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ContextMenu, ContextMenuContent, ContextMenuItem, ContextMenuSeparator, ContextMenuTrigger } from "@/components/ui/context-menu";
import type { UiElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { actionsOf, lifecycleFor } from "@/domain/ui";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { ActionParameters, AddParameterButton, AddParameterMenuItems } from "./ActionParameters";
import { useAddOwnedAction } from "./use-add-owned-action";

export { AddOwnedActionDropdownItem, AddOwnedActionMenuItem } from "./OwnedActionMenuItems";

/** The actions that belong to a screen or block, listed under it in the tree. */
export function OwnedActions({ project, owner }: { project: Project; owner: UiElement }) {
  const openElement = useStudioStore((state) => state.openElement);
  const closeElement = useStudioStore((state) => state.closeElement);
  const activeId = useStudioStore((state) => state.activeId);
  const deleteElement = useProjectsStore((state) => state.deleteElement);
  const add = useAddOwnedAction(project, owner);
  const actions = actionsOf(project.elements, owner.id);
  const noun = owner.kind === "screen" ? "Screen Action" : "Block Action";
  const [expandedIds, setExpandedIds] = useState<ReadonlySet<string>>(new Set());

  const toggleExpanded = (actionId: string) =>
    setExpandedIds((current) => {
      const next = new Set(current);
      if (next.has(actionId)) next.delete(actionId);
      else next.add(actionId);
      return next;
    });

  const lifecycleLabelsByAction = new Map<string, string[]>();
  const lifecycles = lifecycleFor(owner.kind);
  for (const [eventId, actionId] of Object.entries(owner.handlers)) {
    const label = lifecycles.find((entry) => entry.id === eventId)?.label ?? eventId;
    const list = lifecycleLabelsByAction.get(actionId) ?? [];
    list.push(label);
    lifecycleLabelsByAction.set(actionId, list);
  }

  return (
    <ul className="mt-0.5 ml-8 grid gap-0.5 border-l border-border/70 pl-2" aria-label={`${noun}s of ${owner.name}`}>
      {actions.map((action) => {
        const shown = expandedIds.has(action.id);
        const boundLabels = lifecycleLabelsByAction.get(action.id) ?? [];
        return (
          <li key={action.id}>
            <div className="flex items-center gap-0.5">
              <Button
                variant="ghost"
                size="icon-xs"
                className="size-6 shrink-0 text-muted-foreground hover:text-foreground"
                aria-label={`${shown ? "Hide" : "Show"} parameters of ${action.name}`}
                aria-expanded={shown}
                onClick={() => toggleExpanded(action.id)}
              >
                <ChevronRight className={cn("size-3.5 transition-transform", shown && "rotate-90")} />
              </Button>
              <div className="min-w-0 flex-1">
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
                      {boundLabels.map((label) => (
                        <span key={label} className="shrink-0 rounded bg-muted px-1 py-0.5 font-mono text-[10px] text-muted-foreground">
                          {label}
                        </span>
                      ))}
                    </button>
                  </ContextMenuTrigger>
                  <ContextMenuContent>
                    <ContextMenuItem onSelect={() => openElement(action.id)}>Open</ContextMenuItem>
                    <AddParameterMenuItems project={project} action={action} />
                    <ContextMenuSeparator />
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
              </div>
              <AddParameterButton project={project} action={action} />
            </div>
            {shown && <ActionParameters project={project} action={action} />}
          </li>
        );
      })}
      <li>
        <button type="button" onClick={add} className="w-full rounded px-2 py-1 text-left text-xs text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none">
          + Add {noun}
        </button>
      </li>
    </ul>
  );
}
