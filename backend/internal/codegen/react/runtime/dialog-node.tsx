import { useEffect, useState, type ReactNode } from "react";
import { X } from "lucide-react";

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

export function DialogView({
  open,
  title,
  domId,
  className,
  onClose,
  children,
}: {
  open: boolean;
  title?: string;
  domId?: string;
  className: string;
  onClose?: () => void;
  children: ReactNode;
}): ReactNode {
  const [signalOpen, setSignalOpen] = useState(false);

  useEffect(() => {
    if (!domId?.trim()) return;
    const targetId = domId.trim();
    const onSignal = (id: string, nextOpen: boolean) => {
      if (id === targetId) setSignalOpen(nextOpen);
    };
    dialogListeners.add(onSignal);
    const handler = (event: Event) => {
      const detail = (event as CustomEvent<{ dialogId?: string; open?: boolean }>).detail;
      if (detail?.dialogId === targetId) {
        setSignalOpen(Boolean(detail.open));
      }
    };
    document.addEventListener(DIALOG_EVENT, handler);
    return () => {
      dialogListeners.delete(onSignal);
      document.removeEventListener(DIALOG_EVENT, handler);
    };
  }, [domId]);

  const isOpen = open || signalOpen;

  useEffect(() => {
    if (!isOpen) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setSignalOpen(false);
        onClose?.();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [isOpen, onClose]);

  if (!isOpen) return null;

  const close = () => {
    setSignalOpen(false);
    onClose?.();
  };

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={title || undefined}
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-[2px]"
      onClick={(event) => {
        if (event.target === event.currentTarget) close();
      }}
    >
      <div
        data-slot="dialog"
        id={domId || undefined}
        className={className || "relative w-full max-w-md overflow-hidden rounded-xl border border-border bg-card text-left text-card-foreground shadow-xl"}
      >
        <div className="flex items-center justify-between gap-2 border-b border-border px-5 py-3.5">
          {title ? <h2 className="text-base font-semibold text-foreground">{title}</h2> : <span />}
          <button
            type="button"
            aria-label="Close dialog"
            onClick={close}
            className="inline-flex size-7 cursor-pointer items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
          >
            <X className="size-4" aria-hidden={true} />
          </button>
        </div>
        {children}
      </div>
    </div>
  );
}
