import { Suspense, lazy, useState } from "react";
import { ChevronDown, ChevronUp, CircleAlert, CircleCheck, Trash2, TriangleAlert } from "lucide-react";
import { PanelListSkeleton } from "@/components/PageSkeletons";
import { Button } from "@/components/ui/button";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import type { Project } from "@/domain/project";
import { tabOfKind } from "@/domain/tree";
import type { Issue } from "@/domain/validate";
import { cn } from "@/lib/utils";
import { useStudioStore, type BottomTab } from "@/features/studio/state/studio-store";
import { BottomResizeHandle } from "./BottomResizeHandle";
import { clampBottomHeight, DEFAULT_BOTTOM_HEIGHT } from "./bottom-panel-height";
import type { ExternalPublishState } from "./CodegenPublishPanel";
import { DebuggerPanel } from "./DebuggerPanel";

const CodegenPublishPanel = lazy(() =>
  import("./CodegenPublishPanel").then((m) => ({ default: m.CodegenPublishPanel })),
);
const MigrationsPanel = lazy(() =>
  import("./MigrationsPanel").then((m) => ({ default: m.MigrationsPanel })),
);
const TestResultsPanel = lazy(() =>
  import("./TestResultsPanel").then((m) => ({ default: m.TestResultsPanel })),
);

interface Props {
  project: Project;
  issues: readonly Issue[];
  publishLog: readonly string[];
  codegenTrigger?: number;
  externalPublish?: ExternalPublishState | null;
  onRetryAppPublish?: () => void;
  onMigrateDb?: () => void;
  onGenerateCode?: () => void;
  /** A full pane of its own (phones): always open, with no collapse button. */
  embedded?: boolean;
}

export function BottomPanel({
  project,
  issues,
  publishLog,
  codegenTrigger = 0,
  externalPublish,
  onRetryAppPublish,
  onMigrateDb,
  onGenerateCode,
  embedded = false,
}: Props) {
  const bottomTab = useStudioStore((state) => state.bottomTab);
  const storeOpen = useStudioStore((state) => state.bottomOpen);
  const open = embedded || storeOpen;
  const showBottom = useStudioStore((state) => state.showBottom);
  const toggleBottom = useStudioStore((state) => state.toggleBottom);
  const openElement = useStudioStore((state) => state.openElement);
  const openSchemaDiagram = useStudioStore((state) => state.openSchemaDiagram);
  const setTab = useStudioStore((state) => state.setTab);

  const debugLines = useStudioStore((state) => state.debugLines);
  const debugRunning = useStudioStore((state) => state.debugRunning);
  const clearDebug = useStudioStore((state) => state.clearDebug);
  const testResults = useStudioStore((state) => state.testResults);
  const runningTestIds = useStudioStore((state) => state.runningTestIds);
  const clearTestResults = useStudioStore((state) => state.clearTestResults);

  const testSuites = project.elements.filter((e) => e.kind === "testSuite");
  const testPassed = testSuites.reduce((sum, s) => sum + (testResults[s.id]?.passedCount ?? 0), 0);
  const testFailed = testSuites.reduce((sum, s) => sum + (testResults[s.id]?.failedCount ?? 0), 0);
  const testRan = testSuites.some((s) => Boolean(testResults[s.id]));

  const errors = issues.filter((issue) => issue.severity === "error").length;
  const warnings = issues.length - errors;

  const selectNode = useStudioStore((state) => state.selectNode);
  const [panelHeight, setPanelHeight] = useState<number>(() => {
    try {
      const saved = Number(localStorage.getItem("studio.bottomPanelHeight"));
      return Number.isFinite(saved) && saved > 0 ? clampBottomHeight(saved) : DEFAULT_BOTTOM_HEIGHT;
    } catch {
      return DEFAULT_BOTTOM_HEIGHT;
    }
  });

  const commitHeight = (next: number) => {
    const clamped = clampBottomHeight(next);
    setPanelHeight(clamped);
    try {
      localStorage.setItem("studio.bottomPanelHeight", String(clamped));
    } catch {
      // ignore storage errors
    }
  };

  const resetHeight = () => commitHeight(DEFAULT_BOTTOM_HEIGHT);

  const goTo = (issue: Issue) => {
    const element = project.elements.find((entry) => entry.id === issue.elementId);
    if (!element) return;
    const tab = tabOfKind(element.kind, project.kind);
    if (tab) setTab(tab);
    if (element.kind === "entityDiagram" && issue.diagramScope) {
      openSchemaDiagram(element.id, issue.diagramScope);
      return;
    }
    openElement(issue.elementId);
    if (issue.nodeId) selectNode(issue.nodeId);
  };

  return (
    <section
      aria-label="Output"
      style={embedded ? undefined : { height: panelHeight }}
      className={cn("flex min-h-0 flex-col bg-card", embedded && "h-full")}
    >
      {!embedded && (
        <BottomResizeHandle
          height={panelHeight}
          onResize={setPanelHeight}
          onCommit={commitHeight}
          onReset={resetHeight}
        />
      )}
      <div className="flex min-h-9 shrink-0 flex-wrap items-center gap-x-2 gap-y-1 border-b px-2 py-1">
        <Tabs value={bottomTab} onValueChange={(value) => showBottom(value as BottomTab)}>
          <TabsList className="h-7">
            <TabsTrigger value="truechange" className="text-xs">
              TrueChange
              {issues.length > 0 && (
                <span
                  className={cn(
                    "ml-1 rounded-full px-1.5 font-mono text-[10px] font-semibold tabular-nums",
                    errors > 0 ? "bg-destructive-solid text-destructive-solid-foreground" : "bg-warning text-background",
                  )}
                >
                  {issues.length}
                </span>
              )}
            </TabsTrigger>
            <TabsTrigger value="debugger" className="text-xs">
              Debugger
            </TabsTrigger>
            <TabsTrigger value="tests" className="text-xs">
              Tests
              {testSuites.length > 0 && (
                <span
                  className={cn(
                    "ml-1 rounded-full px-1.5 font-mono text-[10px] font-semibold tabular-nums",
                    testRan
                      ? testFailed > 0
                        ? "bg-destructive-solid text-destructive-solid-foreground"
                        : "bg-success text-background"
                      : "bg-muted text-muted-foreground",
                  )}
                >
                  {testRan ? (testFailed > 0 ? `${testFailed} failed` : `${testPassed}/${testPassed}`) : testSuites.length}
                </span>
              )}
            </TabsTrigger>
            <TabsTrigger value="publish" className="text-xs">
              1-Click Publish
            </TabsTrigger>
            {project.database && (
              <TabsTrigger value="migrations" className="text-xs">
                Migrations
              </TabsTrigger>
            )}
          </TabsList>
        </Tabs>
        <span className="text-xs text-muted-foreground">
          {errors} error{errors === 1 ? "" : "s"}, {warnings} warning{warnings === 1 ? "" : "s"}
        </span>
        <div className="ml-auto flex items-center gap-1">
          {bottomTab === "debugger" && debugLines.length > 0 && (
            <Button variant="ghost" size="xs" className="text-xs" disabled={debugRunning} onClick={clearDebug}>
              <Trash2 className="size-3.5" /> Clear
            </Button>
          )}
          {bottomTab === "tests" && testRan && (
            <Button variant="ghost" size="xs" className="text-xs" disabled={runningTestIds.length > 0} onClick={clearTestResults}>
              <Trash2 className="size-3.5" /> Clear
            </Button>
          )}
          {!embedded && (
            <Button variant="ghost" size="icon-xs" aria-label={open ? "Hide Output" : "Show Output"} onClick={toggleBottom}>
              {open ? <ChevronDown className="size-4" /> : <ChevronUp className="size-4" />}
            </Button>
          )}
        </div>
      </div>

      {open &&
        (bottomTab === "publish" ? (
          <div className="flex min-h-0 flex-1 flex-col overflow-hidden p-2 text-sm">
            <Suspense fallback={<PanelListSkeleton rows={3} label="Loading publish panel..." />}>
              <CodegenPublishPanel
                project={project}
                publishLog={publishLog}
                codegenTrigger={codegenTrigger}
                externalPublish={externalPublish}
                onRetryAppPublish={onRetryAppPublish}
                onMigrateDb={onMigrateDb}
              />
            </Suspense>
          </div>
        ) : (
          <ScrollArea className="min-h-0 flex-1">
            <div className="p-2 text-sm">
              {bottomTab === "truechange" &&
                (issues.length === 0 ? (
                  <p className="flex items-center gap-2 p-1 text-muted-foreground">
                    <CircleCheck className="size-4 text-success" /> No errors or warnings.
                  </p>
                ) : (
                  <ul>
                    {issues.map((issue) => (
                      <li key={issue.id}>
                        <button
                          type="button"
                          onClick={() => goTo(issue)}
                          className="flex w-full items-center gap-2 rounded px-2 py-1 text-left hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
                        >
                          {issue.severity === "error" ? (
                            <CircleAlert className="size-4 shrink-0 text-destructive" />
                          ) : (
                            <TriangleAlert className="size-4 shrink-0 text-warning" />
                          )}
                          {issue.message}
                        </button>
                      </li>
                    ))}
                  </ul>
                ))}

              {bottomTab === "debugger" && <DebuggerPanel project={project} showRun={embedded} />}

              {bottomTab === "tests" && (
                <Suspense fallback={<PanelListSkeleton rows={3} label="Loading test results..." />}>
                  <TestResultsPanel project={project} onGenerateCode={onGenerateCode} />
                </Suspense>
              )}

              {bottomTab === "migrations" && project.database && (
                <Suspense fallback={<PanelListSkeleton rows={3} label="Loading migrations..." />}>
                  <MigrationsPanel project={project} />
                </Suspense>
              )}
            </div>
          </ScrollArea>
        ))}
    </section>
  );
}
