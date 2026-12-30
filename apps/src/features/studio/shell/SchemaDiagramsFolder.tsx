import { useMemo, useState } from "react";
import { ChevronRight, LayoutGrid, Network, Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { entitySchema, projectSchemas } from "@/domain/database";
import { OVERVIEW_SCOPE } from "@/domain/diagram";
import type { EntityElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";

interface Props {
  project: Project;
}

/**
 * Renders the "Table Diagram" section in the Element Tree for PostgreSQL projects:
 * an Overview entry (all schemas) followed by one directly clickable diagram entry per schema.
 */
export function SchemaDiagramsFolder({ project }: Props) {
  const addElement = useProjectsStore((state) => state.addElement);
  const activeId = useStudioStore((state) => state.activeId);
  const diagramScope = useStudioStore((state) => state.diagramScope);
  const openSchemaDiagram = useStudioStore((state) => state.openSchemaDiagram);

  const [expanded, setExpanded] = useState(false);

  const diagram = project.elements.find((el) => el.kind === "entityDiagram");
  const schemas = projectSchemas(project);

  const activeScope =
    diagramScope === OVERVIEW_SCOPE || (diagramScope && schemas.includes(diagramScope))
      ? diagramScope
      : schemas.length > 1
        ? OVERVIEW_SCOPE
        : (schemas[0] ?? "public");

  const tableCounts = useMemo(() => {
    const counts = new Map<string, number>();
    for (const el of project.elements) {
      if (el.kind !== "entity") continue;
      const schema = entitySchema(el as EntityElement, project);
      counts.set(schema, (counts.get(schema) ?? 0) + 1);
    }
    return counts;
  }, [project]);

  return (
    <li className="mt-1">
      <div className="flex items-center gap-1">
        <button
          type="button"
          aria-expanded={expanded}
          onClick={() => setExpanded((prev) => !prev)}
          className="flex min-w-0 flex-1 items-center gap-1.5 rounded-md px-2 py-1.5 text-left text-xs font-medium text-foreground/90 transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring"
        >
          <ChevronRight className={cn("size-3.5 shrink-0 text-muted-foreground transition-transform duration-150", expanded && "rotate-90")} />
          <span className="truncate">Table Diagram</span>
        </button>
        {!diagram && (
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            title="Create Table Diagram"
            aria-label="Create Table Diagram"
            onClick={() => {
              const created = addElement(project.id, "entityDiagram");
              if (created) openSchemaDiagram(created.id, activeScope);
              setExpanded(true);
            }}
          >
            <Plus className="size-3.5" />
          </Button>
        )}
      </div>

      {expanded && (
        <ul className="mt-0.5 ml-3.5 grid gap-0.5 border-l border-border/70 pl-2">
          {!diagram ? (
            <li className="px-2 py-1.5 text-[11px] text-muted-foreground">No diagram</li>
          ) : (
            <>
              <li>
                <button
                  type="button"
                  onClick={() => openSchemaDiagram(diagram.id, OVERVIEW_SCOPE)}
                  className={cn(
                    "flex w-full min-w-0 items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs text-muted-foreground transition-colors hover:bg-accent/70 hover:text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring",
                    activeId === diagram.id && activeScope === OVERVIEW_SCOPE && "bg-accent font-medium text-foreground",
                  )}
                >
                  <LayoutGrid className="size-3.5 shrink-0 text-muted-foreground" />
                  <span className="min-w-0 flex-1 truncate">Overview</span>
                  <span className="shrink-0 text-[11px] tabular-nums text-muted-foreground">{schemas.length}</span>
                </button>
              </li>
              {schemas.map((schema) => {
                const count = tableCounts.get(schema) ?? 0;
                const isActive = activeId === diagram.id && activeScope === schema;
                return (
                  <li key={schema}>
                    <button
                      type="button"
                      onClick={() => openSchemaDiagram(diagram.id, schema)}
                      className={cn(
                        "flex w-full min-w-0 items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs text-muted-foreground transition-colors hover:bg-accent/70 hover:text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring",
                        isActive && "bg-accent font-medium text-foreground",
                      )}
                    >
                      <Network className="size-3.5 shrink-0 text-muted-foreground" />
                      <span className="min-w-0 flex-1 truncate">{schema}</span>
                      <span className="shrink-0 text-[11px] tabular-nums text-muted-foreground">{count}</span>
                    </button>
                  </li>
                );
              })}
            </>
          )}
        </ul>
      )}
    </li>
  );
}
