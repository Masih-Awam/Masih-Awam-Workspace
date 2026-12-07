import { evaluate } from "./expression";
import { entityActions } from "./attributes";
import { isCryptoOperation, isPasswordAlgorithm, type CryptoOperation, type CryptoRequest } from "./crypto";
import { classifyDuration } from "./profiler";
import { compileAggregateSql, compileRawSql, readSqlParams } from "./query";
import { entitySchema } from "./database";
import type { EntityElement, FlowNode, VariableElement } from "./model";
import type { Project } from "./project";
import { importedTables } from "./sharing";
import { RunError } from "./transports";
import {
  describeEntityOutcome, ENTITY_ACTION_SET, evalFilterId, evalValues, resolveEntityTarget,
  type EntityActionKind, type EntityActionRequest, type RunLevel, type RunOptions,
} from "./run-types";

export interface DataNodeCtx {
  project: Project;
  projects: readonly Project[];
  options: RunOptions;
  scope: Map<string, unknown>;
  depth: number;
  emit: (level: RunLevel, text: string, depth: number, detail?: string) => void;
  withContext: <T>(node: FlowNode, fn: () => T) => T;
  evalText: (node: FlowNode, prop: string) => string;
}

export interface DataNodeOutcome {
  nodeDbMs?: number;
  nodeDetail?: string;
}

export async function executeCryptoNode(ctx: DataNodeCtx, node: FlowNode): Promise<void> {
  const { project, options, scope, depth, emit, withContext, evalText } = ctx;
if (!options.runCrypto) {
  throw new RunError(`${node.name}: Crypto operations require the backend runner.`);
}
const op = node.props.operation?.trim() ?? "";
if (!isCryptoOperation(op)) {
  throw new RunError(`${node.name}: choose a Crypto operation before running.`);
}
const kind = op as CryptoOperation;
const request: CryptoRequest = { operation: kind, signal: options.signal };

const resolveSecret = () => {
  const envId = node.props.secretEnvId?.trim() ?? "";
  const found = project.elements.find((element) => element.kind === "siteProperty" && element.id === envId) as VariableElement | undefined;
  if (!found || !found.value) {
    throw new RunError(`${node.name}: configure a non-empty Environment variable for the JWT secret.`);
  }
  return found.value;
};

if (kind === "HashPassword") {
  const alg = node.props.algorithm?.trim() || "argon2id";
  if (!isPasswordAlgorithm(alg)) throw new RunError(`${node.name}: unsupported password algorithm "${alg}".`);
  const rawInput = withContext(node, () => evalText(node, "input"));
  if (!rawInput) throw new RunError(`${node.name}: password input cannot be empty.`);
  request.algorithm = alg;
  request.input = rawInput;
} else if (kind === "VerifyPassword") {
  const rawInput = withContext(node, () => evalText(node, "input"));
  const storedHash = withContext(node, () => evalText(node, "hash"));
  request.input = rawInput;
  request.hash = storedHash;
} else if (kind === "GenerateToken") {
  request.bytes = 32;
} else if (kind === "HashToken") {
  const rawInput = withContext(node, () => evalText(node, "input"));
  if (!rawInput) throw new RunError(`${node.name}: token input cannot be empty.`);
  request.input = rawInput;
} else if (kind === "SignJWT") {
  request.payload = withContext(node, () => evalValues(node.props.input, scope, node.name));
  request.secret = resolveSecret();
  if (node.props.expiresIn?.trim()) {
    const exp = Number(node.props.expiresIn.trim());
    if (!Number.isFinite(exp) || exp <= 0) throw new RunError(`${node.name}: Expires in (s) must be a positive number.`);
    request.expiresIn = Math.trunc(exp);
  }
} else if (kind === "VerifyJWT") {
  request.input = withContext(node, () => evalText(node, "input"));
  request.secret = resolveSecret();
}

const res = await options.runCrypto(request);
if (options.signal?.aborted) throw new RunError("Stopped by user.");
if (!res.ok) throw new RunError(`${node.name}: ${res.message}`);

switch (kind) {
  case "HashPassword":
    scope.set(`${node.name}.Hash`, res.hash ?? "");
    emit("info", `${node.name}: HashPassword (${request.algorithm}) -> [redacted input]`, depth);
    break;
  case "VerifyPassword":
    scope.set(`${node.name}.Valid`, Boolean(res.valid));
    emit("info", `${node.name}: VerifyPassword -> ${Boolean(res.valid)}`, depth);
    break;
  case "GenerateToken":
    scope.set(`${node.name}.Token`, res.token ?? "");
    emit("info", `${node.name}: GenerateToken -> [32-byte token]`, depth);
    break;
  case "HashToken":
    scope.set(`${node.name}.Hash`, res.hash ?? "");
    emit("info", `${node.name}: HashToken (SHA-256) -> [redacted hash]`, depth);
    break;
  case "SignJWT":
    scope.set(`${node.name}.Token`, res.token ?? "");
    emit("info", `${node.name}: SignJWT (HS256) -> [signed JWT]`, depth);
    break;
  case "VerifyJWT":
    scope.set(`${node.name}.Valid`, Boolean(res.valid));
    scope.set(`${node.name}.Payload`, res.payload ?? null);
    emit("info", `${node.name}: VerifyJWT (HS256) -> valid=${Boolean(res.valid)}`, depth);
    break;
}
}

export async function executeEntityActionNode(ctx: DataNodeCtx, node: FlowNode): Promise<DataNodeOutcome> {
  const { project, projects, options, scope, depth, withContext, evalText } = ctx;
if (!options.runEntityAction) {
  throw new RunError(`${node.name}: a Table Action needs the backend and its database, which are not connected yet.`);
}
const entityId = node.props.entityId?.trim() ?? "";
const chosen = node.props.action?.trim() ?? "";
if (!entityId) throw new RunError(`${node.name}: choose a Table before running.`);
if (!chosen || !ENTITY_ACTION_SET.has(chosen)) {
  throw new RunError(`${node.name}: choose a valid Table Action before running.`);
}
const targetInfo = resolveEntityTarget(project, projects, entityId);
if (!targetInfo) throw new RunError(`${node.name}: the selected table no longer exists.`);
const { entity, targetProject, schema } = targetInfo;
if (!targetProject.database) {
  throw new RunError(`${node.name}: ${targetProject.name} has no database connection configured.`);
}
if (!entityActions(entity).includes(chosen)) {
  throw new RunError(`${node.name}: ${entity.name} does not support ${chosen}.`);
}
const kind = chosen as EntityActionKind;
const request: EntityActionRequest = {
  targetProjectId: targetProject.id,
  targetProjectName: targetProject.name,
  schema,
  table: entity.name,
  entity,
  action: kind,
  signal: options.signal,
};
if (kind === "List") {
  const search = node.props.filter?.trim() ? withContext(node, () => evalText(node, "filter")).trim() : "";
  if (search) request.search = search;
} else if (kind === "Get" || kind === "GetForUpdate" || kind === "Update" || kind === "Delete" || kind === "Restore" || kind === "DeletePermanently") {
  const id = withContext(node, () => evalFilterId(node.props.filter, scope));
  if (!id) throw new RunError(`${node.name}: ${kind} requires a record Id in Record filter.`);
  request.id = id;
}
if (kind === "Create" || kind === "CreateOrUpdate" || kind === "Update") {
  request.values = withContext(node, () => evalValues(node.props.values, scope, node.name));
  if (kind === "CreateOrUpdate") {
    const filterId = withContext(node, () => evalFilterId(node.props.filter, scope));
    const valueId = request.values.Id !== undefined && request.values.Id !== null ? String(request.values.Id).trim() : "";
    const candidate = filterId || (valueId && valueId !== "0" ? valueId : "");
    if (candidate) request.id = candidate;
  }
}
const res = await options.runEntityAction(request);
if (options.signal?.aborted) throw new RunError("Stopped by user.");
if (!res.ok) throw new RunError(`${node.name}: ${res.message}`);
switch (kind) {
  case "List": {
    const rows = res.rows ?? [];
    const count = res.count ?? rows.length;
    scope.set(`${node.name}.List`, rows);
    scope.set(`${node.name}.Count`, count);
    break;
  }
  case "Get":
  case "GetForUpdate":
    scope.set(`${node.name}.Record`, res.record ?? null);
    scope.set(`${node.name}.Found`, Boolean(res.found));
    break;
  case "Create":
  case "CreateOrUpdate":
    scope.set(`${node.name}.Id`, res.id ?? "");
    scope.set(`${node.name}.Record`, res.record ?? null);
    break;
  case "Update":
  case "Delete":
  case "Restore":
  case "DeletePermanently":
    scope.set(`${node.name}.Id`, res.id ?? request.id ?? "");
    break;
}
const qualifiedTable = schema ? `${schema}.${entity.name}` : entity.name;
const nodeDbMs = res.durationMs;
const nodeDetail = `${qualifiedTable}.${kind}`;
const eSev = res.durationMs !== undefined ? classifyDuration(res.durationMs) : "fast";
const eSlow = eSev === "warn" || eSev === "critical" ? eSev : undefined;
options.onLine({
  level: "info",
  text: describeEntityOutcome(qualifiedTable, kind, request, res),
  depth,
  ...(res.durationMs !== undefined ? { durationMs: res.durationMs } : {}),
  ...(eSlow ? { slow: eSlow } : {}),
});
  return { nodeDbMs, nodeDetail };
}

export async function executeAggregateNode(ctx: DataNodeCtx, node: FlowNode): Promise<DataNodeOutcome> {
  const { project, projects, options, scope, depth, withContext } = ctx;
if (!options.runQuery) {
  throw new RunError(`${node.name}: an Aggregate needs the backend and its database, which are not connected yet.`);
}
const entityId = node.props.entityId?.trim() ?? "";
if (!entityId) throw new RunError(`${node.name}: choose a Primary Table before running.`);
const targetInfo = resolveEntityTarget(project, projects, entityId);
if (!targetInfo) throw new RunError(`${node.name}: the selected table no longer exists.`);
const { entity, targetProject, schema } = targetInfo;
if (!targetProject.database) {
  throw new RunError(`${node.name}: ${targetProject.name} has no database connection configured.`);
}
const entityMap = new Map<string, { entity: EntityElement; schema: string }>();
for (const e of project.elements) {
  if (e.kind === "entity") entityMap.set(e.id, { entity: e, schema: entitySchema(e, project) });
}
for (const imp of importedTables(project, projects)) {
  if (!entityMap.has(imp.entity.id)) {
    entityMap.set(imp.entity.id, { entity: imp.entity, schema: entitySchema(imp.entity, imp.source) });
  }
}
const compiled = withContext(node, () =>
  compileAggregateSql({
    entity,
    primarySchema: schema,
    entityMap,
    props: node.props,
    engine: targetProject.database!.engine,
    evaluateExpr: (expr) => evaluate(expr, scope),
  }),
);
if (compiled.error) throw new RunError(`${node.name}: ${compiled.error}`);
const res = await options.runQuery({
  targetProjectId: targetProject.id,
  targetProjectName: targetProject.name,
  engine: targetProject.database.engine,
  schema: schema || undefined,
  sql: compiled.sql,
  params: compiled.params,
  readOnly: true,
  maxRows: node.props.maxRecords?.trim() ? Number(node.props.maxRecords.trim()) : undefined,
  signal: options.signal,
});
if (!res.ok) throw new RunError(`${node.name}: ${res.message}`);
const rows = res.rows;
const currentRow = rows[0] ?? {};
scope.set(`${node.name}.List`, rows);
scope.set(`${node.name}.Current`, currentRow);
scope.set(`${node.name}.Count`, res.count);
scope.set(`${node.name}.Empty`, rows.length === 0);
const nodeDbMs = res.durationMs;
const nodeDetail = `${entity.name} (${rows.length} row(s))`;
const aggSev = classifyDuration(res.durationMs);
const aggSlow = aggSev === "warn" || aggSev === "critical" ? aggSev : undefined;
options.onLine({
  level: "info",
  text: `${entity.name} Aggregate -> ${rows.length} row(s) in ${res.durationMs}ms`,
  depth,
  durationMs: res.durationMs,
  ...(aggSlow ? { slow: aggSlow } : {}),
});
  return { nodeDbMs, nodeDetail };
}

export async function executeSqlNode(ctx: DataNodeCtx, node: FlowNode): Promise<DataNodeOutcome> {
  const { project, projects, options, scope, depth, withContext } = ctx;
if (!options.runQuery) {
  throw new RunError(`${node.name}: a SQL node needs the backend and its database, which are not connected yet.`);
}
const sqlTemplate = node.props.sql?.trim() ?? "";
if (!sqlTemplate) throw new RunError(`${node.name}: enter a SQL query before running.`);
const entityId = node.props.entityId?.trim() ?? "";
let targetProject = project;
let schema = "";
if (entityId) {
  const targetInfo = resolveEntityTarget(project, projects, entityId);
  if (!targetInfo) throw new RunError(`${node.name}: the selected table no longer exists.`);
  targetProject = targetInfo.targetProject;
  schema = targetInfo.schema;
} else if (!targetProject.database) {
  const firstImported = importedTables(project, projects).find((imp) => Boolean(imp.source.database));
  if (firstImported) {
    targetProject = firstImported.source;
    schema = entitySchema(firstImported.entity, firstImported.source);
  }
}
if (!targetProject.database) {
  throw new RunError(`${node.name}: ${targetProject.name} has no database connection configured.`);
}
const declared = readSqlParams(node.props);
const compiled = withContext(node, () =>
  compileRawSql(sqlTemplate, declared, targetProject.database!.engine, (expr) => evaluate(expr, scope)),
);
if (compiled.missingParams.length > 0) {
  throw new RunError(`${node.name}: missing parameter binding(s) for @${compiled.missingParams.join(", @")}.`);
}
const readOnly = node.props.readOnly !== "false";
const res = await options.runQuery({
  targetProjectId: targetProject.id,
  targetProjectName: targetProject.name,
  engine: targetProject.database.engine,
  schema: schema || undefined,
  sql: compiled.sql,
  params: compiled.params,
  readOnly,
  maxRows: node.props.maxRows?.trim() ? Number(node.props.maxRows.trim()) : undefined,
  signal: options.signal,
});
if (!res.ok) throw new RunError(`${node.name}: ${res.message}`);
const rows = res.rows;
scope.set(`${node.name}.List`, rows);
scope.set(`${node.name}.Current`, rows[0] ?? {});
scope.set(`${node.name}.Count`, res.count);
scope.set(`${node.name}.Empty`, rows.length === 0);
scope.set(`${node.name}.RowsAffected`, res.rowsAffected);
const nodeDbMs = res.durationMs;
const nodeDetail = `${rows.length} row(s), ${res.rowsAffected} affected`;
const sqlSev = classifyDuration(res.durationMs);
const sqlSlow = sqlSev === "warn" || sqlSev === "critical" ? sqlSev : undefined;
options.onLine({
  level: "info",
  text: `SQL -> ${rows.length} row(s), ${res.rowsAffected} affected in ${res.durationMs}ms`,
  depth,
  durationMs: res.durationMs,
  ...(sqlSlow ? { slow: sqlSlow } : {}),
});
  return { nodeDbMs, nodeDetail };
}
