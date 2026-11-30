import { Fragment, useState } from "react";
import { ChevronRight, Folder as FolderIcon, FolderOpen, PanelRightClose, Plus } from "lucide-react";
import { InlineNameInput } from "@/components/inline-name-input";
import { NoticeDialog } from "@/components/notice-dialog";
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
import { ScrollArea } from "@/components/ui/scroll-area";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { addAttribute } from "@/domain/attributes";
import { canAddFolder, childFolders, folderChoices, folderOfElement, type ProjectFolder } from "@/domain/folders";
import type { ElementVariant } from "@/domain/factories";
import {
  ELEMENT_LABELS,
  hasParameters,
  isUiElement,
  type EntityElement,
} from "@/domain/model";
import type { Project } from "@/domain/project";
import { canImportDesignSystem } from "@/domain/design-system";
import { supportsSchemas } from "@/domain/database";
import { canImportService } from "@/domain/service-imports";
import { canImport, importersOfTable } from "@/domain/sharing";
import { foldersFor, tabsFor, TAB_LABELS, type FolderDef, type StudioTab } from "@/domain/tree";
import type { Issue } from "@/domain/validate";
import { cn } from "@/lib/utils";
import { useLayout } from "@/lib/use-layout";
import { useProjectsStore } from "@/store/projects-store";
import { dataTabId, useStudioStore } from "@/store/studio-store";
import { ElementIcon } from "./ElementIcon";
import { ActionParameters, AddParameterButton, AddParameterMenuItems } from "./ActionParameters";
import { ImportedDesignSystemFolder } from "./ImportedDesignSystemFolder";
import { ImportedServicesFolder } from "./ImportedServicesFolder";
import { OwnedActions } from "./OwnedActions";
import { SchemaDiagramsFolder } from "./SchemaDiagramsFolder";
import { ImportedTablesFolder } from "./ImportedTablesFolder";
import { DatabaseSchemasTree } from "./DatabaseSchemasTree";
import { PANEL_TAB, PANEL_TABS_LIST } from "./panel-tabs";
import { ELEMENT_DRAG_TYPE, scopeDragType } from "./tree-dnd";

function Folder({
  project,
  folder,
  errorIds,
}: {
  project: Project;
  folder: FolderDef;
  errorIds: ReadonlySet<string>;
}) {
  const [expanded, setExpanded] = useState(true);
  const [renamingId, setRenamingId] = useState<string | null>(null);
  // There is no double-click on a phone, so a tap opens the element there.
  const tapOpens = useLayout() === "mobile";
  const [blocked, setBlocked] = useState<{ name: string; users: string[] } | null>(null);
  const projects = useProjectsStore((state) => state.projects);
  const renameElement = useProjectsStore((state) => state.renameElement);
  const selectedId = useStudioStore((state) => state.selectedId);
  const select = useStudioStore((state) => state.select);
  const openElement = useStudioStore((state) => state.openElement);
  const openData = useStudioStore((state) => state.openData);
  const addElement = useProjectsStore((state) => state.addElement);
  const deleteElement = useProjectsStore((state) => state.deleteElement);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const closeElement = useStudioStore((state) => state.closeElement);
  const addFolder = useProjectsStore((state) => state.addFolder);
  const renameFolder = useProjectsStore((state) => state.renameFolder);
  const deleteFolder = useProjectsStore((state) => state.deleteFolder);
  const moveElement = useProjectsStore((state) => state.moveElement);
  const [collapsed, setCollapsed] = useState<ReadonlySet<string>>(new Set());
  // Where a dragged element would land right now: a folder id, or "top" for the section itself.
  const [dropTarget, setDropTarget] = useState<string | null>(null);
  // Actions whose parameters are shown under them.
  const [shownParameters, setShownParameters] = useState<ReadonlySet<string>>(new Set());
  const userFolders = project.folders ?? [];
  // Logic and Repository each list their own structures, though both are structures.
  const allItems = project.elements.filter(
    (element) => element.kind === folder.kind && (!folder.layer || (element.kind === "structure" && element.layer === folder.layer)) && !(element.kind === "clientAction" && element.ownerId),
  );
  // A list folder (variables) has one entry that opens the editor listing them all.
  const items = folder.list ? allItems.slice(0, 1) : allItems;

  // The same choices serve the + button and the folder's right-click menu.
  const addChoices = folder.fixed ? [] : [
    ...(folder.variantsOnly ? [] : [{ key: "plain", label: folder.list ? "Add variable" : `Add ${ELEMENT_LABELS[folder.kind]}`, variant: undefined }]),
    ...(folder.variants ?? []).map((variant) => ({
      key: variant.id,
      label: `Add ${variant.label}`,
      variant: variant.id,
    })),
  ];
  const choices = folder.nested ? [...addChoices, { key: "folder", label: "Add Folder", variant: undefined }] : addChoices;
  const add = (variant: ElementVariant | undefined, folderId?: string) => {
    const element = addElement(project.id, folder.kind, variant ?? folder.layer, folderId);
    if (element) openElement(element.id);
    setExpanded(true);
    if (folderId) setCollapsed((current) => new Set([...current].filter((id) => id !== folderId)));
  };
  /** Makes an empty folder and opens its name for typing. Folders go at most two levels deep. */
  const addNewFolder = (parentId?: string) => {
    const created = addFolder(project.id, folder.id, parentId);
    if (!created) return;
    setExpanded(true);
    setCollapsed((current) => new Set([...current].filter((id) => id !== parentId)));
    setRenamingId(created.id);
  };
  /** Handlers that make an area a drop target: a folder (by id) or the top level of the section (undefined). */
  const dropOn = (target: string | undefined) => ({
    onDragOver: (event: React.DragEvent) => {
      if (!folder.nested || !event.dataTransfer.types.includes(scopeDragType(folder.id))) return;
      event.preventDefault();
      // The innermost area under the pointer wins, so a folder inside a folder takes the drop first.
      event.stopPropagation();
      event.dataTransfer.dropEffect = "move";
      setDropTarget(target ?? "top");
    },
    onDragLeave: (event: React.DragEvent) => {
      if (!event.currentTarget.contains(event.relatedTarget as Node | null)) setDropTarget(null);
    },
    onDrop: (event: React.DragEvent) => {
      const id = event.dataTransfer.getData(ELEMENT_DRAG_TYPE);
      setDropTarget(null);
      if (!id || !event.dataTransfer.types.includes(scopeDragType(folder.id))) return;
      event.preventDefault();
      event.stopPropagation();
      moveElement(project.id, id, target);
      if (target) setCollapsed((current) => new Set([...current].filter((entry) => entry !== target)));
    },
  });
  const pick = (choice: { key: string; variant: ElementVariant | undefined }) =>
    choice.key === "folder" ? addNewFolder() : add(choice.variant);

  const renderItem = (element: (typeof items)[number]) => {
    const row = (
      <>
              {renamingId === element.id ? (
                <div className="flex items-center gap-1.5 px-2 py-0.5">
                  <ElementIcon element={element} className="size-3.5 shrink-0 text-muted-foreground" />
                  <InlineNameInput
                    value={element.name}
                    label={`Rename ${element.name}`}
                    className="h-6 px-1.5 text-sm"
                    onCommit={(name) => {
                      renameElement(project.id, element.id, name);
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
                    draggable={folder.nested === true}
                    onDragStart={(event) => {
                      event.dataTransfer.setData(ELEMENT_DRAG_TYPE, element.id);
                      event.dataTransfer.setData(scopeDragType(folder.id), "");
                      event.dataTransfer.effectAllowed = "move";
                    }}
                    onDragEnd={() => setDropTarget(null)}
                    onClick={() => (tapOpens ? openElement(element.id) : select(element.id))}
                    onDoubleClick={() => openElement(element.id)}
                    onKeyDown={(event) => {
                      if (event.key === "Enter") openElement(element.id);
                      if (event.key === "F2" && !folder.fixed) setRenamingId(element.id);
                    }}
                    className={cn(
                      "flex min-w-0 flex-1 items-center gap-1.5 rounded px-2 py-1 text-left text-sm hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none",
                      selectedId === element.id && "bg-accent",
                    )}
                  >
                    <ElementIcon element={element} className="size-3.5 shrink-0 text-muted-foreground" />
                    <span className="min-w-0 break-words">{folder.list ? folder.label : element.name || "(unnamed)"}</span>
                    {errorIds.has(element.id) && (
                      <span
                        role="img"
                        aria-label="Has errors"
                        className="ml-auto size-2 shrink-0 rounded-full bg-destructive"
                      />
                    )}
                  </button>
                </ContextMenuTrigger>
                {/* Keep focus off the row so the rename field can take it. */}
                <ContextMenuContent onCloseAutoFocus={(event) => event.preventDefault()}>
                  <ContextMenuItem onSelect={() => openElement(element.id)}>Open</ContextMenuItem>
                  {element.kind === "entity" && <ContextMenuItem onSelect={() => openData(element.id)}>View data</ContextMenuItem>}
                  {hasParameters(element) && <AddParameterMenuItems project={project} action={element} />}
                  {!folder.fixed && <ContextMenuItem onSelect={() => setRenamingId(element.id)}>Rename</ContextMenuItem>}
                  {!folder.fixed && (element.kind === "entity" && !element.isStatic) && (
                    <ContextMenuItem
                      onSelect={() => {
                        updateElement<EntityElement>(project.id, element.id, addAttribute);
                        select(element.id);
                        openElement(element.id);
                      }}
                    >
                      Add Column
                    </ContextMenuItem>
                  )}
                  {folder.nested &&
                    [{ id: undefined, label: "top level" }, ...folderChoices(userFolders, folder.id)]
                      .filter((target) => target.id !== folderOfElement(userFolders, element, folder.id))
                      .map((target) => (
                        <ContextMenuItem key={target.id ?? "top"} onSelect={() => moveElement(project.id, element.id, target.id)}>
                          Move to {target.label}
                        </ContextMenuItem>
                      ))}
                  {!folder.fixed && <ContextMenuSeparator />}
                  {!folder.fixed && <ContextMenuItem
                    variant="destructive"
                    onSelect={() => {
                      // A table other projects import cannot go until they stop using it.
                      const users = importersOfTable(projects, project.id, element.id).map((user) => user.name);
                      if (users.length > 0) {
                        setBlocked({ name: element.name, users });
                        return;
                      }
                      closeElement(element.id);
                      closeElement(dataTabId(element.id));
                      deleteElement(project.id, element.id);
                    }}
                  >
                    Delete
                  </ContextMenuItem>}
                </ContextMenuContent>
              </ContextMenu>
              )}
      </>
    );
    if (!hasParameters(element)) return <li key={element.id}>{row}</li>;
    const shown = shownParameters.has(element.id);
    const toggle = () =>
      setShownParameters((current) => {
        const next = new Set(current);
        if (next.has(element.id)) next.delete(element.id);
        else next.add(element.id);
        return next;
      });
    return (
      <li key={element.id}>
        <div className="flex items-start">
          <Button
            variant="ghost"
            size="icon-xs"
            className="mt-0.5"
            aria-label={`${shown ? "Hide" : "Show"} parameters of ${element.name}`}
            aria-expanded={shown}
            onClick={toggle}
          >
            <ChevronRight className={cn("size-3.5 transition-transform", shown && "rotate-90")} />
          </Button>
          <div className="min-w-0 flex-1">{row}</div>
          <AddParameterButton project={project} action={element} />
        </div>
        {shown && <ActionParameters project={project} action={element} />}
        {shown && isUiElement(element) && <OwnedActions project={project} owner={element} />}
      </li>
    );
  };

  const renderFolder = (userFolder: ProjectFolder, depth: number) => {
    const open = !collapsed.has(userFolder.id);
    const toggle = () =>
      setCollapsed((current) => {
        const next = new Set(current);
        if (next.has(userFolder.id)) next.delete(userFolder.id);
        else next.add(userFolder.id);
        return next;
      });
    const canNest = canAddFolder(userFolders, userFolder.id);
    return (
      <li key={userFolder.id} {...dropOn(userFolder.id)} className={cn("rounded", dropTarget === userFolder.id && "bg-accent ring-1 ring-primary")}>
        {renamingId === userFolder.id ? (
          <div className="flex items-center gap-1.5 px-2 py-0.5">
            <FolderIcon className="size-3.5 shrink-0 text-muted-foreground" />
            <InlineNameInput
              value={userFolder.name}
              label={`Rename folder ${userFolder.name}`}
              className="h-6 px-1.5 text-sm"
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
                className="flex w-full min-w-0 items-center gap-1.5 rounded px-2 py-1 text-left text-sm hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
              >
                <ChevronRight className={cn("size-3.5 shrink-0 transition-transform", open && "rotate-90")} />
                {open ? <FolderOpen className="size-3.5 shrink-0 text-muted-foreground" /> : <FolderIcon className="size-3.5 shrink-0 text-muted-foreground" />}
                <span className="min-w-0 break-words">{userFolder.name}</span>
              </button>
            </ContextMenuTrigger>
            <ContextMenuContent onCloseAutoFocus={(event) => event.preventDefault()}>
              {addChoices.map((choice) => (
                <ContextMenuItem key={choice.key} onSelect={() => add(choice.variant, userFolder.id)}>
                  {choice.label} here
                </ContextMenuItem>
              ))}
              {canNest && <ContextMenuItem onSelect={() => addNewFolder(userFolder.id)}>Add Folder here</ContextMenuItem>}
              <ContextMenuSeparator />
              <ContextMenuItem onSelect={() => setRenamingId(userFolder.id)}>Rename</ContextMenuItem>
              <ContextMenuItem variant="destructive" onSelect={() => deleteFolder(project.id, userFolder.id)}>
                Delete folder (keeps what is inside)
              </ContextMenuItem>
            </ContextMenuContent>
          </ContextMenu>
        )}
        {open && (
          <ul className="ml-3 border-l pl-1">
            {renderLevel(userFolder.id, depth + 1)}
            {items.every((element) => folderOfElement(userFolders, element, folder.id) !== userFolder.id) &&
              childFolders(userFolders, folder.id, userFolder.id).length === 0 && (
                <li className="px-2 py-1 text-xs text-muted-foreground">Empty folder.</li>
              )}
          </ul>
        )}
      </li>
    );
  };

  /** One level of the section: its folders first, then the elements that sit directly in it. */
  const renderLevel = (parentId: string | undefined, depth: number): React.ReactNode => (
    <>
      {folder.nested && childFolders(userFolders, folder.id, parentId).map((userFolder) => renderFolder(userFolder, depth))}
      {items
        .filter((element) => !folder.nested || folderOfElement(userFolders, element, folder.id) === parentId)
        .map(renderItem)}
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
              className="flex min-w-0 flex-1 items-center gap-1 rounded px-2 py-1 text-sm font-medium hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
            >
              <ChevronRight className={cn("size-3.5 shrink-0 transition-transform", expanded && "rotate-90")} />
              <span className="min-w-0 break-words">{folder.label}</span>
            </button>
          </ContextMenuTrigger>
          <ContextMenuContent>
            {folder.fixed && items[0] && (
              <ContextMenuItem onSelect={() => openElement(items[0].id)}>Open diagram</ContextMenuItem>
            )}
            {choices.map((choice) => (
              <ContextMenuItem key={choice.key} onSelect={() => pick(choice)}>
                {choice.label}
              </ContextMenuItem>
            ))}
          </ContextMenuContent>
        </ContextMenu>

        {choices.length === 0 ? null : choices.length === 1 ? (
          <Button
            variant="ghost"
            size="icon-xs"
            aria-label={choices[0].label}
            onClick={() => add(undefined)}
          >
            <Plus className="size-4" />
          </Button>
        ) : (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="icon-xs" aria-label={`Add to ${folder.label}`}>
                <Plus className="size-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              {choices.map((choice) => (
                <DropdownMenuItem key={choice.key} onSelect={() => pick(choice)}>
                  {choice.label}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </div>

      {expanded && (
        <ul className="ml-3 border-l pl-1">
          {items.length === 0 && childFolders(userFolders, folder.id).length === 0 && !folder.fixed && (
            <li className="px-2 py-1 text-xs text-muted-foreground">
              Use + to add one.
            </li>
          )}
          {renderLevel(undefined, 1)}
        </ul>
      )}
      {blocked && (
        <NoticeDialog
          title={`Cannot delete ${blocked.name}`}
          description="These projects import this table. Remove the import there first:"
          items={blocked.users}
          onClose={() => setBlocked(null)}
        />
      )}
    </li>
  );
}

/** A collapsible heading that holds several folders, such as the three kinds of variables. */
function FolderGroup({ label, children }: { label: string; children: React.ReactNode }) {
  const [expanded, setExpanded] = useState(true);
  return (
    <li>
      <button
        type="button"
        aria-expanded={expanded}
        onClick={() => setExpanded(!expanded)}
        className="flex w-full items-center gap-1 rounded px-2 py-1 text-sm font-medium hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
      >
        <ChevronRight className={cn("size-3.5 shrink-0 transition-transform", expanded && "rotate-90")} />
        {label}
      </button>
      {expanded && <ul className="ml-3 border-l pl-1">{children}</ul>}
    </li>
  );
}

/** The project's main tabs (Logic, Interface, ...), with the button that hides the panel. */
export function ElementTreeTabs({ project, onCollapse }: { project: Project; onCollapse?: () => void }) {
  const tab = useStudioStore((state) => state.tab) as StudioTab;
  const setTab = useStudioStore((state) => state.setTab);
  return (
    <div className="flex items-center gap-1 p-2">
      <Tabs value={tab} onValueChange={(value) => setTab(value as StudioTab)} className="min-w-0 flex-1">
        {/* Tabs wrap onto a second row when the panel is narrow, so none is hidden and nothing scrolls. */}
        <TabsList className={cn(PANEL_TABS_LIST, "flex-wrap")}>
          {tabsFor(project.kind).map((value) => (
            <TabsTrigger key={value} value={value} className={cn(PANEL_TAB, "min-w-fit px-1 xl:px-2")}>
              {TAB_LABELS[value]}
            </TabsTrigger>
          ))}
        </TabsList>
      </Tabs>
      {onCollapse && (
        <Button variant="ghost" size="icon-xs" aria-label="Hide Elements" onClick={onCollapse}>
          <PanelRightClose className="size-4" />
        </Button>
      )}
    </div>
  );
}

/** The folders and elements of the main tab that is open. */
export function ElementTreeList({ project, issues }: { project: Project; issues: readonly Issue[] }) {
  const tab = useStudioStore((state) => state.tab) as StudioTab;
  const hasOwnDatabase = Boolean(project.database);
  const folders = foldersFor(tab, project.kind, hasOwnDatabase);
  const errorIds = new Set(
    issues.filter((issue) => issue.severity === "error").map((issue) => issue.elementId),
  );
  return (
    <ScrollArea className="min-h-0 flex-1">
      <ul className="px-2 pb-2">
        {tab === "data" && !hasOwnDatabase && canImport("database", project.kind) && (
          <ImportedTablesFolder project={project} />
        )}
        {folders.map((folder) => {
          if (folder.group) {
            // The folders of a group are drawn together, where the first of them appears.
            if (folders.find((entry) => entry.group === folder.group) !== folder) return null;
            return (
              <FolderGroup key={folder.group} label={folder.group}>
                {folders
                  .filter((entry) => entry.group === folder.group)
                  .map((entry) => (
                    <Folder key={entry.id} project={project} folder={entry} errorIds={errorIds} />
                  ))}
              </FolderGroup>
            );
          }
          return (
            <Fragment key={folder.id}>
              {folder.id === "entities" && supportsSchemas(project) ? (
                <DatabaseSchemasTree project={project} errorIds={errorIds} />
              ) : folder.id === "diagrams" && supportsSchemas(project) ? (
                <SchemaDiagramsFolder project={project} />
              ) : (
                <Folder project={project} folder={folder} errorIds={errorIds} />
              )}
              {folder.id === "entities" && canImport("database", project.kind) && (
                <ImportedTablesFolder project={project} />
              )}
              {folder.id === "client-actions" && canImportService("backend", project.kind) && <ImportedServicesFolder project={project} />}
              {folder.id === "blocks" && canImportDesignSystem("design", project.kind) && <ImportedDesignSystemFolder project={project} />}
            </Fragment>
          );
        })}
      </ul>
    </ScrollArea>
  );
}

export function ElementTree({
  project,
  issues,
  onCollapse,
}: {
  project: Project;
  issues: readonly Issue[];
  onCollapse?: () => void;
}) {
  return (
    <section aria-label="Element tree" className="flex h-full min-h-0 flex-col">
      <ElementTreeTabs project={project} onCollapse={onCollapse} />
      <ElementTreeList project={project} issues={issues} />
    </section>
  );
}
