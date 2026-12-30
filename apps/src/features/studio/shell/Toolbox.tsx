import { withDesignSystem } from "@/domain/design-system";
import { ELEMENT_LABELS, isFlowElement, isUiElement, type ModelElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { linkedDatabaseProjects } from "@/domain/sharing";
import { useLayout } from "@/lib/use-layout";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { SqlSchemaToolbox } from "../editors/sql/SqlSchemaToolbox";
import { AddItemDrawer } from "../editors/ui/designer/AddItemDrawer";
import { LogicNodeDrawer } from "../frontend/LogicNodeDrawer";

/** Unified mobile & embedded Toolbox reusing the modern desktop AddItemDrawer and LogicNodeDrawer. */
export function Toolbox({
  project,
  active,
  onCollapse,
}: {
  project: Project;
  active: ModelElement | null;
  onCollapse?: () => void;
}) {
  const projects = useProjectsStore((state) => state.projects);
  const mobile = useLayout() === "mobile";
  const setMobilePane = useStudioStore((state) => state.setMobilePane);
  const onInserted = mobile ? () => setMobilePane("editor") : undefined;

  if (isFlowElement(active)) {
    return (
      <LogicNodeDrawer
        project={project}
        action={active}
        onClose={onCollapse}
        onInserted={onInserted}
      />
    );
  }

  if (isUiElement(active)) {
    const themedProject = withDesignSystem(project, projects);
    return (
      <AddItemDrawer
        project={themedProject}
        owner={active}
        onClose={onCollapse}
        onInserted={onInserted}
      />
    );
  }

  if (active?.kind === "sqlQuery") {
    const sqlProject = project.database ? project : (linkedDatabaseProjects(project, projects)[0] ?? project);
    return (
      <section aria-label="Database Schema" className="flex h-full min-h-0 flex-col bg-card">
        <div className="flex h-11 shrink-0 items-center border-b border-border px-4">
          <span className="text-xs font-semibold text-foreground">Database Schema</span>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto">
          <SqlSchemaToolbox project={sqlProject} />
        </div>
      </section>
    );
  }

  return (
    <section aria-label="Toolbox" className="flex h-full flex-col bg-card">
      <div className="flex h-11 shrink-0 items-center border-b border-border px-4">
        <span className="text-xs font-semibold text-foreground">Toolbox</span>
      </div>
      <p className="p-4 text-xs text-muted-foreground">
        {active
          ? `The ${ELEMENT_LABELS[active.kind]} has no toolbox.`
          : "Open an element from Elements to see its toolbox."}
      </p>
    </section>
  );
}
