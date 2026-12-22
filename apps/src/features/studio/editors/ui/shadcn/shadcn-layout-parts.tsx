import { useState, type MouseEvent, type ReactNode } from "react";
import { Check, Copy, Inbox, X } from "lucide-react";
import { cn } from "@/lib/utils";
import { cardVariants, customShadcnClasses, itemVariants } from "./shadcn-utils";

export function SidebarWidget({
  props,
  className,
  domEditProps,
  children,
}: {
  props: Record<string, string>;
  className: string;
  domEditProps: Record<string, unknown>;
  children: ReactNode;
}) {
  const variant = props.variant || "sidebar";
  const collapsible = props.collapsible || "offcanvas";
  const side = props.side || "left";
  const isIcon = collapsible === "icon";
  return (
    <aside
      {...domEditProps}
      data-slot="sidebar"
      data-variant={variant}
      data-collapsible={collapsible}
      data-side={side}
      className={cn(
        "flex h-full flex-col gap-2 border border-border bg-card p-3 text-card-foreground transition-all",
        isIcon ? "w-14 items-center px-2" : "w-64",
        variant === "floating" ? "rounded-xl shadow-lg" : variant === "inset" ? "rounded-lg bg-muted/40" : "rounded-lg",
        side === "right" && "ml-auto",
        className,
      )}
    >
      {children}
    </aside>
  );
}

export function EmptyWidget({
  props,
  className,
  domEditProps,
  children,
  hasChildren,
}: {
  props: Record<string, string>;
  className: string;
  domEditProps: Record<string, unknown>;
  children: ReactNode;
  hasChildren: boolean;
}) {
  const variant = props.variant || "default";
  return (
    <div
      {...domEditProps}
      data-slot="empty"
      data-variant={variant}
      className={cn(
        "flex flex-col items-center justify-center gap-3 rounded-lg p-8 text-center text-sm text-muted-foreground",
        variant === "outline"
          ? "border border-dashed border-border bg-transparent"
          : variant === "muted"
            ? "border border-transparent bg-muted/50"
            : "border border-dashed border-border bg-card",
        className,
      )}
    >
      {hasChildren ? (
        children
      ) : (
        <>
          <div className="flex size-10 items-center justify-center rounded-full bg-muted text-muted-foreground">
            <Inbox className="size-5" />
          </div>
          <div className="grid gap-1">
            <h4 className="font-semibold text-foreground">{props.title || "No items yet"}</h4>
            <p className="text-xs text-muted-foreground">{props.description || "Get started by creating your first item."}</p>
          </div>
        </>
      )}
    </div>
  );
}

export function ItemWidget({
  props,
  className,
  domEditProps,
  children,
}: {
  props: Record<string, string>;
  className: string;
  domEditProps: Record<string, unknown>;
  children: ReactNode;
}) {
  const variant = (props.variant || "outline") as "default" | "outline" | "muted";
  const size = (props.size || "default") as "default" | "sm" | "xs";
  return (
    <div
      {...domEditProps}
      data-slot="item"
      data-variant={variant}
      data-size={size}
      className={cn(itemVariants({ variant, size }), customShadcnClasses("item", className))}
    >
      {children}
    </div>
  );
}

export function CardWidget({
  props,
  className,
  domEditProps,
  mode,
  onAction,
  children,
}: {
  props: Record<string, string>;
  className: string;
  domEditProps: Record<string, unknown>;
  mode?: "edit" | "preview";
  onAction?: () => void;
  children: ReactNode;
}) {
  const variant = (props.variant || "default") as "default" | "outline" | "muted";
  const size = (props.size || "default") as "default" | "sm";
  const isEdit = mode === "edit";
  const interactive = props.interactive === "true" || Boolean(props.onClick?.trim() || props.screenId?.trim() || props.href?.trim());
  const editClick = typeof domEditProps.onClick === "function" ? (domEditProps.onClick as (e: MouseEvent) => void) : undefined;
  return (
    <div
      {...domEditProps}
      data-slot="card"
      data-variant={variant}
      data-size={size}
      data-interactive={interactive ? "true" : undefined}
      role={interactive && !isEdit ? "button" : undefined}
      tabIndex={interactive && !isEdit ? 0 : undefined}
      onClick={
        interactive
          ? (e) => {
              if (isEdit) {
                editClick?.(e);
                return;
              }
              e.stopPropagation();
              onAction?.();
            }
          : editClick
      }
      onKeyDown={
        interactive && !isEdit
          ? (e) => {
              if (e.key === "Enter" || e.key === " ") {
                e.preventDefault();
                onAction?.();
              }
            }
          : undefined
      }
      className={cn(cardVariants({ variant, size }), interactive && "cursor-pointer", customShadcnClasses("card", className))}
    >
      {children}
    </div>
  );
}

export function AspectRatioWidget({
  props,
  className,
  domEditProps,
  children,
}: {
  props: Record<string, string>;
  className: string;
  domEditProps: Record<string, unknown>;
  children: ReactNode;
}) {
  const ratio = props.ratio || "16/9";
  return (
    <div
      {...domEditProps}
      data-slot="aspect-ratio"
      data-ratio={ratio}
      style={{ aspectRatio: ratio }}
      className={cn("relative flex w-full items-center justify-center overflow-hidden rounded-md border border-border bg-muted text-muted-foreground", className)}
    >
      {children}
    </div>
  );
}

export function CodeBlockWidget({
  props,
  className,
  domEditProps,
  isEdit,
}: {
  props: Record<string, string>;
  className: string;
  domEditProps: Record<string, unknown>;
  isEdit: boolean;
}) {
  const [copied, setCopied] = useState(false);
  const code = props.text || 'const greeting = "Hello, shadcn!";';
  const showLineNumbers = props.showLineNumbers === "true";
  const copyable = props.copyable !== "false";
  const lines = code.split("\n");
  return (
    <div
      {...domEditProps}
      data-slot="code-block"
      data-language={props.language || undefined}
      className={cn("w-full overflow-hidden rounded-lg border border-border bg-muted text-foreground", className)}
    >
      {(props.language || copyable) && (
        <div className="flex items-center justify-between border-b border-border bg-muted/60 px-3 py-1.5 text-xs text-muted-foreground">
          <span className="font-mono">{props.language || "code"}</span>
          {copyable && (
            <button
              type="button" data-slot="button" data-variant="ghost"
              disabled={isEdit}
              aria-label="Copy code"
              onClick={() => {
                if (typeof navigator !== "undefined" && navigator.clipboard) {
                  void navigator.clipboard.writeText(code);
                }
                setCopied(true);
                setTimeout(() => setCopied(false), 1500);
              }}
              className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 hover:bg-accent hover:text-foreground"
            >
              {copied ? <Check className="size-3.5 text-success" /> : <Copy className="size-3.5" />}
            </button>
          )}
        </div>
      )}
      <pre className="overflow-x-auto p-4 font-mono text-xs">
        <code>
          {showLineNumbers
            ? lines.map((line, i) => (
                <span key={i} className="block">
                  <span className="mr-4 inline-block w-5 text-right text-muted-foreground select-none">{i + 1}</span>
                  {line}
                </span>
              ))
            : code}
        </code>
      </pre>
    </div>
  );
}

export function BubbleWidget({
  props,
  className,
  domEditProps,
  children,
}: {
  props: Record<string, string>;
  className: string;
  domEditProps: Record<string, unknown>;
  children: ReactNode;
}) {
  const variant = props.variant === "outgoing" ? "outgoing" : "incoming";
  return (
    <div
      {...domEditProps}
      data-slot="bubble"
      data-variant={variant}
      className={cn(
        "max-w-[80%] rounded-2xl px-4 py-2.5 text-sm",
        variant === "outgoing" ? "ml-auto bg-primary text-primary-foreground" : "bg-muted text-foreground",
        className,
      )}
    >
      {children}
    </div>
  );
}

export function TraceWidget({
  props,
  className,
  domEditProps,
  children,
}: {
  props: Record<string, string>;
  className: string;
  domEditProps: Record<string, unknown>;
  children: ReactNode;
}) {
  const status = props.status || "default";
  const statusClass =
    status === "success"
      ? "border-success/40 bg-success/5"
      : status === "warning"
        ? "border-warning/40 bg-warning/5"
        : status === "error"
          ? "border-destructive/40 bg-destructive/5"
          : status === "running"
            ? "border-primary/40 bg-primary/5"
            : "border-border bg-muted/40";
  return (
    <div {...domEditProps} data-slot="trace" data-status={status} className={cn("grid gap-2 rounded-lg border p-3 font-mono text-xs text-foreground", statusClass, className)}>
      {children}
    </div>
  );
}

export function AttachmentWidget({
  props,
  className,
  domEditProps,
  isEdit,
  children,
  onAction,
}: {
  props: Record<string, string>;
  className: string;
  domEditProps: Record<string, unknown>;
  isEdit: boolean;
  children: ReactNode;
  onAction?: () => void;
}) {
  const removable = props.removable === "true";
  return (
    <div
      {...domEditProps}
      data-slot="attachment"
      data-removable={removable ? "true" : undefined}
      className={cn("inline-flex items-center gap-2 rounded-md border border-border bg-muted/50 px-3 py-1.5 text-sm text-foreground", className)}
    >
      <div className="flex items-center gap-2">{children}</div>
      {removable && (
        <button
          type="button"
          disabled={isEdit}
          aria-label="Remove attachment"
          onClick={() => !isEdit && onAction?.()}
          className="rounded p-0.5 text-muted-foreground hover:bg-accent hover:text-foreground"
        >
          <X className="size-3.5" />
        </button>
      )}
    </div>
  );
}
