import { ReactFlowProvider } from "@xyflow/react";
import type { FlowElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { EditableTitle } from "../EditableTitle";
import { FlowCanvas } from "./FlowCanvas";

/** The flow of a Server or Repository Action. Its parameters and variables live under it in the tree. */
export function ServerActionEditor({ project, element }: { project: Project; element: FlowElement }) {
  return (
    <div className="flex h-full flex-col">
      <div className="flex items-center gap-3 border-b px-3 py-1.5">
        <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-sm" />
      </div>
      <div className="min-h-0 flex-1">
        <ReactFlowProvider>
          <FlowCanvas project={project} action={element} />
        </ReactFlowProvider>
      </div>
    </div>
  );
}
