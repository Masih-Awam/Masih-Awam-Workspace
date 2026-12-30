import { useState } from "react";
import { ChevronRight, Layers, Loader2, MoreHorizontal, Plus, RefreshCw } from "lucide-react";
import { fetchDatabaseSchemas } from "@/adapters/data-api";
import { InlineNameInput } from "@/components/inline-name-input";
import { NoticeDialog } from "@/components/notice-dialog";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from "@/components/ui/context-menu";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { createAttribute } from "@/domain/attributes";
import { entitySchema, projectSchemas } from "@/domain/database";
import type { ElementVariant } from "@/domain/factories";
import type { EntityElement, SqlQueryElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { importersOfTable } from "@/domain/sharing";
import { cn } from "@/lib/utils";
import { useLayout } from "@/lib/use-layout";
import { useProjectsStore } from "@/shared/state/projects-store";
import { dataTabId, useStudioStore } from "@/features/studio/state/studio-store";
import { ElementIcon } from "./ElementIcon";

interface Props {
  project: Project;
  errorIds: ReadonlySet<string>;
}

/**
 * Renders the Schemas -> Tables hierarchy in the Data tab for PostgreSQL projects.
 * Users can add schemas, discover live schemas from the database, and create/organize tables per schema.
 */
export function DatabaseSchemasTree({ project, errorIds }: Props) {
  const projects = useProjectsStore((state) => state.projects);
  const addSchema = useProjectsStore((state) => state.addSchema);
  const renameSchema = useProjectsStore((state) => state.renameSchema);
  const deleteSchema = useProjectsStore((state) => state.deleteSchema);
  const syncSchemas = useProjectsStore((state) => state.syncSchemas);
  const setEntitySchema = useProjectsStore((state) => state.setEntitySchema);
  const addElement = useProjectsStore((state) => state.addElement);
  const renameElement = useProjectsStore((state) => state.renameElement);
  const deleteElement = useProjectsStore((state) => state.deleteElement);
  const updateElement = useProjectsStore((state) => state.updateElement);

  const selectedId = useStudioStore((state) => state.selectedId);
  const select = useStudioStore((state) => state.select);
  const openElement = useStudioStore((state) => state.openElement);
  const openData = useStudioStore((state) => state.openData);
  const openSchemaDiagram = useStudioStore((state) => state.openSchemaDiagram);
  const closeElement = useStudioStore((state) => state.closeElement);
  const tapOpens = useLayout() === "mobile";

  const [expanded, setExpanded] = useState(false);
  const [expandedSchemas, setExpandedSchemas] = useState<ReadonlySet<string>>(new Set());
  const [addingSchema, setAddingSchema] = useState(false);
  const [newSchemaName, setNewSchemaName] = useState("");
  const [schemaError, setSchemaError] = useState<string | null>(null);
  const [renamingSchema, setRenamingSchema] = useState<string | null>(null);
  const [renamingId, setRenamingId] = useState<string | null>(null);
  const [syncing, setSyncing] = useState(false);
  const [confirmDeleteSchema, setConfirmDeleteSchema] = useState<{ name: string; tableCount: number } | null>(null);
  const [blocked, setBlocked] = useState<{ title: string; description: string; users: string[] } | null>(null);

  const schemas = projectSchemas(project);
  const entities = project.elements.filter((el): el is EntityElement => el.kind === "entity");
  const diagram = project.elements.find((el) => el.kind === "entityDiagram");

  const toggleSchema = (name: string) => {
    setExpandedSchemas((prev) => {
      const next = new Set(prev);
      if (next.has(name)) next.delete(name);
      else next.add(name);
      return next;
    });
  };

  const handleAddSchema = () => {
    const err = addSchema(project.id, newSchemaName);
    if (err) {
      setSchemaError(err);
      return;
    }
    setSchemaError(null);
    setNewSchemaName("");
    setAddingSchema(false);
    setExpanded(true);
  };

  const handleDiscoverSchemas = async () => {
    if (syncing) return;
    setSyncing(true);
    setSchemaError(null);
    const res = await fetchDatabaseSchemas(project.id);
    setSyncing(false);
    if (!res.ok) {
      setSchemaError(res.message);
      return;
    }
    syncSchemas(project.id, res.value);
    setExpanded(true);
  };

  const addTableToSchema = (schemaName: string, variant?: ElementVariant) => {
    const created = addElement(project.id, "entity", variant, undefined, schemaName);
    if (created) openElement(created.id);
    setExpanded(true);
    setExpandedSchemas((prev) => {
      const next = new Set(prev);
      next.add(schemaName);
      return next;
    });
  };

  const openNewQuery = (schemaName: string, tableName?: string) => {
    const created = addElement(project.id, "sqlQuery");
    if (!created) return;
    const sql = tableName
      ? `SELECT *\nFROM "${schemaName}"."${tableName}"\nLIMIT 100;`
      : `-- Schema: ${schemaName}\nSELECT 1;`;
    updateElement<SqlQueryElement>(project.id, created.id, (current) => ({
      ...current,
      name: tableName ? `${tableName}Query` : current.name,
      schema: schemaName,
      sql,
      readOnly: true,
    }));
    openElement(created.id);
  };

  const removeTable = (entity: EntityElement) => {
    const users = importersOfTable(projects, project.id, entity.id).map((u) => u.name);
    if (users.length > 0) {
      setBlocked({
        title: `Cannot delete ${entity.name}`,
        description: "These projects import this table. Remove the import there first:",
        users,
      });
      return;
    }
    closeElement(entity.id);
    closeElement(dataTabId(entity.id));
    deleteElement(project.id, entity.id);
  };

  const removeSchema = (schemaName: string) => {
    const users = deleteSchema(project.id, schemaName);
    if (users.length > 0) {
      setBlocked({
        title: `Cannot delete schema ${schemaName}`,
        description: "Tables in this schema are imported by other projects:",
        users,
      });
      return;
    }
    for (const entity of entities) {
      if (entitySchema(entity, project) === schemaName) {
        closeElement(entity.id);
        closeElement(dataTabId(entity.id));
      }
    }
  };

  return (
    <li>
      <div className="flex items-center">
        <button
          type="button"
          aria-expanded={expanded}
          onClick={() => setExpanded(!expanded)}
          className="flex min-w-0 flex-1 items-center gap-1.5 rounded-md px-2 py-1.5 text-left text-xs font-medium text-foreground/90 transition-colors hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
        >
          <ChevronRight className={cn("size-3.5 shrink-0 text-muted-foreground transition-transform", expanded && "rotate-90")} />
          <span className="min-w-0 flex-1 truncate">Schemas</span>
        </button>
        <Button
          variant="ghost"
          size="icon-xs"
          className="size-6 shrink-0 text-muted-foreground hover:text-foreground"
          aria-label="Refresh schemas from database"
          title="Refresh schemas from database"
          disabled={syncing}
          onClick={() => void handleDiscoverSchemas()}
        >
          {syncing ? <Loader2 className="size-3.5 animate-spin" /> : <RefreshCw className="size-3.5" />}
        </Button>
        <Button
          variant="ghost"
          size="icon-xs"
          className="size-6 shrink-0 text-muted-foreground hover:text-foreground"
          aria-label="Add Schema"
          title="Add Schema"
          onClick={() => {
            setExpanded(true);
            setAddingSchema(true);
            setSchemaError(null);
          }}
        >
          <Plus className="size-3.5" />
        </Button>
      </div>

      {schemaError && (
        <p role="alert" className="px-3 py-1 text-xs text-destructive">
          {schemaError}
        </p>
      )}

      {addingSchema && (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            handleAddSchema();
          }}
          className="ml-3 flex items-center gap-1 border-l py-1 pl-2 pr-1"
        >
          <Input
            aria-label="New schema name"
            placeholder="schema_name"
            className="h-6 px-1.5 text-xs"
            value={newSchemaName}
            onChange={(e) => {
              setNewSchemaName(e.target.value);
              setSchemaError(null);
            }}
            onKeyDown={(e) => {
              if (e.key === "Escape") {
                setAddingSchema(false);
                setNewSchemaName("");
                setSchemaError(null);
              }
            }}
            autoFocus
          />
          <Button type="submit" size="xs" className="h-6 px-2 text-xs">
            Add
          </Button>
        </form>
      )}

      {expanded && (
        <ul className="mt-0.5 ml-3.5 grid gap-0.5 border-l border-border/70 pl-2">
          {schemas.map((schemaName) => {
            const isOpen = expandedSchemas.has(schemaName);
            const schemaTables = entities.filter((e) => entitySchema(e, project) === schemaName);

            return (
              <li key={schemaName}>
                {renamingSchema === schemaName ? (
                  <div className="flex items-center gap-1.5 px-2 py-0.5">
                    <Layers className="size-3.5 shrink-0 text-muted-foreground" />
                    <InlineNameInput
                      value={schemaName}
                      label={`Rename schema ${schemaName}`}
                      className="h-7 px-2 text-xs"
                      onCommit={(next) => {
                        const err = renameSchema(project.id, schemaName, next);
                        if (err) {
                          setSchemaError(err);
                          return;
                        }
                        setSchemaError(null);
                        setRenamingSchema(null);
                      }}
                      onCancel={() => setRenamingSchema(null)}
                    />
                  </div>
                ) : (
                  <div className="flex items-center">
                    <ContextMenu>
                      <ContextMenuTrigger asChild>
                        <button
                          type="button"
                          aria-expanded={isOpen}
                          onClick={() => toggleSchema(schemaName)}
                          className="flex min-w-0 flex-1 items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs font-medium text-foreground/90 transition-colors hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
                        >
                          <ChevronRight className={cn("size-3.5 shrink-0 text-muted-foreground transition-transform", isOpen && "rotate-90")} />
                          <Layers className="size-3.5 shrink-0 text-muted-foreground" />
                          <span className="min-w-0 flex-1 truncate">{schemaName}</span>
                          <span className="text-[11px] text-muted-foreground">{schemaTables.length}</span>
                        </button>
                      </ContextMenuTrigger>
                      <ContextMenuContent>
                        {diagram && (
                          <>
                            <ContextMenuItem onSelect={() => openSchemaDiagram(diagram.id, schemaName)}>Open Diagram</ContextMenuItem>
                            <ContextMenuSeparator />
                          </>
                        )}
                        <ContextMenuItem onSelect={() => addTableToSchema(schemaName)}>Add Table</ContextMenuItem>
                        <ContextMenuItem onSelect={() => addTableToSchema(schemaName, "static")}>Add Static Table</ContextMenuItem>
                        <ContextMenuItem onSelect={() => openNewQuery(schemaName)}>New SQL Query</ContextMenuItem>
                        {schemaName !== "public" && (
                          <>
                            <ContextMenuSeparator />
                            <ContextMenuItem onSelect={() => setRenamingSchema(schemaName)}>Rename Schema</ContextMenuItem>
                          </>
                        )}
                        <ContextMenuSeparator />
                        <ContextMenuItem
                          variant="destructive"
                          onSelect={() => setConfirmDeleteSchema({ name: schemaName, tableCount: schemaTables.length })}
                        >
                          Delete Schema
                        </ContextMenuItem>
                      </ContextMenuContent>
                    </ContextMenu>

                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button
                          variant="ghost"
                          size="icon-xs"
                          className="size-6 shrink-0 text-muted-foreground hover:text-foreground"
                          aria-label={`Add table to ${schemaName}`}
                        >
                          <Plus className="size-3.5" />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        {diagram && (
                          <>
                            <DropdownMenuItem onSelect={() => openSchemaDiagram(diagram.id, schemaName)}>Open Diagram</DropdownMenuItem>
                            <DropdownMenuSeparator />
                          </>
                        )}
                        <DropdownMenuItem onSelect={() => addTableToSchema(schemaName)}>Add Table</DropdownMenuItem>
                        <DropdownMenuItem onSelect={() => addTableToSchema(schemaName, "static")}>Add Static Table</DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>

                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button
                          variant="ghost"
                          size="icon-xs"
                          className="size-6 shrink-0 text-muted-foreground hover:text-foreground"
                          aria-label={`Actions for schema ${schemaName}`}
                        >
                          <MoreHorizontal className="size-3.5" />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        {diagram && (
                          <>
                            <DropdownMenuItem onSelect={() => openSchemaDiagram(diagram.id, schemaName)}>Open Diagram</DropdownMenuItem>
                            <DropdownMenuSeparator />
                          </>
                        )}
                        <DropdownMenuItem onSelect={() => addTableToSchema(schemaName)}>Add Table</DropdownMenuItem>
                        <DropdownMenuItem onSelect={() => addTableToSchema(schemaName, "static")}>Add Static Table</DropdownMenuItem>
                        {schemaName !== "public" && (
                          <DropdownMenuItem onSelect={() => setRenamingSchema(schemaName)}>Rename Schema</DropdownMenuItem>
                        )}
                        <DropdownMenuSeparator />
                        <DropdownMenuItem
                          variant="destructive"
                          onSelect={() => setConfirmDeleteSchema({ name: schemaName, tableCount: schemaTables.length })}
                        >
                          Delete Schema
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </div>
                )}

                {isOpen && (
                  <ul className="mt-0.5 ml-3.5 grid gap-0.5 border-l border-border/70 pl-2">
                    {schemaTables.length === 0 ? (
                      <li className="px-2 py-1.5 text-[11px] text-muted-foreground">No tables yet.</li>
                    ) : (
                      schemaTables.map((entity) => (
                        <li key={entity.id}>
                          {renamingId === entity.id ? (
                            <div className="flex items-center gap-1.5 px-2 py-0.5">
                              <ElementIcon element={entity} className="size-3.5 shrink-0 text-muted-foreground" />
                              <InlineNameInput
                                value={entity.name}
                                label={`Rename ${entity.name}`}
                                className="h-7 px-2 text-xs"
                                onCommit={(name) => {
                                  renameElement(project.id, entity.id, name);
                                  setRenamingId(null);
                                }}
                                onCancel={() => setRenamingId(null)}
                              />
                            </div>
                          ) : (
                            <ContextMenu>
                              <ContextMenuTrigger asChild>
                                <button
                                  type="button"
                                  onClick={() => (tapOpens ? openElement(entity.id) : select(entity.id))}
                                  onDoubleClick={() => openElement(entity.id)}
                                  className={cn(
                                    "flex w-full min-w-0 items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs text-muted-foreground transition-colors hover:bg-accent/70 hover:text-foreground focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none",
                                    selectedId === entity.id && "bg-accent font-medium text-foreground",
                                  )}
                                >
                                  <ElementIcon element={entity} className="size-3.5 shrink-0 text-muted-foreground" />
                                  <span className="min-w-0 flex-1 truncate">{entity.name}</span>
                                  {errorIds.has(entity.id) && (
                                    <span aria-label="Has errors" className="size-2 shrink-0 rounded-full bg-destructive" />
                                  )}
                                </button>
                              </ContextMenuTrigger>
                              <ContextMenuContent>
                                <ContextMenuItem onSelect={() => openElement(entity.id)}>Open</ContextMenuItem>
                                <ContextMenuItem onSelect={() => openData(entity.id)}>View Data</ContextMenuItem>
                                <ContextMenuItem onSelect={() => openNewQuery(schemaName, entity.name)}>
                                  Query Table (SQL)
                                </ContextMenuItem>
                                <ContextMenuItem
                                  onSelect={() => {
                                    updateElement<EntityElement>(project.id, entity.id, (current) => ({
                                      ...current,
                                      attributes: [...current.attributes, createAttribute(current.attributes)],
                                    }));
                                    openElement(entity.id);
                                  }}
                                >
                                  Add Column
                                </ContextMenuItem>
                                {schemas.length > 1 && (
                                  <>
                                    <ContextMenuSeparator />
                                    {schemas
                                      .filter((target) => target !== schemaName)
                                      .map((target) => (
                                        <ContextMenuItem
                                          key={target}
                                          onSelect={() => setEntitySchema(project.id, entity.id, target)}
                                        >
                                          Move to {target}
                                        </ContextMenuItem>
                                      ))}
                                  </>
                                )}
                                <ContextMenuSeparator />
                                <ContextMenuItem onSelect={() => setRenamingId(entity.id)}>Rename</ContextMenuItem>
                                <ContextMenuItem variant="destructive" onSelect={() => removeTable(entity)}>
                                  Delete
                                </ContextMenuItem>
                              </ContextMenuContent>
                            </ContextMenu>
                          )}
                        </li>
                      ))
                    )}
                  </ul>
                )}
              </li>
            );
          })}
        </ul>
      )}

      {confirmDeleteSchema && (
        <Dialog open onOpenChange={(open) => !open && setConfirmDeleteSchema(null)}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Delete schema {confirmDeleteSchema.name}?</DialogTitle>
              <DialogDescription>
                {confirmDeleteSchema.name === "public"
                  ? `This removes "public" and its ${confirmDeleteSchema.tableCount} modeled table${confirmDeleteSchema.tableCount === 1 ? "" : "s"} from the project. PostgreSQL's built-in public schema itself is preserved.`
                  : `This removes "${confirmDeleteSchema.name}" and its ${confirmDeleteSchema.tableCount} table${confirmDeleteSchema.tableCount === 1 ? "" : "s"} from the project. Running 1-Click Publish will drop the schema and its tables from PostgreSQL (recorded in Migration Journal with rollback SQL).`}
              </DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <Button variant="outline" onClick={() => setConfirmDeleteSchema(null)}>
                Cancel
              </Button>
              <Button
                variant="destructive"
                onClick={() => {
                  const target = confirmDeleteSchema.name;
                  setConfirmDeleteSchema(null);
                  removeSchema(target);
                }}
              >
                Delete Schema
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      )}

      {blocked && (
        <NoticeDialog
          title={blocked.title}
          description={blocked.description}
          items={blocked.users}
          onClose={() => setBlocked(null)}
        />
      )}
    </li>
  );
}
