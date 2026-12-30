import { ControlButton, Controls } from "@xyflow/react";
import { Hand, SquareDashedMousePointer } from "lucide-react";
import { useStudioStore, type CanvasMode } from "@/features/studio/state/studio-store";

interface Props {
  effectiveMode: CanvasMode;
}

/**
 * Shared ReactFlow canvas controls with a Pan/Select mode toggle button
 * below Zoom In, Zoom Out, and Fit View (works on touch/mobile and flips live with Ctrl).
 */
export function CanvasControls({ effectiveMode }: Props) {
  const toggleCanvasMode = useStudioStore((state) => state.toggleCanvasMode);
  const isSelect = effectiveMode === "select";

  return (
    <Controls showInteractive={false}>
      <ControlButton
        onClick={toggleCanvasMode}
        title={
          isSelect
            ? "Select mode (drag to select nodes) — click or hold Ctrl for Pan mode"
            : "Pan mode (drag to move canvas) — click or hold Ctrl for Select mode"
        }
        aria-label={isSelect ? "Switch to Pan mode" : "Switch to Select mode"}
        aria-pressed={isSelect}
        className={isSelect ? "!bg-primary !text-primary-foreground hover:!bg-primary/90" : undefined}
      >
        {isSelect ? (
          <SquareDashedMousePointer className="!max-h-3.5 !max-w-3.5 !fill-none" />
        ) : (
          <Hand className="!max-h-3.5 !max-w-3.5 !fill-none" />
        )}
      </ControlButton>
    </Controls>
  );
}
