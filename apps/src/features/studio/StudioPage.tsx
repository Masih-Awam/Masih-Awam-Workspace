import { useEffect, useMemo, useState } from "react";
import { usePanelRef } from "react-resizable-panels";
import { Navigate, useParams } from "react-router-dom";
import { ResizableHandle, ResizablePanel, ResizablePanelGroup } from "@/components/ui/resizable";
import { TooltipProvider } from "@/components/ui/tooltip";
import { simulatePublish } from "@/domain/publish";
import { techLabel } from "@/domain/project";
import { tabsFor } from "@/domain/tree";
import { validateProject } from "@/domain/validate";
import { isUiElement } from "@/domain/model";
import { useLayout } from "@/lib/use-layout";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { CollapsedRail } from "./shell/CollapsedRail";
import { useCollapsiblePanel } from "./shell/use-collapsible-panel";
import { BottomPanel } from "./shell/BottomPanel";
import { EditorArea } from "./shell/EditorArea";
import { SideTreePanel } from "./shell/SideTreePanel";
import { PropertiesPanel } from "./shell/PropertiesPanel";
import { Toolbox } from "./shell/Toolbox";
import { TopBar } from "./shell/TopBar";
import { StudioMobile } from "./StudioMobile";

export function StudioPage() {
  const { projectId = "" } = useParams();
  const layout = useLayout();
  const projects = useProjectsStore((state) => state.projects);
  const project = projects.find((p) => p.id === projectId);
  const enter = useStudioStore((state) => state.enter);
  const activeId = useStudioStore((state) => state.activeId);
  const showBottom = useStudioStore((state) => state.showBottom);
  const setViewport = useStudioStore((state) => state.setViewport);
  const ready = useStudioStore((state) => state.projectId === projectId);
  const [publishLog, setPublishLog] = useState<string[]>([]);
  // On a tablet the side panels get what they need to show their tabs; the toolbox is collapsed on arrival.
  const sizes = layout === "tablet" ? { toolbox: "5%", editor: "53%", side: "42%" } : { toolbox: "18%", editor: "50%", side: "32%" };
  const toolbox = useCollapsiblePanel(sizes.toolbox === "5%" ? "18%" : sizes.toolbox);
  const side = useCollapsiblePanel(sizes.side);
  const properties = useCollapsiblePanel("45%");
  const bottom = usePanelRef();
  const bottomOpen = useStudioStore((state) => state.bottomOpen);
  const setBottomOpen = useStudioStore((state) => state.setBottomOpen);

  const kind = project?.kind;
  const activeElement = project?.elements.find((element) => element.id === activeId) ?? null;
  const editingUi = isUiElement(activeElement);
  useEffect(() => {
    if (!kind) return;
    enter(projectId, tabsFor(kind)[0]);
    // Undo history starts fresh for each project session.
    useProjectsStore.temporal.getState().clear();
  }, [enter, projectId, kind]);

  useEffect(() => {
    if (activeElement?.kind === "entityDiagram" && !toolbox.collapsed) {
      toolbox.ref.current?.collapse();
    }
  }, [activeElement?.kind, toolbox.collapsed, toolbox.ref]);

  // A phone shows a Screen or Block at phone width.
  useEffect(() => {
    if (editingUi && layout === "mobile") setViewport("mobile");
  }, [editingUi, activeId, layout, setViewport]);

  // The store says whether the bottom panel should be open (Publish opens it); keep the panel in step.
  useEffect(() => {
    const panel = bottom.current;
    if (!panel || panel.isCollapsed() === !bottomOpen) return;
    if (bottomOpen) panel.expand();
    else panel.collapse();
  }, [bottom, bottomOpen]);

  // On a tablet the side panels start as slim rails so the editor keeps the width.
  useEffect(() => {
    if (layout !== "tablet") return;
    // The panels register with the group a moment after mount, so wait for that.
    const timer = setTimeout(() => {
      toolbox.ref.current?.collapse();
      properties.ref.current?.collapse();
    }, 100);
    return () => clearTimeout(timer);
  }, [layout, toolbox.ref, properties.ref]);

  const issues = useMemo(() => (project ? validateProject(project, projects) : []), [project, projects]);

  if (!project) return <Navigate to="/projects" replace />;
  if (!ready) return null;

  const publish = () => {
    const result = simulatePublish(techLabel(project), issues);
    setPublishLog(result.steps);
    showBottom(result.ok ? "publish" : "truechange");
  };

  const active = project.elements.find((element) => element.id === activeId) ?? null;

  if (layout === "mobile") {
    return (
      <TooltipProvider>
        <StudioMobile project={project} issues={issues} publishLog={publishLog} onPublish={publish} />
      </TooltipProvider>
    );
  }

  return (
    <TooltipProvider>
      <div className="flex h-dvh flex-col">
        <TopBar project={project} onPublish={publish} />
        <ResizablePanelGroup orientation="vertical" className="min-h-0 flex-1">
          <ResizablePanel defaultSize="78%" minSize="30%">
            <ResizablePanelGroup orientation="horizontal">
              <ResizablePanel
                panelRef={toolbox.ref}
                onResize={toolbox.onResize}
                collapsible
                collapsedSize="36px"
                defaultSize={sizes.toolbox}
                minSize="150px"
              >
                {toolbox.collapsed ? (
                  <CollapsedRail label="Toolbox" edge="left" onExpand={toolbox.expand} />
                ) : (
                  <Toolbox project={project} active={active} onCollapse={toolbox.collapse} />
                )}
              </ResizablePanel>
              <ResizableHandle />
              <ResizablePanel defaultSize={sizes.editor} minSize="25%">
                <EditorArea project={project} />
              </ResizablePanel>
              <ResizableHandle />
              <ResizablePanel
                panelRef={side.ref}
                onResize={side.onResize}
                collapsible
                collapsedSize="36px"
                defaultSize={sizes.side}
                minSize="240px"
              >
                {side.collapsed ? (
                  <CollapsedRail label="Elements" edge="right" onExpand={side.expand} />
                ) : (
                  <ResizablePanelGroup orientation="vertical">
                    <ResizablePanel defaultSize="55%" minSize="25%">
                      <SideTreePanel project={project} issues={issues} onCollapse={side.collapse} />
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
                        <CollapsedRail label="Properties" edge="bottom" onExpand={properties.expand} />
                      ) : (
                        <PropertiesPanel project={project} onCollapse={properties.collapse} />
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
