import { useEffect, useRef, useState, type ReactNode } from "react";
import { DesignSystemIcon } from "@/components/DesignSystemIcon";
import { evaluate } from "@/domain/expression";
import type { Scope } from "@/domain/expression";
import { cn } from "@/lib/utils";
import { DIALOG_EVENT, dialogListeners } from "./dialog-events";

export function StudioDialogNode({
  mode,
  domId,
  title,
  openExpr,
  onCloseAction,
  scope,
  className,
  fullCls,
  domEditProps,
  children,
  onRunAction,
}: {
  mode: "edit" | "preview";
  domId?: string;
  title?: string;
  openExpr?: string;
  onCloseAction?: string;
  scope: Scope;
  className: string;
  fullCls: string;
  domEditProps: Record<string, unknown>;
  children: ReactNode;
  onRunAction: (actionId: string) => void;
}) {
  const [signalOpen, setSignalOpen] = useState(false);
  const dialogRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (mode !== "preview" || !domId?.trim()) return;
    const targetId = domId.trim();
    const onSignal = (id: string, open: boolean) => {
      if (id === targetId) setSignalOpen(open);
    };
    dialogListeners.add(onSignal);
    const handler = (event: Event) => {
      const detail = (event as CustomEvent<{ dialogId?: string; open?: boolean }>).detail;
      if (detail?.dialogId === targetId) {
        setSignalOpen(Boolean(detail.open));
      }
    };
    const doc = document;
    doc.addEventListener(DIALOG_EVENT, handler);
    const iframes = doc.querySelectorAll("iframe");
    for (const frame of iframes) {
      frame.contentDocument?.addEventListener(DIALOG_EVENT, handler);
    }
    return () => {
      dialogListeners.delete(onSignal);
      doc.removeEventListener(DIALOG_EVENT, handler);
      for (const frame of iframes) {
        frame.contentDocument?.removeEventListener(DIALOG_EVENT, handler);
      }
    };
  }, [domId, mode]);

  useEffect(() => {
    if (mode !== "preview" || !signalOpen) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setSignalOpen(false);
        if (onCloseAction) onRunAction(onCloseAction);
      }
    };
    const iframeDoc = dialogRef.current?.ownerDocument;
    window.addEventListener("keydown", onKeyDown);
    iframeDoc?.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      iframeDoc?.removeEventListener("keydown", onKeyDown);
    };
  }, [mode, onCloseAction, onRunAction, signalOpen]);

  if (mode === "edit") {
    return (
      <div
        {...domEditProps}
        data-slot="dialog"
        data-dialog-preview="1"
        className={cn("mt-2 w-full max-w-md overflow-hidden rounded-xl border border-border bg-card text-left text-card-foreground shadow-lg", fullCls)}
      >
        <div className="flex items-center justify-between gap-2 border-b border-border px-5 py-3.5">
          <h2 className="truncate text-sm font-semibold text-foreground">
            {title || "Modal Dialog"}
          </h2>
          <span className="shrink-0 font-mono text-[10px] text-muted-foreground">
            {domId ? `#${domId}` : `open: ${openExpr || "False"}`}
          </span>
        </div>
        {children}
      </div>
    );
  }

  let exprOpen = false;
  if (openExpr?.trim()) {
    try {
      exprOpen = Boolean(evaluate(openExpr, scope));
    } catch {
      exprOpen = false;
    }
  }
  const isOpen = exprOpen || signalOpen;
  if (!isOpen) return null;

  const close = () => {
    setSignalOpen(false);
    if (onCloseAction) onRunAction(onCloseAction);
  };

  return (
    <div
      ref={dialogRef}
      role="dialog"
      aria-modal="true"
      aria-label={title || "Dialog"}
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-[2px]"
      onClick={(event) => {
        if (event.target === event.currentTarget) close();
      }}
    >
      <div
        data-slot="dialog"
        className={cn("relative w-full max-w-md overflow-hidden rounded-xl border border-border bg-card text-left text-card-foreground shadow-xl", className)}
      >
        <div className="flex items-center justify-between gap-2 border-b border-border px-5 py-3.5">
          {title ? (
            <h2 className="text-base font-semibold text-foreground">{title}</h2>
          ) : (
            <span />
          )}
          <button
            type="button"
            aria-label="Close dialog"
            onClick={close}
            className="inline-flex size-7 cursor-pointer items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
          >
            <DesignSystemIcon name="x" className="size-4" />
          </button>
        </div>
        {children}
      </div>
    </div>
  );
}
