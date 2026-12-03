import { useMemo, useState } from "react";
import {
  CheckCircle2,
  Circle,
  Code2,
  Copy,
  Database,
  ExternalLink,
  FlaskConical,
  KeyRound,
  Play,
  Plus,
  SlidersHorizontal,
  Trash2,
  XCircle,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { computeFlowCoverage } from "@/domain/coverage";
import { createId, uniqueName } from "@/domain/ids";
import type {
  AssertionKind,
  AssertionOperator,
  PlaywrightStepAction,
  TestActionStub,
  TestAssertion,
  TestCase,
  TestSuiteElement,
} from "@/domain/model";
import { PLAYWRIGHT_ACTION_LABELS, generatePlaywrightSpec } from "@/domain/playwright-codegen";
import { formatDurationMs } from "@/domain/profiler";
import type { Project } from "@/domain/project";
import {
  buildDefaultInputs,
  hasAnyNonEmptyValue,
  isPlainObject,
  mergeJsonDrafts,
  normalizeInputsForRun,
  resolveAuthMiddlewareAction,
  setNestedValue,
  type JsonDrafts,
} from "@/domain/run-inputs";
import { structuresFor } from "@/domain/service-imports";
import { runCaseInStudio, runSuitesInStudio } from "../test-runner-client";
import {
  ASSERTION_KIND_LABELS,
  ASSERTION_OPERATOR_LABELS,
  allowedAssertionKinds,
  createDefaultTestCase,
  detectedCalleesOf,
  layerTestBadge,
  nodeNamesOf,
  resolveSuiteTarget,
} from "@/domain/testing";
import { cn } from "@/lib/utils";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { InfoHint, ParameterFieldGroup } from "../shell/InputFieldsEditor";
import { EditableTitle } from "./EditableTitle";

const ALL_OPERATORS: readonly AssertionOperator[] = ["eq", "neq", "contains", "gt", "gte", "lt", "lte", "exists"];

export function TestSuiteEditor({ project, element }: { project: Project; element: TestSuiteElement }) {
  const projects = useProjectsStore((state) => state.projects);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const openElement = useStudioStore((state) => state.openElement);
  const suiteResult = useStudioStore((state) => state.testResults[element.id]);
  const running = useStudioStore((state) => state.runningTestIds.includes(element.id));
  const setTestSuiteResult = useStudioStore((state) => state.setTestSuiteResult);
  const setTestRunning = useStudioStore((state) => state.setTestRunning);
  const testRunError = useStudioStore((state) => state.testRunError);
  const showBottom = useStudioStore((state) => state.showBottom);

  const [selectedCaseId, setSelectedCaseId] = useState<string>(() => element.cases[0]?.id ?? "");
  const [workbenchTab, setWorkbenchTab] = useState<"steps" | "playwrightCode" | "inputs" | "auth" | "mocks" | "assertions" | "results">(
    () => (element.layer === "interface" ? "steps" : "inputs"),
  );
  const [inputMode, setInputMode] = useState<"form" | "json">("form");
  const [jsonDrafts, setJsonDrafts] = useState<JsonDrafts>({});
  const [revealedFields, setRevealedFields] = useState<Record<string, boolean>>({});
  const [jsonError, setJsonError] = useState<string | null>(null);

  const structures = useMemo(() => structuresFor(project, projects), [project, projects]);
  const { action, handlerContext } = useMemo(() => resolveSuiteTarget(project, element), [project, element]);
  const authAction = useMemo(() => resolveAuthMiddlewareAction(project, handlerContext), [project, handlerContext]);
  const roles = useMemo(() => project.elements.filter((entry) => entry.kind === "role"), [project.elements]);
  const callees = useMemo(() => (action && element.methodology === "whitebox" ? detectedCalleesOf(project, action) : []), [project, action, element.methodology]);
  const nodeNames = useMemo(() => (action && element.methodology === "whitebox" ? nodeNamesOf(action) : []), [action, element.methodology]);
  const assertionKinds = useMemo(() => allowedAssertionKinds(element.methodology, element.layer), [element.methodology, element.layer]);

  const selectedCase = element.cases.find((c) => c.id === selectedCaseId) ?? element.cases[0] ?? null;
  const caseResult = selectedCase ? suiteResult?.cases.find((r) => r.caseId === selectedCase.id) : undefined;

  const hasActionInputs = Boolean(action && action.inputs.length > 0);
  const hasAuthInputs = Boolean(authAction && authAction.inputs.length > 0);
  const isWhitebox = element.methodology === "whitebox";
  const isInterfaceE2E = element.layer === "interface";
  const playwrightSpec = useMemo(
    () => (isInterfaceE2E ? generatePlaywrightSpec(project, element) : ""),
    [isInterfaceE2E, project, element],
  );

  const effectiveTab = (() => {
    if (isInterfaceE2E) {
      if (workbenchTab === "steps" || workbenchTab === "playwrightCode" || workbenchTab === "results") return workbenchTab;
      return "steps";
    }
    if (workbenchTab === "steps" || workbenchTab === "playwrightCode") return hasActionInputs ? "inputs" : "assertions";
    if (workbenchTab === "auth" && !hasAuthInputs) return hasActionInputs ? "inputs" : "assertions";
    if (workbenchTab === "mocks" && !isWhitebox) return hasActionInputs ? "inputs" : "assertions";
    if (workbenchTab === "inputs" && !hasActionInputs) return hasAuthInputs ? "auth" : "assertions";
    return workbenchTab;
  })();

  const patchCases = (updater: (cases: readonly TestCase[]) => TestCase[]) => {
    updateElement<TestSuiteElement>(project.id, element.id, (current) => ({
      ...current,
      cases: updater(current.cases),
    }));
  };

  const patchSelectedCase = (updater: (testCase: TestCase) => TestCase) => {
    if (!selectedCase) return;
    patchCases((cases) => cases.map((c) => (c.id === selectedCase.id ? updater(c) : c)));
  };

  const handleAddCase = () => {
    const created = createDefaultTestCase(
      project,
      projects,
      element,
      element.cases.map((c) => c.name),
    );
    patchCases((cases) => [...cases, created]);
    setSelectedCaseId(created.id);
    setJsonDrafts({});
    setJsonError(null);
  };

  const handleDuplicateCase = (target: TestCase) => {
    const copy: TestCase = {
      ...structuredClone(target),
      id: createId(),
      name: uniqueName(`${target.name} Copy`, element.cases.map((c) => c.name)),
      assertions: target.assertions.map((a) => ({ ...a, id: createId() })),
      ...(target.stubs ? { stubs: target.stubs.map((s) => ({ ...s, id: createId() })) } : {}),
    };
    patchCases((cases) => [...cases, copy]);
    setSelectedCaseId(copy.id);
  };

  const handleDeleteCase = (caseId: string) => {
    const remaining = element.cases.filter((c) => c.id !== caseId);
    patchCases(() => remaining);
    if (selectedCase?.id === caseId) {
      setSelectedCaseId(remaining[0]?.id ?? "");
    }
  };

  const commitDraftsForCase = (testCase: TestCase): TestCase | null => {
    setJsonError(null);
    let nextInputs = testCase.inputs;
    let nextAuthInputs = testCase.authInputs;

    if (hasActionInputs && action) {
      const merged = mergeJsonDrafts(testCase.inputs, jsonDrafts, `case:${testCase.id}:action`);
      if (!merged.ok) {
        setJsonError(merged.message);
        return null;
      }
      nextInputs = normalizeInputsForRun(action.inputs, merged.values, structures);
    }
    if (hasAuthInputs && authAction) {
      const merged = mergeJsonDrafts(testCase.authInputs ?? {}, jsonDrafts, `case:${testCase.id}:auth`);
      if (!merged.ok) {
        setJsonError(merged.message);
        return null;
      }
      nextAuthInputs = normalizeInputsForRun(authAction.inputs, merged.values, structures);
    }
    return { ...testCase, inputs: nextInputs, ...(nextAuthInputs ? { authInputs: nextAuthInputs } : {}) };
  };

  const handleRunAll = async () => {
    if (running || element.cases.length === 0) return;
    await runSuitesInStudio(project, projects, [element]);
  };

  const handleRunSingle = async () => {
    if (running || !selectedCase) return;
    const prepared = commitDraftsForCase(selectedCase);
    if (!prepared) return;
    setTestRunning(element.id, true);
    try {
      const caseRes = await runCaseInStudio(project, projects, element, prepared);
      if (!caseRes) return;
      const existingCases = suiteResult?.cases.filter((c) => c.caseId !== prepared.id) ?? [];
      const allCases = [...existingCases, caseRes];
      const passedCount = allCases.filter((c) => c.passed).length;
      setTestSuiteResult(element.id, {
        suiteId: element.id,
        passedCount,
        failedCount: allCases.length - passedCount,
        totalMs: allCases.reduce((sum, c) => sum + c.durationMs, 0),
        ranAt: Date.now(),
        cases: allCases,
      });
      setWorkbenchTab("results");
    } finally {
      setTestRunning(element.id, false);
    }
  };

  const handleAddAssertion = () => {
    const kind = assertionKinds[0] ?? "succeeded";
    const next: TestAssertion = {
      id: createId(),
      kind,
      operator: kind === "dbQueryCountMax" || kind === "maxDurationMs" ? "lte" : "eq",
      expected: kind === "httpStatus" ? "200" : kind === "succeeded" ? "true" : "",
    };
    patchSelectedCase((c) => ({ ...c, assertions: [...c.assertions, next] }));
  };

  const handleAddStub = (calleeId: string) => {
    const callee = callees.find((c) => c.id === calleeId);
    if (!callee) return;
    const defaultOutputs = buildDefaultInputs(callee.outputs, structures);
    const stub: TestActionStub = {
      id: createId(),
      calleeId,
      behavior: "return",
      outputs: defaultOutputs,
    };
    patchSelectedCase((c) => ({ ...c, stubs: [...(c.stubs ?? []), stub] }));
  };

  const targetTitle = handlerContext
    ? `${handlerContext.operation.httpMethod} ${handlerContext.service.address}${handlerContext.operation.route}`
    : action?.name ?? "Missing target";

  const suiteCoverage = useMemo(() => {
    if (!isWhitebox || !action || !suiteResult) return null;
    const nodeIds = new Set<string>();
    const edgeIds = new Set<string>();
    for (const c of suiteResult.cases) {
      for (const nid of c.outcome.executedNodeIds ?? []) nodeIds.add(nid);
      for (const eid of c.outcome.executedEdgeIds ?? []) edgeIds.add(eid);
    }
    return computeFlowCoverage(action, nodeIds, edgeIds);
  }, [isWhitebox, action, suiteResult]);

  return (
    <div className="flex h-full min-h-0 flex-col bg-background">
      {/* Header Bar */}
      <div className="flex flex-wrap items-center gap-2 border-b px-4 py-2.5">
        <FlaskConical className="size-4 shrink-0 text-muted-foreground" />
        <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-sm font-semibold" />
        <span
          className={cn(
            "rounded px-1.5 py-0.5 font-mono text-[10px] font-medium",
            isWhitebox
              ? "bg-violet-500/15 text-violet-700 dark:text-violet-300"
              : "bg-blue-500/15 text-blue-700 dark:text-blue-300",
          )}
        >
          {layerTestBadge(element.layer)}
        </span>
        <InfoHint
          text={
            isWhitebox
              ? "White-box suite: supports internal dependency mocks, branch/node assertions, and DB query count budgets."
              : "Black-box E2E suite: verifies external HTTP contract (auth, status, headers, body) without mocking internal nodes."
          }
        />

        <button
          type="button"
          onClick={() => openElement(element.targetId)}
          className="inline-flex items-center gap-1 rounded border bg-muted/20 px-2 py-0.5 font-mono text-[11px] text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          title="Open target in editor"
        >
          <span className="max-w-52 truncate">{targetTitle}</span>
          <ExternalLink className="size-3 shrink-0" />
        </button>

        <div className="ml-auto flex items-center gap-2">
          {suiteCoverage && (
            <Tooltip>
              <TooltipTrigger asChild>
                <span className="rounded border bg-muted/20 px-2 py-0.5 font-mono text-[11px] text-muted-foreground">
                  Nodes <strong className="text-foreground">{suiteCoverage.nodes.pct}%</strong> · Branches <strong className="text-foreground">{suiteCoverage.branches.pct}%</strong>
                </span>
              </TooltipTrigger>
              <TooltipContent className="max-w-xs font-mono text-xs">
                <div>Nodes: {suiteCoverage.nodes.covered}/{suiteCoverage.nodes.total}</div>
                <div>Branches: {suiteCoverage.branches.covered}/{suiteCoverage.branches.total}</div>
                {suiteCoverage.nodes.uncoveredNames.length > 0 && (
                  <div className="mt-1 font-medium text-amber-300 dark:text-amber-700">Uncovered nodes: {suiteCoverage.nodes.uncoveredNames.join(", ")}</div>
                )}
                {suiteCoverage.branches.uncoveredLabels.length > 0 && (
                  <div className="font-medium text-amber-300 dark:text-amber-700">Uncovered branches: {suiteCoverage.branches.uncoveredLabels.join(", ")}</div>
                )}
              </TooltipContent>
            </Tooltip>
          )}
          {suiteResult && (
            <span
              className={cn(
                "rounded px-2 py-0.5 font-mono text-xs font-medium",
                suiteResult.failedCount === 0
                  ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
                  : "bg-destructive/15 text-destructive",
              )}
            >
              {suiteResult.passedCount}/{suiteResult.cases.length} passed · {formatDurationMs(suiteResult.totalMs)}
            </span>
          )}
          <Button size="xs" disabled={running || element.cases.length === 0} onClick={() => void handleRunAll()}>
            <Play className="size-3.5" /> {running ? "Running..." : "Run All"}
          </Button>
        </div>
      </div>

      {testRunError && (
        <div
          role="alert"
          className="flex flex-wrap items-center justify-between gap-2 border-b border-destructive/30 bg-destructive/10 px-3 py-1.5 text-xs text-destructive"
        >
          <span>{testRunError.message}</span>
          {testRunError.code === "code_not_generated" && (
            <Button size="xs" variant="outline" onClick={() => showBottom("publish")}>
              Open 1-Click Publish
            </Button>
          )}
        </div>
      )}

      {/* Master-Detail Body */}
      <div className="grid min-h-0 flex-1 grid-cols-[220px_1fr]">
        {/* Left: Test Cases List */}
        <aside aria-label="Test cases" className="flex min-h-0 flex-col border-r bg-muted/10">
          <div className="flex items-center justify-between border-b px-3 py-2">
            <span className="text-[11px] font-semibold tracking-wide text-muted-foreground uppercase">
              Cases ({element.cases.length})
            </span>
            <Tooltip>
              <TooltipTrigger asChild>
                <Button variant="ghost" size="icon-xs" aria-label="Add test case" onClick={handleAddCase}>
                  <Plus className="size-3.5" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>Add test case</TooltipContent>
            </Tooltip>
          </div>
          <ul className="min-h-0 flex-1 space-y-0.5 overflow-y-auto p-1.5">
            {element.cases.map((testCase) => {
              const res = suiteResult?.cases.find((r) => r.caseId === testCase.id);
              const selected = selectedCase?.id === testCase.id;
              return (
                <li key={testCase.id} className="group flex items-center gap-1">
                  <button
                    type="button"
                    onClick={() => {
                      setSelectedCaseId(testCase.id);
                      setJsonDrafts({});
                      setJsonError(null);
                    }}
                    className={cn(
                      "flex min-w-0 flex-1 items-center gap-1.5 rounded px-2 py-1.5 text-left text-xs transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring",
                      selected && "bg-accent font-medium",
                    )}
                  >
                    {res ? (
                      res.passed ? (
                        <CheckCircle2 className="size-3.5 shrink-0 text-emerald-600 dark:text-emerald-400" />
                      ) : (
                        <XCircle className="size-3.5 shrink-0 text-destructive" />
                      )
                    ) : (
                      <Circle className="size-3.5 shrink-0 text-muted-foreground/50" />
                    )}
                    <span className="min-w-0 flex-1 truncate">{testCase.name}</span>
                    {res && (
                      <span className="font-mono text-[10px] text-muted-foreground">
                        {formatDurationMs(res.durationMs)}
                      </span>
                    )}
                  </button>
                </li>
              );
            })}
          </ul>
        </aside>

        {/* Right: Selected Case Workbench */}
        {!selectedCase ? (
          <div className="flex items-center justify-center p-6 text-xs text-muted-foreground">
            Add a test case on the left to start testing.
          </div>
        ) : (
          <div className="flex min-h-0 flex-col">
            {/* Case Top Bar */}
            <div className="flex flex-wrap items-center gap-2 border-b px-4 py-2">
              <Input
                aria-label="Test case name"
                className="h-7 max-w-xs text-xs font-medium"
                value={selectedCase.name}
                onChange={(e) => patchSelectedCase((c) => ({ ...c, name: e.target.value }))}
              />
              {roles.length > 0 && (
                <Select
                  value={selectedCase.roleId ?? "__none__"}
                  onValueChange={(val) =>
                    patchSelectedCase((c) => ({ ...c, roleId: val === "__none__" ? undefined : val }))
                  }
                >
                  <SelectTrigger aria-label="Simulated role" size="sm" className="h-7 w-36 text-xs">
                    <SelectValue placeholder="Role" />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="__none__">No role</SelectItem>
                    {roles.map((r) => (
                      <SelectItem key={r.id} value={r.id}>
                        {r.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              )}
              <div className="ml-auto flex items-center gap-1">
                <Button variant="outline" size="xs" disabled={running} onClick={() => void handleRunSingle()}>
                  <Play className="size-3" /> Run
                </Button>
                <Tooltip>
                  <TooltipTrigger asChild>
                    <Button
                      variant="ghost"
                      size="icon-xs"
                      aria-label="Duplicate case"
                      onClick={() => handleDuplicateCase(selectedCase)}
                    >
                      <Copy className="size-3.5" />
                    </Button>
                  </TooltipTrigger>
                  <TooltipContent>Duplicate case</TooltipContent>
                </Tooltip>
                <Tooltip>
                  <TooltipTrigger asChild>
                    <Button
                      variant="ghost"
                      size="icon-xs"
                      aria-label="Delete case"
                      onClick={() => handleDeleteCase(selectedCase.id)}
                    >
                      <Trash2 className="size-3.5" />
                    </Button>
                  </TooltipTrigger>
                  <TooltipContent>Delete case</TooltipContent>
                </Tooltip>
              </div>
            </div>

            {/* Workbench Tabs */}
            <div className="flex items-center justify-between gap-2 border-b bg-muted/15 px-4">
              <div className="flex items-center gap-4" role="tablist" aria-label="Test case sections">
                {isInterfaceE2E && (
                  <>
                    <button
                      type="button"
                      role="tab"
                      aria-selected={effectiveTab === "steps"}
                      onClick={() => setWorkbenchTab("steps")}
                      className={cn(
                        "border-b-2 py-2 text-xs font-medium transition-colors",
                        effectiveTab === "steps"
                          ? "border-primary text-foreground"
                          : "border-transparent text-muted-foreground hover:text-foreground",
                      )}
                    >
                      Steps ({selectedCase.steps?.length ?? 0})
                    </button>
                    <button
                      type="button"
                      role="tab"
                      aria-selected={effectiveTab === "playwrightCode"}
                      onClick={() => setWorkbenchTab("playwrightCode")}
                      className={cn(
                        "inline-flex items-center gap-1.5 border-b-2 py-2 text-xs font-medium transition-colors",
                        effectiveTab === "playwrightCode"
                          ? "border-primary text-foreground"
                          : "border-transparent text-muted-foreground hover:text-foreground",
                      )}
                    >
                      <Code2 className="size-3" /> Playwright Code
                    </button>
                  </>
                )}
                {!isInterfaceE2E && hasActionInputs && (
                  <button
                    type="button"
                    role="tab"
                    aria-selected={effectiveTab === "inputs"}
                    onClick={() => setWorkbenchTab("inputs")}
                    className={cn(
                      "border-b-2 py-2 text-xs font-medium transition-colors",
                      effectiveTab === "inputs"
                        ? "border-primary text-foreground"
                        : "border-transparent text-muted-foreground hover:text-foreground",
                    )}
                  >
                    {handlerContext ? "Body" : "Inputs"}
                  </button>
                )}
                {hasAuthInputs && (
                  <button
                    type="button"
                    role="tab"
                    aria-selected={effectiveTab === "auth"}
                    onClick={() => setWorkbenchTab("auth")}
                    className={cn(
                      "inline-flex items-center gap-1.5 border-b-2 py-2 text-xs font-medium transition-colors",
                      effectiveTab === "auth"
                        ? "border-primary text-foreground"
                        : "border-transparent text-muted-foreground hover:text-foreground",
                    )}
                  >
                    <KeyRound className="size-3" />
                    <span>Auth</span>
                    <span
                      className={cn(
                        "size-1.5 rounded-full",
                        hasAnyNonEmptyValue(selectedCase.authInputs) ? "bg-emerald-500" : "bg-amber-500",
                      )}
                    />
                  </button>
                )}
                {isWhitebox && (
                  <button
                    type="button"
                    role="tab"
                    aria-selected={effectiveTab === "mocks"}
                    onClick={() => setWorkbenchTab("mocks")}
                    className={cn(
                      "border-b-2 py-2 text-xs font-medium transition-colors",
                      effectiveTab === "mocks"
                        ? "border-primary text-foreground"
                        : "border-transparent text-muted-foreground hover:text-foreground",
                    )}
                  >
                    Mocks {(selectedCase.stubs?.length ?? 0) > 0 ? `(${selectedCase.stubs?.length})` : ""}
                  </button>
                )}
                {!isInterfaceE2E && (
                  <button
                    type="button"
                    role="tab"
                    aria-selected={effectiveTab === "assertions"}
                    onClick={() => setWorkbenchTab("assertions")}
                    className={cn(
                      "border-b-2 py-2 text-xs font-medium transition-colors",
                      effectiveTab === "assertions"
                        ? "border-primary text-foreground"
                        : "border-transparent text-muted-foreground hover:text-foreground",
                    )}
                  >
                    Assertions ({selectedCase.assertions.length})
                  </button>
                )}
                <button
                  type="button"
                  role="tab"
                  aria-selected={effectiveTab === "results"}
                  onClick={() => setWorkbenchTab("results")}
                  className={cn(
                    "inline-flex items-center gap-1.5 border-b-2 py-2 text-xs font-medium transition-colors",
                    effectiveTab === "results"
                      ? "border-primary text-foreground"
                      : "border-transparent text-muted-foreground hover:text-foreground",
                  )}
                >
                  <span>Results</span>
                  {caseResult && (
                    <span
                      className={cn(
                        "size-1.5 rounded-full",
                        caseResult.passed ? "bg-emerald-500" : "bg-destructive",
                      )}
                    />
                  )}
                </button>
              </div>

              {(effectiveTab === "inputs" || effectiveTab === "auth") && (
                <div className="inline-flex rounded-md border bg-muted/30 p-0.5">
                  <button
                    type="button"
                    onClick={() => setInputMode("form")}
                    className={cn(
                      "inline-flex items-center gap-1 rounded px-2 py-0.5 text-[11px] font-medium",
                      inputMode === "form" ? "bg-background text-foreground shadow-xs" : "text-muted-foreground",
                    )}
                  >
                    <SlidersHorizontal className="size-3" /> Form
                  </button>
                  <button
                    type="button"
                    onClick={() => setInputMode("json")}
                    className={cn(
                      "inline-flex items-center gap-1 rounded px-2 py-0.5 text-[11px] font-medium",
                      inputMode === "json" ? "bg-background text-foreground shadow-xs" : "text-muted-foreground",
                    )}
                  >
                    <Code2 className="size-3" /> JSON
                  </button>
                </div>
              )}
            </div>

            {/* Tab Content */}
            <div className="min-h-0 flex-1 overflow-y-auto p-4">
              {jsonError && (
                <p role="alert" className="mb-3 rounded border border-destructive/40 bg-destructive/10 px-3 py-1.5 text-xs text-destructive">
                  {jsonError}
                </p>
              )}

              {effectiveTab === "steps" && isInterfaceE2E && (
                <div className="grid gap-3">
                  <div className="flex items-center justify-between">
                    <p className="text-xs text-muted-foreground">
                      Playwright browser steps executed in order (`goto`, `fill`, `click`, `expectVisible`, `expectUrl`).
                    </p>
                    <Button
                      type="button"
                      variant="outline"
                      size="xs"
                      onClick={() =>
                        patchSelectedCase((c) => ({
                          ...c,
                          steps: [...(c.steps ?? []), { id: createId(), action: "click", target: "" }],
                        }))
                      }
                    >
                      <Plus className="size-3.5" /> Add Step
                    </Button>
                  </div>
                  {(selectedCase.steps ?? []).length === 0 ? (
                    <p className="rounded-md border border-dashed p-4 text-center text-xs text-muted-foreground">
                      No Playwright steps yet. Click Add Step to define browser interactions.
                    </p>
                  ) : (
                    <div className="divide-y rounded-md border">
                      {(selectedCase.steps ?? []).map((step, idx) => (
                        <div key={step.id} className="grid grid-cols-[1.5rem_9rem_minmax(0,1fr)_minmax(0,1fr)_2rem] items-center gap-2 px-3 py-2">
                          <span className="font-mono text-[11px] text-muted-foreground">{idx + 1}.</span>
                          <Select
                            value={step.action}
                            onValueChange={(next) =>
                              patchSelectedCase((c) => ({
                                ...c,
                                steps: (c.steps ?? []).map((s) =>
                                  s.id === step.id ? { ...s, action: next as PlaywrightStepAction } : s,
                                ),
                              }))
                            }
                          >
                            <SelectTrigger size="sm" className="h-7 text-xs">
                              <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                              {(Object.keys(PLAYWRIGHT_ACTION_LABELS) as PlaywrightStepAction[]).map((k) => (
                                <SelectItem key={k} value={k}>
                                  {PLAYWRIGHT_ACTION_LABELS[k]}
                                </SelectItem>
                              ))}
                            </SelectContent>
                          </Select>
                          <Input
                            aria-label="Step target"
                            placeholder={step.action === "goto" || step.action === "expectUrl" ? "/route" : "Label or visible text"}
                            className="h-7 text-xs"
                            value={step.target}
                            onChange={(e) =>
                              patchSelectedCase((c) => ({
                                ...c,
                                steps: (c.steps ?? []).map((s) => (s.id === step.id ? { ...s, target: e.target.value } : s)),
                              }))
                            }
                          />
                          {step.action === "fill" || step.action === "expectText" ? (
                            <Input
                              aria-label="Step value"
                              placeholder="Value"
                              className="h-7 text-xs"
                              value={step.value ?? ""}
                              onChange={(e) =>
                                patchSelectedCase((c) => ({
                                  ...c,
                                  steps: (c.steps ?? []).map((s) => (s.id === step.id ? { ...s, value: e.target.value } : s)),
                                }))
                              }
                            />
                          ) : (
                            <span className="text-[11px] text-muted-foreground/60">—</span>
                          )}
                          <Button
                            type="button"
                            variant="ghost"
                            size="icon-xs"
                            aria-label="Remove step"
                            onClick={() =>
                              patchSelectedCase((c) => ({
                                ...c,
                                steps: (c.steps ?? []).filter((s) => s.id !== step.id),
                              }))
                            }
                          >
                            <Trash2 className="size-3.5" />
                          </Button>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              )}

              {effectiveTab === "playwrightCode" && isInterfaceE2E && (
                <div className="grid gap-2">
                  <div className="flex items-center justify-between">
                    <span className="font-mono text-xs text-muted-foreground">
                      {element.name}.spec.ts
                    </span>
                    <Button
                      type="button"
                      variant="outline"
                      size="xs"
                      onClick={() => void navigator.clipboard.writeText(playwrightSpec)}
                    >
                      <Copy className="size-3.5" /> Copy .spec.ts
                    </Button>
                  </div>
                  <pre className="overflow-x-auto rounded-md border bg-muted/30 p-4 font-mono text-xs leading-relaxed text-foreground">
                    {playwrightSpec}
                  </pre>
                </div>
              )}

              {effectiveTab === "inputs" && action && (
                inputMode === "form" ? (
                  <ParameterFieldGroup
                    prefix={`case:${selectedCase.id}:action`}
                    params={action.inputs}
                    structures={structures}
                    values={selectedCase.inputs}
                    jsonDrafts={jsonDrafts}
                    revealedFields={revealedFields}
                    onChangeValue={(path, val) =>
                      patchSelectedCase((c) => ({ ...c, inputs: setNestedValue(c.inputs, path, val) }))
                    }
                    onChangeJsonDraft={(key, raw) => setJsonDrafts((prev) => ({ ...prev, [key]: raw }))}
                    onToggleReveal={(key) => setRevealedFields((prev) => ({ ...prev, [key]: !prev[key] }))}
                  />
                ) : (
                  <Textarea
                    rows={12}
                    className="font-mono text-xs"
                    spellCheck={false}
                    defaultValue={JSON.stringify(selectedCase.inputs, null, 2)}
                    onBlur={(e) => {
                      try {
                        const parsed: unknown = JSON.parse(e.target.value);
                        if (!isPlainObject(parsed)) {
                          setJsonError("Inputs JSON must be an object.");
                          return;
                        }
                        setJsonError(null);
                        patchSelectedCase((c) => ({ ...c, inputs: parsed }));
                      } catch {
                        setJsonError("Invalid JSON in inputs.");
                      }
                    }}
                  />
                )
              )}

              {effectiveTab === "auth" && authAction && (
                inputMode === "form" ? (
                  <ParameterFieldGroup
                    prefix={`case:${selectedCase.id}:auth`}
                    params={authAction.inputs}
                    structures={structures}
                    values={selectedCase.authInputs ?? {}}
                    jsonDrafts={jsonDrafts}
                    revealedFields={revealedFields}
                    onChangeValue={(path, val) =>
                      patchSelectedCase((c) => ({
                        ...c,
                        authInputs: setNestedValue(c.authInputs ?? {}, path, val),
                      }))
                    }
                    onChangeJsonDraft={(key, raw) => setJsonDrafts((prev) => ({ ...prev, [key]: raw }))}
                    onToggleReveal={(key) => setRevealedFields((prev) => ({ ...prev, [key]: !prev[key] }))}
                  />
                ) : (
                  <Textarea
                    rows={10}
                    className="font-mono text-xs"
                    spellCheck={false}
                    defaultValue={JSON.stringify(selectedCase.authInputs ?? {}, null, 2)}
                    onBlur={(e) => {
                      try {
                        const parsed: unknown = JSON.parse(e.target.value);
                        if (!isPlainObject(parsed)) {
                          setJsonError("Auth JSON must be an object.");
                          return;
                        }
                        setJsonError(null);
                        patchSelectedCase((c) => ({ ...c, authInputs: parsed }));
                      } catch {
                        setJsonError("Invalid JSON in auth inputs.");
                      }
                    }}
                  />
                )
              )}

              {effectiveTab === "mocks" && isWhitebox && (
                <div className="space-y-4">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-xs text-muted-foreground">Mock called actions:</span>
                    {callees.length === 0 ? (
                      <span className="text-xs text-muted-foreground">No internal calls detected in this flow.</span>
                    ) : (
                      callees.map((callee) => {
                        const alreadyMocked = (selectedCase.stubs ?? []).some((s) => s.calleeId === callee.id);
                        return (
                          <Button
                            key={callee.id}
                            variant="outline"
                            size="xs"
                            disabled={alreadyMocked}
                            onClick={() => handleAddStub(callee.id)}
                          >
                            <Plus className="size-3" /> {callee.name}
                          </Button>
                        );
                      })
                    )}
                  </div>

                  {(selectedCase.stubs ?? []).map((stub) => {
                    const callee = project.elements.find((e) => e.id === stub.calleeId);
                    return (
                      <div key={stub.id} className="space-y-2 rounded-md border p-3">
                        <div className="flex items-center gap-2">
                          <span className="font-mono text-xs font-semibold">{callee?.name ?? stub.calleeId}</span>
                          <Select
                            value={stub.behavior}
                            onValueChange={(behavior: "return" | "throw") =>
                              patchSelectedCase((c) => ({
                                ...c,
                                stubs: (c.stubs ?? []).map((s) => (s.id === stub.id ? { ...s, behavior } : s)),
                              }))
                            }
                          >
                            <SelectTrigger size="sm" className="h-7 w-28 text-xs">
                              <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                              <SelectItem value="return">Return</SelectItem>
                              <SelectItem value="throw">Throw error</SelectItem>
                            </SelectContent>
                          </Select>
                          <Button
                            variant="ghost"
                            size="icon-xs"
                            className="ml-auto"
                            aria-label="Remove mock"
                            onClick={() =>
                              patchSelectedCase((c) => ({
                                ...c,
                                stubs: (c.stubs ?? []).filter((s) => s.id !== stub.id),
                              }))
                            }
                          >
                            <Trash2 className="size-3.5" />
                          </Button>
                        </div>
                        {stub.behavior === "throw" ? (
                          <Input
                            className="h-8 text-xs"
                            placeholder="Error message..."
                            value={stub.errorMessage ?? ""}
                            onChange={(e) =>
                              patchSelectedCase((c) => ({
                                ...c,
                                stubs: (c.stubs ?? []).map((s) =>
                                  s.id === stub.id ? { ...s, errorMessage: e.target.value } : s,
                                ),
                              }))
                            }
                          />
                        ) : (
                          <Textarea
                            rows={4}
                            className="font-mono text-xs"
                            spellCheck={false}
                            defaultValue={JSON.stringify(stub.outputs ?? {}, null, 2)}
                            onBlur={(e) => {
                              try {
                                const parsed: unknown = JSON.parse(e.target.value);
                                if (!isPlainObject(parsed)) {
                                  setJsonError("Mock outputs must be a JSON object.");
                                  return;
                                }
                                setJsonError(null);
                                patchSelectedCase((c) => ({
                                  ...c,
                                  stubs: (c.stubs ?? []).map((s) =>
                                    s.id === stub.id ? { ...s, outputs: parsed } : s,
                                  ),
                                }));
                              } catch {
                                setJsonError("Invalid JSON in mock outputs.");
                              }
                            }}
                          />
                        )}
                      </div>
                    );
                  })}
                </div>
              )}

              {effectiveTab === "assertions" && (
                <div className="space-y-2.5">
                  {selectedCase.assertions.map((assertion) => {
                    const res = caseResult?.assertions.find((r) => r.assertionId === assertion.id);
                    const needsTarget =
                      assertion.kind === "headerContains" ||
                      assertion.kind === "bodyField" ||
                      assertion.kind === "outputField";
                    const isNodePick = assertion.kind === "nodeExecuted" || assertion.kind === "nodeNotExecuted";

                    return (
                      <div key={assertion.id} className="space-y-1 rounded-md border p-2">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <Select
                            value={assertion.kind}
                            onValueChange={(kind: AssertionKind) =>
                              patchSelectedCase((c) => ({
                                ...c,
                                assertions: c.assertions.map((a) => (a.id === assertion.id ? { ...a, kind } : a)),
                              }))
                            }
                          >
                            <SelectTrigger size="sm" className="h-7 w-40 text-xs">
                              <SelectValue />
                            </SelectTrigger>
                            <SelectContent>
                              {assertionKinds.map((kind) => (
                                <SelectItem key={kind} value={kind}>
                                  {ASSERTION_KIND_LABELS[kind]}
                                </SelectItem>
                              ))}
                            </SelectContent>
                          </Select>

                          {needsTarget && (
                            <Input
                              className="h-7 w-36 font-mono text-xs"
                              placeholder={assertion.kind === "headerContains" ? "Set-Cookie" : "Result.Found"}
                              value={assertion.target ?? ""}
                              onChange={(e) =>
                                patchSelectedCase((c) => ({
                                  ...c,
                                  assertions: c.assertions.map((a) =>
                                    a.id === assertion.id ? { ...a, target: e.target.value } : a,
                                  ),
                                }))
                              }
                            />
                          )}

                          {!isNodePick && assertion.kind !== "dbQueryCountMax" && assertion.kind !== "maxDurationMs" && (
                            <Select
                              value={assertion.operator}
                              onValueChange={(operator: AssertionOperator) =>
                                patchSelectedCase((c) => ({
                                  ...c,
                                  assertions: c.assertions.map((a) =>
                                    a.id === assertion.id ? { ...a, operator } : a,
                                  ),
                                }))
                              }
                            >
                              <SelectTrigger size="sm" className="h-7 w-24 font-mono text-xs">
                                <SelectValue />
                              </SelectTrigger>
                              <SelectContent>
                                {ALL_OPERATORS.map((op) => (
                                  <SelectItem key={op} value={op}>
                                    {ASSERTION_OPERATOR_LABELS[op]}
                                  </SelectItem>
                                ))}
                              </SelectContent>
                            </Select>
                          )}

                          {isNodePick && nodeNames.length > 0 ? (
                            <Select
                              value={assertion.expected || undefined}
                              onValueChange={(expected) =>
                                patchSelectedCase((c) => ({
                                  ...c,
                                  assertions: c.assertions.map((a) =>
                                    a.id === assertion.id ? { ...a, expected } : a,
                                  ),
                                }))
                              }
                            >
                              <SelectTrigger size="sm" className="h-7 flex-1 font-mono text-xs">
                                <SelectValue placeholder="Pick node..." />
                              </SelectTrigger>
                              <SelectContent>
                                {nodeNames.map((n) => (
                                  <SelectItem key={n} value={n}>
                                    {n}
                                  </SelectItem>
                                ))}
                              </SelectContent>
                            </Select>
                          ) : (
                            assertion.operator !== "exists" && (
                              <Input
                                className="h-7 min-w-28 flex-1 font-mono text-xs"
                                placeholder="Expected value"
                                value={assertion.expected}
                                onChange={(e) =>
                                  patchSelectedCase((c) => ({
                                    ...c,
                                    assertions: c.assertions.map((a) =>
                                      a.id === assertion.id ? { ...a, expected: e.target.value } : a,
                                    ),
                                  }))
                                }
                              />
                            )
                          )}

                          <Button
                            variant="ghost"
                            size="icon-xs"
                            aria-label="Remove assertion"
                            onClick={() =>
                              patchSelectedCase((c) => ({
                                ...c,
                                assertions: c.assertions.filter((a) => a.id !== assertion.id),
                              }))
                            }
                          >
                            <Trash2 className="size-3.5" />
                          </Button>
                        </div>
                        {res && (
                          <div
                            className={cn(
                              "flex items-center gap-1.5 font-mono text-[11px]",
                              res.passed ? "text-emerald-700 dark:text-emerald-300" : "text-destructive",
                            )}
                          >
                            {res.passed ? <CheckCircle2 className="size-3" /> : <XCircle className="size-3" />}
                            <span>{res.message}</span>
                          </div>
                        )}
                      </div>
                    );
                  })}
                  <Button variant="outline" size="xs" onClick={handleAddAssertion}>
                    <Plus className="size-3.5" /> Add assertion
                  </Button>
                </div>
              )}

              {effectiveTab === "results" && (
                !caseResult ? (
                  <p className="text-xs text-muted-foreground">No results yet. Click Run to execute this test case.</p>
                ) : (
                  <div className="space-y-4">
                    <div className="flex flex-wrap items-center gap-2 border-b pb-2 font-mono text-xs">
                      <span
                        className={cn(
                          "rounded px-2 py-0.5 font-semibold",
                          caseResult.passed
                            ? "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300"
                            : "bg-destructive/15 text-destructive",
                        )}
                      >
                        {caseResult.passed ? "PASS" : "FAIL"}
                      </span>
                      <span className="text-muted-foreground">{formatDurationMs(caseResult.durationMs)}</span>
                      <span className="inline-flex items-center gap-1 text-muted-foreground">
                        <Database className="size-3" /> {caseResult.dbCount} DB
                      </span>
                      {caseResult.outcome.response && (
                        <span className="rounded bg-muted px-1.5 py-0.5">
                          HTTP {caseResult.outcome.response.status}
                        </span>
                      )}
                    </div>

                    <div className="space-y-1.5">
                      <h3 className="text-xs font-semibold text-foreground">Assertions</h3>
                      {caseResult.assertions.map((res) => (
                        <div
                          key={res.assertionId}
                          className={cn(
                            "flex items-center gap-2 rounded border px-2.5 py-1.5 font-mono text-xs",
                            res.passed ? "border-emerald-500/30 bg-emerald-500/5" : "border-destructive/40 bg-destructive/5",
                          )}
                        >
                          {res.passed ? (
                            <CheckCircle2 className="size-3.5 shrink-0 text-emerald-600 dark:text-emerald-400" />
                          ) : (
                            <XCircle className="size-3.5 shrink-0 text-destructive" />
                          )}
                          <span>{res.message}</span>
                        </div>
                      ))}
                    </div>

                    {isWhitebox && caseResult.outcome.executedNodes.length > 0 && (
                      <div className="space-y-1.5">
                        <h3 className="text-xs font-semibold text-foreground">Executed Nodes</h3>
                        <div className="flex flex-wrap gap-1">
                          {caseResult.outcome.executedNodes.map((nodeName) => (
                            <span key={nodeName} className="rounded border bg-muted/30 px-1.5 py-0.5 font-mono text-[11px]">
                              {nodeName}
                            </span>
                          ))}
                        </div>
                      </div>
                    )}

                    {caseResult.outcome.errorMessage && (
                      <div className="space-y-1">
                        <h3 className="text-xs font-semibold text-destructive">Error</h3>
                        <pre className="overflow-x-auto rounded border border-destructive/30 bg-destructive/5 p-2 font-mono text-xs text-destructive">
                          {caseResult.outcome.errorMessage}
                        </pre>
                      </div>
                    )}

                    <div className="space-y-1">
                      <h3 className="text-xs font-semibold text-foreground">
                        {caseResult.outcome.response ? "Response" : "Outputs"}
                      </h3>
                      <pre className="overflow-x-auto rounded border bg-muted/20 p-2 font-mono text-xs">
                        {JSON.stringify(
                          caseResult.outcome.response ?? caseResult.outcome.outputs,
                          null,
                          2,
                        )}
                      </pre>
                    </div>
                  </div>
                )
              )}
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
