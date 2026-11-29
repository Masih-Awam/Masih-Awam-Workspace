import { useMemo, useState, type CSSProperties, type DragEvent, type ReactNode } from "react";
import { ArrowDown, ArrowUp, ChevronUp, EllipsisVertical, Copy, Plus, SquareArrowOutUpRight, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Label } from "@/components/ui/label";
import type { BlockElement, UiElement, Viewport, Widget } from "@/domain/model";
import type { Scope } from "@/domain/expression";
import { evaluate } from "@/domain/expression";
import { designSystemOf, pageVariables, tokensOf } from "@/domain/design-system";
import { WIDGET_DEFS, classesOf, instanceInput, propsOf } from "@/domain/widgets";
import { isShown, listRows, previewScope, showValue, withItem } from "@/domain/preview";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";
import { withPrefix } from "@/lib/tailwind-runtime";
import { tailwindTheme } from "@/lib/tailwind-theme";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { startRun } from "../../debug";
import { WIDGET_MOVE_TYPE, isWidgetDrag } from "./use-widget-actions";
import { effectiveStyle, styleForViewport, VIEWPORTS } from "@/domain/ui-styles";

/** A block inside a block inside a block, no deeper: a block that holds itself is a mistake flagged elsewhere, not a loop here. */
const MAX_DEPTH = 6;

const TEXT_STYLE: Record<string, string> = {
  body: "text-sm",
  heading: "text-lg font-semibold",
  muted: "text-sm text-muted-foreground",
};

/** Only an address that is safe to put in an image: https, a data image, or one on this site. */
const safeImage = (value: string): boolean => /^(https:\/\/|data:image\/|\/)/i.test(value.trim());

interface Context {
  project: Project;
  projects: readonly Project[];
  owner: UiElement;
  selectedId: string | null;
  viewport: Viewport;
  mode: "edit" | "preview";
  editingTextId: string | null;
  canEditContent: boolean;
  select: (id: string) => void;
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
  run: (actionId: string | undefined) => void;
  open: (elementId: string | undefined) => void;
}

function Frame({ widget, scope, ctx, children }: { widget: Widget; scope: Scope; ctx: Context; children: ReactNode }) {
  const shown = isShown(widget.props.visible, scope);
  if (!shown && ctx.mode === "preview") return null;
  // Running, a widget is drawn with nothing around it, so its classes lay it out exactly.
  if (ctx.mode === "preview") return <>{children}</>;
  return (
    <div
      data-widget={widget.type}
      draggable={ctx.mode === "edit" && ctx.canEditContent && ctx.editingTextId !== widget.id}
      onDragStart={(event) => {
        // Only the widget under the pointer is picked up, not the ones around it.
        event.stopPropagation();
        event.dataTransfer.setData(WIDGET_MOVE_TYPE, widget.id);
        event.dataTransfer.effectAllowed = "move";
      }}
      onClick={(event) => {
        if (ctx.mode === "preview") return;
        event.stopPropagation();
        if (ctx.editingTextId && ctx.editingTextId !== widget.id) ctx.finishEditingText();
        ctx.select(widget.id);
      }}
      title={shown ? undefined : "Hidden when the page runs: its Visible expression is false."}
      className={cn("relative outline-offset-1", ctx.mode === "edit" && "cursor-pointer hover:outline hover:outline-1 hover:outline-ring/60", ctx.mode === "edit" && ctx.selectedId === widget.id && "outline outline-2 outline-primary", !shown && "opacity-40")}
    >
      {children}
      {ctx.mode === "edit" && ctx.selectedId === widget.id && (
        <div role="toolbar" aria-label={`${widget.name} toolbar`} className="absolute bottom-full left-0 mb-1 z-20 flex items-center rounded-md border bg-background p-0.5 shadow-sm" onClick={(event) => event.stopPropagation()}>
          <Button type="button" variant="ghost" size="icon-xs" aria-label={`Select parent of ${widget.name}`} onClick={() => ctx.selectParent(widget.id)}><ChevronUp className="size-3.5" /></Button>
          <Button type="button" variant="ghost" size="icon-xs" aria-label={`Move ${widget.name} up`} onClick={() => ctx.nudge(widget.id, -1)}><ArrowUp className="size-3.5" /></Button>
          <Button type="button" variant="ghost" size="icon-xs" aria-label={`Move ${widget.name} down`} onClick={() => ctx.nudge(widget.id, 1)}><ArrowDown className="size-3.5" /></Button>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button type="button" variant="ghost" size="icon-xs" aria-label="Block options"><EllipsisVertical className="size-3.5" /></Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start">
              <DropdownMenuItem aria-label={`Duplicate ${widget.name}`} onSelect={() => ctx.duplicate(widget.id)}><Copy className="size-4" /> Duplicate</DropdownMenuItem>
              <DropdownMenuItem variant="destructive" aria-label={`Delete ${widget.name}`} onSelect={() => ctx.remove(widget.id)}><Trash2 className="size-4" /> Delete</DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      )}
    </div>
  );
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
      className={cn("w-full resize-y rounded-sm border border-primary/40 bg-background px-1 py-0.5 outline-none focus-visible:ring-2 focus-visible:ring-ring", style)}
    />
  );
}

function InsertPoint({ ctx, parentId, index, first = false }: { ctx: Context; parentId: string | null; index: number; first?: boolean }) {
  if (ctx.mode !== "edit" || !ctx.canEditContent) return null;
  return (
    <div className="group/insert relative z-10 h-0">
      <span className="absolute inset-x-0 top-0 h-px bg-primary opacity-0 group-hover/insert:opacity-100 group-focus-within/insert:opacity-100" />
      <Button
        type="button"
        variant="ghost"
        size="xs"
        aria-label={first ? "Add first block" : "Add block here"}
        onClick={() => ctx.insertAt(parentId, index)}
        className="absolute -top-2 right-0 size-5 p-0 bg-background text-muted-foreground opacity-0 focus-visible:opacity-100 group-hover/insert:opacity-100"
      >
        <Plus className="size-3.5" />
        <span className="sr-only">Add block</span>
      </Button>
    </div>
  );
}

function WidgetList({
  widgets,
  parentId,
  scope,
  ctx,
  depth,
  allowInsert = true,
  gap = "16px",
  contents = false,
  bare = false,
}: {
  widgets: Widget[];
  parentId: string | null;
  scope: Scope;
  ctx: Context;
  depth: number;
  allowInsert?: boolean;
  gap?: string;
  contents?: boolean;
  /** Draw the widgets with nothing around them, as when they are laid out by the classes of what holds them. */
  bare?: boolean;
}) {
  if (bare) return <>{widgets.map((widget) => <Node key={widget.id} widget={widget} scope={scope} ctx={ctx} depth={depth} />)}</>;
  if (widgets.length === 0) {
    return ctx.mode === "edit" && allowInsert && ctx.canEditContent
      ? <InsertPoint ctx={ctx} parentId={parentId} index={0} first />
      : <Empty>No blocks yet</Empty>;
  }
  // A widget dropped on a container goes in at its end; dropped on any other, it goes in just after it.
  const droppable = ctx.mode === "edit" && ctx.canEditContent && allowInsert;
  const dropProps = (widget: Widget, index: number) =>
    !droppable
      ? {}
      : {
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
        };
  return (
    <div className={contents ? "contents" : "grid"} style={contents ? undefined : { gap }}>
      {widgets.map((widget, index) => (
        <div key={widget.id} {...dropProps(widget, index)} className={cn(ctx.dropTarget === widget.id && "rounded-sm outline outline-2 outline-dashed outline-primary")}>
          {allowInsert && <InsertPoint ctx={ctx} parentId={parentId} index={index} first={index === 0} />}
          <Node widget={widget} scope={scope} ctx={ctx} depth={depth} />
          {allowInsert && index === widgets.length - 1 && <InsertPoint ctx={ctx} parentId={parentId} index={index + 1} />}
        </div>
      ))}
    </div>
  );
}

function Node({ widget, scope, ctx, depth }: { widget: Widget; scope: Scope; ctx: Context; depth: number }) {
  // A folder is only for the List View: it draws what it holds, with nothing of its own around it.
  if (widget.type === "folder") {
    if (widget.children.length === 0 && ctx.mode === "preview") return null;
    return <WidgetList widgets={widget.children} parentId={widget.id} scope={scope} ctx={ctx} depth={depth} contents />;
  }
  // A use of a UI Component has the component's settings besides its own.
  const p = propsOf(widget, ctx.project.elements);
  // How a widget looks is its Tailwind classes and nothing else, whichever way they were set.
  const cls = withPrefix(classesOf(widget, ctx.project, tailwindTheme));
  // Running, a widget has nothing around it, so what holds it lays it out exactly as its classes say.
  const children = (inner: Scope = scope, allowInsert = true) => <WidgetList widgets={widget.children} parentId={widget.id} scope={inner} ctx={ctx} depth={depth} allowInsert={allowInsert} contents bare={ctx.mode === "preview"} />;
  let body: ReactNode;
  switch (widget.type) {
    case "container":
      body = <div className={cls}>{children()}</div>;
      break;
    case "form":
      body = (
        <form
          className={cls}
          onSubmit={(event) => {
            event.preventDefault();
            ctx.run(p.onSubmit);
          }}
        >
          {children()}
        </form>
      );
      break;
    case "text":
      body = ctx.mode === "edit" && ctx.canEditContent && ctx.editingTextId === widget.id ? (
        <InlineTextEditor widget={widget} ctx={ctx} />
      ) : (
        <p className={cls} onClick={() => ctx.mode === "edit" && ctx.canEditContent && ctx.startEditingText(widget.id)}>
          {p.text}
        </p>
      );
      break;
    case "expression":
      body = p.value ? <Value expression={p.value} scope={scope} className={cls} /> : <Empty>Expression</Empty>;
      break;
    case "image": {
      const src = showValue(p.src ?? "", scope);
      body = src.text && !src.failed && safeImage(src.text) ? <img src={src.text} alt={p.alt ?? ""} className={cls} /> : <Empty>{src.text && !src.failed ? "Image (only https and data images are drawn)" : "Image"}</Empty>;
      break;
    }
    case "button":
      body = (
        <button
          type="button"
          className={cls}
          disabled={!isShown(p.enabled, scope)}
          onClick={(event) => {
            if (ctx.mode === "preview") {
              event.stopPropagation();
              ctx.run(p.onClick);
            }
          }}
        >
          {p.label}
        </button>
      );
      break;
    case "link":
      body = (
        <button
          type="button"
          className={cls}
          onClick={(event) => {
            if (ctx.mode === "preview") {
              event.stopPropagation();
              ctx.open(p.screenId);
            }
          }}
        >
          {p.label}
        </button>
      );
      break;
    case "input":
      body = (
        <div className="grid gap-1.5">
          <Label>{p.label}{p.required === "true" && <span className="text-destructive"> *</span>}</Label>
          <input readOnly tabIndex={-1} type={p.inputType || "text"} placeholder={p.placeholder} value={showValue(p.variable ?? "", scope).text} className={cls} />
        </div>
      );
      break;
    case "list": {
      const { rows, sample } = listRows(ctx.project, ctx.owner, p.source ?? "", scope, ctx.projects);
      body = (
        <div className={cls}>
          {rows.length === 0 ? (
            <p className="text-sm text-muted-foreground">{p.emptyText || "Nothing to show."}</p>
          ) : (
            rows.map((row, index) => (
              <div key={index} className="contents">
                {sample && ctx.mode === "edit" && <span className="text-[10px] tracking-wide text-muted-foreground uppercase">Sample row</span>}
                {children(withItem(scope, row, index), index === 0)}
              </div>
            ))
          )}
        </div>
      );
      break;
    }
    case "if": {
      const holds = isShown(p.condition, scope);
      if (!holds && ctx.mode === "preview") return null;
      body = (
        <div className={cn(ctx.mode === "edit" && "rounded-md border border-dashed", cls)}>
          {ctx.mode === "edit" && <span className="mb-1 block text-[10px] tracking-wide text-muted-foreground uppercase">If {holds ? "holds" : "does not hold: not shown"}</span>}
          {children()}
        </div>
      );
      break;
    }
    case "blockInstance": {
      const block = ctx.project.elements.find((element): element is BlockElement => element.kind === "block" && element.id === p.blockId);
      if (!block) {
        body = <Empty>Choose a block</Empty>;
        break;
      }
      if (depth >= MAX_DEPTH) {
        body = <Empty>Too many blocks inside blocks to draw</Empty>;
        break;
      }
      // The block draws with its own variables, and the inputs it was given in place of its own.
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
      body = (
        <div className={cn(ctx.mode === "edit" && "rounded-md border border-dashed", cls)}>
          {ctx.mode === "edit" && <span className="mb-1 block text-[10px] tracking-wide text-muted-foreground uppercase">Block · {block.name}</span>}
          <div className="grid gap-3" style={styleForViewport(effectiveStyle(ctx.project, undefined, block.style), ctx.viewport)}>
            <WidgetList
              widgets={block.widgets}
              parentId={null}
              scope={own}
              ctx={{ ...ctx, owner: block, selectedId: null, canEditContent: false, insertAt: () => {}, select: () => ctx.select(widget.id) }}
              depth={depth + 1}
              allowInsert={false}
              gap={String(styleForViewport(effectiveStyle(ctx.project, undefined, block.style), ctx.viewport).gap ?? "16px")}
            />
            {ctx.mode === "edit" && ctx.selectedId === widget.id && (
              <Button type="button" variant="outline" size="xs" onClick={(event) => { event.stopPropagation(); ctx.open(block.id); }}>
                <SquareArrowOutUpRight className="size-3.5" /> Edit source
              </Button>
            )}
          </div>
        </div>
      );
      break;
    }
  }
  return <Frame widget={widget} scope={scope} ctx={ctx}>{body}</Frame>;
}

function Empty({ children }: { children: ReactNode }) {
  return <div className="rounded-md border border-dashed px-3 py-2 text-xs text-muted-foreground">{children}</div>;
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
}) {
  const [dropTarget, setDropTarget] = useState<string | null>(null);
  const projects = useProjectsStore((state) => state.projects);
  const selectedId = useStudioStore((state) => state.selectedNodeId);
  const select = useStudioStore((state) => state.selectNode);
  const openElement = useStudioStore((state) => state.openElement);
  const running = useStudioStore((state) => state.debugRunning);
  const scope = useMemo(() => previewScope(project, owner, projects), [project, owner, projects]);
  const ctx: Context = {
    project,
    projects,
    owner,
    selectedId,
    viewport,
    mode,
    editingTextId,
    canEditContent: true,
    select: id => { select(id); useStudioStore.getState().setTreePanel("widgets"); },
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
    run: (actionId) => {
      const action = project.elements.find((element) => element.kind === "clientAction" && element.id === actionId);
      if (action?.kind === "clientAction" && !running) void startRun(project, action);
    },
    open: (elementId) => {
      if (elementId) openElement(elementId);
    },
  };
  const viewportSize = VIEWPORTS.find((entry) => entry.id === viewport)?.width ?? 1200;
  const rootStyles = styleForViewport(effectiveStyle(project, undefined, owner.style), viewport);
  const design = project.design;
  // The page is drawn in the Design System's colors, fonts and widths, set on the page so the studio around it keeps its own.
  const system = project.kind === "design" ? project : designSystemOf(project, projects);
  const tokens = tokensOf(system);
  const page = pageVariables(tokens);
  return (
    <div
      className={cn("min-h-0 flex-1 overflow-auto bg-muted/30", mode==="edit" && "py-10")}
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
      onClick={(event) => { if (mode === "edit" && !(event.target as HTMLElement).closest("[data-widget]")) { onSelectRoot(); onFinishEditingText(); } }}>
      <div data-canvas={viewport} className="mx-auto min-h-full bg-background" style={{ width: `${viewportSize}px`, maxWidth: "100%", minHeight: "100%", "--ma-content-width": design?.contentWidth ?? "720px", "--ma-wide-width": design?.wideWidth ?? "1200px", ...page, ...(tokens ? { fontFamily: tokens.fonts.sans, backgroundColor: tokens.colors.background, color: tokens.colors.foreground } : {}) } as CSSProperties}>
        <div className={cn("mx-auto min-h-full", owner.widgets.length === 0 && "grid place-content-center")} style={{ width: rootStyles.width ?? "100%", maxWidth: rootStyles.maxWidth ?? tokens?.wideWidth ?? design?.wideWidth ?? "1200px", marginInline: "auto", ...rootStyles }}>
        {owner.widgets.length === 0 ? (
          <div className="grid min-h-52 place-content-center gap-2 text-center">
            {mode === "edit" && <Button type="button" variant="outline" onClick={() => onInsertAt(null, 0)}><Plus /> Add block</Button>}
          </div>
        ) : (
          <WidgetList widgets={owner.widgets} parentId={null} scope={scope} ctx={ctx} depth={0} gap={String(rootStyles.gap ?? "16px")} />
        )}
        </div>
      </div>
    </div>
  );
}
