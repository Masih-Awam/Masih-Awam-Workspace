import { useMemo, useState, type ReactNode } from "react";
import { Plus, SquareArrowOutUpRight } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import type { BlockElement, UiElement, Widget } from "@/domain/model";
import type { Scope } from "@/domain/expression";
import { evaluate } from "@/domain/expression";
import { instanceInput } from "@/domain/widgets";
import { isShown, listRows, previewScope, showValue, withItem } from "@/domain/preview";
import type { Project } from "@/domain/project";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { startRun } from "../../debug";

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
  mode: "edit" | "preview";
  editingTextId: string | null;
  canEditContent: boolean;
  select: (id: string) => void;
  startEditingText: (id: string) => void;
  changeText: (id: string, text: string) => void;
  finishEditingText: () => void;
  insertAt: (parentId: string | null, index: number) => void;
  run: (actionId: string | undefined) => void;
  open: (elementId: string | undefined) => void;
}

function Frame({ widget, scope, ctx, children }: { widget: Widget; scope: Scope; ctx: Context; children: ReactNode }) {
  const shown = isShown(widget.props.visible, scope);
  return (
    <div
      data-widget={widget.type}
      onClick={(event) => {
        if (ctx.mode === "preview") return;
        event.stopPropagation();
        if (ctx.editingTextId && ctx.editingTextId !== widget.id) ctx.finishEditingText();
        ctx.select(widget.id);
      }}
      title={shown ? undefined : "Hidden when the page runs: its Visible expression is false."}
      className={cn("relative rounded-md outline-offset-2", ctx.mode === "edit" && "cursor-pointer hover:outline hover:outline-1 hover:outline-ring/60", ctx.mode === "edit" && ctx.selectedId === widget.id && "outline outline-2 outline-ring", !shown && "opacity-40")}
    >
      {children}
    </div>
  );
}

function Value({ expression, scope, className }: { expression: string; scope: Scope; className?: string }) {
  const shown = showValue(expression, scope);
  return <span className={cn(className, shown.failed && "text-destructive")}>{shown.text}</span>;
}

function InlineTextEditor({ widget, ctx }: { widget: Widget; ctx: Context }) {
  const [initialText] = useState(widget.props.text ?? "");
  const [text, setText] = useState(initialText);
  const style = TEXT_STYLE[widget.props.style] ?? TEXT_STYLE.body;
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
    <div className="group/insert flex items-center gap-2 py-0.5">
      <span className="h-px flex-1 bg-border" />
      <Button
        type="button"
        variant="ghost"
        size="xs"
        aria-label={first ? "Add first block" : "Add block here"}
        onClick={() => ctx.insertAt(parentId, index)}
        className="text-muted-foreground sm:opacity-50 sm:group-hover/insert:opacity-100 sm:focus-visible:opacity-100"
      >
        <Plus className="size-3.5" />
        <span>Add block</span>
      </Button>
      <span className="h-px flex-1 bg-border" />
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
}: {
  widgets: Widget[];
  parentId: string | null;
  scope: Scope;
  ctx: Context;
  depth: number;
  allowInsert?: boolean;
}) {
  if (widgets.length === 0) {
    return ctx.mode === "edit" && allowInsert && ctx.canEditContent
      ? <InsertPoint ctx={ctx} parentId={parentId} index={0} first />
      : <Empty>No blocks yet</Empty>;
  }
  return (
    <div className="grid gap-1">
      {widgets.map((widget, index) => (
        <div key={widget.id}>
          {allowInsert && <InsertPoint ctx={ctx} parentId={parentId} index={index} first={index === 0} />}
          <Node widget={widget} scope={scope} ctx={ctx} depth={depth} />
          {allowInsert && <InsertPoint ctx={ctx} parentId={parentId} index={index + 1} />}
        </div>
      ))}
    </div>
  );
}

function Node({ widget, scope, ctx, depth }: { widget: Widget; scope: Scope; ctx: Context; depth: number }) {
  const p = widget.props;
  const children = (inner: Scope = scope, allowInsert = true) => <WidgetList widgets={widget.children} parentId={widget.id} scope={inner} ctx={ctx} depth={depth} allowInsert={allowInsert} />;
  let body: ReactNode;
  switch (widget.type) {
    case "container":
      body = <div className={cn("p-1", p.layout === "row" ? "[&>div]:flex [&>div]:flex-wrap [&>div]:items-start [&>div]:gap-3" : "")}>{children()}</div>;
      break;
    case "form":
      body = (
        <form
          className="grid gap-3 rounded-md border p-3"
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
        <p
          className={TEXT_STYLE[p.style] ?? TEXT_STYLE.body}
          onClick={() => ctx.mode === "edit" && ctx.canEditContent && ctx.startEditingText(widget.id)}
        >
          {p.text}
        </p>
      );
      break;
    case "expression":
      body = p.value ? <Value expression={p.value} scope={scope} className={TEXT_STYLE[p.style] ?? TEXT_STYLE.body} /> : <Empty>Expression</Empty>;
      break;
    case "image": {
      const src = showValue(p.src ?? "", scope);
      body = src.text && !src.failed && safeImage(src.text) ? <img src={src.text} alt={p.alt ?? ""} className="max-h-40 rounded-md" /> : <Empty>{src.text && !src.failed ? "Image (only https and data images are drawn)" : "Image"}</Empty>;
      break;
    }
    case "button":
      body = (
        <Button
          type="button"
          size="sm"
          variant={p.variant === "outline" ? "outline" : "default"}
          disabled={!isShown(p.enabled, scope)}
          onClick={(event) => {
            if (ctx.mode === "preview") {
              event.stopPropagation();
              ctx.run(p.onClick);
            }
          }}
        >
          {p.label}
        </Button>
      );
      break;
    case "link":
      body = (
        <button
          type="button"
          className="text-sm text-primary underline underline-offset-4"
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
          <Input readOnly tabIndex={-1} type={p.inputType || "text"} placeholder={p.placeholder} value={showValue(p.variable ?? "", scope).text} className="h-8" />
        </div>
      );
      break;
    case "list": {
      const { rows, sample } = listRows(ctx.project, ctx.owner, p.source ?? "", scope, ctx.projects);
      body = (
        <div className="grid gap-2 rounded-md border border-dashed p-2">
          {rows.length === 0 ? (
            <p className="text-sm text-muted-foreground">{p.emptyText || "Nothing to show."}</p>
          ) : (
            rows.map((row, index) => (
              <div key={index} className="grid gap-2 rounded-md border bg-card/50 p-2">
                {sample && <span className="text-[10px] tracking-wide text-muted-foreground uppercase">Sample row</span>}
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
      body = (
        <div className={cn("rounded-md border border-dashed p-2", !holds && "opacity-50")}>
          <span className="mb-1 block text-[10px] tracking-wide text-muted-foreground uppercase">If {holds ? "holds" : "does not hold: not shown"}</span>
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
        <div className="rounded-md border border-dashed p-2">
          <span className="mb-1 block text-[10px] tracking-wide text-muted-foreground uppercase">Block · {block.name}</span>
          <div className="grid gap-3">
            <WidgetList
              widgets={block.widgets}
              parentId={null}
              scope={own}
              ctx={{ ...ctx, owner: block, selectedId: null, canEditContent: false, insertAt: () => {}, select: () => ctx.select(widget.id) }}
              depth={depth + 1}
              allowInsert={false}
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
  editingTextId,
  onStartEditingText,
  onChangeText,
  onFinishEditingText,
  onInsertAt,
}: {
  project: Project;
  owner: UiElement;
  mode: "edit" | "preview";
  editingTextId: string | null;
  onStartEditingText: (id: string) => void;
  onChangeText: (id: string, text: string) => void;
  onFinishEditingText: () => void;
  onInsertAt: (parentId: string | null, index: number) => void;
}) {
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
    mode,
    editingTextId,
    canEditContent: true,
    select,
    startEditingText: onStartEditingText,
    changeText: onChangeText,
    finishEditingText: onFinishEditingText,
    insertAt: onInsertAt,
    run: (actionId) => {
      const action = project.elements.find((element) => element.kind === "clientAction" && element.id === actionId);
      if (action?.kind === "clientAction" && !running) void startRun(project, action);
    },
    open: (elementId) => {
      if (elementId) openElement(elementId);
    },
  };
  return (
    <div className="min-h-0 flex-1 overflow-auto bg-muted/20 p-4" onClick={() => { if (mode === "edit") { select(null); onFinishEditingText(); } }}>
      <div className={cn("mx-auto max-w-3xl rounded-lg border bg-background p-4 shadow-xs", owner.widgets.length === 0 && "min-h-56")}>
        {owner.widgets.length === 0 ? (
          <div className="grid min-h-52 place-content-center gap-2 text-center">
            <p className="text-sm text-muted-foreground">This {owner.kind === "screen" ? "Screen" : "Block"} is empty.</p>
            {mode === "edit" && <Button type="button" variant="outline" onClick={() => onInsertAt(null, 0)}><Plus /> Add block</Button>}
          </div>
        ) : (
          <WidgetList widgets={owner.widgets} parentId={null} scope={scope} ctx={ctx} depth={0} />
        )}
      </div>
    </div>
  );
}
