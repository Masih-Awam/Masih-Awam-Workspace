import { ListTree } from "lucide-react";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { isUiElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import type { Issue } from "@/domain/validate";
import { useStudioStore } from "@/store/studio-store";
import { WidgetTree } from "../editors/ui/WidgetTree";
import { ElementTree, ElementTreeList, ElementTreeTabs } from "./ElementTree";
import { PANEL_TAB, PANEL_TABS_LIST } from "./panel-tabs";

/**
 * The element tree. While a Screen or Block is open, a second row under the main tabs switches between the tree and
 * a List View of its widgets, so the main tabs never move when switching.
 */
export function SideTreePanel({ project, issues, onCollapse }: { project: Project; issues: readonly Issue[]; onCollapse?: () => void }) {
  const activeId = useStudioStore((state) => state.activeId);
  const projectTab = useStudioStore((state) => state.tab);
  const treePanel = useStudioStore((state) => state.treePanel);
  const setTreePanel = useStudioStore((state) => state.setTreePanel);
  const active = project.elements.find((element) => element.id === activeId);

  if (projectTab !== "interface" || !isUiElement(active)) {
    return <ElementTree project={project} issues={issues} onCollapse={onCollapse} />;
  }

  return (
    <section aria-label="Element tree" className="flex h-full min-h-0 flex-col">
      <ElementTreeTabs project={project} onCollapse={onCollapse} />
      <Tabs value={treePanel} onValueChange={(next) => setTreePanel(next as "elements" | "widgets")} className="min-h-0 flex-1 gap-0">
        <div className="px-2 pb-2">
          <TabsList className={`${PANEL_TABS_LIST} grid grid-cols-2`}>
            <TabsTrigger value="elements" className={PANEL_TAB}>Elements</TabsTrigger>
            <TabsTrigger value="widgets" className={PANEL_TAB}><ListTree className="size-3.5" /> List View</TabsTrigger>
          </TabsList>
        </div>
        <TabsContent value="elements" className="flex min-h-0 flex-1 flex-col"><ElementTreeList project={project} issues={issues} /></TabsContent>
        <TabsContent value="widgets" className="min-h-0 flex-1"><WidgetTree project={project} owner={active} /></TabsContent>
      </Tabs>
    </section>
  );
}
