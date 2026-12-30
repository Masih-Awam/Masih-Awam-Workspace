import { useState } from "react";
import { ChevronRight, FlaskConical, Folder as FolderIcon, FolderOpen, Play, Plus } from "lucide-react";
import { InlineNameInput } from "@/components/inline-name-input";
import { Button } from "@/components/ui/button";
import {
  ContextMenu,
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from "@/components/ui/context-menu";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { childFolders, folderOfElement } from "@/domain/folders";
import type {
  ClientActionElement,
  ExposedServiceElement,
  ExternalServiceElement,
  ModelElement,
  RepositoryActionElement,
  ScreenElement,
  ServerActionElement,
  TestLayer,
  TestSuiteElement,
  TimerElement,
  WorkflowElement,
} from "@/domain/model";
import type { Project } from "@/domain/project";
import { createSuiteForTarget, layerTestBadge } from "@/domain/testing";
import type { Issue } from "@/domain/validate";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { orderedProjectTestSuites, runSuitesInStudio } from "../test-runner-client";
import { InfoHint } from "./InputFieldsEditor";

function SuiteResultBadge({ suite }: { suite: TestSuiteElement }) {
  const result = useStudioStore((state) => state.testResults[suite.id]);
  const running = useStudioStore((state) => state.runningTestIds.includes(suite.id));
  if (running) {
    return <span className="ml-auto shrink-0 font-mono text-[10px] text-amber-600 dark:text-amber-400">...</span>;
  }
  if (!result) {
    return <span className="ml-auto shrink-0 font-mono text-[10px] text-muted-foreground">{suite.cases.length}</span>;
  }
  const allPassed = result.failedCount === 0;
  return (
    <span
      className={cn(
        "ml-auto shrink-0 rounded px-1 py-0.2 font-mono text-[10px] font-medium",
        allPassed
          ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
          : "bg-destructive/15 text-destructive",
      )}
    >
      {result.passedCount}/{result.cases.length}
    </span>
  );
}

export function TestTreePanel({
  project,
  layer,
  issues,
}: {
  project: Project;
  layer: TestLayer;
  issues: readonly Issue[];
}) {
  const projects = useProjectsStore((state) => state.projects);
  const addTestSuite = useProjectsStore((state) => state.addTestSuite);
  const renameElement = useProjectsStore((state) => state.renameElement);
  const deleteElement = useProjectsStore((state) => state.deleteElement);
  const selectedId = useStudioStore((state) => state.selectedId);
  const select = useStudioStore((state) => state.select);
  const openElement = useStudioStore((state) => state.openElement);
  const closeElement = useStudioStore((state) => state.closeElement);
  const showBottom = useStudioStore((state) => state.showBottom);
  const runningTestIds = useStudioStore((state) => state.runningTestIds);

  const [expanded, setExpanded] = useState<ReadonlySet<string>>(new Set());
  const [renamingId, setRenamingId] = useState<string | null>(null);

  const errorIds = new Set(issues.filter((i) => i.severity === "error").map((i) => i.elementId));
  const suites = project.elements.filter(
    (entry): entry is TestSuiteElement => entry.kind === "testSuite" && entry.layer === layer,
  );
  const userFolders = project.folders ?? [];

  const toggle = (key: string) =>
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });

  const handleCreateSuite = (targetId: string, operationId?: string) => {
    const suite = createSuiteForTarget(project, projects, layer, targetId, operationId);
    const created = addTestSuite(project.id, suite);
    if (created) openElement(created.id);
  };

  const handleRunSuites = async (list: readonly TestSuiteElement[]) => {
    if (runningTestIds.length > 0 || list.length === 0) return;
    showBottom("tests");
    await runSuitesInStudio(project, projects, list);
  };

  const handleRunAllProjectSuites = () => {
    const all = orderedProjectTestSuites(project);
    if (runningTestIds.length > 0 || all.length === 0) return;
    showBottom("tests");
    void runSuitesInStudio(project, projects, all);
  };

  const renderSuiteRow = (suite: TestSuiteElement) => {
    if (renamingId === suite.id) {
      return (
        <li key={suite.id} className="flex items-center gap-1.5 px-2 py-0.5">
          <FlaskConical className="size-3.5 shrink-0 text-muted-foreground" />
          <InlineNameInput
            value={suite.name}
            label={`Rename ${suite.name}`}
            className="h-7 px-2 text-xs"
            onCommit={(name) => {
              renameElement(project.id, suite.id, name);
              setRenamingId(null);
            }}
            onCancel={() => setRenamingId(null)}
          />
        </li>
      );
    }
    return (
      <li key={suite.id} className="min-w-0">
        <ContextMenu>
          <ContextMenuTrigger asChild>
            <div className="group flex min-w-0 items-center gap-0.5">
              <button
                type="button"
                title={suite.name}
                onClick={() => select(suite.id)}
                onDoubleClick={() => openElement(suite.id)}
                className={cn(
                  "flex min-w-0 flex-1 items-center gap-1.5 rounded px-1.5 py-1 text-left text-xs transition-colors hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none",
                  selectedId === suite.id && "bg-accent font-medium",
                  errorIds.has(suite.id) && "text-destructive",
                )}
              >
                <FlaskConical className="size-3.5 shrink-0 text-muted-foreground" />
                <span className="min-w-0 flex-1 truncate">{suite.name}</span>
                <SuiteResultBadge suite={suite} />
              </button>
              <Button
                variant="ghost"
                size="icon-xs"
                aria-label={`Run ${suite.name}`}
                title="Run test suite"
                className="hidden shrink-0 group-hover:inline-flex focus-visible:inline-flex"
                onClick={() => void handleRunSuites([suite])}
              >
                <Play className="size-3" />
              </Button>
            </div>
          </ContextMenuTrigger>
          <ContextMenuContent>
            <ContextMenuItem onSelect={() => openElement(suite.id)}>Open</ContextMenuItem>
            <ContextMenuItem onSelect={() => void handleRunSuites([suite])}>Run</ContextMenuItem>
            <ContextMenuItem onSelect={() => setRenamingId(suite.id)}>Rename</ContextMenuItem>
            <ContextMenuSeparator />
            <ContextMenuItem
              variant="destructive"
              onSelect={() => {
                deleteElement(project.id, suite.id);
                closeElement(suite.id);
              }}
            >
              Delete
            </ContextMenuItem>
          </ContextMenuContent>
        </ContextMenu>
      </li>
    );
  };

  const renderTargetNode = (target: ModelElement) => {
    const targetSuites = suites.filter((s) => s.targetId === target.id);
    if (targetSuites.length === 0) {
      return (
        <li key={target.id} className="group flex min-w-0 items-center gap-1 rounded-md px-2 py-1.5 text-xs text-muted-foreground hover:bg-accent/50">
          <span title={target.name} className="min-w-0 flex-1 truncate">{target.name}</span>
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="ghost"
                size="icon-xs"
                className="shrink-0"
                aria-label={`Create test for ${target.name}`}
                onClick={() => handleCreateSuite(target.id)}
              >
                <Plus className="size-3.5" />
              </Button>
            </TooltipTrigger>
            <TooltipContent>New test suite for {target.name}</TooltipContent>
          </Tooltip>
        </li>
      );
    }
    return (
      <li key={target.id} className="min-w-0 space-y-0.5">
        <div className="flex min-w-0 items-center gap-1 px-2 py-0.5 text-[11px] font-medium text-muted-foreground">
          <span title={target.name} className="min-w-0 flex-1 truncate">{target.name}</span>
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="ghost"
                size="icon-xs"
                className="shrink-0"
                aria-label={`Add test suite for ${target.name}`}
                onClick={() => handleCreateSuite(target.id)}
              >
                <Plus className="size-3.5" />
              </Button>
            </TooltipTrigger>
            <TooltipContent>Add test suite</TooltipContent>
          </Tooltip>
        </div>
        <ul className="mt-0.5 ml-2 flex min-w-0 flex-col gap-0.5 border-l border-border/70 pl-2">
          {targetSuites.map((suite) => renderSuiteRow(suite))}
        </ul>
      </li>
    );
  };

  const renderMirroredScope = (
    sectionKey: string,
    title: string,
    scope: string,
    targets: readonly ModelElement[],
  ) => {
    const isExpanded = expanded.has(sectionKey);
    const targetIds = new Set(targets.map((t) => t.id));
    const sectionSuites = suites.filter((s) => targetIds.has(s.targetId));

    const collectFolderSuites = (folderId: string): TestSuiteElement[] => {
      const directTargets = new Set(
        targets.filter((t) => folderOfElement(userFolders, t, scope) === folderId).map((t) => t.id),
      );
      const nested = childFolders(userFolders, scope, folderId).flatMap((child) => collectFolderSuites(child.id));
      return [...suites.filter((s) => directTargets.has(s.targetId)), ...nested];
    };

    const renderFolder = (folderId: string | undefined) => {
      const foldersHere = childFolders(userFolders, scope, folderId);
      const targetsHere = targets.filter((t) => folderOfElement(userFolders, t, scope) === folderId);
      return (
        <>
          {foldersHere.map((folder) => {
            const folderExpanded = expanded.has(`f:${folder.id}`);
            const folderSuites = collectFolderSuites(folder.id);
            return (
              <li key={folder.id} className="min-w-0">
                <div className="group flex min-w-0 items-center gap-1">
                  <button
                    type="button"
                    aria-expanded={folderExpanded}
                    onClick={() => toggle(`f:${folder.id}`)}
                    className="flex min-w-0 flex-1 items-center gap-1.5 rounded-md px-2 py-1.5 text-left text-xs font-medium text-foreground/90 transition-colors hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
                  >
                    {folderExpanded ? (
                      <FolderOpen className="size-3.5 shrink-0 text-muted-foreground" />
                    ) : (
                      <FolderIcon className="size-3.5 shrink-0 text-muted-foreground" />
                    )}
                    <span className="min-w-0 flex-1 truncate">{folder.name}</span>
                  </button>
                  {folderSuites.length > 0 && (
                    <Button
                      variant="ghost"
                      size="icon-xs"
                      className="shrink-0"
                      aria-label={`Run all tests in ${folder.name}`}
                      title={`Run ${folderSuites.length} suite(s)`}
                      onClick={() => void handleRunSuites(folderSuites)}
                    >
                      <Play className="size-3" />
                    </Button>
                  )}
                </div>
                {folderExpanded && (
                  <ul className="mt-0.5 ml-3.5 flex min-w-0 flex-col gap-0.5 border-l border-border/70 pl-2">
                    {renderFolder(folder.id)}
                  </ul>
                )}
              </li>
            );
          })}
          {targetsHere.map((target) => renderTargetNode(target))}
        </>
      );
    };

    return (
      <li key={sectionKey} className="mb-1 min-w-0">
        <div className="flex min-w-0 items-center gap-1">
          <button
            type="button"
            aria-expanded={isExpanded}
            onClick={() => toggle(sectionKey)}
            className="flex min-w-0 flex-1 items-center gap-1.5 rounded-md px-2 py-1.5 text-left text-xs font-medium text-foreground/90 transition-colors hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
          >
            <ChevronRight className={cn("size-3.5 shrink-0 text-muted-foreground transition-transform", isExpanded && "rotate-90")} />
            <span className="min-w-0 flex-1 truncate">{title}</span>
          </button>
          {sectionSuites.length > 0 && (
            <Button
              variant="ghost"
              size="icon-xs"
              className="shrink-0"
              aria-label={`Run all ${title}`}
              title={`Run all ${sectionSuites.length} suite(s)`}
              onClick={() => void handleRunSuites(sectionSuites)}
            >
              <Play className="size-3" />
            </Button>
          )}
        </div>
        {isExpanded && (
          <ul className="mt-0.5 ml-3.5 flex min-w-0 flex-col gap-0.5 border-l border-border/70 pl-2">
            {targets.length === 0 ? (
              <li className="px-2 py-1.5 text-[11px] text-muted-foreground">No items yet.</li>
            ) : (
              renderFolder(undefined)
            )}
          </ul>
        )}
      </li>
    );
  };

  const renderHandlersTree = () => {
    const services = project.elements.filter(
      (e): e is ExposedServiceElement => e.kind === "exposedService",
    );
    const timers = project.elements.filter(
      (e): e is TimerElement => e.kind === "timer",
    );
    const serviceSuites = suites.filter((s) => services.some((svc) => svc.id === s.targetId));
    const timerSuites = suites.filter((s) => timers.some((t) => t.id === s.targetId));

    return (
      <>
        <li className="mb-1 min-w-0">
          <div className="flex min-w-0 items-center gap-1">
            <button
              type="button"
              aria-expanded={expanded.has("e2e-services")}
              onClick={() => toggle("e2e-services")}
              className="flex min-w-0 flex-1 items-center gap-1.5 rounded-md px-2 py-1.5 text-left text-xs font-medium text-foreground/90 transition-colors hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
            >
              <ChevronRight className={cn("size-3.5 shrink-0 text-muted-foreground transition-transform", expanded.has("e2e-services") && "rotate-90")} />
              <span className="min-w-0 flex-1 truncate">Exposed Services</span>
            </button>
            {serviceSuites.length > 0 && (
              <Button
                variant="ghost"
                size="icon-xs"
                className="shrink-0"
                aria-label="Run all service E2E tests"
                title={`Run ${serviceSuites.length} suite(s)`}
                onClick={() => void handleRunSuites(serviceSuites)}
              >
                <Play className="size-3" />
              </Button>
            )}
          </div>
          {expanded.has("e2e-services") && (
            <ul className="mt-0.5 ml-3.5 flex min-w-0 flex-col gap-0.5 border-l border-border/70 pl-2">
              {services.length === 0 ? (
                <li className="px-2 py-1.5 text-[11px] text-muted-foreground">No Exposed Services yet.</li>
              ) : (
                services.map((service) => {
                  const svcExpanded = expanded.has(`svc:${service.id}`);
                  const svcSuites = suites.filter((s) => s.targetId === service.id);
                  return (
                    <li key={service.id} className="min-w-0">
                      <div className="flex min-w-0 items-center gap-1">
                        <button
                          type="button"
                          aria-expanded={svcExpanded}
                          onClick={() => toggle(`svc:${service.id}`)}
                          className="flex min-w-0 flex-1 items-center gap-1.5 rounded-md px-2 py-1.5 text-left text-xs font-medium text-foreground/90 transition-colors hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
                        >
                          {svcExpanded ? (
                            <FolderOpen className="size-3.5 shrink-0 text-muted-foreground" />
                          ) : (
                            <FolderIcon className="size-3.5 shrink-0 text-muted-foreground" />
                          )}
                          <span className="min-w-0 flex-1 truncate">{service.name}</span>
                        </button>
                        {svcSuites.length > 0 && (
                          <Button
                            variant="ghost"
                            size="icon-xs"
                            className="shrink-0"
                            aria-label={`Run all tests for ${service.name}`}
                            onClick={() => void handleRunSuites(svcSuites)}
                          >
                            <Play className="size-3" />
                          </Button>
                        )}
                      </div>
                      {svcExpanded && (
                        <ul className="mt-0.5 ml-3.5 flex min-w-0 flex-col gap-0.5 border-l border-border/70 pl-2">
                          {service.operations.map((op) => {
                            const opSuites = svcSuites.filter((s) => s.operationId === op.id);
                            return (
                              <li key={op.id} className="min-w-0 space-y-0.5">
                                <div className="flex min-w-0 items-center gap-1 px-2 py-0.5 text-[11px] text-muted-foreground">
                                  <span className="shrink-0 font-mono text-[10px] font-semibold">{op.httpMethod}</span>
                                  <span title={op.route} className="min-w-0 flex-1 truncate font-mono">{op.route}</span>
                                  <Tooltip>
                                    <TooltipTrigger asChild>
                                      <Button
                                        variant="ghost"
                                        size="icon-xs"
                                        className="shrink-0"
                                        aria-label={`Add E2E test for ${op.name}`}
                                        onClick={() => handleCreateSuite(service.id, op.id)}
                                      >
                                        <Plus className="size-3.5" />
                                      </Button>
                                    </TooltipTrigger>
                                    <TooltipContent>New E2E test for {op.name}</TooltipContent>
                                  </Tooltip>
                                </div>
                                {opSuites.length > 0 && (
                                  <ul className="mt-0.5 ml-2 flex min-w-0 flex-col gap-0.5 border-l border-border/70 pl-2">
                                    {opSuites.map((suite) => renderSuiteRow(suite))}
                                  </ul>
                                )}
                              </li>
                            );
                          })}
                        </ul>
                      )}
                    </li>
                  );
                })
              )}
            </ul>
          )}
        </li>

        {timers.length > 0 && (
          <li className="mb-1 min-w-0">
            <div className="flex min-w-0 items-center gap-1">
              <button
                type="button"
                aria-expanded={expanded.has("e2e-timers")}
                onClick={() => toggle("e2e-timers")}
                className="flex min-w-0 flex-1 items-center gap-1.5 rounded-md px-2 py-1.5 text-left text-xs font-medium text-foreground/90 transition-colors hover:bg-accent focus-visible:ring-1 focus-visible:ring-ring focus-visible:outline-none"
              >
                <ChevronRight className={cn("size-3.5 shrink-0 text-muted-foreground transition-transform", expanded.has("e2e-timers") && "rotate-90")} />
                <span className="min-w-0 flex-1 truncate">Timers</span>
              </button>
              {timerSuites.length > 0 && (
                <Button
                  variant="ghost"
                  size="icon-xs"
                  className="shrink-0"
                  aria-label="Run all Timer tests"
                  onClick={() => void handleRunSuites(timerSuites)}
                >
                  <Play className="size-3" />
                </Button>
              )}
            </div>
            {expanded.has("e2e-timers") && (
              <ul className="mt-0.5 ml-3.5 flex min-w-0 flex-col gap-0.5 border-l border-border/70 pl-2">
                {timers.map((timer) => renderTargetNode(timer))}
              </ul>
            )}
          </li>
        )}
      </>
    );
  };

  const methodologyHint =
    layer === "interface"
      ? "Black-box Playwright E2E tests verify screen routes, UI rendering, and user journeys."
      : layer === "handlers"
        ? "Black-box E2E tests verify HTTP contracts (auth, status, headers, body) without mocking internal actions."
        : layer === "logic"
          ? "White-box unit tests run Server/Client Actions with optional dependency mocks and node coverage checks."
          : "White-box integration tests verify Repository queries, outputs, N+1 query budgets, and branch execution.";

  const allProjectSuites = orderedProjectTestSuites(project);

  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
      <div className="mx-2 mb-1.5 flex min-w-0 items-center justify-between gap-1.5 rounded border bg-muted/20 px-2 py-1">
        <span title={layerTestBadge(layer)} className="min-w-0 truncate whitespace-nowrap font-mono text-[10px] font-medium text-muted-foreground">
          {layerTestBadge(layer)}
        </span>
        <div className="flex shrink-0 items-center gap-1">
          <InfoHint text={methodologyHint} />
          {allProjectSuites.length > 0 && (
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="ghost"
                  size="xs"
                  className="h-5 px-1.5 text-[10px]"
                  disabled={runningTestIds.length > 0}
                  onClick={handleRunAllProjectSuites}
                >
                  <Play className="size-3" /> Run All
                </Button>
              </TooltipTrigger>
              <TooltipContent>Run all tests: Handlers (E2E) → Logic (Unit) → Repository (Integration)</TooltipContent>
            </Tooltip>
          )}
        </div>
      </div>
      <ScrollArea className="min-h-0 min-w-0 flex-1">
        <ul className="min-w-0 px-2 pb-2">
          {layer === "interface" &&
            renderMirroredScope(
              "scr-tests",
              "Screens",
              "screens",
              project.elements.filter((e): e is ScreenElement => e.kind === "screen"),
            )}
          {layer === "logic" && (
            <>
              {(project.kind === "backend" || project.kind === "fullstack") && (
                <>
                  {renderMirroredScope(
                    "sa-tests",
                    "Server Actions",
                    "server-actions",
                    project.elements.filter((e): e is ServerActionElement => e.kind === "serverAction"),
                  )}
                  {renderMirroredScope(
                    "wf-tests",
                    "Workflows",
                    "workflows",
                    project.elements.filter((e): e is WorkflowElement => e.kind === "workflow"),
                  )}
                </>
              )}
              {(project.kind === "frontend" || project.kind === "fullstack") && (
                <>
                  {renderMirroredScope(
                    "ca-tests",
                    "Client Actions",
                    "client-actions",
                    project.elements.filter((e): e is ClientActionElement => e.kind === "clientAction" && !e.ownerId),
                  )}
                  {renderMirroredScope(
                    "owned-ca-tests",
                    "Screen & Block Actions",
                    "owned-actions",
                    project.elements.filter((e): e is ClientActionElement => e.kind === "clientAction" && Boolean(e.ownerId)),
                  )}
                </>
              )}
            </>
          )}
          {layer === "repository" && (
            <>
              {renderMirroredScope(
                "ra-tests",
                "Repository Actions",
                "repository-actions",
                project.elements.filter((e): e is RepositoryActionElement => e.kind === "repositoryAction"),
              )}
              {renderMirroredScope(
                "ext-tests",
                "External Services",
                "external-services",
                project.elements.filter((e): e is ExternalServiceElement => e.kind === "externalService"),
              )}
            </>
          )}
          {layer === "handlers" && renderHandlersTree()}
        </ul>
      </ScrollArea>
    </div>
  );
}
