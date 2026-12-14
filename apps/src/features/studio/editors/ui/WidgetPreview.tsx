import {  useCallback, useEffect, useMemo, useRef, useState,  type CSSProperties } from "react";
import { createPortal } from "react-dom";
import { ArrowDown, ArrowUp, ChevronUp, Copy, EllipsisVertical, Plus, SquareArrowOutUpRight, Trash2 } from "lucide-react";
import { assetPreviewUrl } from "@/adapters/assets-api";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import type { AssetElement,  UiElement, Viewport, Widget } from "@/domain/model";
import { DEFAULT_COLORS, designSystemOf, pageVariables, safeStylePreset, structuralCss, tokensOf } from "@/domain/design-system";
import { WIDGET_DEFS,  findWidget,   ownerCodeClasses } from "@/domain/widgets";
import {   previewScope } from "@/domain/preview";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";
import { MotionFrame } from "./MotionFrame";
import { tailwindTheme } from "@/lib/tailwind-theme";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { startRun } from "../../debug";
import { SHADCN_INTERNAL_CLASSES } from "./shadcn/shadcn-utils";
import {  isWidgetDrag } from "./use-widget-actions";
import { useWidgetTailwind } from "./use-widget-tailwind";
import { effectiveStyle, styleForViewport, VIEWPORTS } from "@/domain/ui-styles";

import { WidgetList, type Context, type DropIndicator, type RectBox } from "./WidgetPreviewNodes";


/**
 * Floating Figma/WordPress-style selection chrome rendered in an overlay above the canvas
 * so it never shifts or breaks CSS Grid / Flexbox layout inside the page.
 */
function SelectionOverlay({
  canvasRef,
  iframeRef,
  iframeDoc,
  owner,
  selectedWidget,
  hoveredWidget,
  dropTarget,
  onSelectParent,
  onNudge,
  onInsertAt,
  onDuplicate,
  onRemove,
  onOpenBlock,
}: {
  canvasRef: React.RefObject<HTMLDivElement | null>;
  iframeRef: React.RefObject<HTMLIFrameElement | null>;
  iframeDoc: Document | null;
  owner: UiElement;
  selectedWidget: Widget | undefined;
  hoveredWidget: Widget | undefined;
  dropTarget: DropIndicator | null;
  onSelectParent: (id: string) => void;
  onNudge: (id: string, by: -1 | 1) => void;
  onInsertAt: (parentId: string | null, index: number) => void;
  onDuplicate: (id: string) => void;
  onRemove: (id: string) => void;
  onOpenBlock: (blockId: string) => void;
}) {
  const [selectedRect, setSelectedRect] = useState<RectBox | null>(null);
  const [hoveredRect, setHoveredRect] = useState<RectBox | null>(null);
  const [dropRect, setDropRect] = useState<RectBox | null>(null);

  const measure = useCallback(
    (widgetId: string | null): RectBox | null => {
      const container = canvasRef.current;
      const iframe = iframeRef.current;
      const doc = iframeDoc;
      if (!container || !iframe || !doc || !widgetId) return null;
      const el = doc.querySelector<HTMLElement>(`[data-widget-id="${CSS.escape(widgetId)}"]`);
      if (!el) return null;
      // If `display: contents` is used, fall back to its first rendered child for bounding box.
      const win = doc.defaultView;
      const target = win && win.getComputedStyle(el).display === "contents" && el.firstElementChild instanceof HTMLElement ? el.firstElementChild : el;
      const cr = container.getBoundingClientRect();
      const ir = iframe.getBoundingClientRect();
      const er = target.getBoundingClientRect();
      if (er.width === 0 && er.height === 0) return null;
      return {
        top: ir.top - cr.top + er.top + container.scrollTop,
        left: ir.left - cr.left + er.left + container.scrollLeft,
        width: er.width,
        height: er.height,
      };
    },
    [canvasRef, iframeDoc, iframeRef],
  );

  const refresh = useCallback(() => {
    setSelectedRect(measure(selectedWidget?.id ?? null));
    setHoveredRect(hoveredWidget && hoveredWidget.id !== selectedWidget?.id ? measure(hoveredWidget.id) : null);
    setDropRect(measure(dropTarget?.widgetId ?? null));
  }, [dropTarget, hoveredWidget, measure, selectedWidget]);

  useEffect(() => {
    const raf = requestAnimationFrame(refresh);
    const container = canvasRef.current;
    if (!container) return () => cancelAnimationFrame(raf);
    const ro = new ResizeObserver(() => refresh());
    ro.observe(container);
    if (iframeDoc?.body) ro.observe(iframeDoc.body);
    container.addEventListener("scroll", refresh, { passive: true });
    const iframeWin = iframeDoc?.defaultView;
    iframeWin?.addEventListener("scroll", refresh, { passive: true });
    iframeWin?.addEventListener("resize", refresh);
    window.addEventListener("resize", refresh);
    return () => {
      cancelAnimationFrame(raf);
      ro.disconnect();
      container.removeEventListener("scroll", refresh);
      iframeWin?.removeEventListener("scroll", refresh);
      iframeWin?.removeEventListener("resize", refresh);
      window.removeEventListener("resize", refresh);
    };
  }, [canvasRef, iframeDoc, owner, refresh]);

  const placeToolbarBelow = selectedRect ? selectedRect.top < 40 : false;
  const insertParentId = selectedWidget && WIDGET_DEFS[selectedWidget.type].container ? selectedWidget.id : null;
  const insertIndex = selectedWidget && WIDGET_DEFS[selectedWidget.type].container ? selectedWidget.children.length : owner.widgets.length;

  const dropTargetWidget = dropTarget ? findWidget(owner.widgets, dropTarget.widgetId) : undefined;

  return (
    <div className="pointer-events-none absolute inset-0 z-30">
      {dropRect && dropTarget && (
        dropTarget.position === "inside" ? (
          <div
            style={{ top: dropRect.top, left: dropRect.left, width: dropRect.width, height: dropRect.height }}
            className="absolute rounded border-2 border-dashed border-blue-600 bg-blue-600/10"
          >
            <span className="absolute -top-5 left-0 rounded bg-blue-600 px-1.5 py-0.5 text-[10px] font-medium text-white shadow-xs">
              Drop inside {dropTargetWidget?.name ?? "container"}
            </span>
          </div>
        ) : (
          <div
            style={{
              top: dropTarget.position === "before" ? dropRect.top - 1 : dropRect.top + dropRect.height - 1,
              left: dropRect.left,
              width: dropRect.width,
            }}
            className="absolute h-0.5 bg-blue-600 shadow-xs"
          >
            <span className="absolute -top-1 -left-1 size-2 rounded-full bg-blue-600" />
            <span className="absolute -top-1 -right-1 size-2 rounded-full bg-blue-600" />
          </div>
        )
      )}
      {hoveredRect && hoveredWidget && (
        <div
          style={{ top: Math.max(4, hoveredRect.top - 20), left: hoveredRect.left }}
          className="absolute rounded bg-blue-600/90 px-1.5 py-0.5 text-[10px] font-medium text-white shadow-xs"
        >
          {hoveredWidget.name}
        </div>
      )}
      {selectedRect && selectedWidget && (
        <div
          role="toolbar"
          aria-label={`${selectedWidget.name} toolbar`}
          style={{
            top: placeToolbarBelow ? selectedRect.top + selectedRect.height + 6 : Math.max(6, selectedRect.top - 34),
            left: Math.max(8, selectedRect.left),
          }}
          className="pointer-events-auto absolute flex items-center gap-0.5 rounded-md border border-blue-600/25 bg-background/95 px-1 py-0.5 shadow-md backdrop-blur-xs"
          onClick={(event) => event.stopPropagation()}
        >
          <span className="max-w-36 truncate px-1.5 text-[11px] font-medium text-blue-600">
            {selectedWidget.name}
          </span>
          <span className="mx-0.5 h-3.5 w-px bg-border" />
          <Button type="button" variant="ghost" size="icon-xs" title="Select parent" aria-label={`Select parent of ${selectedWidget.name}`} onClick={() => onSelectParent(selectedWidget.id)}>
            <ChevronUp className="size-3.5" />
          </Button>
          <Button type="button" variant="ghost" size="icon-xs" title="Move up" aria-label={`Move ${selectedWidget.name} up`} onClick={() => onNudge(selectedWidget.id, -1)}>
            <ArrowUp className="size-3.5" />
          </Button>
          <Button type="button" variant="ghost" size="icon-xs" title="Move down" aria-label={`Move ${selectedWidget.name} down`} onClick={() => onNudge(selectedWidget.id, 1)}>
            <ArrowDown className="size-3.5" />
          </Button>
          <Button type="button" variant="ghost" size="icon-xs" title="Insert widget" aria-label={`Insert into ${selectedWidget.name}`} onClick={() => onInsertAt(insertParentId, insertIndex)}>
            <Plus className="size-3.5" />
          </Button>
          {selectedWidget.type === "blockInstance" && selectedWidget.props.blockId && (
            <Button type="button" variant="ghost" size="icon-xs" title="Edit source block" aria-label={`Edit source of ${selectedWidget.name}`} onClick={() => onOpenBlock(selectedWidget.props.blockId)}>
              <SquareArrowOutUpRight className="size-3.5" />
            </Button>
          )}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button type="button" variant="ghost" size="icon-xs" aria-label="Block options">
                <EllipsisVertical className="size-3.5" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start">
              <DropdownMenuItem aria-label={`Duplicate ${selectedWidget.name}`} onSelect={() => onDuplicate(selectedWidget.id)}>
                <Copy className="size-4" /> Duplicate
              </DropdownMenuItem>
              <DropdownMenuItem variant="destructive" aria-label={`Delete ${selectedWidget.name}`} onSelect={() => onRemove(selectedWidget.id)}>
                <Trash2 className="size-4" /> Delete
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      )}
    </div>
  );
}

/**
 * What a screen or block looks like, drawn from its widgets with the values everything starts with. Click a widget to
 * select it. A button runs the Client Action it points to, in the Debugger, and a link opens the screen it points to.
 */
/** Gives the preview page the Design System's structural rules (borders, shadows, blur, density) and its style name. */
function applyStructure(doc: Document | null, css: string, preset: string | null): void {
  if (!doc) return;
  if (preset) doc.documentElement.setAttribute("data-style", preset);
  else doc.documentElement.removeAttribute("data-style");
  let style = doc.getElementById("ma-structural");
  if (!css) {
    style?.remove();
    return;
  }
  if (!style) {
    style = doc.createElement("style");
    style.id = "ma-structural";
    doc.head.appendChild(style);
  }
  style.textContent = css;
}

export function WidgetPreview({
  project,
  owner,
  mode,
  viewport,
  onSelectRoot,
  onSelectParent,
  onDuplicate,
  onRemove,
  onNudge,
  editingTextId,
  onStartEditingText,
  onChangeText,
  onFinishEditingText,
  onInsertAt,
  onPlace,
  previewState,
  previewTick = 0,
  frameless = false,
  onPreviewInputChange,
  onPreviewNavigate,
  onPreviewRunAction,
}: {
  project: Project;
  owner: UiElement;
  mode: "edit" | "preview";
  viewport: Viewport;
  onSelectRoot: () => void;
  onSelectParent: (id: string) => void;
  onDuplicate: (id: string) => void;
  onRemove: (id: string) => void;
  onNudge: (id: string, by: -1 | 1) => void;
  editingTextId: string | null;
  onStartEditingText: (id: string) => void;
  onChangeText: (id: string, text: string) => void;
  onFinishEditingText: () => void;
  onInsertAt: (parentId: string | null, index: number) => void;
  onPlace: (data: DataTransfer, parentId: string | null, index: number) => void;
  previewState?: Map<string, unknown>;
  previewTick?: number;
  frameless?: boolean;
  onPreviewInputChange?: (variableExpr: string, value: string, inputType?: string) => void;
  onPreviewNavigate?: (screenId: string, inputs?: Record<string, unknown>) => void;
  onPreviewRunAction?: (actionId: string | undefined, blockHandlers?: Record<string, string>) => void;
}) {
  const canvasRef = useRef<HTMLDivElement | null>(null);
  const iframeRef = useRef<HTMLIFrameElement | null>(null);
  const structure = useProjectsStore((state) => {
    const found = tokensOf(designSystemOf(project, state.projects)) ?? tokensOf(project);
    return `${safeStylePreset(found?.stylePreset) ?? ""}\n${structuralCss(found)}`;
  });
  const [iframeDoc, setIframeDoc] = useState<Document | null>(null);
  const [portalContainer, setPortalContainer] = useState<HTMLDivElement | null>(null);
  const [dropTarget, setDropTarget] = useState<DropIndicator | null>(null);
  const [motionOpen, setMotionOpen] = useState(false);
  const [hoveredId, setHoveredId] = useState<string | null>(null);

  const ownerClasses = useMemo(() => ownerCodeClasses(owner, project, tailwindTheme), [owner, project]);
  const allIframeClasses = useMemo(() => [...new Set([...ownerClasses, ...SHADCN_INTERNAL_CLASSES])], [ownerClasses]);
  useWidgetTailwind(allIframeClasses, iframeDoc);

  const syncIframeFonts = useCallback(
    (doc: Document) => {
      if (!doc.head) return;
      const desiredSheets = new Set((project.fontStylesheets ?? []).filter((u) => /^https:\/\/fonts\.googleapis\.com\//i.test(u)));
      for (const existing of [...doc.head.querySelectorAll<HTMLLinkElement>('link[data-ma-font="1"]')]) {
        if (!desiredSheets.has(existing.href)) existing.remove();
      }
      for (const href of desiredSheets) {
        if (!doc.head.querySelector(`link[data-ma-font="1"][href="${CSS.escape(href)}"]`)) {
          const link = doc.createElement("link");
          link.rel = "stylesheet";
          link.href = href;
          link.dataset.maFont = "1";
          doc.head.appendChild(link);
        }
      }
      const fontAssets = project.elements.filter((e): e is AssetElement => e.kind === "asset" && e.assetKind === "font");
      const rules = fontAssets
        .map((a) => {
          const src = assetPreviewUrl(project.id, a);
          if (!src) return "";
          const ext = a.fileName.toLowerCase().split(".").pop();
          const fmt = ext === "woff" ? "woff" : ext === "ttf" ? "truetype" : ext === "otf" ? "opentype" : "woff2";
          return `@font-face { font-family: ${JSON.stringify(a.name)}; src: url(${JSON.stringify(src)}) format(${JSON.stringify(fmt)}); font-display: swap; }`;
        })
        .filter(Boolean)
        .join("\n");
      let fontStyle = doc.getElementById("ma-project-fonts");
      if (rules) {
        if (!fontStyle) {
          fontStyle = doc.createElement("style");
          fontStyle.id = "ma-project-fonts";
          doc.head.appendChild(fontStyle);
        }
        fontStyle.textContent = rules;
      } else {
        fontStyle?.remove();
      }
      let protoStyle = doc.getElementById("ma-prototype-css");
      const customCss = project.prototypeCss?.trim() ?? "";
      if (customCss) {
        if (!protoStyle) {
          protoStyle = doc.createElement("style");
          protoStyle.id = "ma-prototype-css";
          doc.head.appendChild(protoStyle);
        }
        protoStyle.textContent = customCss;
      } else {
        protoStyle?.remove();
      }
    },
    [project.elements, project.fontStylesheets, project.prototypeCss, project.id],
  );

  const initIframe = useCallback(() => {
    const doc = iframeRef.current?.contentDocument;
    if (!doc) return;
    if (!doc.getElementById("ma-canvas-base") && doc.head) {
      const base = doc.createElement("style");
      base.id = "ma-canvas-base";
      base.textContent =
        "html, body { margin: 0; padding: 0; min-height: 100%; } " +
        "*::-webkit-scrollbar { width: 8px; height: 8px; } " +
        "*::-webkit-scrollbar-thumb { border-radius: 9999px; border: 2px solid transparent; background-clip: content-box; background-color: #e4e4e7; } " +
        "*::-webkit-scrollbar-thumb:hover { background-color: rgba(113, 113, 122, 0.5); } " +
        "*::-webkit-scrollbar-track, *::-webkit-scrollbar-corner { background: transparent; } " +
        "*::-webkit-scrollbar-button { display: none; } " +
        "@supports not selector(::-webkit-scrollbar) { * { scrollbar-width: thin; scrollbar-color: #e4e4e7 transparent; } } " +
        '[data-ma-edit="1"] { cursor: pointer; transition: outline-color 100ms; } ' +
        '[data-ma-selected="1"] { outline: 2px solid #2563eb; outline-offset: -2px; } ' +
        '[data-ma-hovered="1"] { outline: 1px solid rgba(59, 130, 246, 0.75); outline-offset: -1px; } ' +
        '[data-ma-drop="1"] { outline: 2px dashed #3b82f6; outline-offset: -2px; } ' +
        '[data-ma-hidden="1"] { opacity: 0.4; }';
      doc.head.appendChild(base);
    }
    if (doc.body) {
      doc.body.className = "bg-background text-foreground antialiased";
    }
    doc.documentElement.dataset.theme = "light";
    syncIframeFonts(doc);
    setIframeDoc(doc);
  }, [syncIframeFonts]);

  useEffect(() => {
    const at = structure.indexOf("\n");
    applyStructure(iframeDoc, structure.slice(at + 1), at > 0 ? structure.slice(0, at) : null);
  }, [iframeDoc, structure]);

  useEffect(() => {
    if (iframeDoc) return;
    const raf = requestAnimationFrame(() => {
      const doc = iframeRef.current?.contentDocument;
      if (doc && doc.readyState === "complete" && doc.body) initIframe();
    });
    return () => cancelAnimationFrame(raf);
  }, [iframeDoc, initIframe]);

  useEffect(() => {
    if (iframeDoc) syncIframeFonts(iframeDoc);
  }, [iframeDoc, syncIframeFonts]);
  const projects = useProjectsStore((state) => state.projects);
  const selectedId = useStudioStore((state) => state.selectedNodeId);
  const select = useStudioStore((state) => state.selectNode);
  const openElement = useStudioStore((state) => state.openElement);
  const running = useStudioStore((state) => state.debugRunning);
  const scope = useMemo(() => {
    const base = new Map(previewScope(project, owner, projects));
    if (mode === "preview" && previewState) {
      const vars = [
        ...owner.inputs,
        ...owner.locals,
        ...project.elements.filter((entry) => entry.kind === "clientVariable" || entry.kind === "sessionVariable"),
      ];
      for (const v of vars) {
        if (previewState.has(v.id)) base.set(v.name, previewState.get(v.id));
      }
    }
    return base;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [project, owner, projects, mode, previewState, previewTick]);
  const selectedWidget = useMemo(() => (selectedId ? findWidget(owner.widgets, selectedId) : undefined), [owner.widgets, selectedId]);
  const hoveredWidget = useMemo(() => (hoveredId ? findWidget(owner.widgets, hoveredId) : undefined), [hoveredId, owner.widgets]);

  const ctx: Context = {
    project,
    projects,
    owner,
    selectedId,
    hoveredId,
    viewport,
    mode,
    editingTextId,
    canEditContent: true,
    portalContainer,
    select: (id) => {
      select(id);
      useStudioStore.getState().setTreePanel("widgets");
    },
    setHovered: setHoveredId,
    selectParent: onSelectParent,
    duplicate: onDuplicate,
    remove: onRemove,
    nudge: onNudge,
    selectRoot: onSelectRoot,
    startEditingText: onStartEditingText,
    changeText: onChangeText,
    finishEditingText: onFinishEditingText,
    insertAt: onInsertAt,
    place: onPlace,
    dropTarget,
    setDropTarget,
    run: (actionId, blockHandlers) => {
      if (mode === "preview" && onPreviewRunAction) {
        onPreviewRunAction(actionId, blockHandlers);
        return;
      }
      const action = project.elements.find((element) => element.kind === "clientAction" && element.id === actionId);
      if (action?.kind === "clientAction" && !running) void startRun(project, action);
    },
    open: (elementId, inputs) => {
      if (mode === "preview" && onPreviewNavigate && elementId) {
        onPreviewNavigate(elementId, inputs);
        return;
      }
      if (elementId) openElement(elementId);
    },
    changeInput: (variableExpr, value, inputType) => {
      if (mode === "preview" && onPreviewInputChange && variableExpr) {
        onPreviewInputChange(variableExpr, value, inputType);
      }
    },
  };
  const viewportSize = VIEWPORTS.find((entry) => entry.id === viewport)?.width ?? 1200;
  const rootStyles = styleForViewport(effectiveStyle(project, undefined, owner.style), viewport);
  const design = project.design;
  // The page is drawn in the Design System's colors, fonts and widths, set on the page so the studio around it keeps its own.
  const tokens = tokensOf(designSystemOf(project, projects)) ?? tokensOf(project);
  const fallbackVars = useMemo(
    () => ({
      ...Object.fromEntries(Object.entries(DEFAULT_COLORS).map(([name, value]) => [`--${name}`, value])),
      "--ds-radius": "0.5rem",
    }),
    [],
  );
  const page = useMemo<Record<string, string>>(() => ({ ...fallbackVars, ...pageVariables(tokens) }), [fallbackVars, tokens]);
  const isFrameless = frameless && mode === "preview";
  const canvasContent = (
    <div
      data-canvas={viewport}
      className="min-h-full w-full bg-white text-zinc-900"
      style={
        {
          minHeight: "100vh",
          "--ma-content-width": design?.contentWidth ?? "720px",
          "--ma-wide-width": design?.wideWidth ?? "1200px",
          ...page,
          ...(tokens ? { fontFamily: tokens.fonts.sans, backgroundColor: page["--background"], color: page["--foreground"] } : {}),
        } as CSSProperties
      }
      onMouseLeave={() => setHoveredId(null)}
      onDragOver={(event) => {
        if (mode === "edit" && isWidgetDrag(event.dataTransfer)) event.preventDefault();
      }}
      onDragLeave={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget as Node | null)) setDropTarget(null);
      }}
      onDrop={(event) => {
        if (mode !== "edit" || !isWidgetDrag(event.dataTransfer)) return;
        event.preventDefault();
        setDropTarget(null);
        onPlace(event.dataTransfer, null, owner.widgets.length);
      }}
      onClick={(event) => {
        if (mode === "edit" && !(event.target as HTMLElement).closest("[data-widget]")) {
          onSelectRoot();
          onFinishEditingText();
        }
      }}
    >
      <div
        className={cn("min-h-full w-full", owner.widgets.length === 0 && "grid place-content-center")}
        style={{ width: rootStyles.width ?? "100%", maxWidth: rootStyles.maxWidth ?? "none", ...rootStyles }}
      >
        {owner.widgets.length === 0 ? (
          <div className="grid min-h-52 place-content-center gap-2 text-center">
            {mode === "edit" && (
              <Button type="button" variant="outline" onClick={() => onInsertAt(null, 0)}>
                <Plus /> Add block
              </Button>
            )}
          </div>
        ) : (
          <WidgetList widgets={owner.widgets} parentId={null} scope={scope} ctx={ctx} depth={0} bare />
        )}
      </div>
      <div ref={setPortalContainer} data-theme="light" style={page as CSSProperties} />
    </div>
  );

  const motionScript = project.motionScript?.trim() ?? "";
  const showMotion = motionOpen && Boolean(motionScript) && iframeDoc !== null;
  return (
    <div
      ref={canvasRef}
      className={cn(
        "relative flex min-h-0 flex-1 flex-col overflow-auto",
        isFrameless ? "min-h-screen w-full bg-background" : "bg-zinc-100/80 dark:bg-zinc-900/60",
        mode === "edit" && "p-6",
      )}
    >
      {motionScript && !showMotion && (
        <Button type="button" size="sm" variant="outline" className="absolute top-2 right-2 z-10 bg-background" onClick={() => setMotionOpen(true)}>
          Motion
        </Button>
      )}
      {showMotion && iframeDoc && <MotionFrame doc={iframeDoc} script={motionScript} onClose={() => setMotionOpen(false)} />}
      <iframe
        ref={iframeRef}
        title={`${owner.name} canvas`}
        src="about:blank"
        onLoad={initIframe}
        className={cn(
          "block min-h-full flex-1 border-0 bg-white",
          isFrameless ? "w-full" : "mx-auto",
          showMotion && "hidden",
          mode === "edit" && "rounded-lg border border-zinc-200/90 shadow-xs dark:border-zinc-800",
        )}
        style={{
          width: isFrameless ? "100%" : `${viewportSize}px`,
          maxWidth: isFrameless ? "none" : "100%",
        }}
      />
      {iframeDoc?.body ? createPortal(canvasContent, iframeDoc.body) : null}
      {mode === "edit" && !showMotion && (
        <SelectionOverlay
          canvasRef={canvasRef}
          iframeRef={iframeRef}
          iframeDoc={iframeDoc}
          owner={owner}
          selectedWidget={selectedWidget}
          hoveredWidget={hoveredWidget}
          dropTarget={dropTarget}
          onSelectParent={onSelectParent}
          onNudge={onNudge}
          onInsertAt={onInsertAt}
          onDuplicate={onDuplicate}
          onRemove={onRemove}
          onOpenBlock={(blockId) => openElement(blockId)}
        />
      )}
    </div>
  );
}
