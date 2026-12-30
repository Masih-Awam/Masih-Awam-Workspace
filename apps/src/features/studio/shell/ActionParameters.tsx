import { Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ContextMenu, ContextMenuContent, ContextMenuItem, ContextMenuTrigger } from "@/components/ui/context-menu";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { addParameter, removeParameter } from "@/domain/flow";
import { isUiElement, type ParameterGroup, type ParameterOwner } from "@/domain/model";
import type { Project } from "@/domain/project";
import { entityChoices } from "@/domain/sharing";
import { structuresFor } from "@/domain/service-imports";
import { isStructureAllowedIn, layerOf, typeLabel } from "@/domain/types";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { AddOwnedActionDropdownItem, AddOwnedActionMenuItem } from "./OwnedActionMenuItems";
import { parameterKindsFor } from "./parameter-kinds";

function useAddParameter(project: Project, action: ParameterOwner) {
  const updateElement = useProjectsStore((state) => state.updateElement);
  const selectParameter = useStudioStore((state) => state.selectParameter);
  return (group: ParameterGroup) => {
    let created = "";
    updateElement<ParameterOwner>(project.id, action.id, (current) => {
      const next = addParameter(current, group);
      created = next[group][next[group].length - 1].id;
      return next;
    });
    selectParameter(action.id, group, created);
  };
}

/** The "+" at the end of an action's row: adds an input, an output, or a local variable. */
export function AddParameterButton({ project, action }: { project: Project; action: ParameterOwner }) {
  const add = useAddParameter(project, action);
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon-xs" className="size-6 shrink-0 text-muted-foreground hover:text-foreground" aria-label={`Add to ${action.name}`}>
          <Plus className="size-3.5" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {parameterKindsFor(action).map(({ group, label, icon: Icon, tone }) => (
          <DropdownMenuItem key={group} onSelect={() => add(group)}>
            <Icon className={cn("size-4", tone)} /> Add {label}
          </DropdownMenuItem>
        ))}
        {isUiElement(action) && <AddOwnedActionDropdownItem project={project} owner={action} />}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/** The same choices in the action's right-click menu. */
export function AddParameterMenuItems({ project, action }: { project: Project; action: ParameterOwner }) {
  const add = useAddParameter(project, action);
  return (
    <>
      {parameterKindsFor(action).map(({ group, label, icon: Icon, tone }) => (
        <ContextMenuItem key={group} onSelect={() => add(group)}>
          <Icon className={cn("size-4", tone)} /> Add {label}
        </ContextMenuItem>
      ))}
      {isUiElement(action) && <AddOwnedActionMenuItem project={project} owner={action} />}
    </>
  );
}

/**
 * What an action takes in, hands back, and keeps, listed straight under it in the tree: inputs, then outputs,
 * then local variables. A row is the icon and the name. The type is on hover and in Properties.
 */
export function ActionParameters({ project, action }: { project: Project; action: ParameterOwner }) {
  const projects = useProjectsStore((state) => state.projects);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const selected = useStudioStore((state) => state.selectedParameter);
  const selectParameter = useStudioStore((state) => state.selectParameter);
  const layer = layerOf(action) ?? "logic";
  const structures = structuresFor(project, projects).filter((entry) => isStructureAllowedIn(entry.layer, layer));
  const entities = entityChoices(project, projects);

  return (
    // Pushed in past the action's own icon (the chevron before it is as wide as the ml), so they read as its children.
    <ul className="mt-0.5 ml-8 grid gap-0.5 border-l border-border/70 pl-2">
      {parameterKindsFor(action).flatMap(({ group, icon: Icon, tone, label }) =>
        action[group].map((parameter) => (
          <li key={parameter.id}>
            <ContextMenu>
              <ContextMenuTrigger asChild>
                <button
                  type="button"
                  title={`${label}: ${typeLabel(parameter, structures, entities)}`}
                  onClick={() => selectParameter(action.id, group, parameter.id)}
                  className={cn(
                    "flex w-full min-w-0 items-center gap-2 rounded-md px-2 py-1 text-left text-xs text-muted-foreground transition-colors hover:bg-accent/70 hover:text-foreground focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none",
                    selected?.parameterId === parameter.id && "bg-accent font-medium text-foreground",
                  )}
                >
                  <Icon className={cn("size-3.5 shrink-0", tone)} />
                  <span className="min-w-0 flex-1 truncate">{parameter.name || "(unnamed)"}</span>
                </button>
              </ContextMenuTrigger>
              <ContextMenuContent>
                <ContextMenuItem
                  variant="destructive"
                  onSelect={() => updateElement<ParameterOwner>(project.id, action.id, (current) => removeParameter(current, group, parameter.id))}
                >
                  Delete
                </ContextMenuItem>
              </ContextMenuContent>
            </ContextMenu>
          </li>
        )),
      )}
      {parameterKindsFor(action).every(({ group }) => action[group].length === 0) && (
        <li className="px-2 py-1 text-xs text-muted-foreground">No parameters.</li>
      )}
    </ul>
  );
}
