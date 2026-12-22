import { createId, uniqueName } from "./ids";
import {
  isFlowElement,
  isServerLogicElement,
  type AssertionKind,
  type AssertionOperator,
  type ClientActionElement,
  type ExposedServiceElement,
  type FlowElement,
  type RepositoryActionElement,
  type ServerActionElement,
  type ServerLogicElement,
  type TestAssertion,
  type TestCase,
  type TestLayer,
  type TestMethodology,
  type TestSuiteElement,
  type WorkflowElement,
} from "./model";
import type { Project } from "./project";
import { buildDefaultInputs, resolveAuthMiddlewareAction } from "./run-inputs";
import { defaultPlaywrightStepsForScreen } from "./playwright-codegen";
import { structuresFor } from "./service-imports";

export interface TestRunOutcome {
  ok: boolean;
  outputs: Record<string, unknown>;
  state?: Record<string, unknown>;
  feedbacks?: string[];
  response?: { status: number; body: unknown; headers: Record<string, string | string[]> };
  errorMessage?: string;
  executedNodes: string[];
  executedNodeIds?: string[];
  executedEdgeIds?: string[];
  dbCount: number;
  totalMs: number;
}

export interface AssertionResult {
  assertionId: string;
  passed: boolean;
  actual: string;
  message: string;
}

export const ASSERTION_KIND_LABELS: Record<AssertionKind, string> = {
  httpStatus: "HTTP Status",
  headerContains: "Header Contains",
  bodyField: "Body Field",
  outputField: "Output Field",
  variableField: "Variable / State Field",
  feedbackContains: "Feedback Contains",
  succeeded: "Succeeded",
  errorContains: "Error Contains",
  nodeExecuted: "Node Executed",
  nodeNotExecuted: "Node Not Executed",
  dbQueryCountMax: "Max DB Queries",
  maxDurationMs: "Max Duration (ms)",
};

export const ASSERTION_OPERATOR_LABELS: Record<AssertionOperator, string> = {
  eq: "==",
  neq: "!=",
  contains: "contains",
  gt: ">",
  gte: ">=",
  lt: "<",
  lte: "<=",
  exists: "exists",
};

/** Interface & Handlers are strictly black-box E2E; Logic & Repository are white-box. */
export function methodologyForLayer(layer: TestLayer): TestMethodology {
  return layer === "handlers" || layer === "interface" ? "blackbox" : "whitebox";
}

export function layerTestBadge(layer: TestLayer): string {
  switch (layer) {
    case "interface":
      return "Black-box · E2E (Playwright)";
    case "handlers":
      return "Black-box · E2E";
    case "logic":
      return "White-box · Unit";
    case "repository":
      return "White-box · Integration";
  }
}

export function allowedAssertionKinds(
  methodology: TestMethodology,
  layer: TestLayer,
): readonly AssertionKind[] {
  if (layer === "interface") {
    return ["succeeded", "bodyField", "errorContains", "maxDurationMs"];
  }
  if (methodology === "blackbox" || layer === "handlers") {
    return ["httpStatus", "headerContains", "bodyField", "succeeded", "errorContains", "maxDurationMs"];
  }
  if (layer === "repository") {
    return [
      "succeeded",
      "outputField",
      "errorContains",
      "nodeExecuted",
      "nodeNotExecuted",
      "dbQueryCountMax",
      "maxDurationMs",
    ];
  }
  return [
    "succeeded",
    "outputField",
    "variableField",
    "feedbackContains",
    "httpStatus",
    "headerContains",
    "bodyField",
    "errorContains",
    "nodeExecuted",
    "nodeNotExecuted",
    "dbQueryCountMax",
    "maxDurationMs",
  ];
}

export function detectedCalleesOf(
  project: Project,
  target: FlowElement,
): (ServerActionElement | WorkflowElement | RepositoryActionElement | ClientActionElement)[] {
  const seen = new Set<string>();
  const callees: (ServerActionElement | WorkflowElement | RepositoryActionElement | ClientActionElement)[] = [];
  for (const node of target.nodes) {
    if (
      node.type !== "runServerAction" &&
      node.type !== "runRepositoryAction" &&
      node.type !== "runClientAction" &&
      node.type !== "startWorkflow"
    ) {
      continue;
    }
    const actionId = node.type === "startWorkflow" ? node.props.workflowId : node.props.actionId;
    if (!actionId || seen.has(actionId)) continue;
    const found = project.elements.find(
      (entry): entry is ServerActionElement | WorkflowElement | RepositoryActionElement | ClientActionElement =>
        entry.id === actionId &&
        (entry.kind === "serverAction" || entry.kind === "workflow" || entry.kind === "repositoryAction" || entry.kind === "clientAction"),
    );
    if (found) {
      seen.add(actionId);
      callees.push(found);
    }
  }
  return callees;
}

export function nodeNamesOf(target: FlowElement): string[] {
  return target.nodes
    .filter((node) => node.type !== "start" && node.type !== "end" && node.type !== "exceptionHandler")
    .map((node) => node.name);
}

export function resolveSuiteTarget(
  project: Project,
  suite: Pick<TestSuiteElement, "targetId" | "operationId">,
): {
  action: FlowElement | null;
  handlerContext?: { service: ExposedServiceElement; operation: ExposedServiceElement["operations"][number] };
} {
  const target = project.elements.find((entry) => entry.id === suite.targetId);
  if (!target) return { action: null };
  if (target.kind === "exposedService") {
    const operation = target.operations.find((op) => op.id === suite.operationId) ?? target.operations[0];
    if (!operation) return { action: null };
    const action = project.elements.find(
      (entry): entry is ServerLogicElement => isServerLogicElement(entry) && entry.id === operation.actionId,
    ) ?? null;
    return { action, handlerContext: { service: target, operation } };
  }
  if (target.kind === "timer") {
    const action = project.elements.find(
      (entry): entry is ServerLogicElement => isServerLogicElement(entry) && entry.id === target.actionId,
    ) ?? null;
    return { action };
  }
  return { action: isFlowElement(target) ? target : null };
}

export function createDefaultTestCase(
  project: Project,
  projects: readonly Project[],
  suite: Pick<TestSuiteElement, "layer" | "methodology" | "targetId" | "operationId">,
  existingNames: readonly string[] = [],
): TestCase {
  const structures = structuresFor(project, projects);
  const { action, handlerContext } = resolveSuiteTarget(project, suite);
  const targetName = project.elements.find((entry) => entry.id === suite.targetId)?.name;
  const inputs = action ? buildDefaultInputs(action.inputs, structures) : {};
  const authAction = resolveAuthMiddlewareAction(project, handlerContext);
  const authInputs = authAction && authAction.inputs.length > 0 ? buildDefaultInputs(authAction.inputs, structures) : undefined;

  const starterAssertion: TestAssertion = suite.layer === "handlers"
    ? { id: createId(), kind: "httpStatus", operator: "eq", expected: "200" }
    : { id: createId(), kind: "succeeded", operator: "eq", expected: "true" };

  const targetScreen = suite.layer === "interface"
    ? project.elements.find((entry) => entry.kind === "screen" && entry.id === suite.targetId)
    : undefined;

  return {
    id: createId(),
    name: suite.layer === "interface" && targetName ? uniqueName(`Renders ${targetName}`, existingNames) : uniqueName("Case", existingNames),
    inputs,
    ...(authInputs ? { authInputs } : {}),
    ...(targetScreen?.kind === "screen" ? { steps: defaultPlaywrightStepsForScreen(targetScreen) } : {}),
    assertions: [starterAssertion],
  };
}

export function createSuiteForTarget(
  project: Project,
  projects: readonly Project[],
  layer: TestLayer,
  targetId: string,
  operationId?: string,
): TestSuiteElement {
  const methodology = methodologyForLayer(layer);
  const existingNames = project.elements
    .filter((entry) => entry.kind === "testSuite")
    .map((entry) => entry.name);
  const target = project.elements.find((entry) => entry.id === targetId);
  let baseName = target ? `${target.name} Test` : "Test Suite";
  if (layer === "interface" && target) {
    baseName = `${target.name}E2E`;
  } else if (target?.kind === "exposedService" && operationId) {
    const op = target.operations.find((entry) => entry.id === operationId);
    if (op) baseName = `${op.httpMethod} ${op.route} E2E`;
  }
  const suite: TestSuiteElement = {
    id: createId(),
    name: uniqueName(baseName, existingNames),
    kind: "testSuite",
    layer,
    methodology,
    targetId,
    ...(operationId ? { operationId } : {}),
    cases: [],
  };
  suite.cases.push(createDefaultTestCase(project, projects, suite, []));
  return suite;
}

function getByDotPath(root: unknown, dotPath: string): unknown {
  const parts = dotPath.split(".").map((p) => p.trim()).filter(Boolean);
  let cursor: unknown = root;
  for (const part of parts) {
    if (cursor === null || cursor === undefined) return undefined;
    if (Array.isArray(cursor)) {
      const idx = Number(part);
      if (!Number.isInteger(idx) || idx < 0 || idx >= cursor.length) return undefined;
      cursor = cursor[idx];
      continue;
    }
    if (typeof cursor !== "object") return undefined;
    const obj = cursor as Record<string, unknown>;
    const key = Object.keys(obj).find((k) => k === part) ?? Object.keys(obj).find((k) => k.toLowerCase() === part.toLowerCase());
    if (key === undefined) return undefined;
    cursor = obj[key];
  }
  return cursor;
}

function compareValues(actual: unknown, operator: AssertionOperator, expected: string): boolean {
  if (operator === "exists") {
    return actual !== undefined && actual !== null && actual !== "";
  }
  const actualStr = actual === undefined || actual === null ? "" : typeof actual === "object" ? JSON.stringify(actual) : String(actual);
  if (operator === "contains") {
    return actualStr.toLowerCase().includes(expected.toLowerCase());
  }
  if (operator === "gt" || operator === "gte" || operator === "lt" || operator === "lte") {
    const a = Number(actual);
    const b = Number(expected);
    if (Number.isNaN(a) || Number.isNaN(b)) return false;
    if (operator === "gt") return a > b;
    if (operator === "gte") return a >= b;
    if (operator === "lt") return a < b;
    return a <= b;
  }
  const eq =
    typeof actual === "boolean"
      ? String(actual) === expected.trim().toLowerCase()
      : typeof actual === "number" && expected.trim() !== "" && !Number.isNaN(Number(expected))
        ? actual === Number(expected)
        : actualStr === expected;
  return operator === "eq" ? eq : !eq;
}

function formatActual(val: unknown): string {
  if (val === undefined) return "undefined";
  if (val === null) return "null";
  if (typeof val === "object") return JSON.stringify(val);
  return String(val);
}

/**
 * Which node a node assertion names, and whether it must have run. The editor keeps the node's name in `expected`; a model
 * that names it in `target` and gives `expected` as true/false means the same, so both read alike.
 */
function nodeAssertion(assertion: TestAssertion, target: string): { nodeName: string; wantsExecuted: boolean } {
  const expected = assertion.expected.trim();
  const isFlag = /^(true|false)$/i.test(expected);
  const nodeName = isFlag && target ? target : expected || target;
  const flippedByFlag = isFlag && Boolean(target) && expected.toLowerCase() === "false";
  return { nodeName, wantsExecuted: (assertion.kind === "nodeExecuted") !== flippedByFlag };
}

/** The assertion kinds the generated Node tests run: any other makes the generated test throw "Unsupported test assertion kind". */
export const GENERATED_ASSERTION_KINDS: ReadonlySet<string> = new Set([
  "succeeded",
  "outputField",
  "variableField",
  "feedbackContains",
  "errorContains",
]);

/** An expected value as the text every comparison works on: a model may give a boolean, a number or an object. */
export function expectedText(value: unknown): string {
  if (value === undefined || value === null) return "";
  return typeof value === "string" ? value : JSON.stringify(value);
}

export function evaluateAssertion(given: TestAssertion, outcome: TestRunOutcome): AssertionResult {
  const assertion: TestAssertion = { ...given, expected: expectedText(given.expected) };
  const target = assertion.target?.trim() ?? "";
  let actualVal: unknown;
  let passed = false;

  switch (assertion.kind) {
    case "succeeded":
      actualVal = outcome.ok;
      passed = compareValues(outcome.ok, assertion.operator, assertion.expected);
      break;
    case "httpStatus":
      actualVal = outcome.response?.status;
      passed = actualVal !== undefined && compareValues(actualVal, assertion.operator, assertion.expected);
      break;
    case "headerContains": {
      const headers = outcome.response?.headers ?? {};
      const headerKey = Object.keys(headers).find((k) => k.toLowerCase() === target.toLowerCase());
      const rawHeader = headerKey ? headers[headerKey] : undefined;
      actualVal = Array.isArray(rawHeader) ? rawHeader.join("; ") : rawHeader;
      passed = actualVal !== undefined && String(actualVal).toLowerCase().includes(assertion.expected.toLowerCase());
      break;
    }
    case "bodyField": {
      let body: unknown = outcome.response?.body;
      if (typeof body === "string") {
        try {
          body = JSON.parse(body);
        } catch {
          // Keep raw string when response body is not JSON.
        }
      }
      actualVal = target ? getByDotPath(body, target) : body;
      passed = compareValues(actualVal, assertion.operator, assertion.expected);
      break;
    }
    case "outputField":
      actualVal = target ? getByDotPath(outcome.outputs, target) : outcome.outputs;
      passed = compareValues(actualVal, assertion.operator, assertion.expected);
      break;
    case "variableField":
      actualVal = target ? getByDotPath(outcome.state, target) : outcome.state;
      passed = compareValues(actualVal, assertion.operator, assertion.expected);
      break;
    case "feedbackContains": {
      const joined = (outcome.feedbacks ?? []).join(" | ");
      actualVal = joined;
      passed = joined.toLowerCase().includes(assertion.expected.toLowerCase());
      break;
    }
    case "errorContains":
      actualVal = outcome.errorMessage ?? "";
      passed = String(actualVal).toLowerCase().includes(assertion.expected.toLowerCase());
      break;
    case "nodeExecuted":
    case "nodeNotExecuted": {
      const { nodeName, wantsExecuted } = nodeAssertion(assertion, target);
      const hit = outcome.executedNodes.some((n) => n === nodeName);
      actualVal = hit ? `executed (${nodeName})` : `not executed (${nodeName})`;
      passed = hit === wantsExecuted;
      break;
    }
    case "dbQueryCountMax": {
      const max = Number(assertion.expected);
      actualVal = outcome.dbCount;
      passed = !Number.isNaN(max) && outcome.dbCount <= max;
      break;
    }
    case "maxDurationMs": {
      const max = Number(assertion.expected);
      actualVal = Math.round(outcome.totalMs);
      passed = !Number.isNaN(max) && outcome.totalMs <= max;
      break;
    }
  }

  const label = ASSERTION_KIND_LABELS[assertion.kind];
  const actualStr = formatActual(actualVal);
  return {
    assertionId: assertion.id,
    passed,
    actual: actualStr,
    message: passed
      ? `${label}${target ? ` (${target})` : ""}: passed (${actualStr})`
      : `${label}${target ? ` (${target})` : ""}: expected ${ASSERTION_OPERATOR_LABELS[assertion.operator]} "${assertion.expected}", got ${actualStr}`,
  };
}
