import {  useCallback, useEffect, useMemo, useRef, useState,  type CSSProperties } from "react";
import { createPortal } from "react-dom";
import { ArrowDown, ArrowUp, ChevronUp, Copy, EllipsisVertical, Plus, SquareArrowOutUpRight, Trash2 } from "lucide-react";
import { assetPreviewUrl } from "@/adapters/assets-api";
import { Button } from "@/components/ui/button";
import { IconThemeProvider } from "@/components/DesignSystemIcon";
import { normalizeIconLibrary, normalizeIconWeight } from "@/domain/icon-libraries";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import type { AssetElement,  UiElement, Viewport, Widget } from "@/domain/model";
import { DECLARATIVE_MOTION_CSS, DEFAULT_COLORS, DEFAULT_DARK_COLORS, DEFAULT_MICRO_INTERACTION_CSS, designSystemOf, pageVariables, safeStylePreset, structuralCss, tokensOf } from "@/domain/design-system";
import { inferThemePreset, loadPresetFont } from "@/domain/theme-presets";
import { WIDGET_DEFS, findWidget, ownerCodeClasses, widgetPath } from "@/domain/widgets";
import {   previewScope } from "@/domain/preview";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";
import { MotionFrame } from "./MotionFrame";
import { tailwindTheme } from "@/lib/tailwind-theme";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { SHADCN_INTERNAL_CLASSES } from "./shadcn/shadcn-utils";
import {  isWidgetDrag } from "./use-widget-actions";
import { useWidgetTailwind } from "./use-widget-tailwind";
import { effectiveStyle, styleForViewport, VIEWPORTS } from "@/domain/ui-styles";

import { WidgetList, type Context, type DropIndicator, type RectBox } from "./WidgetPreviewNodes";
import { useLocalPreviewRuntime } from "./use-preview-runner";


/**
 * Floating Figma/WordPress-style selection chrome rendered in an overlay above the canvas
 * so it never shifts or breaks CSS Grid / Flexbox layout inside the page.
 */
function SelectionOverlay({
  canvasRef,
  iframeRef,
  iframeDoc,
  owner,
  zoom,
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
  zoom: number;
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
      const scale = iframe.offsetWidth > 0 ? ir.width / iframe.offsetWidth : 1;
      return {
        top: ir.top - cr.top + er.top * scale + container.scrollTop,
        left: ir.left - cr.left + er.left * scale + container.scrollLeft,
        width: er.width * scale,
        height: er.height * scale,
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
    let raf = requestAnimationFrame(refresh);
    const scheduleRefresh = () => {
      cancelAnimationFrame(raf);
      raf = requestAnimationFrame(refresh);
    };
    const container = canvasRef.current;
    if (!container) return () => cancelAnimationFrame(raf);
    const ro = new ResizeObserver(scheduleRefresh);
    ro.observe(container);
    if (iframeDoc?.body) ro.observe(iframeDoc.body);
    container.addEventListener("scroll", refresh, { passive: true });
    const iframeWin = iframeDoc?.defaultView;
    iframeWin?.addEventListener("scroll", refresh, { passive: true });
    iframeWin?.addEventListener("resize", scheduleRefresh);
    window.addEventListener("resize", scheduleRefresh);
    return () => {
      cancelAnimationFrame(raf);
      ro.disconnect();
      container.removeEventListener("scroll", refresh);
      iframeWin?.removeEventListener("scroll", refresh);
      iframeWin?.removeEventListener("resize", scheduleRefresh);
      window.removeEventListener("resize", scheduleRefresh);
    };
  }, [canvasRef, iframeDoc, owner, refresh, zoom]);

  const placeToolbarBelow = selectedRect ? selectedRect.top < 40 : false;
  const insertParentId = selectedWidget && WIDGET_DEFS[selectedWidget.type].container ? selectedWidget.id : null;
  const insertIndex = selectedWidget && WIDGET_DEFS[selectedWidget.type].container ? selectedWidget.children.length : owner.widgets.length;

  const dropTargetWidget = dropTarget ? findWidget(owner.widgets, dropTarget.widgetId) : undefined;

  return (
    <div className="pointer-events-none absolute inset-0 z-20 overflow-hidden">
      {dropRect && dropTarget && (
        dropTarget.position === "inside" ? (
          <div
            style={{ top: dropRect.top, left: dropRect.left, width: dropRect.width, height: dropRect.height }}
            className="absolute rounded border-2 border-dashed border-[#10b981] bg-[#10b981]/10"
          >
            <span className="absolute -top-5 left-0 rounded bg-[#10b981] px-1.5 py-0.5 text-[10px] font-semibold text-[#020202] shadow-xs">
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
            className="absolute h-0.5 bg-[#10b981] shadow-xs"
          >
            <span className="absolute -top-1 -left-1 size-2 rounded-full bg-[#10b981]" />
            <span className="absolute -top-1 -right-1 size-2 rounded-full bg-[#10b981]" />
          </div>
        )
      )}
      {hoveredRect && hoveredWidget && (
        <div
          style={{ top: hoveredRect.top, left: hoveredRect.left, width: hoveredRect.width, height: hoveredRect.height }}
          className="absolute border border-[#10b981]/75"
        >
          <span className="absolute -top-5 left-0 rounded bg-[#10b981]/90 px-1.5 py-0.5 text-[10px] font-medium text-[#020202] shadow-xs">
            {hoveredWidget.name}
          </span>
        </div>
      )}
      {selectedRect && selectedWidget && (
        <>
          <div
            style={{
              top: selectedRect.top,
              left: selectedRect.left,
              width: selectedRect.width,
              height: selectedRect.height,
            }}
            className="absolute border-[1.5px] border-[#10b981]"
          >
            <span className="absolute -top-[3px] -left-[3px] size-1.5 border border-[#10b981] bg-background" />
            <span className="absolute -top-[3px] -right-[3px] size-1.5 border border-[#10b981] bg-background" />
            <span className="absolute -bottom-[3px] -left-[3px] size-1.5 border border-[#10b981] bg-background" />
            <span className="absolute -right-[3px] -bottom-[3px] size-1.5 border border-[#10b981] bg-background" />
          </div>
          <div
            role="toolbar"
            aria-label={`${selectedWidget.name} toolbar`}
            style={{
              top: placeToolbarBelow ? selectedRect.top + selectedRect.height + 6 : Math.max(6, selectedRect.top - 30),
              left: Math.max(8, selectedRect.left),
            }}
            className="pointer-events-auto absolute flex items-center gap-0.5 rounded-md border border-[#10b981]/40 bg-card/95 pr-1 shadow-md backdrop-blur-xs"
            onClick={(event) => event.stopPropagation()}
          >
            <span className="max-w-36 truncate rounded-l-[5px] bg-[#10b981] px-2 py-0.5 text-[11px] font-semibold text-[#020202]">
              {selectedWidget.name}
            </span>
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
        </>
      )}
    </div>
  );
}

/**
 * What a screen or block looks like, drawn from its widgets with the values everything starts with. Click a widget to
 * select it. A button runs the Client Action it points to, in the Debugger, and a link opens the screen it points to.
 */
/** Gives the preview page the Design System's structural rules (borders, shadows, blur, density) and its style name. */
function syncIframeTheme(doc: Document | null, colorMode: "light" | "dark"): void {
  if (!doc) return;
  doc.documentElement.dataset.theme = colorMode;
  doc.documentElement.classList.toggle("dark", colorMode === "dark");
}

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
  fluid = false,
  colorMode = "light",
  canvasWidth,
  zoom = 100,
  macroMode = false,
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
  fluid?: boolean;
  colorMode?: "light" | "dark";
  canvasWidth?: number;
  zoom?: number;
  macroMode?: boolean;
  onPreviewInputChange?: (variableExpr: string, value: string, inputType?: string) => void;
  onPreviewNavigate?: (screenId: string, inputs?: Record<string, unknown>) => void;
  onPreviewRunAction?: (actionId: string | undefined, blockHandlers?: Record<string, string>, inputs?: Record<string, unknown>) => void;
}) {
  const canvasRef = useRef<HTMLDivElement | null>(null);
  const iframeRef = useRef<HTMLIFrameElement | null>(null);
  const structure = useProjectsStore((state) => {
    const found = tokensOf(designSystemOf(project, state.projects)) ?? tokensOf(project);
    return `${safeStylePreset(found?.stylePreset) ?? ""}\n${DECLARATIVE_MOTION_CSS}\n${DEFAULT_MICRO_INTERACTION_CSS}\n${structuralCss(found)}`;
  });
  const [iframeDoc, setIframeDoc] = useState<Document | null>(null);
  const [portalContainer, setPortalContainer] = useState<HTMLDivElement | null>(null);
  const [dropTarget, setDropTarget] = useState<DropIndicator | null>(null);
  const [dismissedKey, setDismissedKey] = useState("");
  const [motionReadyKey, setMotionReadyKey] = useState("");
  const [previewToast, setPreviewToast] = useState<string | null>(null);
  const toastTimerRef = useRef<number | null>(null);
  const [hoveredId, setHoveredId] = useState<string | null>(null);

  const showPreviewToast = useCallback((message: string) => {
    setPreviewToast(message);
    if (toastTimerRef.current !== null) window.clearTimeout(toastTimerRef.current);
    toastTimerRef.current = window.setTimeout(() => setPreviewToast(null), 2800);
  }, []);

  const motionScript = project.motionScript?.trim() ?? "";
  const currentMotionKey = mode === "preview" && motionScript && iframeDoc ? `${owner.id}:${motionScript.length}` : "";
  const motionReady = Boolean(currentMotionKey) && motionReadyKey === currentMotionKey;
  const motionDismissed = Boolean(currentMotionKey) && dismissedKey === currentMotionKey;

  useEffect(() => {
    if (!currentMotionKey) return;
    const timer = window.setTimeout(() => setMotionReadyKey(currentMotionKey), 250);
    return () => window.clearTimeout(timer);
  }, [currentMotionKey]);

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
        "@layer theme, base, components, utilities; " +
        "@layer base { " +
        "*, ::before, ::after { box-sizing: border-box; border-width: 0; border-style: solid; border-color: var(--border, currentColor); } " +
        "button, input, select, textarea { font: inherit; color: inherit; } " +
        "button { background: transparent; padding: 0; cursor: pointer; } " +
        "html, body { margin: 0; padding: 0; min-height: 100%; } " +
        "} " +
        "*::-webkit-scrollbar { width: 8px; height: 8px; } " +
        "*::-webkit-scrollbar-thumb { border-radius: 9999px; border: 2px solid transparent; background-clip: content-box; background-color: #e4e4e7; } " +
        "*::-webkit-scrollbar-thumb:hover { background-color: rgba(113, 113, 122, 0.5); } " +
        "*::-webkit-scrollbar-track, *::-webkit-scrollbar-corner { background: transparent; } " +
        "*::-webkit-scrollbar-button { display: none; } " +
        "@supports not selector(::-webkit-scrollbar) { * { scrollbar-width: thin; scrollbar-color: #e4e4e7 transparent; } } " +
        '[data-ma-edit="1"] { cursor: pointer; transition: outline-color 100ms; } ' +
        '[data-ma-selected="1"] { outline: 1.5px solid #10b981; outline-offset: -1.5px; } ' +
        '[data-ma-hovered="1"] { outline: 1px solid rgba(16, 185, 129, 0.7); outline-offset: -1px; } ' +
        '[data-ma-drop="1"] { outline: 2px dashed #10b981; outline-offset: -2px; } ' +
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
    if (!iframeDoc) return;
    const nodes = Array.from(iframeDoc.querySelectorAll<HTMLElement>("[data-motion]"));
    if (nodes.length === 0) return;
    if (mode !== "preview") {
      for (const el of nodes) delete el.dataset.motionState;
      return;
    }
    const win = iframeDoc.defaultView ?? window;
    const reduced = win.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false;
    const ObserverCtor = (win as Window & { IntersectionObserver?: typeof IntersectionObserver }).IntersectionObserver ?? IntersectionObserver;
    if (reduced || typeof ObserverCtor !== "function") {
      for (const el of nodes) el.dataset.motionState = "visible";
      return;
    }
    const vh = win.innerHeight || 900;
    const pending: HTMLElement[] = [];
    for (const el of nodes) {
      if (el.getBoundingClientRect().top < vh * 1.05) {
        el.dataset.motionState = "visible";
      } else {
        el.dataset.motionState = "pending";
        pending.push(el);
      }
    }
    if (pending.length === 0) return;
    const observer = new ObserverCtor(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            (entry.target as HTMLElement).dataset.motionState = "visible";
            observer.unobserve(entry.target);
          }
        }
      },
      { threshold: 0.08, rootMargin: "0px 0px -40px 0px" },
    );
    for (const el of pending) observer.observe(el);
    return () => observer.disconnect();
  }, [iframeDoc, mode, owner.id, owner.widgets]);

  useEffect(() => {
    syncIframeTheme(iframeDoc, colorMode);
  }, [iframeDoc, colorMode]);

  useEffect(() => {
    if (iframeDoc) syncIframeFonts(iframeDoc);
  }, [iframeDoc, syncIframeFonts]);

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
  const localRuntime = useLocalPreviewRuntime(
    project,
    owner,
    projects,
    mode === "preview" && !onPreviewRunAction,
    showPreviewToast,
    openElement,
  );
  const activePreviewState = previewState ?? localRuntime.state;
  const activePreviewTick = previewState ? previewTick : localRuntime.tick;
  const scope = useMemo(() => {
    const base = new Map(previewScope(project, owner, projects));
    if (mode === "preview" && activePreviewState) {
      const vars = [
        ...owner.inputs,
        ...owner.locals,
        ...project.elements.filter((entry) => entry.kind === "clientVariable" || entry.kind === "sessionVariable"),
      ];
      for (const v of vars) {
        if (activePreviewState.has(v.id)) base.set(v.name, activePreviewState.get(v.id));
      }
    }
    return base;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [project, owner, projects, mode, activePreviewState, activePreviewTick]);
  const selectedWidget = useMemo(() => (selectedId ? findWidget(owner.widgets, selectedId) : undefined), [owner.widgets, selectedId]);
  const hoveredWidget = useMemo(() => (hoveredId ? findWidget(owner.widgets, hoveredId) : undefined), [hoveredId, owner.widgets]);

  const resolveTargetId = useCallback(
    (id: string): string => (macroMode ? (widgetPath(owner.widgets, id)[0]?.id ?? id) : id),
    [macroMode, owner.widgets],
  );

  const ctx: Context = {
    project,
    projects,
    owner,
    selectedId,
    hoveredId,
    viewport,
    mode,
    editingTextId: macroMode ? null : editingTextId,
    canEditContent: true,
    portalContainer,
    select: (id) => {
      select(resolveTargetId(id));
      useStudioStore.getState().setTreePanel("widgets");
    },
    setHovered: (id) => setHoveredId(id ? resolveTargetId(id) : null),
    selectParent: onSelectParent,
    duplicate: onDuplicate,
    remove: onRemove,
    nudge: onNudge,
    selectRoot: onSelectRoot,
    startEditingText: macroMode ? () => {} : onStartEditingText,
    changeText: onChangeText,
    finishEditingText: onFinishEditingText,
    insertAt: onInsertAt,
    place: onPlace,
    dropTarget,
    setDropTarget,
    run: (actionId, blockHandlers, inputs) => {
      if (mode !== "preview") return;
      if (onPreviewRunAction) {
        onPreviewRunAction(actionId, blockHandlers, inputs);
        return;
      }
      void localRuntime.runAction(actionId, blockHandlers, inputs);
    },
    notify: showPreviewToast,
    toggleTheme: () => {
      if (mode === "preview") {
        setPreviewColorModeOverride((prev) => ((prev ?? colorMode) === "dark" ? "light" : "dark"));
      }
    },
    open: (elementId, inputs) => {
      if (mode === "preview" && onPreviewNavigate && elementId) {
        onPreviewNavigate(elementId, inputs);
        return;
      }
      if (elementId) openElement(elementId);
    },
    changeInput: (variableExpr, value, inputType) => {
      if (mode !== "preview") return;
      if (onPreviewInputChange && variableExpr) {
        onPreviewInputChange(variableExpr, value, inputType);
        return;
      }
      if (variableExpr) localRuntime.changeInput(variableExpr, value, inputType);
    },
  };
  const viewportSize = canvasWidth ?? VIEWPORTS.find((entry) => entry.id === viewport)?.width ?? 1200;
  const scale = zoom / 100;
  const rootStyles = styleForViewport(effectiveStyle(project, undefined, owner.style), viewport);
  const design = project.design;
  // The page is drawn in the Design System's colors, fonts and widths, set on the page so the studio around it keeps its own.
  const tokens = tokensOf(designSystemOf(project, projects)) ?? tokensOf(project);
  const presetFontId = tokens ? inferThemePreset(tokens).font : null;
  const [previewColorModeOverride, setPreviewColorModeOverride] = useState<"light" | "dark" | null>(null);
  useEffect(() => {
    setPreviewColorModeOverride(null);
  }, [colorMode, mode]);
  const effectiveColorMode = mode === "preview" && previewColorModeOverride ? previewColorModeOverride : colorMode;
  useEffect(() => {
    if (presetFontId) loadPresetFont(presetFontId, iframeDoc);
  }, [presetFontId, iframeDoc]);
  useEffect(() => {
    iframeRef.current?.contentDocument?.documentElement.setAttribute("data-theme", effectiveColorMode);
  }, [iframeDoc, effectiveColorMode]);
  const fallbackVars = useMemo(() => {
    const palette = effectiveColorMode === "dark" ? DEFAULT_DARK_COLORS : DEFAULT_COLORS;
    return {
      ...Object.fromEntries(Object.entries(palette).map(([name, value]) => [`--${name}`, value])),
      "--ds-radius": "0.5rem",
    };
  }, [effectiveColorMode]);
  const page = useMemo<Record<string, string>>(() => ({ ...fallbackVars, ...pageVariables(tokens, effectiveColorMode) }), [fallbackVars, tokens, effectiveColorMode]);
  const isFrameless = frameless && mode === "preview";
  const isFluid = fluid && mode === "preview";
  const canvasContent = (
    <div
      data-canvas={viewport}
      className={cn("min-h-full w-full bg-white text-zinc-900", effectiveColorMode === "dark" && "dark")}
      style={
        {
          minHeight: isFluid ? "100%" : "100vh",
          height: isFluid ? "100%" : undefined,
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
          <IconThemeProvider library={normalizeIconLibrary(tokens?.iconLibrary)} weight={normalizeIconWeight(tokens?.iconWeight)}>
            <WidgetList widgets={owner.widgets} parentId={null} scope={scope} ctx={ctx} depth={0} bare />
          </IconThemeProvider>
        )}
      </div>
      <div ref={setPortalContainer} data-theme={colorMode} style={page as CSSProperties} />
    </div>
  );

  const motionAssetsMeta = useMemo(
    () =>
      project.elements
        .filter((el): el is AssetElement => el.kind === "asset")
        .map((asset) => ({ url: assetPreviewUrl(project.id, asset), name: asset.name, fileName: asset.fileName }))
        .filter((entry) => Boolean(entry.url)),
    [project.elements, project.id],
  );
  const showMotion = mode === "preview" && Boolean(motionScript) && iframeDoc !== null && motionReady && !motionDismissed;
  return (
    <div
      ref={canvasRef}
      className={cn(
        "relative flex min-h-0 flex-1 flex-col",
        isFluid ? "h-full w-full overflow-hidden" : "overflow-auto",
        isFrameless ? "h-full w-full bg-background" : "bg-background",
        mode === "edit" && !isFrameless && "workspace-dot-grid p-8",
        mode === "edit" && isFrameless && "p-8",
      )}
    >
      {mode === "preview" && motionScript && motionDismissed && !isFrameless && (
        <Button type="button" size="sm" variant="outline" className="absolute top-2 right-2 z-10 bg-background" onClick={() => setDismissedKey("")}>
          Motion
        </Button>
      )}
      {showMotion && iframeDoc && <MotionFrame doc={iframeDoc} script={motionScript} assetsMeta={motionAssetsMeta} frameless={isFrameless} onAction={(actionId) => ctx.run(actionId)} onClose={() => setDismissedKey(currentMotionKey)} />}
      {mode === "preview" && previewToast && (
        <div
          role="status"
          className="pointer-events-none fixed right-4 bottom-4 z-50 max-w-sm rounded-lg border border-border bg-card px-4 py-2.5 text-xs font-medium text-foreground shadow-md"
        >
          {previewToast}
        </div>
      )}
      <div
        className={cn(
          "relative flex-1 overflow-hidden",
          isFluid ? "h-full w-full" : isFrameless ? "h-full w-full" : "mx-auto min-h-full",
          showMotion && "hidden",
        )}
        style={{
          width: isFluid || isFrameless ? "100%" : `${Math.floor(viewportSize * scale)}px`,
        }}
      >
        <iframe
          ref={iframeRef}
          title={`${owner.name} canvas`}
          src="about:blank"
          onLoad={initIframe}
          className={cn(
            "block border-0 bg-white",
            mode === "edit" && "rounded-lg border border-border shadow-lg",
          )}
          style={{
            width: isFluid || isFrameless ? "100%" : `${viewportSize}px`,
            height: isFluid || isFrameless ? "100%" : scale !== 1 ? `${(100 / scale).toFixed(3)}%` : "100%",
            minHeight: isFluid || isFrameless ? "100%" : scale !== 1 ? `${(100 / scale).toFixed(3)}%` : "100%",
            ...(scale !== 1 ? { transform: `scale(${scale})`, transformOrigin: "top left" } : {}),
          }}
        />
      </div>
      {iframeDoc?.body ? createPortal(canvasContent, iframeDoc.body) : null}
      {mode === "edit" && !showMotion && (
        <SelectionOverlay
          canvasRef={canvasRef}
          iframeRef={iframeRef}
          iframeDoc={iframeDoc}
          owner={owner}
          zoom={zoom}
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
