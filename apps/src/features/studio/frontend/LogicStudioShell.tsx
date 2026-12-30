import { lazy, Suspense, useEffect, useMemo, useState } from "react";
import { ReactFlowProvider } from "@xyflow/react";
import {
  ArrowLeft,
  ChevronDown,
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
  Terminal,
  Undo2,
  X,
  Zap,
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
import type { Project } from "@/domain/project";
import type { PublishButtonState } from "@/domain/publish-state";
import type { Issue } from "@/domain/validate";
import { cn } from "@/lib/utils";
import { DialogOverlaySkeleton, EditorCanvasSkeleton } from "@/components/PageSkeletons";
import { useLayout } from "@/lib/use-layout";
import { PanelResizeHandle } from "@/shared/components/panel/PanelResizeHandle";
import {
  MAX_LEFT_WIDTH,
  MAX_RIGHT_WIDTH,
  MIN_LEFT_WIDTH,
  MIN_RIGHT_WIDTH,
  useResizablePanels,
} from "@/shared/components/panel/use-resizable-panels";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { startRun, stopRun } from "../debug";
import { CanvasGridControl } from "../editors/CanvasGridControl";
import { StructureEditor } from "../editors/StructureEditor";
import { FlowCanvas } from "../editors/flow/FlowCanvas";

const TestSuiteEditor = lazy(() =>
  import("../editors/TestSuiteEditor").then((module) => ({ default: module.TestSuiteEditor })),
);
const ToolchainsDialog = lazy(() =>
  import("../shell/ToolchainsDialog").then((module) => ({ default: module.ToolchainsDialog })),
);
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { BottomPanel } from "../shell/BottomPanel";
import type { ExternalPublishState } from "../shell/CodegenPublishPanel";

const DependencyGraphPanel = lazy(() =>
  import("../shell/DependencyGraphPanel").then((m) => ({ default: m.DependencyGraphPanel })),
);
import { ElementTreeList } from "../shell/ElementTree";
import { TestTreePanel } from "../shell/TestTreePanel";
import { UnsavedBar } from "../shell/UnsavedBar";
import { LogicInspector } from "./LogicInspector";
import { LogicNodeDrawer } from "./LogicNodeDrawer";
import { StudioLayerSwitch } from "./StudioLayerSwitch";
import { StudioPublishChip } from "./StudioPublishChip";
import { ProjectSyncStatus } from "../shell/ProjectSyncStatus";

type LogicDrawer = "nodes" | "explorer" | "tests" | "dependencies" | null;

const isLogicElement = (el: ModelElement | null | undefined): el is ModelElement => {
  if (!el) return false;
  if (el.kind === "clientAction") return true;
  if (el.kind === "structure" && el.layer === "logic") return true;
  return el.kind === "testSuite" && el.layer === "logic";
};

/**
 * Full Obsidian-Emerald studio shell for Frontend → Logic (Client Actions, Structures, Tests),
 * matching the Interface Designer chrome (44px Top Bar, 44px Icon Rail, Left Drawers, Right Inspector).
 */
export function LogicStudioShell({
  project,
  issues,
  publishLog,
  codegenTrigger,
  externalPublish,
  publishState,
  onPublish,
  onMigrateDb,
}: {
  project: Project;
  issues: readonly Issue[];
  publishLog: string[];
  codegenTrigger?: number;
  externalPublish?: ExternalPublishState | null;
  publishState: PublishButtonState;
  onPublish: () => void;
  onMigrateDb?: () => void;
}) {
  const activeId = useStudioStore((s) => s.activeId);
  const openIds = useStudioStore((s) => s.openIds);
  const openElement = useStudioStore((s) => s.openElement);
  const setTab = useStudioStore((s) => s.setTab);
  const running = useStudioStore((s) => s.debugRunning);
  const gridSize = useStudioStore((s) => s.canvasGridSize);
  const bottomOpen = useStudioStore((s) => s.bottomOpen);
  const setBottomOpen = useStudioStore((s) => s.setBottomOpen);
  const toggleBottom = useStudioStore((s) => s.toggleBottom);

  const addElement = useProjectsStore((s) => s.addElement);
  const updateElement = useProjectsStore((s) => s.updateElement);
  const temporal = useProjectsStore.temporal;
  const canUndo = useStore(temporal, (s) => s.pastStates.length > 0);
  const canRedo = useStore(temporal, (s) => s.futureStates.length > 0);

  const layout = useLayout();
  const isCompact = layout !== "desktop";

  const [drawer, setDrawer] = useState<LogicDrawer>(() => (layout === "desktop" ? "nodes" : null));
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

  const logicElements = useMemo(
    () => project.elements.filter((e) => e.kind === "clientAction" || (e.kind === "structure" && e.layer === "logic")),
    [project.elements],
  );
  const activeElement = project.elements.find((e) => e.id === activeId) ?? null;
  const activeLogic = isLogicElement(activeElement) ? activeElement : null;
  const flowElement = isFlowElement(activeLogic) ? activeLogic : null;
  const effectiveDrawer: LogicDrawer = drawer === "nodes" && !flowElement ? "explorer" : drawer;
  const errorCount = useMemo(() => issues.filter((i) => i.severity === "error").length, [issues]);

  // Auto-open most recent or first Client Action / Structure when entering Logic tab from another layer.
  useEffect(() => {
    if (activeLogic) return;
    const recentLogic = [...openIds]
      .reverse()
      .map((id) => project.elements.find((el) => el.id === id))
      .find((el) => isLogicElement(el));
    const target = recentLogic ?? logicElements[0];
    if (target) openElement(target.id);
  }, [activeLogic, logicElements, openIds, openElement, project.elements]);

  useEffect(() => {
    setBottomOpen(false);
  }, [setBottomOpen]);

  const createLogicElement = (kind: "clientAction" | "structure") => {
    const created = addElement(project.id, kind);
    if (created) openElement(created.id);
  };

  const handleAutoLayout = () => {
    if (!flowElement) return;
    updateElement<FlowElement>(project.id, flowElement.id, (current) => autoLayoutFlow(current, gridSize));
    setLayoutVersion((v) => v + 1);
  };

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
                aria-label="Switch action or structure"
                className="inline-flex h-7 max-w-44 items-center gap-1 rounded-md border border-border bg-secondary/60 px-2 text-xs font-medium text-foreground hover:bg-accent"
              >
                <span className="truncate">{activeLogic?.name ?? "Select logic"}</span>
                <ChevronDown className="size-3 shrink-0 text-muted-foreground" />
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start" className="w-56">
              {logicElements.map((el) => (
                <DropdownMenuItem key={el.id} onSelect={() => openElement(el.id)} className="flex items-center justify-between">
                  <span className="truncate">{el.name}</span>
                  <span className="text-[10px] text-muted-foreground">{el.kind === "clientAction" ? "Action" : "Structure"}</span>
                </DropdownMenuItem>
              ))}
              {logicElements.length > 0 && <DropdownMenuSeparator />}
              <DropdownMenuItem onSelect={() => createLogicElement("clientAction")}>
                <Plus className="size-3.5" /> New Client Action
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => createLogicElement("structure")}>
                <Plus className="size-3.5" /> New Structure
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>

        {/* Center Flow Controls */}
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
        <nav aria-label="Logic tools" className="flex h-full w-16 shrink-0 flex-col items-center border-r border-border bg-card py-2.5">
          <StudioLayerSwitch active="logic" onChange={setTab} />

          <Separator className="my-3 w-8" />

          <Tooltip>
            <TooltipTrigger asChild>
              <button
                type="button"
                aria-label={flowElement ? "Add node" : "New Client Action"}
                aria-pressed={effectiveDrawer === "nodes"}
                onClick={() => {
                  if (flowElement) {
                    setDrawer((curr) => {
                      const opening = curr !== "nodes";
                      if (opening && isCompact) setInspectorOpen(false);
                      return opening ? "nodes" : null;
                    });
                  } else {
                    createLogicElement("clientAction");
                  }
                }}
                className="mb-1.5 grid size-8 place-items-center rounded-full bg-ring text-primary-foreground shadow-sm transition-transform hover:scale-105"
              >
                <Plus className="size-4 stroke-[2.5]" />
              </button>
            </TooltipTrigger>
            <TooltipContent side="right">{flowElement ? "Add flow node" : "New Client Action"}</TooltipContent>
          </Tooltip>

          <div className="flex flex-col items-center gap-1.5">
            <Tooltip>
              <TooltipTrigger asChild>
                <button
                  type="button"
                  aria-label="Actions and Structures"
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
              <TooltipContent side="right">Actions & Structures</TooltipContent>
            </Tooltip>

            <Tooltip>
              <TooltipTrigger asChild>
                <button
                  type="button"
                  aria-label="Logic Tests"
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
              <TooltipContent side="right">Logic Tests</TooltipContent>
            </Tooltip>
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
                <button type="button" aria-label="Logic shortcuts" className="grid size-8 place-items-center rounded-lg text-muted-foreground hover:bg-accent/70 hover:text-foreground">
                  <HelpCircle className="size-4" />
                </button>
              </PopoverTrigger>
              <PopoverContent side="right" align="end" className="w-56 border-border bg-popover p-3 text-xs">
                <p className="mb-2 font-semibold">Logic Shortcuts</p>
                <ul className="grid gap-1.5 text-muted-foreground">
                  <li className="flex justify-between"><span>Save</span><kbd className="font-mono text-[11px] text-foreground">Ctrl + S</kbd></li>
                  <li className="flex justify-between"><span>Delete node</span><kbd className="font-mono text-[11px] text-foreground">Del</kbd></li>
                  <li className="flex justify-between"><span>Pan canvas</span><kbd className="font-mono text-[11px] text-foreground">Space + Drag</kbd></li>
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

        {/* Left Drawers + Center Flow / Structure Canvas */}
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
                {effectiveDrawer === "nodes" && flowElement && (
                  <LogicNodeDrawer
                    project={project}
                    action={flowElement}
                    onClose={() => setDrawer(null)}
                  />
                )}
                {effectiveDrawer === "explorer" && (
                  <aside aria-label="Actions and Structures" className="flex h-full min-h-0 w-full min-w-0 flex-col bg-card">
                    <div className="flex h-11 shrink-0 items-center justify-between border-b border-border px-4">
                      <span className="text-xs font-semibold">Actions & Structures</span>
                      <button type="button" aria-label="Close explorer" onClick={() => setDrawer(null)} className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-foreground">
                        <X className="size-3.5" />
                      </button>
                    </div>
                    <div className="flex min-h-0 flex-1 flex-col">
                      <ElementTreeList project={project} issues={issues} />
                    </div>
                  </aside>
                )}
                {effectiveDrawer === "tests" && (
                  <aside aria-label="Logic Tests" className="flex h-full min-h-0 w-full min-w-0 flex-col bg-card">
                    <div className="flex h-11 shrink-0 items-center justify-between border-b border-border px-4">
                      <span className="text-xs font-semibold">Logic Tests</span>
                      <button type="button" aria-label="Close tests" onClick={() => setDrawer(null)} className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-foreground">
                        <X className="size-3.5" />
                      </button>
                    </div>
                    <div className="flex min-h-0 flex-1 flex-col">
                      <TestTreePanel project={project} layer="logic" issues={issues} />
                    </div>
                  </aside>
                )}
                {effectiveDrawer === "dependencies" && (
                  <Suspense fallback={<PanelListSkeleton rows={5} label="Loading dependencies..." />}>
                    <DependencyGraphPanel project={project} onClose={() => setDrawer(null)} />
                  </Suspense>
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
              {flowElement ? (
                <ReactFlowProvider>
                  <FlowCanvas project={project} action={flowElement} layoutVersion={layoutVersion} />
                </ReactFlowProvider>
              ) : activeLogic?.kind === "structure" ? (
                <StructureEditor project={project} element={activeLogic} />
              ) : activeLogic?.kind === "testSuite" ? (
                <Suspense fallback={<EditorCanvasSkeleton />}>
                  <TestSuiteEditor project={project} element={activeLogic} />
                </Suspense>
              ) : (
                <div className="workspace-dot-grid flex h-full flex-col items-center justify-center gap-3 p-6 text-center">
                  <Zap className="size-8 text-ring/70" />
                  <div>
                    <p className="font-medium text-foreground">No Client Action or Structure open</p>
                    <p className="mt-1 text-xs text-muted-foreground">Create an action flow or data structure to get started.</p>
                  </div>
                  <div className="flex gap-2">
                    <Button size="sm" onClick={() => createLogicElement("clientAction")} className="bg-ring text-primary-foreground hover:bg-ring/90">
                      <Plus className="size-3.5" /> New Client Action
                    </Button>
                    <Button size="sm" variant="outline" onClick={() => createLogicElement("structure")}>
                      <Plus className="size-3.5" /> New Structure
                    </Button>
                  </div>
                </div>
              )}

              {!inspectorOpen && (
                <Button
                  type="button"
                  variant="secondary"
                  size="icon-xs"
                  aria-label="Show Logic Inspector"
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
              <LogicInspector
                project={project}
                activeElement={activeLogic}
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
