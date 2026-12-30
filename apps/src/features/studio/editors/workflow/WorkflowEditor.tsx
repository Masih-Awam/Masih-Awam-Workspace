import { useMemo, useState } from "react";
import { ReactFlowProvider } from "@xyflow/react";
import { ArrowDown, ArrowRight, Play, RotateCcw, Square } from "lucide-react";
import { Button } from "@/components/ui/button";
import { findFlowLayoutIssues } from "@/domain/flow-layout";
import type { WorkflowElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { autoLayoutWorkflow, inferWorkflowDirection, type WorkflowDirection } from "@/domain/workflows";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { startRun, stopRun } from "../../debug";
import { CanvasGridControl } from "../CanvasGridControl";
import { EditableTitle } from "../EditableTitle";
import { WorkflowCanvas } from "./WorkflowCanvas";

/**
 * Dedicated K2 / OutSystems-style Workflow Designer for stateful business processes.
 */
export function WorkflowEditor({ project, element }: { project: Project; element: WorkflowElement }) {
  const running = useStudioStore((state) => state.debugRunning);
  const gridSize = useStudioStore((state) => state.canvasGridSize);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const [direction, setDirection] = useState<WorkflowDirection>(() => inferWorkflowDirection(element));
  const [layoutVersion, setLayoutVersion] = useState(0);

  const stepCount = element.nodes.filter((node) => node.type !== "start" && node.type !== "end" && node.type !== "comment").length;
  const approvalCount = element.nodes.filter((node) => node.type === "humanApproval").length;
  const layoutIssueCount = useMemo(() => findFlowLayoutIssues(element, direction).length, [element, direction]);

  const applyLayout = (nextDirection: WorkflowDirection) => {
    updateElement<WorkflowElement>(project.id, element.id, (current) =>
      autoLayoutWorkflow(current, nextDirection, gridSize),
    );
    setLayoutVersion((v) => v + 1);
  };

  const handleDirectionChange = (nextDirection: WorkflowDirection) => {
    if (nextDirection === direction) return;
    setDirection(nextDirection);
    applyLayout(nextDirection);
  };

  return (
    <div className="flex h-full flex-col">
      <div className="flex flex-wrap items-center gap-2 border-b px-3 py-1.5">
        <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-sm" />
        <span className="rounded border border-teal-500/30 bg-teal-500/10 px-1.5 py-0.5 text-[10px] font-medium text-teal-700 dark:text-teal-300">
          Workflow
        </span>
        <span className="text-xs text-muted-foreground">
          {stepCount} {stepCount === 1 ? "step" : "steps"}
          {approvalCount > 0 ? ` · ${approvalCount} ${approvalCount === 1 ? "approval" : "approvals"}` : ""}
        </span>

        <div className="ml-auto flex items-center gap-1.5">
          <div className="flex items-center rounded-md border border-border bg-muted/40 p-0.5" role="group" aria-label="Flow direction">
            <button
              type="button"
              onClick={() => handleDirectionChange("vertical")}
              className={cn(
                "inline-flex h-5 items-center gap-1 rounded px-2 text-xs font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                direction === "vertical"
                  ? "border border-border bg-card text-foreground"
                  : "text-muted-foreground hover:text-foreground",
              )}
              title="Top-to-bottom layout"
            >
              <ArrowDown className="size-3" /> Vertical
            </button>
            <button
              type="button"
              onClick={() => handleDirectionChange("horizontal")}
              className={cn(
                "inline-flex h-5 items-center gap-1 rounded px-2 text-xs font-medium transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                direction === "horizontal"
                  ? "border border-border bg-card text-foreground"
                  : "text-muted-foreground hover:text-foreground",
              )}
              title="Left-to-right layout"
            >
              <ArrowRight className="size-3" /> Horizontal
            </button>
          </div>
          <CanvasGridControl />
          <Button
            variant={layoutIssueCount > 0 ? "outline" : "ghost"}
            size="xs"
            className={layoutIssueCount > 0 ? "border-amber-500/50 text-amber-700 hover:bg-amber-500/10 dark:text-amber-300" : undefined}
            onClick={() => applyLayout(direction)}
            title={
              layoutIssueCount > 0
                ? `${layoutIssueCount} layout overlap warning(s) — click to fix with Auto-layout`
                : "Arrange workflow cards neatly on the grid"
            }
          >
            <RotateCcw className="size-3.5" /> Auto-layout
            {layoutIssueCount > 0 && (
              <span className="ml-0.5 rounded-full bg-amber-500/20 px-1.5 py-0 text-[10px] font-semibold">
                {layoutIssueCount}
              </span>
            )}
          </Button>
          <Button
            variant="outline"
            size="xs"
            onClick={() => (running ? stopRun() : void startRun(project, element))}
          >
            {running ? <Square className="size-3.5" /> : <Play className="size-3.5" />} {running ? "Stop" : "Run"}
          </Button>
        </div>
      </div>

      <div className="min-h-0 flex-1">
        <ReactFlowProvider>
          <WorkflowCanvas
            project={project}
            workflow={element}
            direction={direction}
            layoutVersion={layoutVersion}
          />
        </ReactFlowProvider>
      </div>
    </div>
  );
}
