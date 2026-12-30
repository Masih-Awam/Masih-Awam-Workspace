import { useState } from "react";
import { ReactFlowProvider } from "@xyflow/react";
import { Play, RotateCcw, Square } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { autoLayoutFlow } from "@/domain/flow-layout";
import type { FlowElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { startRun, stopRun } from "../../debug";
import { EditableTitle } from "../EditableTitle";
import { CanvasGridControl } from "../CanvasGridControl";
import { FlowCanvas } from "./FlowCanvas";

/** The flow of a Server or Repository Action, or of an External Service. Its parameters and variables live under it in the tree. */
export function ServerActionEditor({ project, element }: { project: Project; element: FlowElement }) {
  const running = useStudioStore((state) => state.debugRunning);
  const roleId = useStudioStore((state) => state.debugRoleId);
  const setRole = useStudioStore((state) => state.setDebugRole);
  const gridSize = useStudioStore((state) => state.canvasGridSize);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const roles = element.kind === "serverAction" ? project.elements.filter((entry) => entry.kind === "role") : [];
  const selectedRole = roles.find((entry) => entry.id === roleId);
  const [chosenId, setChosenId] = useState<string>();
  const [layoutVersion, setLayoutVersion] = useState(0);
  // A service is run on its own, one operation at a time, so there is one to choose beside Run.
  const operations = element.kind === "externalService" ? element.operations : [];
  const operation = operations.find((entry) => entry.id === chosenId) ?? operations[0];

  const handleAutoLayout = () => {
    updateElement<FlowElement>(project.id, element.id, (current) => autoLayoutFlow(current, gridSize));
    setLayoutVersion((v) => v + 1);
  };

  return (
    <div className="flex h-full flex-col">
      <div className="flex items-center gap-3 border-b px-3 py-1.5">
        <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-sm" />
        <div className="ml-auto flex items-center gap-1.5">
          {roles.length > 0 && !running && (
            <Select value={selectedRole?.id ?? "none"} onValueChange={(value) => setRole(value === "none" ? null : value)}>
              <SelectTrigger size="sm" className="h-6 w-36 text-xs" aria-label="Run as role">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="none">Run as: No role</SelectItem>
                {roles.map((role) => <SelectItem key={role.id} value={role.id}>Run as: {role.name}</SelectItem>)}
              </SelectContent>
            </Select>
          )}
          {operation && !running && (
            <Select value={operation.id} onValueChange={setChosenId}>
              <SelectTrigger size="sm" className="h-6 w-32 text-xs" aria-label="Operation to run">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {operations.map((entry) => (
                  <SelectItem key={entry.id} value={entry.id}>
                    {entry.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}
          <CanvasGridControl />
          <Button
            variant="ghost"
            size="xs"
            onClick={handleAutoLayout}
            title="Arrange nodes and lines neatly on the grid"
          >
            <RotateCcw className="size-3.5" /> Auto-layout
          </Button>
          {/* While it runs the same button stops it, so the Debugger needs no controls of its own. */}
          <Button variant="outline" size="xs" onClick={() => (running ? stopRun() : void startRun(project, element, operation?.id))}>
            {running ? <Square className="size-3.5" /> : <Play className="size-3.5" />} {running ? "Stop" : "Run"}
          </Button>
        </div>
      </div>
      <div className="min-h-0 flex-1">
        <ReactFlowProvider>
          <FlowCanvas project={project} action={element} layoutVersion={layoutVersion} />
        </ReactFlowProvider>
      </div>
    </div>
  );
}
