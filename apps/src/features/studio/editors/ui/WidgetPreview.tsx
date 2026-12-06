import { createElement, useCallback, useEffect, useMemo, useRef, useState, type ComponentType, type CSSProperties, type DragEvent, type MouseEvent, type ReactNode } from "react";
import { createPortal } from "react-dom";
import * as LucideIcons from "lucide-react";
import { ArrowDown, ArrowUp, ChevronUp, Copy, EllipsisVertical, Plus, SquareArrowOutUpRight, Trash2 } from "lucide-react";
import { assetPreviewUrl } from "@/adapters/assets-api";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import type { AssetElement, BlockElement, UiElement, Viewport, Widget } from "@/domain/model";
import type { Scope } from "@/domain/expression";
import { evaluate } from "@/domain/expression";
import { designSystemOf, pageVariables, tokensOf } from "@/domain/design-system";
import { WIDGET_DEFS, classesOf, findWidget, instanceHandler, instanceInput, ownerCodeClasses, propsOf } from "@/domain/widgets";
import { isShown, listRows, previewScope, showValue, withItem } from "@/domain/preview";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";
import { tailwindTheme } from "@/lib/tailwind-theme";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { startRun } from "../../debug";
import { WIDGET_MOVE_TYPE, isWidgetDrag } from "./use-widget-actions";
import { useWidgetTailwind } from "./use-widget-tailwind";
import { effectiveStyle, styleForViewport, VIEWPORTS } from "@/domain/ui-styles";

/** A block inside a block inside a block, no deeper: a block that holds itself is a mistake flagged elsewhere, not a loop here. */
const MAX_DEPTH = 6;

function toggleDocumentTheme(): void {
  const root = document.documentElement;
  const next = root.getAttribute("data-theme") === "dark" ? "light" : "dark";
  root.setAttribute("data-theme", next);
  try {
    localStorage.setItem("theme", next);
  } catch {
    // Ignore storage errors in preview.
  }
}

const TEXT_STYLE: Record<string, string> = {
  body: "text-sm",
  heading: "text-lg font-semibold",
  muted: "text-sm text-muted-foreground",
};

/** Only an address that is safe to put in an image: https, a data image, or one on this site. */
const safeImage = (value: string): boolean => /^(https:\/\/|data:image\/|\/)/i.test(value.trim());

type LucideComp = ComponentType<{ className?: string; "aria-hidden"?: boolean }>;
const LUCIDE_REGISTRY = LucideIcons as unknown as Record<string, LucideComp | undefined>;

function resolveLucideIcon(name: string | undefined): LucideComp {
  const pascal = (name ?? "")
    .trim()
    .split(/[^a-zA-Z0-9]+/)
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join("");
  return (pascal && LUCIDE_REGISTRY[pascal]) || LucideIcons.Circle;
}

function LucideIconView({ name, className, ...rest }: { name?: string; className?: string } & Record<string, unknown>) {
  return createElement(resolveLucideIcon(name), { ...rest, className, "aria-hidden": true });
}

interface RectBox {
  top: number;
  left: number;
  width: number;
  height: number;
}

interface Context {
  project: Project;
  projects: readonly Project[];
  owner: UiElement;
  selectedId: string | null;
  hoveredId: string | null;
  viewport: Viewport;
  mode: "edit" | "preview";
  editingTextId: string | null;
  canEditContent: boolean;
  select: (id: string) => void;
  setHovered: (id: string | null) => void;
  selectParent: (id: string) => void;
  duplicate: (id: string) => void;
  remove: (id: string) => void;
  nudge: (id: string, by: -1 | 1) => void;
  selectRoot: () => void;
  startEditingText: (id: string) => void;
  changeText: (id: string, text: string) => void;
  finishEditingText: () => void;
  insertAt: (parentId: string | null, index: number) => void;
  /** A widget dragged from the Toolbox and dropped here, and the widget it is being dropped on. */
  place: (data: DataTransfer, parentId: string | null, index: number) => void;
  dropTarget: string | null;
  setDropTarget: (id: string | null) => void;
  run: (actionId: string | undefined, blockHandlers?: Record<string, string>) => void;
  open: (elementId: string | undefined, inputs?: Record<string, unknown>) => void;
  changeInput: (variableExpr: string | undefined, value: string, inputType?: string) => void;
  blockHandlers?: Record<string, string>;
}

/**
 * Interactive edit-mode props applied directly to a widget's own root DOM element (zero wrapper divs),
 * so CSS Grid/Flexbox parents keep 100% identical geometry between Edit and Preview modes.
 */
function editAttrs(widget: Widget, parentId: string | null, index: number, ctx: Context, shown: boolean) {
  if (ctx.mode !== "edit" || !ctx.canEditContent) return {};
  const isSelected = ctx.selectedId === widget.id;
  const isHovered = ctx.hoveredId === widget.id && !isSelected;
  const isDrop = ctx.dropTarget === widget.id;
  return {
    "data-widget": widget.type,
    "data-widget-id": widget.id,
    "data-ma-edit": "1",
    ...(isSelected ? { "data-ma-selected": "1" } : {}),
    ...(isHovered ? { "data-ma-hovered": "1" } : {}),
    ...(isDrop ? { "data-ma-drop": "1" } : {}),
    ...(!shown ? { "data-ma-hidden": "1" } : {}),
    draggable: ctx.editingTextId !== widget.id,
    title: shown ? undefined : "Hidden when the page runs: its Visible expression is false.",
    onDragStart: (event: DragEvent) => {
      event.stopPropagation();
      event.dataTransfer.setData(WIDGET_MOVE_TYPE, widget.id);
      event.dataTransfer.effectAllowed = "move";
    },
    onDragOver: (event: DragEvent) => {
      if (!isWidgetDrag(event.dataTransfer)) return;
      event.preventDefault();
      event.stopPropagation();
      ctx.setDropTarget(widget.id);
    },
    onDrop: (event: DragEvent) => {
      if (!isWidgetDrag(event.dataTransfer)) return;
      event.preventDefault();
      event.stopPropagation();
      ctx.setDropTarget(null);
      if (WIDGET_DEFS[widget.type].container) ctx.place(event.dataTransfer, widget.id, widget.children.length);
      else ctx.place(event.dataTransfer, parentId, index + 1);
    },
    onMouseEnter: (event: MouseEvent) => {
      event.stopPropagation();
      ctx.setHovered(widget.id);
    },
    onMouseLeave: (event: MouseEvent) => {
      event.stopPropagation();
      if (ctx.hoveredId === widget.id) ctx.setHovered(null);
    },
    onClick: (event: MouseEvent) => {
      event.stopPropagation();
      if (ctx.editingTextId && ctx.editingTextId !== widget.id) ctx.finishEditingText();
      ctx.select(widget.id);
    },
  };
}

function Value({ expression, scope, className, style }: { expression: string; scope: Scope; className?: string; style?: CSSProperties }) {
  const shown = showValue(expression, scope);
  return <span className={cn(className, shown.failed && "text-destructive")} style={style}>{shown.text}</span>;
}

function InlineTextEditor({ widget, ctx }: { widget: Widget; ctx: Context }) {
  const [initialText] = useState(propsOf(widget, ctx.project.elements).text ?? "");
  const [text, setText] = useState(initialText);
  const style = TEXT_STYLE[propsOf(widget, ctx.project.elements).style] ?? TEXT_STYLE.body;
  return (
    <textarea
      autoFocus
      aria-label={`Edit ${widget.name} text`}
      rows={Math.max(2, text.split("\n").length)}
      value={text}
      onClick={(event) => event.stopPropagation()}
      onChange={(event) => {
        setText(event.target.value);
        ctx.changeText(widget.id, event.target.value);
      }}
      onBlur={ctx.finishEditingText}
      onKeyDown={(event) => {
        if (event.key === "Escape") {
          event.preventDefault();
          event.stopPropagation();
          ctx.changeText(widget.id, initialText);
          ctx.finishEditingText();
        } else if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) {
          event.preventDefault();
          event.currentTarget.blur();
        }
      }}
      className={cn("w-full resize-y rounded-sm border border-blue-500/60 bg-background px-1.5 py-0.5 outline-none focus-visible:ring-2 focus-visible:ring-blue-500", style)}
    />
  );
}

function WidgetList({
  widgets,
  parentId,
  scope,
  ctx,
  depth,
  gap = "16px",
  bare = false,
}: {
  widgets: Widget[];
  parentId: string | null;
  scope: Scope;
  ctx: Context;
  depth: number;
  gap?: string;
  bare?: boolean;
}) {
  if (bare) {
    return (
      <>
        {widgets.map((widget, index) => (
          <Node key={widget.id} widget={widget} parentId={parentId} index={index} scope={scope} ctx={ctx} depth={depth} />
        ))}
      </>
    );
  }
  if (widgets.length === 0) {
    return ctx.mode === "edit" && ctx.canEditContent ? (
      <div className="flex min-h-24 items-center justify-center rounded-lg border border-dashed border-zinc-300 p-4">
        <Button type="button" variant="outline" size="sm" aria-label="Add first block" onClick={() => ctx.insertAt(parentId, 0)}>
          <Plus className="size-3.5" /> Add block
        </Button>
      </div>
    ) : (
      <Empty>No blocks yet</Empty>
    );
  }
  return (
    <div className="grid" style={{ gap }}>
      {widgets.map((widget, index) => (
        <Node key={widget.id} widget={widget} parentId={parentId} index={index} scope={scope} ctx={ctx} depth={depth} />
      ))}
    </div>
  );
}

function Node({
  widget,
  parentId,
  index,
  scope,
  ctx,
  depth,
}: {
  widget: Widget;
  parentId: string | null;
  index: number;
  scope: Scope;
  ctx: Context;
  depth: number;
}) {
  // A folder is only for the List View: it draws what it holds, with nothing of its own around it.
  if (widget.type === "folder") {
    if (widget.children.length === 0 && ctx.mode === "preview") return null;
    return <WidgetList widgets={widget.children} parentId={widget.id} scope={scope} ctx={ctx} depth={depth} bare />;
  }
  const shown = isShown(widget.props.visible, scope);
  if (!shown && ctx.mode === "preview") return null;

  const p = propsOf(widget, ctx.project.elements);
  const cls = classesOf(widget, ctx.project, tailwindTheme);
  const domEditProps = editAttrs(widget, parentId, index, ctx, shown);
  const fullCls = cls;
  const children = (inner: Scope = scope) => (
    <WidgetList widgets={widget.children} parentId={widget.id} scope={inner} ctx={ctx} depth={depth} bare />
  );

  switch (widget.type) {
    case "container":
      return (
        <div {...domEditProps} id={p.domId || undefined} className={fullCls}>
          {children()}
        </div>
      );
    case "form":
      return (
        <form
          {...domEditProps}
          className={fullCls}
          onSubmit={(event) => {
            event.preventDefault();
            if (ctx.mode === "preview") ctx.run(p.onSubmit, ctx.blockHandlers);
          }}
        >
          {children()}
        </form>
      );
    case "text":
      if (ctx.mode === "edit" && ctx.canEditContent && ctx.editingTextId === widget.id) {
        return <InlineTextEditor widget={widget} ctx={ctx} />;
      }
      return (
        <p
          {...domEditProps}
          className={fullCls}
          onDoubleClick={(event) => {
            if (ctx.mode === "edit" && ctx.canEditContent) {
              event.stopPropagation();
              ctx.startEditingText(widget.id);
            }
          }}
        >
          {p.text}
        </p>
      );
    case "expression":
      return p.value ? (
        <span {...domEditProps} className={fullCls}>
          <Value expression={p.value} scope={scope} />
        </span>
      ) : (
        <div {...domEditProps} className="rounded-md border border-dashed px-3 py-2 text-xs text-muted-foreground">
          Expression
        </div>
      );
    case "image": {
      const asset = p.asset ? ctx.project.elements.find((entry) => entry.kind === "asset" && entry.id === p.asset) : undefined;
      const assetUrl = asset?.kind === "asset" ? assetPreviewUrl(ctx.project.id, asset) : "";
      if (assetUrl && safeImage(assetUrl)) {
        return <img {...domEditProps} src={assetUrl} alt={p.alt ?? ""} className={fullCls} />;
      }
      const src = showValue(p.src ?? "", scope);
      return src.text && !src.failed && safeImage(src.text) ? (
        <img {...domEditProps} src={src.text} alt={p.alt ?? ""} className={fullCls} />
      ) : (
        <div {...domEditProps} className="rounded-md border border-dashed px-3 py-2 text-xs text-muted-foreground">
          {src.text && !src.failed ? "Image (only https and data images are drawn)" : "Image"}
        </div>
      );
    }
    case "icon":
      return <LucideIconView {...domEditProps} name={p.name} className={cls || "size-4 shrink-0"} />;
    case "dialog": {
      if (ctx.mode === "edit") {
        return (
          <div {...domEditProps} className={cn("rounded-lg border border-dashed border-blue-400/70 bg-background/80 p-3", fullCls)}>
            <div className="mb-2 flex items-center justify-between text-xs font-medium text-muted-foreground">
              <span>Dialog{p.title ? ` · ${p.title}` : ""}</span>
              <span className="font-mono text-[10px]">open: {p.open || "False"}</span>
            </div>
            {children()}
          </div>
        );
      }
      let isOpen = false;
      if (p.open?.trim()) {
        try {
          isOpen = Boolean(evaluate(p.open, scope));
        } catch {
          isOpen = false;
        }
      }
      if (!isOpen) return null;
      return (
        <div
          role="dialog"
          aria-modal="true"
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
          onClick={(event) => {
            if (event.target === event.currentTarget && p.onClose) ctx.run(p.onClose, ctx.blockHandlers);
          }}
        >
          <div className={cls || "relative w-full max-w-lg rounded-xl border bg-background p-6 shadow-xl"}>
            {(p.title || p.onClose) && (
              <div className="mb-3 flex items-center justify-between gap-2">
                {p.title ? <h2 className="text-base font-semibold">{p.title}</h2> : <span />}
                {p.onClose && (
                  <button
                    type="button"
                    aria-label="Close dialog"
                    onClick={() => ctx.run(p.onClose, ctx.blockHandlers)}
                    className="rounded p-1 text-sm opacity-70 hover:opacity-100"
                  >
                    ×
                  </button>
                )}
              </div>
            )}
            {children()}
          </div>
        </div>
      );
    }
    case "button":
      return (
        <button
          {...domEditProps}
          type="button"
          className={fullCls}
          aria-pressed={p.pressed?.trim() ? isShown(p.pressed, scope) : undefined}
          disabled={ctx.mode === "preview" && !isShown(p.enabled, scope)}
          onClick={(event) => {
            if (ctx.mode === "edit" && ctx.canEditContent) {
              if ("onClick" in domEditProps && typeof domEditProps.onClick === "function") domEditProps.onClick(event);
              return;
            }
            event.stopPropagation();
            ctx.run(p.onClick, ctx.blockHandlers);
          }}
        >
          {widget.children.length > 0 ? children() : p.label}
        </button>
      );
    case "link":
      return (
        <button
          {...domEditProps}
          type="button"
          className={widget.children.length > 0 ? `${fullCls} text-left` : fullCls}
          onClick={(event) => {
            if (ctx.mode === "edit" && ctx.canEditContent) {
              if ("onClick" in domEditProps && typeof domEditProps.onClick === "function") domEditProps.onClick(event);
              return;
            }
            event.stopPropagation();
            if (p.href?.trim().startsWith("#")) {
              document.getElementById(p.href.trim().slice(1))?.scrollIntoView({ behavior: "smooth" });
              return;
            }
            if (p.themeToggle === "true") {
              toggleDocumentTheme();
              if (!p.screenId) return;
            }
            const targetScreen = ctx.project.elements.find((entry) => entry.kind === "screen" && entry.id === p.screenId);
            const passedInputs: Record<string, unknown> = {};
            if (targetScreen?.kind === "screen") {
              for (const input of targetScreen.inputs) {
                const expr = (p[instanceInput(input)] ?? "").trim();
                if (!expr) continue;
                try {
                  passedInputs[input.name] = evaluate(expr, scope);
                } catch {
                  // Ignore unevaluated link param in preview.
                }
              }
            }
            ctx.open(p.screenId, passedInputs);
          }}
        >
          {widget.children.length > 0 ? children() : p.label}
        </button>
      );
    case "input": {
      const val = showValue(p.variable ?? "", scope).text;
      if (p.inputType === "textarea") {
        return (
          <textarea
            {...domEditProps}
            readOnly={ctx.mode !== "preview"}
            tabIndex={ctx.mode === "preview" ? 0 : -1}
            rows={p.rows ? Number(p.rows) || undefined : undefined}
            placeholder={p.placeholder}
            value={val}
            onChange={(event) => {
              if (ctx.mode === "preview") ctx.changeInput(p.variable, event.target.value, p.inputType);
            }}
            className={cls}
          />
        );
      }
      if (p.inputType === "select") {
        let opts: { value: string; label: string }[] = [];
        if (p.options) {
          try {
            const parsed = JSON.parse(p.options);
            if (Array.isArray(parsed)) opts = parsed;
          } catch {
            opts = [];
          }
        }
        return (
          <select
            {...domEditProps}
            disabled={ctx.mode !== "preview"}
            tabIndex={ctx.mode === "preview" ? 0 : -1}
            value={val}
            onChange={(event) => {
              if (ctx.mode === "preview") ctx.changeInput(p.variable, event.target.value, p.inputType);
            }}
            className={cls}
          >
            {opts.map((opt, idx) => (
              <option key={`${opt.value}-${idx}`} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>
        );
      }
      return (
        <input
          {...domEditProps}
          readOnly={ctx.mode !== "preview"}
          tabIndex={ctx.mode === "preview" ? 0 : -1}
          type={p.inputType || "text"}
          placeholder={p.placeholder}
          value={val}
          onChange={(event) => {
            if (ctx.mode === "preview") ctx.changeInput(p.variable, event.target.value, p.inputType);
          }}
          className={cls}
        />
      );
    }
    case "list": {
      const { rows, sample } = listRows(ctx.project, ctx.owner, p.source ?? "", scope, ctx.projects);
      const displayRows = ctx.mode === "preview" && sample ? [] : rows;
      return (
        <div {...domEditProps} className={fullCls}>
          {displayRows.length === 0 ? (
            <p className="px-4 py-3 text-sm text-muted-foreground">{p.emptyText || "Nothing to show."}</p>
          ) : (
            displayRows.map((row, rowIndex) => (
              <div key={rowIndex} className="contents">
                {children(withItem(scope, row, rowIndex))}
              </div>
            ))
          )}
        </div>
      );
    }
    case "if": {
      const holds = isShown(p.condition, scope);
      if (!holds && ctx.mode === "preview") return null;
      return (
        <div {...domEditProps} className="contents">
          {children()}
        </div>
      );
    }
    case "blockInstance": {
      const block = ctx.project.elements.find((element): element is BlockElement => element.kind === "block" && element.id === p.blockId);
      if (!block) {
        return (
          <div {...domEditProps} className="rounded-md border border-dashed px-3 py-2 text-xs text-muted-foreground">
            Choose a block
          </div>
        );
      }
      if (depth >= MAX_DEPTH) {
        return (
          <div {...domEditProps} className="rounded-md border border-dashed px-3 py-2 text-xs text-muted-foreground">
            Too many blocks inside blocks to draw
          </div>
        );
      }
      const own = new Map(previewScope(ctx.project, block, ctx.projects));
      for (const input of block.inputs) {
        const expression = (p[instanceInput(input)] ?? "").trim();
        if (!expression) continue;
        try {
          own.set(input.name, evaluate(expression, scope));
        } catch {
          // An input that cannot be worked out keeps the block's own default.
        }
      }
      const blockHandlers: Record<string, string> = {};
      for (const event of block.events) {
        const handlerId = p[instanceHandler(event.id)];
        if (handlerId) blockHandlers[event.id] = handlerId;
      }
      const innerCtx: Context = {
        ...ctx,
        owner: block,
        selectedId: null,
        hoveredId: null,
        canEditContent: false,
        blockHandlers,
        insertAt: () => {},
        select: () => ctx.select(widget.id),
      };
      return (
        <div
          {...domEditProps}
          className={block.widgets.length === 1 && !cls ? "contents" : cls}
        >
          <WidgetList widgets={block.widgets} parentId={null} scope={own} ctx={innerCtx} depth={depth + 1} bare />
        </div>
      );
    }
  }
}

function Empty({ children }: { children: ReactNode }) {
  return <div className="rounded-md border border-dashed px-3 py-2 text-xs text-muted-foreground">{children}</div>;
}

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
  onSelectParent: (id: string) => void;
  onNudge: (id: string, by: -1 | 1) => void;
  onInsertAt: (parentId: string | null, index: number) => void;
  onDuplicate: (id: string) => void;
  onRemove: (id: string) => void;
  onOpenBlock: (blockId: string) => void;
}) {
  const [selectedRect, setSelectedRect] = useState<RectBox | null>(null);
  const [hoveredRect, setHoveredRect] = useState<RectBox | null>(null);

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
  }, [hoveredWidget, measure, selectedWidget]);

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

  return (
    <div className="pointer-events-none absolute inset-0 z-30">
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
  const [iframeDoc, setIframeDoc] = useState<Document | null>(null);
  const [dropTarget, setDropTarget] = useState<string | null>(null);
  const [hoveredId, setHoveredId] = useState<string | null>(null);

  const ownerClasses = useMemo(() => ownerCodeClasses(owner, project, tailwindTheme), [owner, project]);
  useWidgetTailwind(ownerClasses, iframeDoc);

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
    },
    [project.elements, project.fontStylesheets, project.id],
  );

  const initIframe = useCallback(() => {
    const doc = iframeRef.current?.contentDocument;
    if (!doc) return;
    if (!doc.getElementById("ma-canvas-base") && doc.head) {
      const base = doc.createElement("style");
      base.id = "ma-canvas-base";
      base.textContent =
        "html, body { margin: 0; padding: 0; min-height: 100%; } " +
        '[data-ma-edit="1"] { cursor: pointer; transition: outline-color 100ms; } ' +
        '[data-ma-selected="1"] { outline: 2px solid #2563eb; outline-offset: -2px; } ' +
        '[data-ma-hovered="1"] { outline: 1px solid rgba(59, 130, 246, 0.75); outline-offset: -1px; } ' +
        '[data-ma-drop="1"] { outline: 2px dashed #3b82f6; outline-offset: -2px; } ' +
        '[data-ma-hidden="1"] { opacity: 0.4; }';
      doc.head.appendChild(base);
    }
    if (doc.body) {
      doc.body.className = "bg-white text-zinc-900 antialiased";
    }
    syncIframeFonts(doc);
    setIframeDoc(doc);
  }, [syncIframeFonts]);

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
  const page = pageVariables(tokens);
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
          ...(tokens ? { fontFamily: tokens.fonts.sans, backgroundColor: tokens.colors.background, color: tokens.colors.foreground } : {}),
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
    </div>
  );

  return (
    <div
      ref={canvasRef}
      className={cn(
        "relative flex min-h-0 flex-1 flex-col overflow-auto",
        isFrameless ? "min-h-screen w-full bg-background" : "bg-zinc-100/80 dark:bg-zinc-900/60",
        mode === "edit" && "p-6",
      )}
    >
      <iframe
        ref={iframeRef}
        title={`${owner.name} canvas`}
        src="about:blank"
        onLoad={initIframe}
        className={cn(
          "block min-h-full flex-1 border-0 bg-white",
          isFrameless ? "w-full" : "mx-auto",
          mode === "edit" && "rounded-lg border border-zinc-200/90 shadow-xs dark:border-zinc-800",
        )}
        style={{
          width: isFrameless ? "100%" : `${viewportSize}px`,
          maxWidth: isFrameless ? "none" : "100%",
        }}
      />
      {iframeDoc?.body ? createPortal(canvasContent, iframeDoc.body) : null}
      {mode === "edit" && (
        <SelectionOverlay
          canvasRef={canvasRef}
          iframeRef={iframeRef}
          iframeDoc={iframeDoc}
          owner={owner}
          selectedWidget={selectedWidget}
          hoveredWidget={hoveredWidget}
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
