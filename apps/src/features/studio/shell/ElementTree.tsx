import { Fragment, useState } from "react";
import { ChevronRight, PanelRightClose, Plus } from "lucide-react";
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
import type { ElementVariant } from "@/domain/factories";
import {
  ELEMENT_LABELS,
  type EntityElement,
  type StructureElement,
} from "@/domain/model";
import type { Project } from "@/domain/project";
import { canImport, importersOfTable } from "@/domain/sharing";
import { foldersFor, tabsFor, TAB_LABELS, type FolderDef, type StudioTab } from "@/domain/tree";
import type { Issue } from "@/domain/validate";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/store/projects-store";
import { dataTabId, useStudioStore } from "@/store/studio-store";
import { ElementIcon } from "./ElementIcon";
import { ImportedTablesFolder } from "./ImportedTablesFolder";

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
  const allItems = project.elements.filter((element) => element.kind === folder.kind);
  const items = folder.id === "environment" ? allItems.slice(0, 1) : allItems;

  // The same choices serve the + button and the folder's right-click menu.
  const choices = folder.fixed ? [] : [
    { key: "plain", label: folder.id === "environment" ? "Add variable" : `Add ${ELEMENT_LABELS[folder.kind]}`, variant: undefined },
    ...(folder.variants ?? []).map((variant) => ({
      key: variant.id,
      label: `Add ${variant.label}`,
      variant: variant.id,
    })),
  ];
  const add = (variant: ElementVariant | undefined) => {
    const element = addElement(project.id, folder.kind, variant);
    if (element) openElement(element.id);
    setExpanded(true);
  };

  return (
    <li>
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
              <span className="truncate">{folder.label}</span>
            </button>
          </ContextMenuTrigger>
          <ContextMenuContent>
            {folder.fixed && items[0] && (
              <ContextMenuItem onSelect={() => openElement(items[0].id)}>Open diagram</ContextMenuItem>
            )}
            {choices.map((choice) => (
              <ContextMenuItem key={choice.key} onSelect={() => add(choice.variant)}>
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
                <DropdownMenuItem key={choice.key} onSelect={() => add(choice.variant)}>
                  {choice.label}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </div>

      {expanded && (
        <ul className="ml-3 border-l pl-1">
          {items.length === 0 && !folder.fixed && (
            <li className="px-2 py-1 text-xs text-muted-foreground">
              Use + to add one.
            </li>
          )}
          {items.map((element) => (
            <li key={element.id}>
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
                    onClick={() => select(element.id)}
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
                    <span className="truncate">{folder.id === "environment" ? "Environment" : element.name || "(unnamed)"}</span>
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
                  {!folder.fixed && <ContextMenuItem onSelect={() => setRenamingId(element.id)}>Rename</ContextMenuItem>}
                  {!folder.fixed && (element.kind === "structure" || (element.kind === "entity" && !element.isStatic)) && (
                    <ContextMenuItem
                      onSelect={() => {
                        updateElement<EntityElement | StructureElement>(project.id, element.id, addAttribute);
                        select(element.id);
                        openElement(element.id);
                      }}
                    >
                      Add {element.kind === "entity" ? "Column" : "Field"}
                    </ContextMenuItem>
                  )}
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
            </li>
          ))}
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

export function ElementTree({
  project,
  issues,
  onCollapse,
}: {
  project: Project;
  issues: readonly Issue[];
  onCollapse: () => void;
}) {
  const tab = useStudioStore((state) => state.tab) as StudioTab;
  const setTab = useStudioStore((state) => state.setTab);
  const errorIds = new Set(
    issues.filter((issue) => issue.severity === "error").map((issue) => issue.elementId),
  );

  return (
    <section aria-label="Element tree" className="flex h-full min-h-0 flex-col">
      <div className="flex items-center gap-1 p-2">
        <Tabs value={tab} onValueChange={(value) => setTab(value as StudioTab)} className="min-w-0 flex-1">
          <TabsList className="w-full">
            {tabsFor(project.kind).map((value) => (
              <TabsTrigger key={value} value={value}>
                {TAB_LABELS[value]}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>
        <Button variant="ghost" size="icon-xs" aria-label="Hide Elements" onClick={onCollapse}>
          <PanelRightClose className="size-4" />
        </Button>
      </div>
      <ScrollArea className="min-h-0 flex-1">
        <ul className="px-2 pb-2">
          {foldersFor(tab, project.kind).map((folder) => (
            <Fragment key={folder.id}>
              <Folder project={project} folder={folder} errorIds={errorIds} />
              {folder.id === "entities" && canImport("database", project.kind) && (
                <ImportedTablesFolder project={project} />
              )}
            </Fragment>
          ))}
        </ul>
      </ScrollArea>
    </section>
  );
}
