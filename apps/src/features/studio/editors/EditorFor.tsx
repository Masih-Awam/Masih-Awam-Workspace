import { lazy, Suspense } from "react";
import { ELEMENT_LABELS, type ModelElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { AttributesEditor } from "./AttributesEditor";
import { DesignTokensEditor } from "./DesignTokensEditor";
import { ServiceEditor } from "./ServiceEditor";
import { StructureEditor } from "./StructureEditor";
import { TimerEditor } from "./TimerEditor";
import { UiComponentEditor } from "./ui/UiComponentEditor";
import { UiEditor } from "./ui/UiEditor";
import { VariablesEditor } from "./VariablesEditor";

const DiagramEditor = lazy(() =>
  import("./DiagramEditor").then((module) => ({ default: module.DiagramEditor })),
);

const ServerActionEditor = lazy(() =>
  import("./flow/ServerActionEditor").then((module) => ({ default: module.ServerActionEditor })),
);

const SELF_EXPLANATORY = new Set(["role"]);

/** The single place that maps an element kind to its editor. */
export function EditorFor({ project, element }: { project: Project; element: ModelElement }) {
  switch (element.kind) {
    case "entity":
      return <AttributesEditor project={project} element={element} />;
    case "structure":
      return <StructureEditor project={project} element={element} />;
    case "siteProperty":
    case "serverVariable":
    case "clientVariable":
      return <VariablesEditor project={project} kind={element.kind} />;
    case "timer":
      return <TimerEditor project={project} element={element} />;
    case "exposedService":
      return <ServiceEditor project={project} element={element} />;
    // An External Service is drawn as a flow, like a Repository Action.
    case "externalService":
    case "serverAction":
    case "repositoryAction":
    case "clientAction":
      return (
        <Suspense fallback={null}>
          <ServerActionEditor project={project} element={element} />
        </Suspense>
      );
    case "screen":
    case "block":
      return <UiEditor project={project} element={element} />;
    case "designTokens":
      return <DesignTokensEditor project={project} element={element} />;
    case "uiComponent":
      return <UiComponentEditor project={project} element={element} />;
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
