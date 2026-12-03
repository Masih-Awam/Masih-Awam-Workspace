import { useState } from "react";
import { Check, ChevronRight, Palette, Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ContextMenu, ContextMenuContent, ContextMenuItem, ContextMenuTrigger } from "@/components/ui/context-menu";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { canImportDesignSystem, designSystemOf } from "@/domain/design-system";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/store/projects-store";

/**
 * The Design System this project uses. It belongs to another project, so it is only chosen here: its colors, fonts and
 * UI Components reach the screens, and changing it there changes them here.
 */
export function ImportedDesignSystemFolder({ project }: { project: Project }) {
  const projects = useProjectsStore((state) => state.projects);
  const setDesignSystem = useProjectsStore((state) => state.setDesignSystem);
  const [expanded, setExpanded] = useState(false);
  const system = designSystemOf(project, projects);
  const choices = projects.filter((entry) => canImportDesignSystem(entry.kind, project.kind));
  const components = system?.elements.filter((element) => element.kind === "uiComponent").length ?? 0;

  return (
    <li>
      <div className="flex items-center">
        <button
          type="button"
          aria-expanded={expanded}
          onClick={() => setExpanded(!expanded)}
          className="flex min-w-0 flex-1 items-center gap-1 rounded px-2 py-1 text-sm font-medium hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
        >
          <ChevronRight className={cn("size-3.5 shrink-0 transition-transform", expanded && "rotate-90")} />
          <span className="min-w-0 break-words">Design System</span>
        </button>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" size="icon-xs" aria-label="Choose a Design System">
              <Plus className="size-4" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            {choices.length === 0 && <DropdownMenuItem disabled>No Design System yet</DropdownMenuItem>}
            {choices.map((entry) => (
              <DropdownMenuItem key={entry.id} onSelect={() => setDesignSystem(project.id, entry.id)}>
                {entry.name}
                {entry.id === system?.id && <Check className="ml-auto size-4" />}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      </div>

      {expanded && (
        <ul className="ml-3 border-l pl-1">
          {!system && <li className="px-2 py-1 text-xs text-muted-foreground">Use + to choose one.</li>}
          {system && (
            <li>
              <ContextMenu>
                <ContextMenuTrigger asChild>
                  <div className="flex min-w-0 items-center gap-1.5 rounded px-2 py-1 text-sm">
                    <Palette className="size-3.5 shrink-0 text-muted-foreground" />
                    <span className="min-w-0 break-words">{system.name}</span>
                    <span className="ml-auto text-xs text-muted-foreground">{components} {components === 1 ? "component" : "components"}</span>
                  </div>
                </ContextMenuTrigger>
                <ContextMenuContent>
                  <ContextMenuItem variant="destructive" onSelect={() => setDesignSystem(project.id, undefined)}>
                    Stop using
                  </ContextMenuItem>
                </ContextMenuContent>
              </ContextMenu>
            </li>
          )}
        </ul>
      )}
    </li>
  );
}
