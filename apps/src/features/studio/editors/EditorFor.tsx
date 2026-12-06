import { lazy, Suspense } from "react";
import { ELEMENT_LABELS, type ModelElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { AttributesEditor } from "./AttributesEditor";
import { ServiceEditor } from "./ServiceEditor";
import { StructureEditor } from "./StructureEditor";
import { TimerEditor } from "./TimerEditor";
import { VariablesEditor } from "./VariablesEditor";

const DiagramEditor = lazy(() =>
  import("./DiagramEditor").then((module) => ({ default: module.DiagramEditor })),
);

const SqlQueryEditor = lazy(() =>
  import("./sql/SqlQueryEditor").then((module) => ({ default: module.SqlQueryEditor })),
);

const TestSuiteEditor = lazy(() =>
  import("./TestSuiteEditor").then((module) => ({ default: module.TestSuiteEditor })),
);

const ServerActionEditor = lazy(() =>
  import("./flow/ServerActionEditor").then((module) => ({ default: module.ServerActionEditor })),
);

const WorkflowEditor = lazy(() =>
  import("./workflow/WorkflowEditor").then((module) => ({ default: module.WorkflowEditor })),
);

const DesignTokensEditor = lazy(() =>
  import("./DesignTokensEditor").then((module) => ({ default: module.DesignTokensEditor })),
);

const AssetEditor = lazy(() =>
  import("./AssetEditor").then((module) => ({ default: module.AssetEditor })),
);

const UiComponentEditor = lazy(() =>
  import("./ui/UiComponentEditor").then((module) => ({ default: module.UiComponentEditor })),
);

const UiEditor = lazy(() =>
  import("./ui/UiEditor").then((module) => ({ default: module.UiEditor })),
);

const UiuxHtmlEditor = lazy(() =>
  import("./ui/UiuxHtmlEditor").then((module) => ({ default: module.UiuxHtmlEditor })),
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
    case "sessionVariable":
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
    case "workflow":
      return (
        <Suspense fallback={null}>
          <WorkflowEditor project={project} element={element} />
        </Suspense>
      );
    case "screen":
      if (project.kind === "uiux") {
        return (
          <Suspense fallback={null}>
            <UiuxHtmlEditor project={project} element={element} />
          </Suspense>
        );
      }
      return (
        <Suspense fallback={null}>
          <UiEditor project={project} element={element} />
        </Suspense>
      );
    case "block":
      return (
        <Suspense fallback={null}>
          <UiEditor project={project} element={element} />
        </Suspense>
      );
    case "designTokens":
      return (
        <Suspense fallback={null}>
          <DesignTokensEditor project={project} element={element} />
        </Suspense>
      );
    case "asset":
      return (
        <Suspense fallback={null}>
          <AssetEditor project={project} element={element} />
        </Suspense>
      );
    case "uiComponent":
      return (
        <Suspense fallback={null}>
          <UiComponentEditor project={project} element={element} />
        </Suspense>
      );
    case "entityDiagram":
      return (
        <Suspense fallback={null}>
          <DiagramEditor project={project} element={element} />
        </Suspense>
      );
    case "sqlQuery":
      return (
        <Suspense fallback={null}>
          <SqlQueryEditor project={project} element={element} />
        </Suspense>
      );
    case "testSuite":
      return (
        <Suspense fallback={null}>
          <TestSuiteEditor project={project} element={element} />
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
