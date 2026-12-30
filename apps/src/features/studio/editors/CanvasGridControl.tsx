import { Grid2x2 } from "lucide-react";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { CANVAS_GRID_SIZES, type CanvasGridSize } from "@/domain/canvas-grid";
import { useStudioStore } from "@/features/studio/state/studio-store";

const GRID_LABELS: Record<CanvasGridSize, string> = {
  16: "16px (Compact)",
  20: "20px (Balanced)",
  24: "24px (Default)",
  32: "32px (Spacious)",
};

/** Shared grid-scale selector that updates both dot-grid spacing and snap-to-grid across all canvases. */
export function CanvasGridControl() {
  const gridSize = useStudioStore((state) => state.canvasGridSize);
  const setGridSize = useStudioStore((state) => state.setCanvasGridSize);

  return (
    <Select
      value={String(gridSize)}
      onValueChange={(value) => setGridSize(Number(value) as CanvasGridSize)}
    >
      <SelectTrigger
        size="sm"
        aria-label="Canvas grid size"
        title="Grid snap & dot spacing across all flows (hold Alt to drag freely)"
        className="h-7 gap-1.5 px-2 text-xs"
      >
        <Grid2x2 className="size-3.5 shrink-0 text-muted-foreground" />
        <SelectValue>{gridSize}px</SelectValue>
      </SelectTrigger>
      <SelectContent align="end">
        {CANVAS_GRID_SIZES.map((size) => (
          <SelectItem key={size} value={String(size)}>
            {GRID_LABELS[size]}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
