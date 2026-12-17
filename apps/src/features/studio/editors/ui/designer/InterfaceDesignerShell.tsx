import { lazy, Suspense, useEffect, useMemo, useRef, useState } from "react";
import { DialogOverlaySkeleton } from "@/components/PageSkeletons";
import { ChevronRight, PanelRightOpen, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { isUiElement, type ModelElement, type UiElement } from "@/domain/model";
import { withDesignSystem } from "@/domain/design-system";
import type { Project } from "@/domain/project";
import type { PublishButtonState } from "@/domain/publish-state";
import type { Issue } from "@/domain/validate";
import { findWidget, patchWidget, widgetPath } from "@/domain/widgets";
import { tabsFor } from "@/domain/tree";
import { useLayout } from "@/lib/use-layout";
import { useAnnotationStore } from "@/store/annotation-store";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { EditorFor } from "../../EditorFor";
import { BottomPanel } from "../../../shell/BottomPanel";
import type { ExternalPublishState } from "../../../shell/CodegenPublishPanel";
import { ElementTreeList } from "../../../shell/ElementTree";
import { TestTreePanel } from "../../../shell/TestTreePanel";
import { UnsavedBar } from "../../../shell/UnsavedBar";

const ToolchainsDialog = lazy(() =>
  import("../../../shell/ToolchainsDialog").then((module) => ({ default: module.ToolchainsDialog })),
);
const DesignerCommandPalette = lazy(() =>
  import("./DesignerCommandPalette").then((module) => ({ default: module.DesignerCommandPalette })),
);
import { PreviewAnnotator } from "../PreviewAnnotator";
import { useCanvasAnnotator } from "../use-canvas-annotator";
import { WidgetPreview } from "../WidgetPreview";
import { useWidgetActions } from "../use-widget-actions";
import { AddItemDrawer } from "./AddItemDrawer";
import { DesignerIconRail, type DesignerDrawer } from "./DesignerIconRail";
import { DESIGNER_BREAKPOINTS, type BreakpointPreset, type ZoomMode } from "./breakpoints";
import { DesignerTopBar } from "./DesignerTopBar";
import { DesignerStyleInspector } from "./DesignerStyleInspector";
import { NavigatorDrawer } from "./NavigatorDrawer";
import { PanelResizeHandle } from "../../../frontend/PanelResizeHandle";
import {
  MAX_LEFT_WIDTH,
  MAX_RIGHT_WIDTH,
  MIN_LEFT_WIDTH,
  MIN_RIGHT_WIDTH,
  useResizablePanels,
} from "../../../frontend/use-resizable-panels";

const isInterfaceElement = (el: ModelElement | null | undefined): el is ModelElement => {
  if (!el) return false;
  if (el.kind === "screen" || el.kind === "block" || el.kind === "uiComponent" || el.kind === "asset" || el.kind === "designTokens") {
    return true;
  }
  return el.kind === "testSuite" && el.layer === "interface";
};

/**
 * Full Webflow-style visual Interface Designer shell for Frontend projects on the Interface tab,
 * pairing the far-left icon rail, collapsible Add/Navigator drawers, interactive center canvas,
 * and right Style/Settings/Code inspector using Obsidian-Emerald design tokens.
 */
export function InterfaceDesignerShell({
  project: own,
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
  const projects = useProjectsStore((s) => s.projects);
  const updateElement = useProjectsStore((s) => s.updateElement);
  const project = useMemo(() => withDesignSystem(own, projects), [own, projects]);

  const activeId = useStudioStore((s) => s.activeId);
  const openIds = useStudioStore((s) => s.openIds);
  const selectedNodeId = useStudioStore((s) => s.selectedNodeId);
  const viewport = useStudioStore((s) => s.viewport);
  const bottomOpen = useStudioStore((s) => s.bottomOpen);
  const openElement = useStudioStore((s) => s.openElement);
  const selectNode = useStudioStore((s) => s.selectNode);
  const selectElement = useStudioStore((s) => s.select);
  const setViewport = useStudioStore((s) => s.setViewport);
  const setTab = useStudioStore((s) => s.setTab);
  const setBottomOpen = useStudioStore((s) => s.setBottomOpen);
  const toggleBottom = useStudioStore((s) => s.toggleBottom);

  const layout = useLayout();
  const isCompact = layout !== "desktop";

  const [drawer, setDrawer] = useState<DesignerDrawer>(() => (layout === "desktop" ? "add" : null));
  const [inspectorOpen, setInspectorOpen] = useState(() => layout === "desktop");
  const [mode, setMode] = useState<"edit" | "preview">("edit");
  const [macroMode, setMacroMode] = useState(false);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [breakpoint, setBreakpoint] = useState<BreakpointPreset>("desktop");
  const [zoomMode, setZoomMode] = useState<ZoomMode>("fit");
  const [canvasContainerWidth, setCanvasContainerWidth] = useState(1200);
  const [editingTextId, setEditingTextId] = useState<string | null>(null);
  const [toolsOpen, setToolsOpen] = useState(false);
  const canvasRef = useRef<HTMLDivElement>(null);
  const setAnnotateMode = useAnnotationStore((s) => s.setAnnotateMode);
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

  const activeElement = project.elements.find((el) => el.id === activeId) ?? null;
  const activeInterface = isInterfaceElement(activeElement) ? activeElement : null;
  const activeUi = isUiElement(activeInterface) ? activeInterface : null;

  // Ensure entering Interface (initially or from Logic/Data) lands on an Interface element.
  useEffect(() => {
    if (activeInterface) return;
    const recentInterface = [...openIds]
      .reverse()
      .map((id) => project.elements.find((el) => el.id === id))
      .find((el) => isInterfaceElement(el));
    const target =
      recentInterface ??
      project.elements.find((el): el is UiElement => el.kind === "screen") ??
      project.elements.find((el): el is UiElement => el.kind === "block") ??
      null;
    if (target) openElement(target.id);
  }, [activeInterface, openIds, project.elements, openElement]);

  // Collapse the bottom panel on initial mount of the visual designer so the canvas gets maximum height.
  useEffect(() => {
    setBottomOpen(false);
  }, [setBottomOpen]);
  const fallbackUi = useMemo(
    () =>
      activeUi ??
      project.elements.find((el): el is UiElement => el.kind === "screen") ??
      project.elements.find((el): el is UiElement => el.kind === "block") ??
      null,
    [activeUi, project.elements],
  );

  const selectedWidget = activeUi && selectedNodeId ? findWidget(activeUi.widgets, selectedNodeId) : undefined;
  const breadcrumbs = useMemo(
    () => (activeUi && selectedNodeId ? widgetPath(activeUi.widgets, selectedNodeId) : []),
    [activeUi, selectedNodeId],
  );

  const widgetActions = useWidgetActions(project, activeUi ?? fallbackUi ?? ({ id: "", kind: "screen", name: "", route: "/", access: "anyone", inputs: [], outputs: [], locals: [], handlers: {}, widgets: [] } as UiElement));
  const errorCount = useMemo(() => issues.filter((i) => i.severity === "error").length, [issues]);

  const handleSelectBreakpoint = (bp: BreakpointPreset) => {
    setBreakpoint(bp);
    const matched = DESIGNER_BREAKPOINTS.find((b) => b.id === bp);
    if (matched) setViewport(matched.viewport);
  };

  const activeBpConfig = DESIGNER_BREAKPOINTS.find((b) => b.id === breakpoint) ?? DESIGNER_BREAKPOINTS[0];

  useEffect(() => {
    const el = canvasRef.current;
    if (!el) return;
    let raf = 0;
    const update = () => {
      if (el.clientWidth > 0) setCanvasContainerWidth(el.clientWidth);
    };
    const scheduleUpdate = () => {
      cancelAnimationFrame(raf);
      raf = requestAnimationFrame(update);
    };
    update();
    const ro = new ResizeObserver(scheduleUpdate);
    ro.observe(el);
    return () => {
      cancelAnimationFrame(raf);
      ro.disconnect();
    };
  }, [drawer, inspectorOpen, activeUi?.id]);

  const effectiveZoom = useMemo(() => {
    if (zoomMode !== "fit") return zoomMode;
    const available = Math.max(240, canvasContainerWidth - 64);
    return Math.max(35, Math.min(100, Math.floor((available / activeBpConfig.width) * 100)));
  }, [zoomMode, canvasContainerWidth, activeBpConfig.width]);

  const canvasZoom = macroMode && mode === "edit" ? Math.min(effectiveZoom, 55) : effectiveZoom;

  const emptyOwner = useMemo<UiElement>(
    () => ({ id: "", kind: "screen", name: "", route: "/", access: "anyone", inputs: [], outputs: [], locals: [], handlers: {}, widgets: [] }),
    [],
  );

  const { annotateMode, hoverRect, annotationCount } = useCanvasAnnotator({
    canvasRef,
    project,
    activePreviewOwner: activeUi ?? fallbackUi ?? emptyOwner,
    mode,
  });

  useEffect(() => {
    const isEditable = (target: EventTarget | null) => {
      if (!(target instanceof HTMLElement)) return false;
      const tag = target.tagName;
      return tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || target.isContentEditable;
    };

    const onKeyDown = (event: KeyboardEvent) => {
      if (editingTextId !== null || isEditable(event.target)) return;

      const mod = event.metaKey || event.ctrlKey;
      if (mod && event.key.toLowerCase() === "k") {
        event.preventDefault();
        setPaletteOpen((open) => !open);
        return;
      }
      if (!mod && event.key === "/" && mode === "edit") {
        event.preventDefault();
        setPaletteOpen(true);
        return;
      }
      if (mod && event.key.toLowerCase() === "z") {
        event.preventDefault();
        if (event.shiftKey) useProjectsStore.temporal.getState().redo();
        else useProjectsStore.temporal.getState().undo();
        return;
      }
      if (mod && event.key.toLowerCase() === "y") {
        event.preventDefault();
        useProjectsStore.temporal.getState().redo();
        return;
      }
      if (mod && event.key.toLowerCase() === "d" && mode === "edit" && selectedWidget) {
        event.preventDefault();
        widgetActions.duplicate(selectedWidget.id);
        return;
      }
      if ((event.key === "Delete" || event.key === "Backspace") && mode === "edit" && selectedWidget) {
        event.preventDefault();
        widgetActions.remove(selectedWidget.id);
        return;
      }
      if (event.key === "Escape") {
        if (paletteOpen) {
          setPaletteOpen(false);
        } else if (annotateMode) {
          setAnnotateMode(false);
        } else if (macroMode) {
          setMacroMode(false);
        } else if (mode === "preview") {
          setMode("edit");
        } else if (selectedWidget && activeUi) {
          const path = widgetPath(activeUi.widgets, selectedWidget.id);
          const parent = path.at(-2);
          if (parent) selectNode(parent.id);
          else {
            selectElement(activeUi.id);
            selectNode(null);
          }
        }
      }
    };

    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [activeUi, annotateMode, editingTextId, macroMode, mode, paletteOpen, selectElement, selectNode, selectedWidget, setAnnotateMode, widgetActions]);

  const handleToggleMode = () => {
    setMode((curr) => {
      const next = curr === "edit" ? "preview" : "edit";
      if (next === "preview") {
        setEditingTextId(null);
        setAnnotateMode(false);
        setMacroMode(false);
      }
      return next;
    });
  };

  const handleToggleMacroMode = () => {
    setMacroMode((curr) => {
      const next = !curr;
      if (next) {
        setEditingTextId(null);
        setMode("edit");
      }
      return next;
    });
  };

  const handleToggleDrawer = (next: Exclude<DesignerDrawer, null>) => {
    setDrawer((curr) => {
      const opening = curr !== next;
      if (opening && isCompact) setInspectorOpen(false);
      return opening ? next : null;
    });
  };

  return (
    <div className="flex h-dvh flex-col bg-background text-foreground">
      <DesignerTopBar
        project={project}
        activeUi={activeUi}
        mode={mode}
        macroMode={macroMode}
        breakpoint={breakpoint}
        zoomMode={zoomMode}
        effectiveZoom={canvasZoom}
        annotationCount={annotationCount}
        publishState={publishState}
        onToggleMode={handleToggleMode}
        onToggleMacroMode={handleToggleMacroMode}
        onSelectBreakpoint={handleSelectBreakpoint}
        onSelectZoom={(z) => {
          setMacroMode(false);
          setZoomMode(z);
        }}
        onPublish={onPublish}
      />

      <div className="relative flex min-h-0 flex-1 overflow-hidden">
        {mode === "edit" && (
          <DesignerIconRail
            drawer={drawer}
            tabs={tabsFor(project.kind)}
            bottomOpen={bottomOpen}
            errorCount={errorCount}
            onToggleDrawer={handleToggleDrawer}
            onSwitchLayer={setTab}
            onToggleBottom={toggleBottom}
            onOpenTools={() => setToolsOpen(true)}
          />
        )}

        {/* Collapsible Left Drawers + Center Canvas */}
        <div className="relative flex min-h-0 min-w-0 flex-1 overflow-hidden">
          {isCompact && mode === "edit" && (drawer !== null || (inspectorOpen && activeUi)) && (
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
          {mode === "edit" && drawer !== null && (
            <>
              <div
                className={
                  isCompact
                    ? "absolute inset-y-0 left-0 z-30 flex h-full min-h-0 max-w-[calc(100vw-4rem)] shrink-0 border-r border-border shadow-xl"
                    : "flex h-full min-h-0 shrink-0"
                }
                style={{ width: leftWidth }}
              >
                {(drawer === "add" || drawer === "components") && fallbackUi && (
                  <AddItemDrawer
                    project={project}
                    owner={fallbackUi}
                    componentsOnly={drawer === "components"}
                    onClose={() => setDrawer(null)}
                  />
                )}
                {drawer === "navigator" && fallbackUi && (
                  <NavigatorDrawer project={project} owner={fallbackUi} onClose={() => setDrawer(null)} />
                )}
                {drawer === "pages" && (
                  <aside aria-label="Pages and Assets" className="flex h-full min-h-0 w-full min-w-0 flex-col bg-card">
                    <div className="flex h-11 shrink-0 items-center justify-between border-b border-border px-4">
                      <span className="text-xs font-semibold">Pages & Assets</span>
                      <button type="button" aria-label="Close pages drawer" onClick={() => setDrawer(null)} className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-foreground">
                        <X className="size-3.5" />
                      </button>
                    </div>
                    <div className="flex min-h-0 flex-1 flex-col">
                      <ElementTreeList project={project} issues={issues} />
                    </div>
                  </aside>
                )}
                {drawer === "tests" && (
                  <aside aria-label="Interface Tests" className="flex h-full min-h-0 w-full min-w-0 flex-col bg-card">
                    <div className="flex h-11 shrink-0 items-center justify-between border-b border-border px-4">
                      <span className="text-xs font-semibold">Interface Tests</span>
                      <button type="button" aria-label="Close tests drawer" onClick={() => setDrawer(null)} className="grid size-6 place-items-center rounded text-muted-foreground hover:bg-accent hover:text-foreground">
                        <X className="size-3.5" />
                      </button>
                    </div>
                    <div className="flex min-h-0 flex-1 flex-col">
                      <TestTreePanel project={project} layer="interface" issues={issues} />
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

          {/* Center Interactive Canvas */}
          <main className="relative flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-background">
          {activeUi ? (
            <>
              {macroMode && mode === "edit" && (
                <div className="flex h-7 shrink-0 items-center justify-between border-b border-ring/30 bg-ring/10 px-3 text-[11px] text-foreground">
                  <span className="font-medium text-ring">Macro Zoom Out · Click or drag top-level sections</span>
                  <button
                    type="button"
                    onClick={() => setMacroMode(false)}
                    className="rounded px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground hover:bg-accent hover:text-foreground"
                  >
                    Exit (Esc)
                  </button>
                </div>
              )}
              <div
                ref={canvasRef}
                className={annotateMode ? "relative flex min-h-0 flex-1 flex-col cursor-crosshair" : "relative flex min-h-0 flex-1 flex-col"}
              >
                <WidgetPreview
                  project={project}
                  owner={activeUi}
                  mode={mode}
                  viewport={viewport}
                  canvasWidth={activeBpConfig.width}
                  zoom={canvasZoom}
                  macroMode={macroMode && mode === "edit"}
                  onSelectRoot={() => {
                    selectElement(activeUi.id);
                    selectNode(null);
                  }}
                  onSelectParent={(id) => {
                    const path = widgetPath(activeUi.widgets, id);
                    const parent = path.at(-2);
                    if (parent) selectNode(parent.id);
                    else {
                      selectElement(activeUi.id);
                      selectNode(null);
                    }
                  }}
                  onDuplicate={widgetActions.duplicate}
                  onRemove={widgetActions.remove}
                  onNudge={widgetActions.nudge}
                  editingTextId={editingTextId}
                  onStartEditingText={(id) => {
                    selectNode(id);
                    setEditingTextId(id);
                  }}
                  onChangeText={(id, text) =>
                    updateElement<UiElement>(project.id, activeUi.id, (current) => patchWidget(current, id, { props: { text } }))
                  }
                  onFinishEditingText={() => setEditingTextId(null)}
                  onInsertAt={() => setDrawer("add")}
                  onPlace={(data, parentId, index) => widgetActions.place(data, parentId, index)}
                />
                {annotateMode && hoverRect && (
                  <div
                    data-mawam-annotator="true"
                    style={{
                      left: `${hoverRect.x}px`,
                      top: `${hoverRect.y}px`,
                      width: `${hoverRect.width}px`,
                      height: `${hoverRect.height}px`,
                    }}
                    className="pointer-events-none fixed z-30 rounded border-2 border-ring bg-ring/10 transition-all duration-75"
                  />
                )}
                <PreviewAnnotator />
                {mode === "edit" && !inspectorOpen && (
                  <Button
                    type="button"
                    variant="secondary"
                    size="icon-xs"
                    aria-label="Show Style Inspector"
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

              {/* Compact Widget Breadcrumb Bar */}
              {mode === "edit" && (
                <div className="flex h-8 shrink-0 items-center gap-1.5 border-t border-border bg-card px-4 text-[11px]">
                  <button
                    type="button"
                    onClick={() => {
                      selectElement(activeUi.id);
                      selectNode(null);
                    }}
                    className={breadcrumbs.length === 0 ? "font-semibold text-foreground" : "text-muted-foreground hover:text-foreground"}
                  >
                    {activeUi.name}
                  </button>
                  {breadcrumbs.map((crumb, idx) => (
                    <span key={crumb.id} className="inline-flex items-center gap-1">
                      <ChevronRight className="size-3 text-muted-foreground/60" />
                      <button
                        type="button"
                        onClick={() => selectNode(crumb.id)}
                        className={idx === breadcrumbs.length - 1 ? "rounded bg-ring/15 px-1.5 py-0.5 font-medium text-ring" : "text-muted-foreground hover:text-foreground"}
                      >
                        {crumb.name}
                      </button>
                    </span>
                  ))}
                </div>
              )}
            </>
          ) : activeInterface ? (
            <div className="min-h-0 flex-1 overflow-auto">
              <EditorFor project={project} element={activeInterface} />
            </div>
          ) : (
            <div className="workspace-dot-grid flex h-full items-center justify-center p-6 text-center text-sm text-muted-foreground">
              Select a Screen from Pages to start designing.
            </div>
          )}

          <UnsavedBar project={project} />

          {bottomOpen && (
            <div className="h-52 shrink-0 border-t border-border bg-card">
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

        {/* Right Style Inspector */}
        {mode === "edit" && inspectorOpen && activeUi && (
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
              className={
                isCompact
                  ? "absolute inset-y-0 right-0 z-30 flex h-full min-h-0 max-w-[calc(100vw-4rem)] shrink-0 border-l border-border shadow-xl"
                  : "flex h-full min-h-0 shrink-0"
              }
              style={{ width: rightWidth }}
            >
              <DesignerStyleInspector
                project={project}
                owner={activeUi}
                widget={selectedWidget}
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
      {fallbackUi && paletteOpen && (
        <Suspense fallback={<DialogOverlaySkeleton />}>
          <DesignerCommandPalette
            open={paletteOpen}
            onOpenChange={setPaletteOpen}
            project={project}
            owner={fallbackUi}
            onToggleMacroMode={handleToggleMacroMode}
            onTogglePreview={handleToggleMode}
            onOpenDrawer={(d) => {
              setMode("edit");
              setDrawer(d);
            }}
            onSwitchLayer={setTab}
            onToggleBottom={toggleBottom}
          />
        </Suspense>
      )}
    </div>
  );
}
