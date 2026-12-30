import { lazy, Suspense, useEffect, useMemo, useState } from "react";
import { DialogOverlaySkeleton, PanelListSkeleton } from "@/components/PageSkeletons";
import {
  ArrowLeft,
  FolderTree,
  GitFork,
  HelpCircle,
  PanelRightOpen,
  Plus,
  Redo2,
  Settings,
  Table2,
  Terminal,
  Undo2,
  X,
} from "lucide-react";
import { Link } from "react-router-dom";
import { useStore } from "zustand";
import { ThemeToggle } from "@/components/theme-toggle";
import { UserMenu } from "@/components/user-menu";
import { Button } from "@/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Separator } from "@/components/ui/separator";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { isVariableKind, VARIABLE_TITLES, type StructureElement, type VariableElement, type VariableKind } from "@/domain/model";
import type { Project } from "@/domain/project";
import type { PublishButtonState } from "@/domain/publish-state";
import type { Issue } from "@/domain/validate";
import { cn } from "@/lib/utils";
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
import { StructureEditor } from "../editors/StructureEditor";
import { VariablesEditor } from "../editors/VariablesEditor";
import { BottomPanel } from "../shell/BottomPanel";
import type { ExternalPublishState } from "../shell/CodegenPublishPanel";

const DependencyGraphPanel = lazy(() =>
  import("../shell/DependencyGraphPanel").then((m) => ({ default: m.DependencyGraphPanel })),
);
import { ElementTreeList } from "../shell/ElementTree";
import { UnsavedBar } from "../shell/UnsavedBar";

const ToolchainsDialog = lazy(() =>
  import("../shell/ToolchainsDialog").then((module) => ({ default: module.ToolchainsDialog })),
);
import { DataExplorerDrawer } from "./DataExplorerDrawer";
import { DataInspector } from "./DataInspector";
import { StudioLayerSwitch } from "./StudioLayerSwitch";
import { StudioPublishChip } from "./StudioPublishChip";
import { ProjectSyncStatus } from "../shell/ProjectSyncStatus";

type DataDrawer = "explorer" | "tree" | "dependencies" | null;

/**
 * Full Obsidian-Emerald studio shell for Frontend → Data (Environments, Client Variables,
 * Session Variables, and Connected Backend Services) matching Interface & Logic shells.
 */
export function DataStudioShell({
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
  const setTab = useStudioStore((s) => s.setTab);
  const bottomOpen = useStudioStore((s) => s.bottomOpen);
  const setBottomOpen = useStudioStore((s) => s.setBottomOpen);
  const toggleBottom = useStudioStore((s) => s.toggleBottom);

  const addElement = useProjectsStore((s) => s.addElement);
  const temporal = useProjectsStore.temporal;
  const canUndo = useStore(temporal, (s) => s.pastStates.length > 0);
  const canRedo = useStore(temporal, (s) => s.futureStates.length > 0);

  const layout = useLayout();
  const isCompact = layout !== "desktop";

  const [activeKind, setActiveKind] = useState<VariableKind>("siteProperty");
  const [selectedVarId, setSelectedVarId] = useState<string | null>(null);
  const [selectedStructureId, setSelectedStructureId] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const [drawer, setDrawer] = useState<DataDrawer>(() => (layout === "desktop" ? "explorer" : null));
  const [inspectorOpen, setInspectorOpen] = useState(() => layout === "desktop");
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

  // Sync activeKind if a variable category was clicked from the full tree.
  const activeElement = project.elements.find((e) => e.id === activeId);
  const [syncedActiveId, setSyncedActiveId] = useState(activeId);
  if (syncedActiveId !== activeId) {
    setSyncedActiveId(activeId);
    if (activeElement && isVariableKind(activeElement.kind) && activeElement.kind !== "serverVariable") {
      setSelectedStructureId(null);
      setActiveKind(activeElement.kind);
    } else if (activeElement?.kind === "structure" && activeElement.layer === "data") {
      setSelectedStructureId(activeElement.id);
      setSelectedVarId(null);
    }
  }

  useEffect(() => {
    setBottomOpen(false);
  }, [setBottomOpen]);

  const errorCount = useMemo(() => issues.filter((i) => i.severity === "error").length, [issues]);
  const varsOfActiveKind = useMemo(
    () => project.elements.filter((e): e is VariableElement => e.kind === activeKind),
    [activeKind, project.elements],
  );
  const effectiveSelectedVarId = useMemo(() => {
    if (selectedVarId && varsOfActiveKind.some((v) => v.id === selectedVarId)) return selectedVarId;
    return activeKind !== "siteProperty" ? (varsOfActiveKind[0]?.id ?? null) : null;
  }, [activeKind, selectedVarId, varsOfActiveKind]);
  const selectedStructure = useMemo(
    () =>
      selectedStructureId
        ? project.elements.find((e): e is StructureElement => e.kind === "structure" && e.layer === "data" && e.id === selectedStructureId) ?? null
        : null,
    [project.elements, selectedStructureId],
  );
  const selectedVariable = useMemo(
    () => (selectedStructure ? null : varsOfActiveKind.find((v) => v.id === effectiveSelectedVarId) ?? null),
    [effectiveSelectedVarId, selectedStructure, varsOfActiveKind],
  );

  const handleAddVariable = (kind: VariableKind) => {
    setSelectedStructureId(null);
    setActiveKind(kind);
    const created = addElement(project.id, kind);
    if (created) {
      setSelectedVarId(created.id);
      requestAnimationFrame(() => {
        document.getElementById(`variable-name-${created.id}`)?.focus();
      });
    }
  };

  const handleAddStructure = () => {
    const created = addElement(project.id, "structure", "data");
    if (created) {
      setSelectedStructureId(created.id);
      setSelectedVarId(null);
    }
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
          <span className="hidden rounded-md border border-border bg-secondary/60 px-2 py-1 text-xs font-medium text-foreground md:inline-block">
            {selectedStructure ? "Structures" : VARIABLE_TITLES[activeKind]}
          </span>
        </div>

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
        <nav aria-label="Data tools" className="flex h-full w-16 shrink-0 flex-col items-center border-r border-border bg-card py-2.5">
          <StudioLayerSwitch active="data" onChange={setTab} />

          <Separator className="my-3 w-8" />

          <Tooltip>
            <TooltipTrigger asChild>
              <button
                type="button"
                aria-label="Add variable"
                onClick={() => handleAddVariable(activeKind)}
                className="mb-1.5 grid size-8 place-items-center rounded-full bg-ring text-primary-foreground shadow-sm transition-transform hover:scale-105"
              >
                <Plus className="size-4 stroke-[2.5]" />
              </button>
            </TooltipTrigger>
            <TooltipContent side="right">Add variable</TooltipContent>
          </Tooltip>

          <div className="flex flex-col items-center gap-1.5">
            <Tooltip>
              <TooltipTrigger asChild>
                <button
                  type="button"
                  aria-label="Data Explorer"
                  aria-pressed={drawer === "explorer"}
                  onClick={() =>
                    setDrawer((curr) => {
                      const opening = curr !== "explorer";
                      if (opening && isCompact) setInspectorOpen(false);
                      return opening ? "explorer" : null;
                    })
                  }
                  className={cn(
                    "grid size-8 place-items-center rounded-lg transition-colors",
                    drawer === "explorer" ? "bg-accent text-ring" : "text-muted-foreground hover:bg-accent/70 hover:text-foreground",
                  )}
                >
                  <Table2 className="size-4" />
                </button>
              </TooltipTrigger>
              <TooltipContent side="right">Data Explorer</TooltipContent>
            </Tooltip>

            <Tooltip>
              <TooltipTrigger asChild>
                <button
                  type="button"
                  aria-label="Project Tree"
                  aria-pressed={drawer === "tree"}
                  onClick={() =>
                    setDrawer((curr) => {
                      const opening = curr !== "tree";
                      if (opening && isCompact) setInspectorOpen(false);
                      return opening ? "tree" : null;
                    })
                  }
                  className={cn(
                    "grid size-8 place-items-center rounded-lg transition-colors",
                    drawer === "tree" ? "bg-accent text-ring" : "text-muted-foreground hover:bg-accent/70 hover:text-foreground",
                  )}
                >
                  <FolderTree className="size-4" />
                </button>
              </TooltipTrigger>
              <TooltipContent side="right">Services & Tree</TooltipContent>
            </Tooltip>
          </div>

          <div className="mt-auto flex flex-col items-center gap-1.5">
            <Tooltip>
              <TooltipTrigger asChild>
                <button
                  type="button"
                  aria-label="Dependency Graph"
                  aria-pressed={drawer === "dependencies"}
                  onClick={() =>
                    setDrawer((curr) => {
                      const opening = curr !== "dependencies";
                      if (opening && isCompact) setInspectorOpen(false);
                      return opening ? "dependencies" : null;
                    })
                  }
                  className={cn(
                    "grid size-8 place-items-center rounded-lg transition-colors",
                    drawer === "dependencies" ? "bg-accent text-ring" : "text-muted-foreground hover:bg-accent/70 hover:text-foreground",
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
                <button type="button" aria-label="Data shortcuts" className="grid size-8 place-items-center rounded-lg text-muted-foreground hover:bg-accent/70 hover:text-foreground">
                  <HelpCircle className="size-4" />
                </button>
              </PopoverTrigger>
              <PopoverContent side="right" align="end" className="w-60 border-border bg-popover p-3 text-xs">
                <p className="mb-2 font-semibold">Variable Bindings</p>
                <ul className="grid gap-1.5 text-muted-foreground">
                  <li className="flex justify-between"><span>Environment</span><code className="font-mono text-[11px] text-foreground">Env.Name</code></li>
                  <li className="flex justify-between"><span>Client (localStorage)</span><code className="font-mono text-[11px] text-foreground">Client.Name</code></li>
                  <li className="flex justify-between"><span>Session</span><code className="font-mono text-[11px] text-foreground">Session.Name</code></li>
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

        {/* Left Drawer + Center Variables Workspace */}
        <div className="relative flex min-h-0 min-w-0 flex-1 overflow-hidden">
          {isCompact && (drawer !== null || inspectorOpen) && (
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
          {drawer !== null && (
            <>
              <div
                className={cn(
                  "flex h-full min-h-0 shrink-0",
                  isCompact && "absolute inset-y-0 left-0 z-30 max-w-[calc(100vw-4rem)] border-r border-border shadow-xl",
                )}
                style={{ width: leftWidth }}
              >
              {drawer === "explorer" && (
                <DataExplorerDrawer
                  project={project}
                  activeKind={activeKind}
                  selectedVarId={effectiveSelectedVarId}
                  selectedStructureId={selectedStructure?.id ?? null}
                  search={search}
                  onSearchChange={setSearch}
                  onSelectKind={(k) => {
                    setSelectedStructureId(null);
                    setActiveKind(k);
                    setSelectedVarId(null);
                  }}
                  onSelectVariable={(k, id) => {
                    setSelectedStructureId(null);
                    setActiveKind(k);
                    setSelectedVarId(id);
                  }}
                  onSelectStructure={(id) => {
                    setSelectedStructureId(id);
                    setSelectedVarId(null);
                  }}
                  onAddVariable={handleAddVariable}
                  onAddStructure={handleAddStructure}
                  onClose={() => setDrawer(null)}
                />
              )}
              {drawer === "tree" && (
                <aside aria-label="Services and Tree" className="flex h-full min-h-0 w-full min-w-0 flex-col bg-card">
                  <div className="flex h-11 shrink-0 items-center justify-between border-b border-border px-4">
                    <span className="text-xs font-semibold">Services & Tree</span>
                    <button type="button" aria-label="Close tree" onClick={() => setDrawer(null)} className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-foreground">
                      <X className="size-3.5" />
                    </button>
                  </div>
                  <div className="flex min-h-0 flex-1 flex-col">
                    <ElementTreeList project={project} issues={issues} />
                  </div>
                </aside>
              )}
              {drawer === "dependencies" && (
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

        {/* Center Variables Table Workspace */}
        <main className="relative flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-background">
          <div className="relative min-h-0 flex-1">
            {selectedStructure ? (
              <StructureEditor project={project} element={selectedStructure} />
            ) : (
              <VariablesEditor
                project={project}
                kind={activeKind}
                searchQuery={search}
                selectedId={effectiveSelectedVarId}
                onSelect={setSelectedVarId}
                masterDetail
                hideHeader
              />
            )}
            {!inspectorOpen && (
              <Button
                type="button"
                variant="secondary"
                size="icon-xs"
                aria-label="Show Data Inspector"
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
              <DataInspector
                project={project}
                activeKind={activeKind}
                selectedVariable={selectedVariable}
                selectedStructure={selectedStructure}
                onOpenStructure={(id) => {
                  setSelectedStructureId(id);
                  setSelectedVarId(null);
                }}
                onSelectVariable={(k, id) => {
                  setSelectedStructureId(null);
                  setActiveKind(k);
                  setSelectedVarId(id);
                }}
                onAddVariable={handleAddVariable}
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
