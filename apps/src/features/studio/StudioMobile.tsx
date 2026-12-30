import { useEffect, useMemo } from "react";
import { isFlowElement, isUiElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import type { PublishButtonState } from "@/domain/publish-state";
import type { Issue } from "@/domain/validate";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { BottomPanel } from "./shell/BottomPanel";
import type { ExternalPublishState } from "./shell/CodegenPublishPanel";
import { EditorArea } from "./shell/EditorArea";
import { SideTreePanel } from "./shell/SideTreePanel";
import { MobileNav } from "./shell/MobileNav";
import { PropertiesPanel } from "./shell/PropertiesPanel";
import { Toolbox } from "./shell/Toolbox";
import { TopBar } from "./shell/TopBar";

interface Props {
  project: Project;
  issues: readonly Issue[];
  publishLog: readonly string[];
  codegenTrigger?: number;
  externalPublish?: ExternalPublishState | null;
  publishState: PublishButtonState;
  onPublish: () => void;
}

/** The Studio on a phone: one pane fills the screen and a bottom bar switches between them. */
export function StudioMobile({
  project,
  issues,
  publishLog,
  codegenTrigger = 0,
  externalPublish,
  publishState,
  onPublish,
}: Props) {
  const pane = useStudioStore((state) => state.mobilePane);
  const activeId = useStudioStore((state) => state.activeId);
  const openElement = useStudioStore((state) => state.openElement);
  const active = project.elements.find((element) => element.id === activeId) ?? null;

  const defaultElement = useMemo(
    () =>
      project.elements.find((el) => isUiElement(el)) ??
      project.elements.find((el) => isFlowElement(el)) ??
      project.elements.find((el) => el.kind === "entity" || el.kind === "sqlQuery") ??
      project.elements[0] ??
      null,
    [project.elements],
  );

  useEffect(() => {
    if (!active && defaultElement) {
      openElement(defaultElement.id);
    }
  }, [active, defaultElement, openElement]);

  const resolvedActive = active ?? defaultElement;
  const errors = issues.filter((issue) => issue.severity === "error").length;

  return (
    <div className="flex h-dvh flex-col overflow-hidden bg-background">
      <TopBar project={project} publishState={publishState} onPublish={onPublish} />
      <div className="relative min-h-0 flex-1 overflow-hidden">
        {pane === "elements" && <SideTreePanel project={project} issues={issues} />}
        {pane === "editor" && <EditorArea project={project} />}
        {pane === "properties" && <PropertiesPanel project={project} />}
        {pane === "toolbox" && <Toolbox project={project} active={resolvedActive} />}
        {pane === "output" && (
          <BottomPanel
            project={project}
            issues={issues}
            publishLog={publishLog}
            codegenTrigger={codegenTrigger}
            externalPublish={externalPublish}
            onRetryAppPublish={onPublish}
            embedded
          />
        )}
      </div>
      <MobileNav issueCount={errors} />
    </div>
  );
}
