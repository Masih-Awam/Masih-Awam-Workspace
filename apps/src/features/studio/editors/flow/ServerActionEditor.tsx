import { useState } from "react";
import { ReactFlowProvider } from "@xyflow/react";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import type { ServerActionElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { EditableTitle } from "../EditableTitle";
import { FlowCanvas } from "./FlowCanvas";
import { ParametersEditor } from "./ParametersEditor";

export function ServerActionEditor({
  project,
  element,
}: {
  project: Project;
  element: ServerActionElement;
}) {
  const [view, setView] = useState<"flow" | "variables">("flow");
  return (
    <div className="flex h-full flex-col">
      <div className="flex items-center gap-3 border-b px-3 py-1.5">
        <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-sm" />
        <Tabs value={view} onValueChange={(value) => setView(value as typeof view)}>
          <TabsList className="h-7">
            <TabsTrigger value="flow" className="text-xs">
              Flow
            </TabsTrigger>
            <TabsTrigger value="variables" className="text-xs">
              Parameters and Variables
            </TabsTrigger>
          </TabsList>
        </Tabs>
      </div>
      <div className="min-h-0 flex-1">
        {view === "flow" ? (
          <ReactFlowProvider>
            <FlowCanvas project={project} action={element} />
          </ReactFlowProvider>
        ) : (
          <ParametersEditor project={project} action={element} />
        )}
      </div>
    </div>
  );
}
