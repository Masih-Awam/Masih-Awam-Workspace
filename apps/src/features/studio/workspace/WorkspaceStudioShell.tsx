import { lazy, Suspense, useEffect, useMemo, useState } from "react";
import { ReactFlowProvider } from "@xyflow/react";
import {
  ArrowLeft,
  ChevronDown,
  Database,
  FlaskConical,
  FolderTree,
  GitFork,
  HelpCircle,
  PanelRightOpen,
  Play,
  Plus,
  Redo2,
  RotateCcw,
  Settings,
  Square,
  Table2,
  TableProperties,
  Terminal,
  Undo2,
  X,
} from "lucide-react";
import { Link } from "react-router-dom";
import { useStore } from "zustand";
import { ThemeToggle } from "@/components/theme-toggle";
import { UserMenu } from "@/components/user-menu";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Separator } from "@/components/ui/separator";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { autoLayoutFlow } from "@/domain/flow-layout";
import { isFlowElement, type FlowElement, type ModelElement } from "@/domain/model";
import type { Project, ProjectKind } from "@/domain/project";
import type { PublishButtonState } from "@/domain/publish-state";
import { linkedDatabaseProjects } from "@/domain/sharing";
import { foldersFor, TAB_LABELS, tabsFor, type StudioTab } from "@/domain/tree";
import type { Issue } from "@/domain/validate";
import { cn } from "@/lib/utils";
import { DialogOverlaySkeleton } from "@/components/PageSkeletons";
import { useLayout } from "@/lib/use-layout";
import { useProjectsStore } from "@/shared/state/projects-store";
import { elementIdForTab, isDataTab, useStudioStore } from "@/features/studio/state/studio-store";
import { startRun, stopRun } from "../debug";
import { CanvasGridControl } from "../editors/CanvasGridControl";
import { EditorFor } from "../editors/EditorFor";
import { TableDataEditor } from "../editors/TableDataEditor";
import { FlowCanvas } from "../editors/flow/FlowCanvas";
import { SqlSchemaToolbox } from "../editors/sql/SqlSchemaToolbox";
import { LogicNodeDrawer } from "../frontend/LogicNodeDrawer";
import { PanelResizeHandle } from "@/shared/components/panel/PanelResizeHandle";
import { StudioLayerSwitch } from "../frontend/StudioLayerSwitch";
import { StudioPublishChip } from "../frontend/StudioPublishChip";
import {
  MAX_LEFT_WIDTH,
  MAX_RIGHT_WIDTH,
  MIN_LEFT_WIDTH,
  MIN_RIGHT_WIDTH,
  useResizablePanels,
} from "@/shared/components/panel/use-resizable-panels";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { BottomPanel } from "../shell/BottomPanel";
import type { ExternalPublishState } from "../shell/CodegenPublishPanel";

const DependencyGraphPanel = lazy(() =>
  import("../shell/DependencyGraphPanel").then((m) => ({ default: m.DependencyGraphPanel })),
);
import { ElementTreeList } from "../shell/ElementTree";
import { TestTreePanel } from "../shell/TestTreePanel";
import { ProjectSyncStatus } from "../shell/ProjectSyncStatus";
import { UnsavedBar } from "../shell/UnsavedBar";

const ToolchainsDialog = lazy(() =>
  import("../shell/ToolchainsDialog").then((module) => ({ default: module.ToolchainsDialog })),
);
import { WorkspaceInspector } from "./WorkspaceInspector";

type WorkspaceDrawer = "explorer" | "nodes" | "schema" | "tests" | "dependencies" | null;

const TESTABLE_TABS = new Set<StudioTab>(["handlers", "logic", "repository"]);

function isElementInTab(el: ModelElement | null | undefined, tab: StudioTab, projectKind: ProjectKind): el is ModelElement {
  if (!el) return false;
  switch (tab) {
    case "handlers":
      return el.kind === "timer" || el.kind === "exposedService" || (el.kind === "testSuite" && el.layer === "handlers");
    case "logic":
      return (
        el.kind === "serverAction" ||
        (projectKind === "fullstack" &&
          (el.kind === "clientAction" ||
            el.kind === "repositoryAction" ||
            el.kind === "exposedService" ||
            el.kind === "externalService" ||
            el.kind === "timer" ||
            (el.kind === "structure" && el.layer === "repository") ||
            (el.kind === "testSuite" && (el.layer === "handlers" || el.layer === "repository")))) ||
        el.kind === "workflow" ||
        el.kind === "role" ||
        (el.kind === "structure" && el.layer === "logic") ||
        (el.kind === "testSuite" && el.layer === "logic")
      );
    case "repository":
      return (
        el.kind === "repositoryAction" ||
        el.kind === "externalService" ||
        (el.kind === "structure" && el.layer === "repository") ||
        (el.kind === "testSuite" && el.layer === "repository")
      );
    case "data":
      return (
        el.kind === "entity" ||
        el.kind === "entityDiagram" ||
        el.kind === "sqlQuery" ||
        el.kind === "siteProperty" ||
        el.kind === "serverVariable" ||
        el.kind === "clientVariable" ||
        el.kind === "sessionVariable" ||
        (el.kind === "structure" && el.layer === "data")
      );
    case "interface":
      return false;
  }
}

/**
 * Unified Obsidian-Emerald / Daylight-Emerald desktop studio shell for Backend, Fullstack,
 * and Database projects, matching the Frontend Studio Activity Bar + Docked Resizable Panels.
 */
export function WorkspaceStudioShell({
  project,
  tab,
  issues,
  publishLog,
  codegenTrigger,
  externalPublish,
  publishState,
  onPublish,
  onMigrateDb,
  onGenerateCode,
}: {
  project: Project;
  tab: StudioTab;
  issues: readonly Issue[];
  publishLog: string[];
  codegenTrigger?: number;
  externalPublish?: ExternalPublishState | null;
  publishState: PublishButtonState;
  onPublish: () => void;
  onMigrateDb?: () => void;
  onGenerateCode?: () => void;
}) {
  const activeId = useStudioStore((s) => s.activeId);
  const openIds = useStudioStore((s) => s.openIds);
  const openElement = useStudioStore((s) => s.openElement);
  const openData = useStudioStore((s) => s.openData);
  const setTab = useStudioStore((s) => s.setTab);
  const running = useStudioStore((s) => s.debugRunning);
  const gridSize = useStudioStore((s) => s.canvasGridSize);
  const bottomOpen = useStudioStore((s) => s.bottomOpen);
  const setBottomOpen = useStudioStore((s) => s.setBottomOpen);
  const toggleBottom = useStudioStore((s) => s.toggleBottom);

  const projects = useProjectsStore((s) => s.projects);
  const addElement = useProjectsStore((s) => s.addElement);
  const updateElement = useProjectsStore((s) => s.updateElement);
  const temporal = useProjectsStore.temporal;
  const canUndo = useStore(temporal, (s) => s.pastStates.length > 0);
  const canRedo = useStore(temporal, (s) => s.futureStates.length > 0);

  const layout = useLayout();
  const isCompact = layout !== "desktop";

  const [drawer, setDrawer] = useState<WorkspaceDrawer>(() => (layout === "desktop" ? "nodes" : null));
  const [inspectorOpen, setInspectorOpen] = useState(() => layout === "desktop");
  const [layoutVersion, setLayoutVersion] = useState(0);
  const [toolsOpen, setToolsOpen] = useState(false);

  const {
    leftWidth,
    rightWidth,
    setLeftWidth,
    setRightWidth,
    commitLeftWidth,
    commitRightWidth,
    resetLeftWidth,
    resetRightWidth,
  } = useResizablePanels();

  const tabElements = useMemo(
    () => project.elements.filter((el) => isElementInTab(el, tab, project.kind)),
    [project.elements, project.kind, tab],
  );

  const rawActiveId = activeId ? elementIdForTab(activeId) : null;
  const activeRawElement = rawActiveId ? (project.elements.find((e) => e.id === rawActiveId) ?? null) : null;
  const activeLayerElement = isElementInTab(activeRawElement, tab, project.kind) ? activeRawElement : null;
  const flowElement = isFlowElement(activeLayerElement) ? activeLayerElement : null;
  const isSqlQuery = activeLayerElement?.kind === "sqlQuery";
  const isEntity = activeLayerElement?.kind === "entity";
  const viewingEntityData = isEntity && activeId !== null && isDataTab(activeId);

  const addFolders = useMemo(
    () => foldersFor(tab, project.kind, Boolean(project.database)).filter((f) => !f.fixed),
    [tab, project.kind, project.database],
  );

  // Auto-open most recent or first element belonging to the active layer.
  useEffect(() => {
    if (activeLayerElement) return;
    const recent = [...openIds]
      .reverse()
      .map((id) => project.elements.find((el) => el.id === elementIdForTab(id)))
      .find((el) => isElementInTab(el, tab, project.kind));
    const fallback =
      recent ??
      (tab === "data"
        ? tabElements.find((el) => el.kind === "entity" || el.kind === "entityDiagram" || el.kind === "sqlQuery") ?? tabElements[0]
        : tabElements[0]);
    if (fallback) openElement(fallback.id);
  }, [activeLayerElement, openElement, openIds, project.elements, project.kind, tab, tabElements]);

  useEffect(() => {
    setBottomOpen(false);
  }, [setBottomOpen]);

  const errorCount = useMemo(() => issues.filter((i) => i.severity === "error").length, [issues]);
  const sqlProject = useMemo(
    () => (project.database ? project : (linkedDatabaseProjects(project, projects)[0] ?? project)),
    [project, projects],
  );

  const handleAutoLayout = () => {
    if (!flowElement) return;
    updateElement<FlowElement>(project.id, flowElement.id, (current) => autoLayoutFlow(current, gridSize));
    setLayoutVersion((v) => v + 1);
  };

  const createFolderElement = (folder: (typeof addFolders)[number], variant?: string) => {
    const created = addElement(project.id, folder.kind, (variant as never) ?? folder.layer);
    if (created) openElement(created.id);
  };

  const effectiveDrawer: WorkspaceDrawer =
    drawer === "nodes" && !flowElement
      ? "explorer"
      : drawer === "schema" && !isSqlQuery
        ? "explorer"
        : drawer === "tests" && !TESTABLE_TABS.has(tab)
          ? "explorer"
          : drawer;

  const drawerTitle =
    effectiveDrawer === "nodes"
      ? "Add node"
      : effectiveDrawer === "schema"
        ? "Database Schema"
        : effectiveDrawer === "tests"
          ? `${TAB_LABELS[tab]} Tests`
          : TAB_LABELS[tab];

  return (
    <div className="flex h-dvh flex-col bg-background text-foreground">
      {/* Unified 48px Top Bar */}
      <header className="flex h-12 shrink-0 items-center gap-3 border-b border-border bg-card px-3">
        <div className="flex min-w-0 items-center gap-2">
          <Button asChild variant="ghost" size="icon-xs" className="size-7 text-muted-foreground hover:text-foreground">
            <Link to="/projects" aria-label="Back to Projects" title="Back to Projects">
              <ArrowLeft className="size-4" />
            </Link>
          </Button>

          <span className="hidden max-w-52 truncate text-xs font-semibold text-foreground sm:inline" title={project.name}>
            {project.name}
          </span>
          <span aria-hidden="true" className="mx-0.5 hidden h-4 w-px bg-border/80 sm:inline-block" />

          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                type="button"
                aria-label="Switch element"
                className="inline-flex h-7 max-w-48 items-center gap-1 rounded-md border border-border bg-secondary/60 px-2 text-xs font-medium text-foreground hover:bg-accent"
              >
                <span className="truncate">{activeLayerElement?.name ?? `Select ${TAB_LABELS[tab].toLowerCase()}`}</span>
                <ChevronDown className="size-3 shrink-0 text-muted-foreground" />
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start" className="w-56">
              {tabElements.map((el) => (
                <DropdownMenuItem key={el.id} onSelect={() => openElement(el.id)} className="flex items-center justify-between">
                  <span className="truncate">{el.name || "(unnamed)"}</span>
                  <span className="text-[10px] text-muted-foreground">{el.kind}</span>
                </DropdownMenuItem>
              ))}
              {tabElements.length > 0 && addFolders.length > 0 && <DropdownMenuSeparator />}
              {addFolders.slice(0, 4).map((folder) => (
                <DropdownMenuItem key={folder.id} onSelect={() => createFolderElement(folder, folder.variants?.[0]?.id)}>
                  <Plus className="size-3.5" /> New {folder.label.replace(/s$/, "")}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>

        {/* Contextual Center Controls */}
        {flowElement && (
          <div className="mx-auto hidden items-center gap-1.5 lg:flex">
            <CanvasGridControl />
            <Button
              type="button"
              variant="ghost"
              size="xs"
              onClick={handleAutoLayout}
              title="Arrange nodes neatly on the grid"
              className="h-7 px-2 text-xs"
            >
              <RotateCcw className="size-3.5" /> Auto-layout
            </Button>
            <Button
              type="button"
              variant={running ? "destructive" : "outline"}
              size="xs"
              onClick={() => (running ? stopRun() : void startRun(project, flowElement))}
              className="h-7 gap-1 px-2.5 text-xs"
            >
              {running ? <Square className="size-3" /> : <Play className="size-3" />}
              {running ? "Stop" : "Run"}
            </Button>
          </div>
        )}

        {isEntity && activeLayerElement && (
          <div role="tablist" aria-label="Table view mode" className="mx-auto hidden items-center gap-0.5 rounded-md border border-border bg-secondary/50 p-0.5 sm:inline-flex">
            <button
              type="button"
              role="tab"
              aria-selected={!viewingEntityData}
              onClick={() => openElement(activeLayerElement.id)}
              className={cn(
                "inline-flex h-6 items-center gap-1 rounded px-2.5 text-[11px] font-medium transition-colors",
                !viewingEntityData ? "bg-ring text-primary-foreground" : "text-muted-foreground hover:text-foreground",
              )}
            >
              <TableProperties className="size-3" /> Schema
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={viewingEntityData}
              onClick={() => openData(activeLayerElement.id)}
              className={cn(
                "inline-flex h-6 items-center gap-1 rounded px-2.5 text-[11px] font-medium transition-colors",
                viewingEntityData ? "bg-ring text-primary-foreground" : "text-muted-foreground hover:text-foreground",
              )}
            >
              <Table2 className="size-3" /> Data
            </button>
          </div>
        )}

        {/* Right Actions */}
        <div className="ml-auto flex shrink-0 items-center gap-1.5">
          <Button type="button" variant="ghost" size="icon-xs" aria-label="Undo" disabled={!canUndo} onClick={() => temporal.getState().undo()} className="size-7 text-muted-foreground hover:text-foreground">
            <Undo2 className="size-3.5" />
          </Button>
          <Button type="button" variant="ghost" size="icon-xs" aria-label="Redo" disabled={!canRedo} onClick={() => temporal.getState().redo()} className="size-7 text-muted-foreground hover:text-foreground">
            <Redo2 className="size-3.5" />
          </Button>
          <ProjectSyncStatus projectId={project.id} />
          <StudioPublishChip project={project} publishState={publishState} onPublish={onPublish} />
          <ThemeToggle />
          <UserMenu />
        </div>
      </header>

      {/* Main Workspace Row */}
      <div className="relative flex min-h-0 flex-1 overflow-hidden">
        {/* 64px Far-Left Activity Bar & Contextual Rail */}
        <nav aria-label={`${TAB_LABELS[tab]} tools`} className="flex h-full w-16 shrink-0 flex-col items-center border-r border-border bg-card py-2.5">
          <StudioLayerSwitch active={tab} tabs={tabsFor(project.kind)} onChange={setTab} />

          <Separator className="my-3 w-8" />

          {flowElement ? (
            <Tooltip>
              <TooltipTrigger asChild>
                <button
                  type="button"
                  aria-label="Add node"
                  aria-pressed={effectiveDrawer === "nodes"}
                  onClick={() => setDrawer((curr) => (curr === "nodes" ? null : "nodes"))}
                  className="mb-1.5 grid size-8 place-items-center rounded-full bg-ring text-primary-foreground shadow-sm transition-transform hover:scale-105"
                >
                  <Plus className="size-4 stroke-[2.5]" />
                </button>
              </TooltipTrigger>
              <TooltipContent side="right">Add flow node</TooltipContent>
            </Tooltip>
          ) : (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <button
                  type="button"
                  aria-label={`Add ${TAB_LABELS[tab]} item`}
                  className="mb-1.5 grid size-8 place-items-center rounded-full bg-ring text-primary-foreground shadow-sm transition-transform hover:scale-105"
                >
                  <Plus className="size-4 stroke-[2.5]" />
                </button>
              </DropdownMenuTrigger>
              <DropdownMenuContent side="right" align="start" className="w-48">
                {addFolders.map((folder) => (
                  <DropdownMenuItem key={folder.id} onSelect={() => createFolderElement(folder, folder.variants?.[0]?.id)}>
                    <Plus className="size-3.5" /> Add {folder.label.replace(/s$/, "")}
                  </DropdownMenuItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
          )}

          <div className="flex flex-col items-center gap-1.5">
            <Tooltip>
              <TooltipTrigger asChild>
                <button
                  type="button"
                  aria-label={`${TAB_LABELS[tab]} Explorer`}
                  aria-pressed={effectiveDrawer === "explorer"}
                  onClick={() =>
                    setDrawer((curr) => {
                      const opening = curr !== "explorer";
                      if (opening && isCompact) setInspectorOpen(false);
                      return opening ? "explorer" : null;
                    })
                  }
                  className={cn(
                    "grid size-8 place-items-center rounded-lg transition-colors",
                    effectiveDrawer === "explorer" ? "bg-accent text-ring" : "text-muted-foreground hover:bg-accent/70 hover:text-foreground",
                  )}
                >
                  <FolderTree className="size-4" />
                </button>
              </TooltipTrigger>
              <TooltipContent side="right">{TAB_LABELS[tab]} Explorer</TooltipContent>
            </Tooltip>

            {isSqlQuery && (
              <Tooltip>
                <TooltipTrigger asChild>
                  <button
                    type="button"
                    aria-label="Database Schema"
                    aria-pressed={effectiveDrawer === "schema"}
                    onClick={() =>
                      setDrawer((curr) => {
                        const opening = curr !== "schema";
                        if (opening && isCompact) setInspectorOpen(false);
                        return opening ? "schema" : null;
                      })
                    }
                    className={cn(
                      "grid size-8 place-items-center rounded-lg transition-colors",
                      effectiveDrawer === "schema" ? "bg-accent text-ring" : "text-muted-foreground hover:bg-accent/70 hover:text-foreground",
                    )}
                  >
                    <Database className="size-4" />
                  </button>
                </TooltipTrigger>
                <TooltipContent side="right">Database Schema</TooltipContent>
              </Tooltip>
            )}

            {TESTABLE_TABS.has(tab) && (
              <Tooltip>
                <TooltipTrigger asChild>
                  <button
                    type="button"
                    aria-label={`${TAB_LABELS[tab]} Tests`}
                    aria-pressed={effectiveDrawer === "tests"}
                    onClick={() =>
                      setDrawer((curr) => {
                        const opening = curr !== "tests";
                        if (opening && isCompact) setInspectorOpen(false);
                        return opening ? "tests" : null;
                      })
                    }
                    className={cn(
                      "grid size-8 place-items-center rounded-lg transition-colors",
                      effectiveDrawer === "tests" ? "bg-accent text-ring" : "text-muted-foreground hover:bg-accent/70 hover:text-foreground",
                    )}
                  >
                    <FlaskConical className="size-4" />
                  </button>
                </TooltipTrigger>
                <TooltipContent side="right">{TAB_LABELS[tab]} Tests</TooltipContent>
              </Tooltip>
            )}
          </div>

          <div className="mt-auto flex flex-col items-center gap-1.5">
            <Tooltip>
              <TooltipTrigger asChild>
                <button
                  type="button"
                  aria-label="Dependency Graph"
                  aria-pressed={effectiveDrawer === "dependencies"}
                  onClick={() =>
                    setDrawer((curr) => {
                      const opening = curr !== "dependencies";
                      if (opening && isCompact) setInspectorOpen(false);
                      return opening ? "dependencies" : null;
                    })
                  }
                  className={cn(
                    "grid size-8 place-items-center rounded-lg transition-colors",
                    effectiveDrawer === "dependencies" ? "bg-accent text-ring" : "text-muted-foreground hover:bg-accent/70 hover:text-foreground",
                  )}
                >
                  <GitFork className="size-4" />
                </button>
              </TooltipTrigger>
              <TooltipContent side="right">Dependency Graph</TooltipContent>
            </Tooltip>

            <Tooltip>
              <TooltipTrigger asChild>
                <button
                  type="button"
                  aria-label="Output and TrueChange"
                  aria-pressed={bottomOpen}
                  onClick={toggleBottom}
                  className={cn(
                    "relative grid size-8 place-items-center rounded-lg transition-colors",
                    bottomOpen ? "bg-accent text-ring" : "text-muted-foreground hover:bg-accent/70 hover:text-foreground",
                  )}
                >
                  <Terminal className="size-4" />
                  {errorCount > 0 && <span className="absolute top-0.5 right-0.5 size-2 rounded-full bg-destructive" />}
                </button>
              </TooltipTrigger>
              <TooltipContent side="right">Output & TrueChange</TooltipContent>
            </Tooltip>

            <Popover>
              <PopoverTrigger asChild>
                <button type="button" aria-label="Workspace shortcuts" className="grid size-8 place-items-center rounded-lg text-muted-foreground hover:bg-accent/70 hover:text-foreground">
                  <HelpCircle className="size-4" />
                </button>
              </PopoverTrigger>
              <PopoverContent side="right" align="end" className="w-56 border-border bg-popover p-3 text-xs">
                <p className="mb-2 font-semibold">Studio Shortcuts</p>
                <ul className="grid gap-1.5 text-muted-foreground">
                  <li className="flex justify-between"><span>Save</span><kbd className="font-mono text-[11px] text-foreground">Ctrl + S</kbd></li>
                  <li className="flex justify-between"><span>Undo / Redo</span><kbd className="font-mono text-[11px] text-foreground">Ctrl + Z / Y</kbd></li>
                  <li className="flex justify-between"><span>Reset panel width</span><kbd className="font-mono text-[11px] text-foreground">Double-click divider</kbd></li>
                </ul>
              </PopoverContent>
            </Popover>

            <Tooltip>
              <TooltipTrigger asChild>
                <button type="button" aria-label="Sandbox Tools" onClick={() => setToolsOpen(true)} className="grid size-8 place-items-center rounded-lg text-muted-foreground hover:bg-accent/70 hover:text-foreground">
                  <Settings className="size-4" />
                </button>
              </TooltipTrigger>
              <TooltipContent side="right">Sandbox Tools</TooltipContent>
            </Tooltip>
          </div>
        </nav>

        {/* Left Drawer + Center Editor Canvas */}
        <div className="relative flex min-h-0 min-w-0 flex-1 overflow-hidden">
          {isCompact && (effectiveDrawer !== null || inspectorOpen) && (
            <button
              type="button"
              aria-label="Close overlay panel"
              onClick={() => {
                setDrawer(null);
                setInspectorOpen(false);
              }}
              className="absolute inset-0 z-20 bg-black/30"
            />
          )}
          {effectiveDrawer !== null && (
            <>
              <div
                className={cn(
                  "flex h-full min-h-0 shrink-0",
                  isCompact && "absolute inset-y-0 left-0 z-30 max-w-[calc(100vw-4rem)] border-r border-border shadow-xl",
                )}
                style={{ width: leftWidth }}
              >
                {effectiveDrawer === "nodes" && flowElement ? (
                  <LogicNodeDrawer project={project} action={flowElement} onClose={() => setDrawer(null)} />
                ) : effectiveDrawer === "dependencies" ? (
                  <Suspense fallback={<PanelListSkeleton rows={5} label="Loading dependencies..." />}>
                    <DependencyGraphPanel project={project} onClose={() => setDrawer(null)} />
                  </Suspense>
                ) : (
                  <aside aria-label={drawerTitle} className="flex h-full min-h-0 w-full min-w-0 flex-col bg-card">
                    <div className="flex h-11 shrink-0 items-center justify-between border-b border-border px-4">
                      <span className="text-xs font-semibold">{drawerTitle}</span>
                      <button
                        type="button"
                        aria-label={`Close ${drawerTitle}`}
                        onClick={() => setDrawer(null)}
                        className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-foreground"
                      >
                        <X className="size-3.5" />
                      </button>
                    </div>
                    <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
                      {effectiveDrawer === "schema" ? (
                        <div className="min-h-0 flex-1 overflow-y-auto">
                          <SqlSchemaToolbox project={sqlProject} />
                        </div>
                      ) : effectiveDrawer === "tests" && TESTABLE_TABS.has(tab) ? (
                        <TestTreePanel project={project} layer={tab as "handlers" | "logic" | "repository"} issues={issues} />
                      ) : (
                        <ElementTreeList project={project} issues={issues} />
                      )}
                    </div>
                  </aside>
                )}
              </div>
              {!isCompact && (
                <PanelResizeHandle
                  side="left"
                  label="Resize left panel"
                  width={leftWidth}
                  min={MIN_LEFT_WIDTH}
                  max={MAX_LEFT_WIDTH}
                  onResize={setLeftWidth}
                  onCommit={commitLeftWidth}
                  onReset={resetLeftWidth}
                />
              )}
            </>
          )}

          <main className="relative flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-background">
            <div className="relative flex min-h-0 flex-1 flex-col">
              {viewingEntityData && activeLayerElement?.kind === "entity" ? (
                <TableDataEditor entity={activeLayerElement} project={project} />
              ) : flowElement ? (
                <ReactFlowProvider>
                  <FlowCanvas project={project} action={flowElement} layoutVersion={layoutVersion} />
                </ReactFlowProvider>
              ) : activeLayerElement ? (
                <div className="min-h-0 flex-1 overflow-auto">
                  <EditorFor project={project} element={activeLayerElement} />
                </div>
              ) : (
                <div className="workspace-dot-grid flex h-full flex-col items-center justify-center gap-3 p-6 text-center">
                  <Database className="size-8 text-ring/70" />
                  <div>
                    <p className="font-medium text-foreground">No {TAB_LABELS[tab]} element open</p>
                    <p className="mt-1 text-xs text-muted-foreground">Create or open an item from the left explorer to get started.</p>
                  </div>
                  {addFolders.length > 0 && (
                    <div className="flex flex-wrap justify-center gap-2">
                      {addFolders.slice(0, 2).map((folder, idx) => (
                        <Button
                          key={folder.id}
                          size="sm"
                          variant={idx === 0 ? "default" : "outline"}
                          onClick={() => createFolderElement(folder, folder.variants?.[0]?.id)}
                          className={idx === 0 ? "bg-ring text-primary-foreground hover:bg-ring/90" : undefined}
                        >
                          <Plus className="size-3.5" /> New {folder.label.replace(/s$/, "")}
                        </Button>
                      ))}
                    </div>
                  )}
                </div>
              )}

              {!inspectorOpen && (
                <Button
                  type="button"
                  variant="secondary"
                  size="icon-xs"
                  aria-label="Show Workspace Inspector"
                  onClick={() => {
                    if (isCompact) setDrawer(null);
                    setInspectorOpen(true);
                  }}
                  className="absolute top-3 right-3 z-20 size-7 border border-border shadow-sm"
                >
                  <PanelRightOpen className="size-3.5" />
                </Button>
              )}
            </div>

            <UnsavedBar project={project} />

            {bottomOpen && (
              <div className="shrink-0 bg-card">
                <BottomPanel
                  project={project}
                  issues={issues}
                  publishLog={publishLog}
                  codegenTrigger={codegenTrigger}
                  externalPublish={externalPublish}
                  onRetryAppPublish={onPublish}
                  onMigrateDb={onMigrateDb}
                  onGenerateCode={onGenerateCode}
                />
              </div>
            )}
          </main>
        </div>

        {inspectorOpen && (
          <>
            {!isCompact && (
              <PanelResizeHandle
                side="right"
                label="Resize right inspector"
                width={rightWidth}
                min={MIN_RIGHT_WIDTH}
                max={MAX_RIGHT_WIDTH}
                onResize={setRightWidth}
                onCommit={commitRightWidth}
                onReset={resetRightWidth}
              />
            )}
            <div
              className={cn(
                "flex h-full min-h-0 shrink-0",
                isCompact && "absolute inset-y-0 right-0 z-30 max-w-[calc(100vw-4rem)] border-l border-border shadow-xl",
              )}
              style={{ width: rightWidth }}
            >
              <WorkspaceInspector
                project={project}
                activeElement={activeLayerElement}
                onCollapse={() => setInspectorOpen(false)}
              />
            </div>
          </>
        )}
      </div>

      {toolsOpen && (
        <Suspense fallback={<DialogOverlaySkeleton />}>
          <ToolchainsDialog open={toolsOpen} onClose={() => setToolsOpen(false)} />
        </Suspense>
      )}
    </div>
  );
}
