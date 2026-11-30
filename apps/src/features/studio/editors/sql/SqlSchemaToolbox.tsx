import { useState, type DragEvent } from "react";
import { Check, ChevronRight, GripVertical, Layers, Table2 } from "lucide-react";
import { entitySchema, projectSchemas, supportsSchemas } from "@/domain/database";
import { entitiesOf } from "@/domain/model";
import type { Project } from "@/domain/project";
import { SQL_DROP_MIME, quoteSqlIdent, type SqlDropPayload } from "@/domain/sql-autocomplete";

function startSqlDrag(event: DragEvent, payload: SqlDropPayload, plainFallback: string) {
  event.dataTransfer.setData(SQL_DROP_MIME, JSON.stringify(payload));
  event.dataTransfer.setData("text/plain", plainFallback);
  event.dataTransfer.effectAllowed = "copy";
}

/** Collapsible schema/table/column reference shown in the Toolbox when editing a SQL query. */
export function SqlSchemaToolbox({ project }: { project: Project }) {
  const [collapsedSchemas, setCollapsedSchemas] = useState<Set<string>>(() => new Set());
  const [collapsedTables, setCollapsedTables] = useState<Set<string>>(() => new Set());
  const [copiedKey, setCopiedKey] = useState<string | null>(null);

  const engine = project.database?.engine ?? "";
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
        Drag into editor to build SQL, or click to copy.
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
                draggable
                onDragStart={(e) =>
                  startSqlDrag(e, { kind: "schema", schema: schemaName }, quoteSqlIdent(schemaName, engine))
                }
                onClick={() =>
                  setCollapsedSchemas((prev) => {
                    const next = new Set(prev);
                    if (next.has(schemaName)) next.delete(schemaName);
                    else next.add(schemaName);
                    return next;
                  })
                }
                className="group flex w-full cursor-grab items-center gap-1 rounded px-1.5 py-1 text-left font-medium hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none active:cursor-grabbing"
              >
                <ChevronRight className={`size-3 shrink-0 transition-transform ${schemaOpen ? "rotate-90" : ""}`} />
                <Layers className="size-3.5 shrink-0 text-muted-foreground" />
                <span className="truncate">{schemaName}</span>
                <span className="ml-auto text-[10px] text-muted-foreground">{schemaEntities.length}</span>
              </button>
            )}

            {schemaOpen && (
              <div className={hasSchemas ? "ml-3 space-y-0.5 border-l pl-1.5" : "space-y-0.5"}>
                {schemaEntities.map((entity) => {
                  const tableOpen = !collapsedTables.has(entity.id);
                  const effectiveSchema = hasSchemas ? schemaName : "";
                  const qualified = hasSchemas
                    ? `${quoteSqlIdent(schemaName, engine)}.${quoteSqlIdent(entity.name, engine)}`
                    : quoteSqlIdent(entity.name, engine);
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
                          draggable
                          onDragStart={(e) =>
                            startSqlDrag(
                              e,
                              { kind: "table", schema: effectiveSchema, table: entity.name },
                              qualified,
                            )
                          }
                          onClick={() => copyIdent(`t:${entity.id}`, qualified)}
                          title={`Drag to build SQL or click to copy ${qualified}`}
                          className="group flex min-w-0 flex-1 cursor-grab items-center gap-1.5 rounded px-1 py-0.5 text-left hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none active:cursor-grabbing"
                        >
                          <Table2 className="size-3.5 shrink-0 text-muted-foreground" />
                          <span className="truncate font-medium">{entity.name}</span>
                          {copiedKey === `t:${entity.id}` ? (
                            <Check className="ml-auto size-3 shrink-0 text-emerald-600" />
                          ) : (
                            <GripVertical className="ml-auto size-3 shrink-0 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-60" />
                          )}
                        </button>
                      </div>
                      {tableOpen && (
                        <ul className="ml-5 space-y-0.5 border-l pl-1.5">
                          {cols.map((colName) => {
                            const key = `c:${entity.id}:${colName}`;
                            const quotedCol = quoteSqlIdent(colName, engine);
                            return (
                              <li key={colName}>
                                <button
                                  type="button"
                                  draggable
                                  onDragStart={(e) =>
                                    startSqlDrag(
                                      e,
                                      {
                                        kind: "column",
                                        schema: effectiveSchema,
                                        table: entity.name,
                                        column: colName,
                                      },
                                      quotedCol,
                                    )
                                  }
                                  onClick={() => copyIdent(key, quotedCol)}
                                  title={`Drag to insert or click to copy ${quotedCol}`}
                                  className="group flex w-full cursor-grab items-center gap-1.5 rounded px-1.5 py-0.5 text-left font-mono text-[11px] text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none active:cursor-grabbing"
                                >
                                  <span className="truncate">{colName}</span>
                                  {copiedKey === key ? (
                                    <Check className="ml-auto size-3 shrink-0 text-emerald-600" />
                                  ) : (
                                    <GripVertical className="ml-auto size-2.5 shrink-0 opacity-0 transition-opacity group-hover:opacity-50" />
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
