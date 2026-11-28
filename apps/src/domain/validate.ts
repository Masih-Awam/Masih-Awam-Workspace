import { entityActions } from "./attributes";
import { validateDefaultValue } from "./default-value";
import { NODE_DEFS, reachableNodeIds } from "./flow";
import {
  ELEMENT_LABELS,
  type Attribute,
  type EntityElement,
  type ModelElement,
  type ServerActionElement,
  type VariableElement,
} from "./model";
import type { Project } from "./project";
import { entitiesFor, importProblems } from "./sharing";

type IssueSeverity = "error" | "warning";

export interface Issue {
  id: string;
  severity: IssueSeverity;
  message: string;
  elementId: string;
  /** Set when the issue belongs to a node inside a Server Action. */
  nodeId?: string;
}

const IDENTIFIER = /^[A-Za-z][A-Za-z0-9_]*$/;

interface Context {
  elements: readonly ModelElement[];
  /** Own tables and imported ones. */
  entities: readonly EntityElement[];
  entityIds: ReadonlySet<string>;
  actionIds: ReadonlySet<string>;
  exceptionIds: ReadonlySet<string>;
}

type Rule = (element: ModelElement, context: Context) => Issue[];

function error(elementId: string, key: string, message: string): Issue {
  return { id: `${elementId}:${key}`, severity: "error", message, elementId };
}

function warning(elementId: string, key: string, message: string): Issue {
  return { id: `${elementId}:${key}`, severity: "warning", message, elementId };
}

function nameIssues(
  owner: ModelElement,
  noun: string,
  id: string,
  name: string,
  seen: Set<string>,
): Issue[] {
  const trimmed = name.trim();
  if (trimmed === "") return [error(owner.id, `${id}:empty`, `${noun} name cannot be empty.`)];
  const issues: Issue[] = [];
  if (!IDENTIFIER.test(trimmed)) {
    issues.push(
      error(
        owner.id,
        `${id}:invalid`,
        `${noun} "${trimmed}" must start with a letter and contain only letters, digits, and underscores.`,
      ),
    );
  }
  const key = trimmed.toLowerCase();
  if (seen.has(key)) {
    issues.push(error(owner.id, `${id}:duplicate`, `${noun} "${trimmed}" is already defined.`));
  }
  seen.add(key);
  return issues;
}

function defaultIssue(
  owner: ModelElement,
  id: string,
  label: string,
  attribute: Pick<Attribute, "dataType" | "defaultValue"> & { length?: number },
): Issue[] {
  const problem = validateDefaultValue(attribute.dataType, attribute.defaultValue, attribute.length);
  return problem ? [error(owner.id, `${id}:default`, `${label}: ${problem}`)] : [];
}

function valueIssue(element: VariableElement, label: string): Issue[] {
  const problem = validateDefaultValue(element.dataType, element.value, 0, "value");
  return problem ? [error(element.id, "value", `${label}: ${problem}`)] : [];
}

function identifierIssue(
  owner: ModelElement,
  id: string,
  label: string,
  attribute: Pick<Attribute, "dataType" | "refEntityId">,
  context: Context,
): Issue[] {
  if (attribute.dataType !== "identifier") return [];
  if (!attribute.refEntityId) {
    return [error(owner.id, `${id}:target`, `${label} is an Identifier but has no table selected.`)];
  }
  if (!context.entityIds.has(attribute.refEntityId)) {
    return [error(owner.id, `${id}:target`, `${label} refers to a table that no longer exists.`)];
  }
  return [];
}

/** Advice, not errors, about references that are legal but usually a mistake. */
function referenceAdvice(table: ModelElement, column: Attribute): Issue[] {
  if (column.dataType !== "identifier" || !column.refEntityId) return [];
  const where = `Column "${column.name}" of ${table.name}`;
  const issues: Issue[] = [];
  if (column.mandatory && column.deleteRule === "ignore") {
    issues.push(
      warning(
        table.id,
        `${column.id}:ignore`,
        `${where} is required but set to Ignore on delete, so it can end up pointing at a row that is gone.`,
      ),
    );
  }
  if (column.mandatory && column.refEntityId === table.id) {
    issues.push(
      warning(
        table.id,
        `${column.id}:self`,
        `${where} points to its own table and is required, so the first row can never be created. Make it optional.`,
      ),
    );
  }
  return issues;
}

const attributeRule: Rule = (element, context) => {
  if (element.kind !== "entity" && element.kind !== "structure") return [];
  const seen = new Set<string>();
  return element.attributes.flatMap((attribute) => [
    ...nameIssues(element, `Column of ${element.name}`, attribute.id, attribute.name, seen),
    ...identifierIssue(
      element,
      attribute.id,
      `Column "${attribute.name}" of ${element.name}`,
      attribute,
      context,
    ),
    ...defaultIssue(element, attribute.id, `Column "${attribute.name}" of ${element.name}`, attribute),
    ...referenceAdvice(element, attribute),
  ]);
};

const recordRule: Rule = (element) => {
  if (element.kind !== "entity" || !element.isStatic) return [];
  const names = new Set<string>();
  const issues: Issue[] = [];
  for (const record of element.records) {
    issues.push(...nameIssues(element, `Record of ${element.name}`, record.id, record.name, names));
    const where = `Record "${record.name}" of ${element.name}`;
    for (const column of element.attributes) {
      const value = record.values[column.id] ?? "";
      if (column.mandatory && value.trim() === "") {
        issues.push(error(element.id, `${record.id}:${column.id}:required`, `${where}: ${column.name} is required.`));
        continue;
      }
      const problem = validateDefaultValue(column.dataType, value, column.length);
      if (problem) {
        issues.push(error(element.id, `${record.id}:${column.id}:value`, `${where}: ${column.name}: ${problem}`));
      }
    }
  }
  return issues;
};

const variableRule: Rule = (element, context) => {
  if (element.kind !== "siteProperty" && element.kind !== "clientVariable") return [];
  const label = `${ELEMENT_LABELS[element.kind]} "${element.name}"`;
  return [
    ...identifierIssue(element, "target", label, element, context),
    ...valueIssue(element, label),
  ];
};

function nodeError(action: ServerActionElement, nodeId: string, key: string, message: string): Issue {
  return { ...error(action.id, `${nodeId}:${key}`, message), nodeId };
}

const serverActionRule: Rule = (element, context) => {
  if (element.kind !== "serverAction") return [];
  const action = element;
  const issues: Issue[] = [];

  const seen = new Set<string>();
  for (const group of ["inputs", "outputs", "locals"] as const) {
    for (const parameter of action[group]) {
      issues.push(...nameIssues(action, `Parameter of ${action.name}`, parameter.id, parameter.name, seen));
      issues.push(
        ...identifierIssue(action, parameter.id, `Parameter "${parameter.name}" of ${action.name}`, parameter, context),
      );
    }
  }

  const reachable = reachableNodeIds(action);
  const parameterIds = new Set(
    [...action.outputs, ...action.locals].map((parameter) => parameter.id),
  );
  for (const node of action.nodes) {
    const def = NODE_DEFS[node.type];
    if (node.type === "comment") continue;
    if (!reachable.has(node.id)) {
      issues.push({
        id: `${action.id}:${node.id}:orphan`,
        severity: "warning",
        message: `${node.name} in ${action.name} is not connected to the flow.`,
        elementId: action.id,
        nodeId: node.id,
      });
      continue;
    }
    for (const port of def.ports) {
      if (!action.edges.some((edge) => edge.from === node.id && edge.port === port)) {
        issues.push(
          nodeError(action, node.id, `open:${port}`, `${node.name} in ${action.name} does not lead to an End.`),
        );
        break;
      }
    }
    const where = `${node.name} in ${action.name}`;
    if (node.type === "if" && !node.props.condition?.trim()) {
      issues.push(nodeError(action, node.id, "condition", `${where} needs a condition.`));
    }
    if (node.type === "forEach" && !node.props.source?.trim()) {
      issues.push(nodeError(action, node.id, "source", `${where} needs a record list.`));
    }
    if (node.type === "runServerAction") {
      const target = node.props.actionId;
      if (!target || !context.actionIds.has(target) || target === action.id) {
        issues.push(nodeError(action, node.id, "action", `${where} needs another Server Action to run.`));
      }
    }
    if (node.type === "entityAction") {
      if (!node.props.entityId || !context.entityIds.has(node.props.entityId)) {
        issues.push(nodeError(action, node.id, "entity", `${where} needs a table.`));
      }
      const table = context.entities.find((entity) => entity.id === node.props.entityId);
      const chosen = node.props.action ?? "";
      if (chosen === "") {
        issues.push(nodeError(action, node.id, "entityAction", `${where} needs an action.`));
      } else if (table && !entityActions(table).includes(chosen)) {
        issues.push(
          nodeError(action, node.id, "entityAction", `${where} uses ${chosen}, which ${table.name} does not support.`),
        );
      }
    }
    if (node.type === "raiseException") {
      if (!node.props.exceptionId || !context.exceptionIds.has(node.props.exceptionId)) {
        issues.push(nodeError(action, node.id, "exception", `${where} needs an exception.`));
      }
    }
    if (node.type === "assign") {
      const incomplete =
        node.assignments.length === 0 ||
        node.assignments.some((a) => !parameterIds.has(a.variableId) || !a.value.trim());
      if (incomplete) {
        issues.push(nodeError(action, node.id, "assign", `${where} needs a variable and a value for each assignment.`));
      }
    }
  }
  return issues;
};

const timerRule: Rule = (element, context) => {
  if (element.kind !== "timer") return [];
  const issues: Issue[] = [];
  if (!context.actionIds.has(element.actionId)) {
    issues.push(error(element.id, "action", `Timer "${element.name}" needs a Server Action to run.`));
  }
  if (element.schedule === "cron" && !element.cron.trim()) {
    issues.push(error(element.id, "cron", `Timer "${element.name}" needs a cron expression.`));
  }
  if (!(element.timeoutMinutes > 0)) {
    issues.push(error(element.id, "timeout", `Timer "${element.name}" needs a timeout above zero.`));
  }
  return issues;
};

const restExposedRule: Rule = (element, context) => {
  if (element.kind !== "restExposed") return [];
  const issues: Issue[] = [];
  const names = new Set<string>();
  const routes = new Set<string>();
  for (const method of element.methods) {
    issues.push(...nameIssues(element, `Method of ${element.name}`, method.id, method.name, names));
    if (!method.path.startsWith("/")) {
      issues.push(error(element.id, `${method.id}:path`, `Method "${method.name}" needs a URL path starting with "/".`));
    }
    if (!context.actionIds.has(method.actionId)) {
      issues.push(error(element.id, `${method.id}:action`, `Method "${method.name}" needs a Server Action.`));
    }
    const route = `${method.httpMethod} ${method.path}`;
    if (routes.has(route)) {
      issues.push(error(element.id, `${method.id}:route`, `${route} is already used in ${element.name}.`));
    }
    routes.add(route);
  }
  return issues;
};

const restConsumedRule: Rule = (element) => {
  if (element.kind !== "restConsumed") return [];
  const issues: Issue[] = [];
  if (!/^https?:\/\/\S+/.test(element.baseUrl)) {
    issues.push(error(element.id, "url", `${element.name} needs a base URL starting with http:// or https://.`));
  }
  const names = new Set<string>();
  for (const method of element.methods) {
    issues.push(...nameIssues(element, `Method of ${element.name}`, method.id, method.name, names));
  }
  return issues;
};

const RULES: readonly Rule[] = [
  attributeRule,
  recordRule,
  variableRule,
  serverActionRule,
  timerRule,
  restExposedRule,
  restConsumedRule,
];

/** `projects` is every project, so imported tables can be found. A project on its own has no imports to resolve. */
export function validateProject(project: Project, projects: readonly Project[] = [project]): Issue[] {
  const ids = (kind: ModelElement["kind"]) =>
    project.elements.filter((element) => element.kind === kind).map((element) => element.id);
  const entities = entitiesFor(project, projects);
  const context: Context = {
    elements: project.elements,
    entities,
    entityIds: new Set(entities.map((entity) => entity.id)),
    actionIds: new Set(ids("serverAction")),
    exceptionIds: new Set(ids("exception")),
  };
  const seen = new Map<string, Set<string>>();
  const issues: Issue[] = importProblems(project, projects).map((message, index) =>
    error(project.id, `import:${index}`, message),
  );

  for (const element of project.elements) {
    const names = seen.get(element.kind) ?? new Set<string>();
    seen.set(element.kind, names);
    issues.push(...nameIssues(element, ELEMENT_LABELS[element.kind], "name", element.name, names));
    for (const rule of RULES) issues.push(...rule(element, context));
  }
  return issues;
}
