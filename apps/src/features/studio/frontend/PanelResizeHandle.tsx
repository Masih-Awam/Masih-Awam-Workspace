import { useRef, useState, type KeyboardEvent, type PointerEvent as ReactPointerEvent } from "react";
import { cn } from "@/lib/utils";
import { clampPanelWidth } from "./use-resizable-panels";

/**
 * Accessible IDE-grade vertical resize handle between a side panel and the center canvas.
 * Protects iframes from swallowing pointer events during drag and supports double-click reset
 * as well as keyboard arrow resizing.
 */
export function PanelResizeHandle({
  side,
  label,
  width,
  min,
  max,
  onResize,
  onCommit,
  onReset,
}: {
  side: "left" | "right";
  label: string;
  width: number;
  min: number;
  max: number;
  onResize: (nextWidth: number) => void;
  onCommit: (finalWidth: number) => void;
  onReset: () => void;
}) {
  const [dragging, setDragging] = useState(false);
  const dragRef = useRef<{ startX: number; startWidth: number; latestWidth: number } | null>(null);

  const onPointerDown = (event: ReactPointerEvent<HTMLDivElement>) => {
    if (event.button !== 0) return;
    event.preventDefault();
    dragRef.current = { startX: event.clientX, startWidth: width, latestWidth: width };
    setDragging(true);
    document.body.classList.add("studio-resizing");
    event.currentTarget.setPointerCapture?.(event.pointerId);
  };

  const onPointerMove = (event: ReactPointerEvent<HTMLDivElement>) => {
    const drag = dragRef.current;
    if (!drag) return;
    const delta = side === "left" ? event.clientX - drag.startX : drag.startX - event.clientX;
    const next = clampPanelWidth(drag.startWidth + delta, min, max);
    drag.latestWidth = next;
    onResize(next);
  };

  const endDrag = (event: ReactPointerEvent<HTMLDivElement>) => {
    const drag = dragRef.current;
    if (!drag) return;
    dragRef.current = null;
    setDragging(false);
    document.body.classList.remove("studio-resizing");
    if (event.currentTarget.hasPointerCapture?.(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId);
    }
    onCommit(drag.latestWidth);
  };

  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key === "Home") {
      event.preventDefault();
      onReset();
      return;
    }
    if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
    event.preventDefault();
    const step = event.shiftKey ? 32 : 16;
    const sign =
      side === "left"
        ? event.key === "ArrowRight"
          ? 1
          : -1
        : event.key === "ArrowLeft"
          ? 1
          : -1;
    const next = clampPanelWidth(width + sign * step, min, max);
    onCommit(next);
  };

  return (
    <div
      role="separator"
      tabIndex={0}
      aria-orientation="vertical"
      aria-label={label}
      aria-valuenow={width}
      aria-valuemin={min}
      aria-valuemax={max}
      title="Drag to resize · Double-click to reset"
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={endDrag}
      onPointerCancel={endDrag}
      onDoubleClick={onReset}
      onKeyDown={onKeyDown}
      className={cn(
        "group relative w-px shrink-0 cursor-col-resize select-none bg-border transition-colors focus-visible:bg-ring focus-visible:outline-none",
        "after:absolute after:inset-y-0 after:-left-1 after:z-20 after:w-2.5 after:content-['']",
        dragging ? "bg-ring" : "hover:bg-ring/80",
      )}
    >
      <span
        aria-hidden="true"
        className={cn(
          "pointer-events-none absolute top-1/2 left-1/2 h-8 w-1 -translate-x-1/2 -translate-y-1/2 rounded-full transition-opacity",
          dragging ? "bg-ring opacity-100" : "bg-ring/80 opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100",
        )}
      />
    </div>
  );
}
