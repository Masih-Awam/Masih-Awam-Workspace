import { useEffect, useMemo, useState } from "react";
import { usePanelRef } from "react-resizable-panels";
import { Navigate, useParams } from "react-router-dom";
import { ResizableHandle, ResizablePanel, ResizablePanelGroup } from "@/components/ui/resizable";
import { TooltipProvider } from "@/components/ui/tooltip";
import { simulatePublish } from "@/domain/publish";
import { stackDisplay } from "@/domain/stacks";
import { tabsFor } from "@/domain/tree";
import { validateProject } from "@/domain/validate";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { CollapsedRail } from "./shell/CollapsedRail";
import { useCollapsiblePanel } from "./shell/use-collapsible-panel";
import { BottomPanel } from "./shell/BottomPanel";
import { EditorArea } from "./shell/EditorArea";
import { ElementTree } from "./shell/ElementTree";
import { PropertiesPanel } from "./shell/PropertiesPanel";
import { Toolbox } from "./shell/Toolbox";
import { TopBar } from "./shell/TopBar";

export function StudioPage() {
  const { projectId = "" } = useParams();
  const project = useProjectsStore((state) => state.projects.find((p) => p.id === projectId));
  const enter = useStudioStore((state) => state.enter);
  const activeId = useStudioStore((state) => state.activeId);
  const showBottom = useStudioStore((state) => state.showBottom);
  const ready = useStudioStore((state) => state.projectId === projectId);
  const [publishLog, setPublishLog] = useState<string[]>([]);
  const toolbox = useCollapsiblePanel();
  const side = useCollapsiblePanel();
  const properties = useCollapsiblePanel();
  const bottom = usePanelRef();
  const bottomOpen = useStudioStore((state) => state.bottomOpen);
  const setBottomOpen = useStudioStore((state) => state.setBottomOpen);

  const kind = project?.kind;
  useEffect(() => {
    if (!kind) return;
    enter(projectId, tabsFor(kind)[0]);
    // Undo history starts fresh for each project session.
    useProjectsStore.temporal.getState().clear();
  }, [enter, projectId, kind]);

  // The store says whether the bottom panel should be open (Publish opens it); keep the panel in step.
  useEffect(() => {
    const panel = bottom.current;
    if (!panel || panel.isCollapsed() === !bottomOpen) return;
    if (bottomOpen) panel.expand();
    else panel.collapse();
  }, [bottom, bottomOpen]);

  const issues = useMemo(() => (project ? validateProject(project) : []), [project]);

  if (!project) return <Navigate to="/projects" replace />;
  if (!ready) return null;

  const publish = () => {
    const result = simulatePublish(stackDisplay(project.stackId, project.frameworkId), issues);
    setPublishLog(result.steps);
    showBottom(result.ok ? "publish" : "truechange");
  };

  const active = project.elements.find((element) => element.id === activeId) ?? null;

  return (
    <TooltipProvider>
      <div className="flex h-screen flex-col">
        <TopBar project={project} onPublish={publish} />
        <ResizablePanelGroup orientation="vertical" className="min-h-0 flex-1">
          <ResizablePanel defaultSize="78%" minSize="30%">
            <ResizablePanelGroup orientation="horizontal">
              <ResizablePanel
                panelRef={toolbox.ref}
                onResize={toolbox.onResize}
                collapsible
                collapsedSize="36px"
                defaultSize="18%"
                minSize="150px"
              >
                {toolbox.collapsed ? (
                  <CollapsedRail label="Toolbox" edge="left" onExpand={toolbox.toggle} />
                ) : (
                  <Toolbox project={project} active={active} onCollapse={toolbox.toggle} />
                )}
              </ResizablePanel>
              <ResizableHandle />
              <ResizablePanel defaultSize="50%" minSize="25%">
                <EditorArea project={project} />
              </ResizablePanel>
              <ResizableHandle />
              <ResizablePanel
                panelRef={side.ref}
                onResize={side.onResize}
                collapsible
                collapsedSize="36px"
                defaultSize="32%"
                minSize="240px"
              >
                {side.collapsed ? (
                  <CollapsedRail label="Elements" edge="right" onExpand={side.toggle} />
                ) : (
                  <ResizablePanelGroup orientation="vertical">
                    <ResizablePanel defaultSize="55%" minSize="25%">
                      <ElementTree project={project} issues={issues} onCollapse={side.toggle} />
                    </ResizablePanel>
                    <ResizableHandle />
                    <ResizablePanel
                      panelRef={properties.ref}
                      onResize={properties.onResize}
                      collapsible
                      collapsedSize="36px"
                      defaultSize="45%"
                      minSize="120px"
                    >
                      {properties.collapsed ? (
                        <CollapsedRail label="Properties" edge="bottom" onExpand={properties.toggle} />
                      ) : (
                        <PropertiesPanel project={project} onCollapse={properties.toggle} />
                      )}
                    </ResizablePanel>
                  </ResizablePanelGroup>
                )}
              </ResizablePanel>
            </ResizablePanelGroup>
          </ResizablePanel>
          <ResizableHandle />
          <ResizablePanel
            panelRef={bottom}
            onResize={() => setBottomOpen(!bottom.current?.isCollapsed())}
            collapsible
            collapsedSize="37px"
            defaultSize="22%"
            minSize="120px"
          >
            <BottomPanel project={project} issues={issues} publishLog={publishLog} />
          </ResizablePanel>
        </ResizablePanelGroup>
      </div>
    </TooltipProvider>
  );
}
