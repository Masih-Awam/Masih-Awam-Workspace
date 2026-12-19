import { useRef, useState, type KeyboardEvent, type PointerEvent as ReactPointerEvent } from "react";
import { cn } from "@/lib/utils";

export const DEFAULT_BOTTOM_HEIGHT = 220;
export const MIN_BOTTOM_HEIGHT = 120;

export function maxBottomHeight(): number {
  if (typeof window === "undefined") return 640;
  return Math.max(MIN_BOTTOM_HEIGHT, Math.min(640, Math.floor(window.innerHeight * 0.72)));
}

export function clampBottomHeight(value: number): number {
  return Math.min(maxBottomHeight(), Math.max(MIN_BOTTOM_HEIGHT, Math.round(value)));
}

/**
 * Accessible horizontal resize handle along the top edge of the Studio BottomPanel.
 * Protects iframes from swallowing pointer events during drag and supports double-click reset
 * as well as keyboard ArrowUp/ArrowDown resizing.
 */
export function BottomResizeHandle({
  height,
  onResize,
  onCommit,
  onReset,
}: {
  height: number;
  onResize: (nextHeight: number) => void;
  onCommit: (finalHeight: number) => void;
  onReset: () => void;
}) {
  const [dragging, setDragging] = useState(false);
  const dragRef = useRef<{ startY: number; startHeight: number; latestHeight: number } | null>(null);

  const onPointerDown = (event: ReactPointerEvent<HTMLDivElement>) => {
    if (event.button !== 0) return;
    event.preventDefault();
    dragRef.current = { startY: event.clientY, startHeight: height, latestHeight: height };
    setDragging(true);
    document.body.classList.add("studio-resizing");
    event.currentTarget.setPointerCapture?.(event.pointerId);
  };

  const onPointerMove = (event: ReactPointerEvent<HTMLDivElement>) => {
    const drag = dragRef.current;
    if (!drag) return;
    const next = clampBottomHeight(drag.startHeight + (drag.startY - event.clientY));
    drag.latestHeight = next;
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
    onCommit(drag.latestHeight);
  };

  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key === "Home") {
      event.preventDefault();
      onReset();
      return;
    }
    if (event.key !== "ArrowUp" && event.key !== "ArrowDown") return;
    event.preventDefault();
    const step = event.shiftKey ? 32 : 16;
    const next = clampBottomHeight(height + (event.key === "ArrowUp" ? step : -step));
    onCommit(next);
  };

  return (
    <div
      role="separator"
      tabIndex={0}
      aria-orientation="horizontal"
      aria-label="Resize output panel"
      aria-valuenow={height}
      aria-valuemin={MIN_BOTTOM_HEIGHT}
      aria-valuemax={maxBottomHeight()}
      title="Drag up/down to resize · Double-click to reset"
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={endDrag}
      onPointerCancel={endDrag}
      onDoubleClick={onReset}
      onKeyDown={onKeyDown}
      className={cn(
        "group relative h-px w-full shrink-0 cursor-row-resize select-none bg-border transition-colors focus-visible:bg-ring focus-visible:outline-none",
        "after:absolute after:inset-x-0 after:-top-1 after:z-20 after:h-2.5 after:content-['']",
        dragging ? "bg-ring" : "hover:bg-ring/80",
      )}
    >
      <span
        aria-hidden="true"
        className={cn(
          "pointer-events-none absolute top-1/2 left-1/2 h-1 w-8 -translate-x-1/2 -translate-y-1/2 rounded-full transition-opacity",
          dragging ? "bg-ring opacity-100" : "bg-ring/80 opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100",
        )}
      />
    </div>
  );
}
