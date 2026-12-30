import { useState, type DragEvent, type ReactNode } from "react";
import { ChevronRight, Folder as FolderIcon, FolderOpen, Link2, Plus } from "lucide-react";
import { InlineNameInput } from "@/components/inline-name-input";
import { NoticeDialog } from "@/components/notice-dialog";
import { DialogBody, ScrollableDialogContent } from "@/components/scrollable-dialog";
import { Button } from "@/components/ui/button";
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
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Dialog, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { dataTypeLabel } from "@/domain/data-types";
import {
  canAddFolder,
  childFolders,
  folderChoices,
  folderOfImport,
  IMPORTED_TABLES_SCOPE,
  type ProjectFolder,
} from "@/domain/folders";
import type { Project } from "@/domain/project";
import { entitiesFor, importedTables, importKey, type SharedTable } from "@/domain/sharing";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";
import { ImportTablesDialog } from "./ImportTablesDialog";
import { ELEMENT_DRAG_TYPE, scopeDragType } from "./tree-dnd";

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

/** Tables of Database projects that this project uses by reference, with folder organization. */
export function ImportedTablesFolder({ project }: { project: Project }) {
  const projects = useProjectsStore((state) => state.projects);
  const removeImport = useProjectsStore((state) => state.removeImport);
  const addFolder = useProjectsStore((state) => state.addFolder);
  const renameFolder = useProjectsStore((state) => state.renameFolder);
  const deleteFolder = useProjectsStore((state) => state.deleteFolder);
  const moveImport = useProjectsStore((state) => state.moveImport);

  const [expanded, setExpanded] = useState(false);
  const [expandedFolders, setExpandedFolders] = useState<ReadonlySet<string>>(new Set());
  const [renamingId, setRenamingId] = useState<string | null>(null);
  const [dropTarget, setDropTarget] = useState<string | null>(null);
  const [importing, setImporting] = useState(false);
  const [viewing, setViewing] = useState<SharedTable | null>(null);
  const [blocked, setBlocked] = useState<{ table: SharedTable; uses: string[] } | null>(null);

  const userFolders = project.folders ?? [];
  const tables = importedTables(project, projects);
  const tableByKey = new Map(tables.map((t) => [importKey(t.ref), t]));
  const dragType = scopeDragType(IMPORTED_TABLES_SCOPE);
  const topFolders = childFolders(userFolders, IMPORTED_TABLES_SCOPE, undefined);
  const choices = folderChoices(userFolders, IMPORTED_TABLES_SCOPE);

  const addNewFolder = (parentId?: string) => {
    const created = addFolder(project.id, IMPORTED_TABLES_SCOPE, parentId);
    if (!created) return;
    setExpanded(true);
    if (parentId) {
      setExpandedFolders((current) => new Set([...current, parentId]));
    }
    setRenamingId(created.id);
  };

  const dropOn = (target: string | undefined) => ({
    onDragOver: (event: DragEvent) => {
      if (!event.dataTransfer.types.includes(dragType)) return;
      event.preventDefault();
      event.stopPropagation();
      event.dataTransfer.dropEffect = "move";
      setDropTarget(target ?? "top");
    },
    onDragLeave: (event: DragEvent) => {
      if (!event.currentTarget.contains(event.relatedTarget as Node | null)) setDropTarget(null);
    },
    onDrop: (event: DragEvent) => {
      const key = event.dataTransfer.getData(ELEMENT_DRAG_TYPE);
      setDropTarget(null);
      if (!key || !event.dataTransfer.types.includes(dragType)) return;
      event.preventDefault();
      event.stopPropagation();
      const found = tableByKey.get(key);
      if (!found) return;
      moveImport(project.id, found.ref, target);
      if (target) {
        setExpandedFolders((current) => new Set([...current, target]));
      }
    },
  });

  const renderTable = (table: SharedTable) => {
    const key = importKey(table.ref);
    const currentFolderId = folderOfImport(userFolders, table.ref);
    const moveTargets = [{ id: undefined as string | undefined, label: "top level" }, ...choices].filter(
      (target) => target.id !== currentFolderId,
    );

    return (
      <li key={key}>
        <ContextMenu>
          <ContextMenuTrigger asChild>
            <button
              type="button"
              draggable
              onDragStart={(event) => {
                event.dataTransfer.setData(ELEMENT_DRAG_TYPE, key);
                event.dataTransfer.setData(dragType, "1");
                event.dataTransfer.effectAllowed = "move";
              }}
              onDragEnd={() => setDropTarget(null)}
              onClick={() => setViewing(table)}
              className="flex w-full min-w-0 items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs text-muted-foreground transition-colors hover:bg-accent/70 hover:text-foreground focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
            >
              <Link2 className="size-3.5 shrink-0 text-muted-foreground" />
              <span className="min-w-0 flex-1 truncate">{table.entity.name}</span>
              <span className="ml-auto shrink-0 text-[11px] text-muted-foreground">
                {table.source.name}
              </span>
            </button>
          </ContextMenuTrigger>
          <ContextMenuContent>
            <ContextMenuItem onSelect={() => setViewing(table)}>View columns</ContextMenuItem>
            {moveTargets.length > 0 && (
              <>
                <ContextMenuSeparator />
                {moveTargets.map((target) => (
                  <ContextMenuItem
                    key={target.id ?? "top"}
                    onSelect={() => moveImport(project.id, table.ref, target.id)}
                  >
                    Move to {target.label}
                  </ContextMenuItem>
                ))}
              </>
            )}
            <ContextMenuSeparator />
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
    );
  };

  const renderFolder = (userFolder: ProjectFolder): ReactNode => {
    const open = expandedFolders.has(userFolder.id);
    const toggle = () =>
      setExpandedFolders((current) => {
        const next = new Set(current);
        if (next.has(userFolder.id)) next.delete(userFolder.id);
        else next.add(userFolder.id);
        return next;
      });
    const canNest = canAddFolder(userFolders, userFolder.id);
    const hasNested = childFolders(userFolders, IMPORTED_TABLES_SCOPE, userFolder.id).length > 0;
    const hasTables = tables.some((t) => folderOfImport(userFolders, t.ref) === userFolder.id);

    return (
      <li
        key={userFolder.id}
        {...dropOn(userFolder.id)}
        className={cn("rounded", dropTarget === userFolder.id && "bg-accent ring-1 ring-primary")}
      >
        {renamingId === userFolder.id ? (
          <div className="flex items-center gap-1.5 px-2 py-0.5">
            <FolderIcon className="size-3.5 shrink-0 text-muted-foreground" />
            <InlineNameInput
              value={userFolder.name}
              label={`Rename folder ${userFolder.name}`}
              className="h-7 px-2 text-xs"
              onCommit={(name) => {
                renameFolder(project.id, userFolder.id, name);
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
                aria-expanded={open}
                onClick={toggle}
                onKeyDown={(event) => event.key === "F2" && setRenamingId(userFolder.id)}
                className="flex w-full min-w-0 items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs font-medium text-foreground/90 transition-colors hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
              >
                <ChevronRight className={cn("size-3.5 shrink-0 text-muted-foreground transition-transform", open && "rotate-90")} />
                {open ? (
                  <FolderOpen className="size-3.5 shrink-0 text-muted-foreground" />
                ) : (
                  <FolderIcon className="size-3.5 shrink-0 text-muted-foreground" />
                )}
                <span className="min-w-0 flex-1 truncate">{userFolder.name}</span>
              </button>
            </ContextMenuTrigger>
            <ContextMenuContent onCloseAutoFocus={(event) => event.preventDefault()}>
              {canNest && <ContextMenuItem onSelect={() => addNewFolder(userFolder.id)}>Add Folder here</ContextMenuItem>}
              <ContextMenuItem onSelect={() => setRenamingId(userFolder.id)}>Rename</ContextMenuItem>
              <ContextMenuSeparator />
              <ContextMenuItem variant="destructive" onSelect={() => deleteFolder(project.id, userFolder.id)}>
                Delete folder (keeps tables inside)
              </ContextMenuItem>
            </ContextMenuContent>
          </ContextMenu>
        )}
        {open && (
          <ul className="mt-0.5 ml-3.5 grid gap-0.5 border-l border-border/70 pl-2">
            {renderLevel(userFolder.id)}
            {!hasNested && !hasTables && (
              <li className="px-2 py-1.5 text-[11px] text-muted-foreground">Empty folder.</li>
            )}
          </ul>
        )}
      </li>
    );
  };

  const renderLevel = (parentId: string | undefined): ReactNode => (
    <>
      {childFolders(userFolders, IMPORTED_TABLES_SCOPE, parentId).map(renderFolder)}
      {tables.filter((t) => folderOfImport(userFolders, t.ref) === parentId).map(renderTable)}
    </>
  );

  return (
    <li {...dropOn(undefined)} className={cn("rounded", dropTarget === "top" && "bg-accent/60 ring-1 ring-primary")}>
      <div className="flex items-center">
        <ContextMenu>
          <ContextMenuTrigger asChild>
            <button
              type="button"
              aria-expanded={expanded}
              onClick={() => setExpanded(!expanded)}
              className="flex min-w-0 flex-1 items-center gap-1.5 rounded-md px-2 py-1.5 text-left text-xs font-medium text-foreground/90 transition-colors hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
            >
              <ChevronRight className={cn("size-3.5 shrink-0 text-muted-foreground transition-transform", expanded && "rotate-90")} />
              <span className="min-w-0 flex-1 truncate">Imported Tables</span>
            </button>
          </ContextMenuTrigger>
          <ContextMenuContent onCloseAutoFocus={(event) => event.preventDefault()}>
            <ContextMenuItem onSelect={() => setImporting(true)}>Import tables</ContextMenuItem>
            <ContextMenuItem onSelect={() => addNewFolder()}>Add Folder</ContextMenuItem>
          </ContextMenuContent>
        </ContextMenu>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              variant="ghost"
              size="icon-xs"
              className="size-6 shrink-0 text-muted-foreground hover:text-foreground"
              aria-label="Imported tables actions"
            >
              <Plus className="size-3.5" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" onCloseAutoFocus={(event) => event.preventDefault()}>
            <DropdownMenuItem onSelect={() => setImporting(true)}>Import tables</DropdownMenuItem>
            <DropdownMenuItem onSelect={() => addNewFolder()}>Add Folder</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>

      {expanded && (
        <ul className="mt-0.5 ml-3.5 grid gap-0.5 border-l border-border/70 pl-2">
          {tables.length === 0 && topFolders.length === 0 && (
            <li className="px-2 py-1.5 text-[11px] text-muted-foreground">Use + to import tables.</li>
          )}
          {renderLevel(undefined)}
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
