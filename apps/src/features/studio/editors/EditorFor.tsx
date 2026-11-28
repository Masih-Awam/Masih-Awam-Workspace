import { lazy, Suspense } from "react";
import { ELEMENT_LABELS, type ModelElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { AttributesEditor } from "./AttributesEditor";
import { RestEditor } from "./RestEditor";
import { TimerEditor } from "./TimerEditor";
import { VariableEditor } from "./VariableEditor";
import { EnvironmentEditor } from "./EnvironmentEditor";

const DiagramEditor = lazy(() =>
  import("./DiagramEditor").then((module) => ({ default: module.DiagramEditor })),
);

const ServerActionEditor = lazy(() =>
  import("./flow/ServerActionEditor").then((module) => ({ default: module.ServerActionEditor })),
);

const SELF_EXPLANATORY = new Set(["role", "exception"]);

/** The single place that maps an element kind to its editor. */
export function EditorFor({ project, element }: { project: Project; element: ModelElement }) {
  switch (element.kind) {
    case "entity":
    case "structure":
      return <AttributesEditor project={project} element={element} />;
    case "siteProperty":
      return <EnvironmentEditor project={project} />;
    case "clientVariable":
      return <VariableEditor project={project} element={element} />;
    case "timer":
      return <TimerEditor project={project} element={element} />;
    case "restExposed":
    case "restConsumed":
      return <RestEditor project={project} element={element} />;
    case "serverAction":
      return (
        <Suspense fallback={null}>
          <ServerActionEditor project={project} element={element} />
        </Suspense>
      );
    case "entityDiagram":
      return (
        <Suspense fallback={null}>
          <DiagramEditor project={project} element={element} />
        </Suspense>
      );
    default:
      return (
        <div className="flex h-full items-center justify-center p-6 text-center">
          <div>
            <p className="font-medium">
              {ELEMENT_LABELS[element.kind]}: {element.name}
            </p>
            <p className="mt-1 text-sm text-muted-foreground">
              {SELF_EXPLANATORY.has(element.kind)
                ? "Rename it in Properties. Use it from Server Actions and expressions."
                : "The visual editor for this element is built in a later step."}
            </p>
          </div>
        </div>
      );
  }
}
