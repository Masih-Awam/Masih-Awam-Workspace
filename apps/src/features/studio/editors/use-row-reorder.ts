import { useState, type DragEvent, type KeyboardEvent } from "react";
import { cn } from "@/lib/utils";

/**
 * Drag a row by its handle to reorder it, or press the arrow keys while the handle is focused.
 * `move` receives the id of the row and the position it should take.
 */
export function useRowReorder(move: (id: string, toIndex: number) => void) {
  const [draggingId, setDraggingId] = useState<string | null>(null);
  const [overId, setOverId] = useState<string | null>(null);

  const end = () => {
    setDraggingId(null);
    setOverId(null);
  };

  /** Props for the table row that can receive a dragged row. */
  const rowProps = (id: string, index: number) => ({
    onDragOver: (event: DragEvent) => {
      if (!draggingId) return;
      event.preventDefault();
      setOverId(id);
    },
    onDrop: (event: DragEvent) => {
      event.preventDefault();
      if (draggingId && draggingId !== id) move(draggingId, index);
      end();
    },
    className: cn(
      draggingId === id && "opacity-50",
      overId === id && draggingId !== id && "shadow-[inset_0_2px_0_0_var(--ring)]",
    ),
  });

  /** Props for the small grip button that starts a drag. */
  const handleProps = (id: string, index: number, label: string) => ({
    type: "button" as const,
    draggable: true,
    "aria-label": `Move ${label}`,
    title: "Drag to reorder, or use the arrow keys",
    className:
      "cursor-grab rounded p-1 text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none active:cursor-grabbing",
    onDragStart: (event: DragEvent<HTMLButtonElement>) => {
      setDraggingId(id);
      event.dataTransfer.effectAllowed = "move";
      const row = event.currentTarget.closest("tr");
      if (row) event.dataTransfer.setDragImage(row, 16, 16);
    },
    onDragEnd: end,
    onKeyDown: (event: KeyboardEvent) => {
      if (event.key !== "ArrowUp" && event.key !== "ArrowDown") return;
      event.preventDefault();
      move(id, index + (event.key === "ArrowUp" ? -1 : 1));
    },
  });

  return { rowProps, handleProps };
}
