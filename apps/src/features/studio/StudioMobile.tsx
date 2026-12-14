import type { Project } from "@/domain/project";
import type { PublishButtonState } from "@/domain/publish-state";
import type { Issue } from "@/domain/validate";
import { useStudioStore } from "@/store/studio-store";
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
  const active = project.elements.find((element) => element.id === activeId) ?? null;
  const errors = issues.filter((issue) => issue.severity === "error").length;

  return (
    <div className="flex h-dvh flex-col">
      <TopBar project={project} publishState={publishState} onPublish={onPublish} />
      <div className="relative min-h-0 flex-1">
        {pane === "elements" && <SideTreePanel project={project} issues={issues} />}
        {pane === "editor" && <EditorArea project={project} />}
        {pane === "properties" && <PropertiesPanel project={project} />}
        {pane === "toolbox" && <Toolbox project={project} active={active} />}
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
