import { useEffect, useRef, useState, type ReactNode } from "react";
import { X } from "lucide-react";
import { evaluate } from "@/domain/expression";
import type { Scope } from "@/domain/expression";
import { cn } from "@/lib/utils";

const DIALOG_EVENT = "ma-dialog-toggle";
const dialogListeners = new Set<(dialogId: string, open: boolean) => void>();

export function dispatchDialogToggle(doc: Document, dialogId: string, open: boolean): void {
  const id = dialogId.trim();
  if (!id) return;
  for (const listener of dialogListeners) {
    listener(id, open);
  }
  doc.dispatchEvent(new CustomEvent(DIALOG_EVENT, { detail: { dialogId: id, open } }));
}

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
      <div {...domEditProps} className={cn("rounded-lg border border-dashed border-primary/50 bg-background/80 p-3", fullCls)}>
        <div className="mb-2 flex items-center justify-between gap-2 text-xs font-medium text-muted-foreground">
          <span className="truncate">
            Modal{title ? ` · ${title}` : ""}
          </span>
          <span className="shrink-0 font-mono text-[10px]">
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
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-[1px]"
      style={{
        position: "fixed",
        inset: 0,
        zIndex: 50,
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        backgroundColor: "rgba(0, 0, 0, 0.5)",
        padding: "1rem",
        backdropFilter: "blur(2px)",
      }}
      onClick={(event) => {
        if (event.target === event.currentTarget) close();
      }}
    >
      <div
        data-slot="dialog"
        className={className || "relative w-full max-w-lg rounded-xl border border-border bg-background p-6 text-foreground shadow-xl"}
        style={{
          position: "relative",
          width: "100%",
          maxWidth: "32rem",
          borderRadius: "var(--ds-radius, 0.75rem)",
          border: "var(--ds-border-width, 1px) solid var(--border)",
          backgroundColor: "var(--card)",
          color: "var(--card-foreground)",
          padding: "1.5rem",
          boxShadow: "0 20px 25px -5px rgba(0, 0, 0, 0.2)",
        }}
      >
        <div
          className="mb-3 flex items-center justify-between gap-2"
          style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: "0.5rem", marginBottom: "0.75rem" }}
        >
          {title ? (
            <h2 className="text-base font-semibold text-foreground" style={{ fontSize: "1rem", fontWeight: 600, margin: 0 }}>
              {title}
            </h2>
          ) : (
            <span />
          )}
          <button
            type="button"
            aria-label="Close dialog"
            onClick={close}
            className="inline-flex size-7 cursor-pointer items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
            style={{
              display: "inline-flex",
              width: "1.75rem",
              height: "1.75rem",
              alignItems: "center",
              justifyContent: "center",
              borderRadius: "var(--ds-radius, 0.375rem)",
              border: "none",
              background: "transparent",
              cursor: "pointer",
              color: "var(--muted-foreground)",
            }}
          >
            <X className="size-4" aria-hidden={true} />
          </button>
        </div>
        {children}
      </div>
    </div>
  );
}
