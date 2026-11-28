import { useState } from "react";
import { ChevronRight, Link2, Plus } from "lucide-react";
import { NoticeDialog } from "@/components/notice-dialog";
import { DialogBody, ScrollableDialogContent } from "@/components/scrollable-dialog";
import { Button } from "@/components/ui/button";
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuTrigger,
} from "@/components/ui/context-menu";
import { Dialog, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { dataTypeLabel } from "@/domain/data-types";
import type { Project } from "@/domain/project";
import { entitiesFor, importedTables, type SharedTable } from "@/domain/sharing";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/store/projects-store";
import { ImportTablesDialog } from "./ImportTablesDialog";

/** The columns of an imported table. It belongs to another project, so it is read only here. */
function ColumnsDialog({ project, table, onClose }: { project: Project; table: SharedTable; onClose: () => void }) {
  const projects = useProjectsStore((state) => state.projects);
  const entities = entitiesFor(project, projects);
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <ScrollableDialogContent className="sm:max-w-md">
        <DialogHeader className="px-6 pt-6">
          <DialogTitle>{table.entity.name}</DialogTitle>
          <DialogDescription>
            Imported from {table.source.name}. Change its columns in that project.
          </DialogDescription>
        </DialogHeader>
        <DialogBody>
          <ul className="grid text-sm">
            {table.entity.attributes.map((column) => (
              <li key={column.id} className="flex justify-between gap-4 border-b py-1.5">
                <span>{column.name}</span>
                <span className="text-muted-foreground">
                  {dataTypeLabel(column.dataType, column.refEntityId, entities)}
                </span>
              </li>
            ))}
          </ul>
        </DialogBody>
      </ScrollableDialogContent>
    </Dialog>
  );
}

/** Tables of Database projects that this project uses by reference. */
export function ImportedTablesFolder({ project }: { project: Project }) {
  const projects = useProjectsStore((state) => state.projects);
  const removeImport = useProjectsStore((state) => state.removeImport);
  const [expanded, setExpanded] = useState(true);
  const [importing, setImporting] = useState(false);
  const [viewing, setViewing] = useState<SharedTable | null>(null);
  const [blocked, setBlocked] = useState<{ table: SharedTable; uses: string[] } | null>(null);
  const tables = importedTables(project, projects);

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
          <span className="min-w-0 break-words">Imported Tables</span>
        </button>
        <Button variant="ghost" size="icon-xs" aria-label="Import tables" onClick={() => setImporting(true)}>
          <Plus className="size-4" />
        </Button>
      </div>

      {expanded && (
        <ul className="ml-3 border-l pl-1">
          {tables.length === 0 && (
            <li className="px-2 py-1 text-xs text-muted-foreground">Use + to import tables.</li>
          )}
          {tables.map((table) => (
            <li key={`${table.ref.projectId}:${table.ref.entityId}`}>
              <ContextMenu>
                <ContextMenuTrigger asChild>
                  <button
                    type="button"
                    onClick={() => setViewing(table)}
                    className="flex min-w-0 flex-1 items-center gap-1.5 rounded px-2 py-1 text-left text-sm hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
                  >
                    <Link2 className="size-3.5 shrink-0 text-muted-foreground" />
                    <span className="min-w-0 break-words">{table.entity.name}</span>
                    <span className="ml-auto min-w-0 text-right text-xs break-words text-muted-foreground">{table.source.name}</span>
                  </button>
                </ContextMenuTrigger>
                <ContextMenuContent>
                  <ContextMenuItem onSelect={() => setViewing(table)}>View columns</ContextMenuItem>
                  <ContextMenuItem
                    variant="destructive"
                    onSelect={() => {
                      const uses = removeImport(project.id, table.ref);
                      if (uses.length > 0) setBlocked({ table, uses });
                    }}
                  >
                    Remove import
                  </ContextMenuItem>
                </ContextMenuContent>
              </ContextMenu>
            </li>
          ))}
        </ul>
      )}

      {importing && <ImportTablesDialog project={project} onClose={() => setImporting(false)} />}
      {viewing && <ColumnsDialog project={project} table={viewing} onClose={() => setViewing(null)} />}
      {blocked && (
        <NoticeDialog
          title={`Cannot remove ${blocked.table.entity.name}`}
          description="This project still uses the table. Remove these first:"
          items={blocked.uses}
          onClose={() => setBlocked(null)}
        />
      )}
    </li>
  );
}
