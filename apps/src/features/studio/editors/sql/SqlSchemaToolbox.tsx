import { useState } from "react";
import { Check, ChevronRight, Layers, Table2 } from "lucide-react";
import { entitySchema, projectSchemas, supportsSchemas } from "@/domain/database";
import { entitiesOf } from "@/domain/model";
import type { Project } from "@/domain/project";

/** Collapsible schema/table/column reference shown in the Toolbox when editing a SQL query. */
export function SqlSchemaToolbox({ project }: { project: Project }) {
  const [collapsedSchemas, setCollapsedSchemas] = useState<Set<string>>(() => new Set());
  const [collapsedTables, setCollapsedTables] = useState<Set<string>>(() => new Set());
  const [copiedKey, setCopiedKey] = useState<string | null>(null);

  const hasSchemas = supportsSchemas(project);
  const entities = entitiesOf(project.elements);
  const schemas = hasSchemas ? projectSchemas(project) : ["default"];

  const copyIdent = (key: string, text: string) => {
    void navigator.clipboard?.writeText(text);
    setCopiedKey(key);
    setTimeout(() => setCopiedKey((prev) => (prev === key ? null : prev)), 1400);
  };

  if (entities.length === 0) {
    return (
      <p className="p-3 text-xs text-muted-foreground">
        No modeled tables yet. Add tables in the Data tree to see their columns here.
      </p>
    );
  }

  return (
    <div className="space-y-1 p-2 text-xs">
      <p className="px-1 pb-1 text-[11px] text-muted-foreground">
        Click a table or column to copy its SQL identifier.
      </p>
      {schemas.map((schemaName) => {
        const schemaEntities = hasSchemas
          ? entities.filter((e) => entitySchema(e, project) === schemaName)
          : entities;
        if (schemaEntities.length === 0) return null;
        const schemaOpen = !collapsedSchemas.has(schemaName);

        return (
          <div key={schemaName} className="space-y-0.5">
            {hasSchemas && (
              <button
                type="button"
                onClick={() =>
                  setCollapsedSchemas((prev) => {
                    const next = new Set(prev);
                    if (next.has(schemaName)) next.delete(schemaName);
                    else next.add(schemaName);
                    return next;
                  })
                }
                className="flex w-full items-center gap-1 rounded px-1.5 py-1 text-left font-medium hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
              >
                <ChevronRight className={`size-3 shrink-0 transition-transform ${schemaOpen ? "rotate-90" : ""}`} />
                <Layers className="size-3.5 shrink-0 text-muted-foreground" />
                <span className="truncate">{schemaName}</span>
                <span className="ml-auto text-[10px] text-muted-foreground">{schemaEntities.length}</span>
              </button>
            )}

            {schemaOpen && (
              <div className={hasSchemas ? "ml-3 border-l pl-1.5 space-y-0.5" : "space-y-0.5"}>
                {schemaEntities.map((entity) => {
                  const tableOpen = !collapsedTables.has(entity.id);
                  const qualified = hasSchemas ? `"${schemaName}"."${entity.name}"` : `"${entity.name}"`;
                  const cols = ["Id", ...entity.attributes.map((a) => a.name)];
                  return (
                    <div key={entity.id} className="space-y-0.5">
                      <div className="flex items-center gap-1">
                        <button
                          type="button"
                          aria-label={`Toggle ${entity.name} columns`}
                          onClick={() =>
                            setCollapsedTables((prev) => {
                              const next = new Set(prev);
                              if (next.has(entity.id)) next.delete(entity.id);
                              else next.add(entity.id);
                              return next;
                            })
                          }
                          className="rounded p-0.5 text-muted-foreground hover:bg-accent"
                        >
                          <ChevronRight className={`size-3 transition-transform ${tableOpen ? "rotate-90" : ""}`} />
                        </button>
                        <button
                          type="button"
                          onClick={() => copyIdent(`t:${entity.id}`, qualified)}
                          title={`Copy ${qualified}`}
                          className="flex min-w-0 flex-1 items-center gap-1.5 rounded px-1 py-0.5 text-left hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
                        >
                          <Table2 className="size-3.5 shrink-0 text-muted-foreground" />
                          <span className="truncate font-medium">{entity.name}</span>
                          {copiedKey === `t:${entity.id}` && (
                            <Check className="ml-auto size-3 shrink-0 text-emerald-600" />
                          )}
                        </button>
                      </div>
                      {tableOpen && (
                        <ul className="ml-5 space-y-0.5 border-l pl-1.5">
                          {cols.map((colName) => {
                            const key = `c:${entity.id}:${colName}`;
                            return (
                              <li key={colName}>
                                <button
                                  type="button"
                                  onClick={() => copyIdent(key, `"${colName}"`)}
                                  title={`Copy "${colName}"`}
                                  className="flex w-full items-center gap-1.5 rounded px-1.5 py-0.5 text-left font-mono text-[11px] text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
                                >
                                  <span className="truncate">{colName}</span>
                                  {copiedKey === key && (
                                    <Check className="ml-auto size-3 shrink-0 text-emerald-600" />
                                  )}
                                </button>
                              </li>
                            );
                          })}
                        </ul>
                      )}
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
}
