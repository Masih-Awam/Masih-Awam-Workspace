import { FlaskConical, ListTree } from "lucide-react";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { isUiElement, type TestLayer } from "@/domain/model";
import type { Project } from "@/domain/project";
import type { Issue } from "@/domain/validate";
import { useStudioStore } from "@/store/studio-store";
import { WidgetTree } from "../editors/ui/WidgetTree";
import { ElementTree, ElementTreeList, ElementTreeTabs } from "./ElementTree";
import { TestTreePanel } from "./TestTreePanel";
import { PANEL_TAB, PANEL_TABS_LIST } from "./panel-tabs";

const TESTABLE_LAYERS = new Set<string>(["interface", "handlers", "logic", "repository"]);

/**
 * The element tree. While a Screen or Block is open, a second row under the main tabs switches between the tree,
 * a List View of its widgets, and Interface Playwright E2E tests. On Handlers, Logic, and Repository, a second row
 * switches between Elements and Tests.
 */
export function SideTreePanel({ project, issues, onCollapse }: { project: Project; issues: readonly Issue[]; onCollapse?: () => void }) {
  const activeId = useStudioStore((state) => state.activeId);
  const projectTab = useStudioStore((state) => state.tab);
  const treePanel = useStudioStore((state) => state.treePanel);
  const setTreePanel = useStudioStore((state) => state.setTreePanel);
  const sideSubTab = useStudioStore((state) => state.sideSubTab);
  const setSideSubTab = useStudioStore((state) => state.setSideSubTab);
  const active = project.elements.find((element) => element.id === activeId);

  if (project.kind === "uiux") {
    return <ElementTree project={project} issues={issues} onCollapse={onCollapse} />;
  }

  if (projectTab === "interface" && isUiElement(active)) {
    const suiteCount = project.elements.filter((e) => e.kind === "testSuite" && e.layer === "interface").length;
    const activeSubTab = sideSubTab.interface === "tests" ? "tests" : treePanel;
    return (
      <section aria-label="Element tree" className="flex h-full min-h-0 flex-col">
        <ElementTreeTabs project={project} onCollapse={onCollapse} />
        <Tabs
          value={activeSubTab}
          onValueChange={(next) => {
            if (next === "tests") {
              setSideSubTab("interface", "tests");
            } else {
              setSideSubTab("interface", "elements");
              setTreePanel(next as "elements" | "widgets");
            }
          }}
          className="min-h-0 flex-1 gap-0"
        >
          <div className="px-2 pb-2">
            <TabsList className={`${PANEL_TABS_LIST} grid grid-cols-3`}>
              <TabsTrigger value="elements" className={PANEL_TAB}>Elements</TabsTrigger>
              <TabsTrigger value="widgets" className={PANEL_TAB}><ListTree className="size-3.5" /> List View</TabsTrigger>
              <TabsTrigger value="tests" className={PANEL_TAB}><FlaskConical className="size-3.5" /> Tests{suiteCount > 0 ? ` (${suiteCount})` : ""}</TabsTrigger>
            </TabsList>
          </div>
          <TabsContent value="elements" className="flex min-h-0 flex-1 flex-col"><ElementTreeList project={project} issues={issues} /></TabsContent>
          <TabsContent value="widgets" className="min-h-0 flex-1"><WidgetTree project={project} owner={active} /></TabsContent>
          <TabsContent value="tests" className="flex min-h-0 flex-1 flex-col"><TestTreePanel project={project} layer="interface" issues={issues} /></TabsContent>
        </Tabs>
      </section>
    );
  }

  if (projectTab && TESTABLE_LAYERS.has(projectTab)) {
    const layer = projectTab as TestLayer;
    const subTab = sideSubTab[layer];
    const suiteCount = project.elements.filter((e) => e.kind === "testSuite" && e.layer === layer).length;
    return (
      <section aria-label="Element tree" className="flex h-full min-h-0 flex-col">
        <ElementTreeTabs project={project} onCollapse={onCollapse} />
        <Tabs value={subTab} onValueChange={(next) => setSideSubTab(layer, next as "elements" | "tests")} className="min-h-0 flex-1 gap-0">
          <div className="px-2 pb-2">
            <TabsList className={`${PANEL_TABS_LIST} grid grid-cols-2`}>
              <TabsTrigger value="elements" className={PANEL_TAB}>Elements</TabsTrigger>
              <TabsTrigger value="tests" className={PANEL_TAB}>
                <FlaskConical className="size-3.5" /> Tests{suiteCount > 0 ? ` (${suiteCount})` : ""}
              </TabsTrigger>
            </TabsList>
          </div>
          <TabsContent value="elements" className="flex min-h-0 flex-1 flex-col"><ElementTreeList project={project} issues={issues} /></TabsContent>
          <TabsContent value="tests" className="flex min-h-0 flex-1 flex-col"><TestTreePanel project={project} layer={layer} issues={issues} /></TabsContent>
        </Tabs>
      </section>
    );
  }

  return <ElementTree project={project} issues={issues} onCollapse={onCollapse} />;
}
