import { createAttribute, entityActions } from "./attributes";
import { setTrackTimes } from "./audit";
import { buildElement } from "./factories";
import type { DataTypeId } from "./data-types";
import { resolveEnvVisibility, type EnvVisibility } from "./env-visibility";
import { addNode, connect, patchNode } from "./flow";
import { autoLayoutFlow } from "./flow-layout";
import { addFolder, MAX_FOLDER_DEPTH, renameFolder, type ProjectFolder } from "./folders";
import { createId } from "./ids";
import type {
  Attribute,
  DeleteMode,
  EntityElement,
  ExposedServiceElement,
  FlowElement,
  FlowNode,
  HttpMethod,
  ModelElement,
  NodeType,
  Parameter,
  RepositoryActionElement,
  Schedule,
  ServerActionElement,
  ServiceAuth,
  ServiceAuthType,
  ServiceOperation,
  StructureElement,
  StructureLayer,
  TimerElement,
  VariableElement,
} from "./model";

type RoleElement = ModelElement & { kind: "role" };
type NodePatch = Parameters<typeof patchNode>[2];
import type { Project } from "./project";
import { defaultAuth } from "./services";

export interface BackendFieldSpec {
  name: string;
  type: string;
}

export interface BackendEnvSpec {
  name: string;
  type?: string;
  value?: string;
  visibility?: EnvVisibility;
}

export interface BackendRoleSpec {
  name: string;
  folder?: string;
}

export interface BackendAttributeSpec {
  name: string;
  type: string;
  required?: boolean;
  unique?: boolean;
  ref?: string;
  pk?: boolean;
}

export interface BackendEntitySpec {
  name: string;
  trackTimes?: boolean;
  deleteMode?: DeleteMode;
  isStatic?: boolean;
  attributes: BackendAttributeSpec[];
}

export interface BackendStructureSpec {
  name: string;
  layer?: StructureLayer;
  folder?: string;
  fields: BackendFieldSpec[];
}

export type BackendStepSpec =
  | { assign: { to: string; value: string }[] }
  | { if: string; then: BackendStepSpec[]; else?: BackendStepSpec[] }
  | { checkRole: string }
  | { entityAction: { entity: string; action: string } }
  | { runRepositoryAction: string }
  | { runServerAction: string }
  | { raiseException: { status?: number; message: string } };

export interface BackendActionSpec {
  name: string;
  folder?: string;
  inputs?: BackendFieldSpec[];
  outputs?: BackendFieldSpec[];
  locals?: BackendFieldSpec[];
  steps: BackendStepSpec[];
}

export interface BackendOperationSpec {
  name: string;
  method: HttpMethod;
  route: string;
  action: string;
  allowAnonymous?: boolean;
}

export interface BackendExposedServiceSpec {
  name: string;
  address: string;
  auth?: {
    type: ServiceAuthType;
    keyName?: string;
    secretEnv?: string;
    authAction?: string;
  };
  operations: BackendOperationSpec[];
}

export interface BackendTimerSpec {
  name: string;
  action: string;
  schedule?: Schedule;
  time?: string;
  cron?: string;
}

export interface BackendModelSpec {
  environments?: BackendEnvSpec[];
  roles?: BackendRoleSpec[];
  entities?: BackendEntitySpec[];
  structures?: BackendStructureSpec[];
  repositoryActions?: BackendActionSpec[];
  serverActions?: BackendActionSpec[];
  exposedServices?: BackendExposedServiceSpec[];
  timers?: BackendTimerSpec[];
}

export interface BackendCompileResult {
  elements: ModelElement[];
  folders: ProjectFolder[];
  problems: string[];
}

const BASIC = new Set<string>([
  "text",
  "integer",
  "longInteger",
  "decimal",
  "currency",
  "boolean",
  "date",
  "time",
  "dateTime",
  "email",
  "phoneNumber",
]);

const HTTP_METHODS = new Set<HttpMethod>(["GET", "POST", "PUT", "PATCH", "DELETE"]);
const SERVICE_AUTH_TYPES = new Set<ServiceAuthType>([
  "none",
  "basic",
  "bearer",
  "apiKey",
  "cookie",
  "oauth2",
  "jwt",
  "action",
]);
const nameKey = (name: string | undefined): string => String(name ?? "").toLowerCase().replace(/[^a-z0-9]+/g, "");
const identifier = (name: string | undefined): string => String(name ?? "").replace(/[^A-Za-z0-9_]+/g, "") || "Item";
const uniq = <T,>(items: readonly T[], key: (item: T) => string): T[] => [
  ...new Map(items.map((i) => [key(i).toLowerCase(), i])).values(),
];

class Names<T extends { id: string; name: string }> {
  private readonly byName = new Map<string, T>();
  constructor(items: readonly T[] = []) {
    items.forEach((item) => this.byName.set(nameKey(item.name), item));
  }
  get(name: string | undefined): T | undefined {
    return name ? this.byName.get(nameKey(name)) : undefined;
  }
  put(item: T): T {
    this.byName.set(nameKey(item.name), item);
    return item;
  }
  all(): T[] {
    return [...this.byName.values()];
  }
}

export function compileBackendModel(rawInput: BackendModelSpec, project: Project): BackendCompileResult {
  const problems: string[] = [];
  const pool = project.elements;
  const made: ModelElement[] = [];

  let nextFolders: ProjectFolder[] = [...(project.folders ?? [])];
  const resolveFolder = (scope: string, folderPath: string | undefined): string | undefined => {
    const raw = String(folderPath ?? "").trim();
    if (!raw) return undefined;
    const segments = raw
      .split("/")
      .map((s) => s.trim())
      .filter(Boolean)
      .slice(0, MAX_FOLDER_DEPTH);
    if (segments.length === 0) return undefined;
    let parentId: string | undefined;
    for (const seg of segments) {
      const existing = nextFolders.find(
        (f) => f.scope === scope && (f.parentId ?? undefined) === parentId && f.name.toLowerCase() === seg.toLowerCase(),
      );
      if (existing) {
        parentId = existing.id;
      } else {
        const res = addFolder(nextFolders, scope, parentId);
        if (!res) break;
        nextFolders = renameFolder(res.folders, res.folder.id, seg);
        parentId = res.folder.id;
      }
    }
    return parentId;
  };

  const keep = <T extends ModelElement>(element: T): T => {
    made.push(element);
    return element;
  };

  const envs = new Names(pool.filter((e): e is VariableElement => e.kind === "siteProperty"));
  const roles = new Names(pool.filter((e): e is RoleElement => e.kind === "role"));
  const entities = new Names(pool.filter((e): e is EntityElement => e.kind === "entity"));
  const logicStructures = new Names(pool.filter((e): e is StructureElement => e.kind === "structure" && e.layer === "logic"));
  const repoStructures = new Names(pool.filter((e): e is StructureElement => e.kind === "structure" && e.layer === "repository"));
  const repoActions = new Names(pool.filter((e): e is RepositoryActionElement => e.kind === "repositoryAction"));
  const serverActions = new Names(pool.filter((e): e is ServerActionElement => e.kind === "serverAction"));
  const exposedServices = new Names(pool.filter((e): e is ExposedServiceElement => e.kind === "exposedService"));
  const timers = new Names(pool.filter((e): e is TimerElement => e.kind === "timer"));

  // 1. Environments
  for (const env of rawInput.environments ?? []) {
    if (!env?.name) continue;
    const before = envs.get(env.name);
    if (env.type !== undefined && env.type !== "" && !BASIC.has(env.type)) {
      problems.push(`environment ${env.name}: unknown type "${env.type}".`);
      continue;
    }
    if (
      env.visibility !== undefined &&
      env.visibility !== "public" &&
      env.visibility !== "private" &&
      env.visibility !== "secret"
    ) {
      problems.push(`environment ${env.name}: unknown visibility "${env.visibility}".`);
      continue;
    }
    const dataType: DataTypeId = env.type ? (env.type as DataTypeId) : "text";
    const visibility = resolveEnvVisibility(env.visibility ?? before?.visibility, env.name, "backend");
    keep(
      envs.put({
        ...(buildElement("siteProperty", identifier(env.name)) as VariableElement),
        ...(before ? { id: before.id, folderId: before.folderId } : {}),
        dataType,
        value: env.value ?? before?.value ?? "",
        visibility,
      }),
    );
  }

  // 2. Roles
  for (const r of rawInput.roles ?? []) {
    if (!r?.name) continue;
    const before = roles.get(r.name);
    const folderId = resolveFolder("roles", r.folder) ?? before?.folderId;
    keep(
      roles.put({
        ...(buildElement("role", identifier(r.name)) as RoleElement),
        ...(before ? { id: before.id } : {}),
        ...(folderId ? { folderId } : {}),
      }),
    );
  }

  // 3. Entities (register names first so self/cross-table FK `ref` resolves cleanly)
  for (const ent of rawInput.entities ?? []) {
    if (!ent?.name) continue;
    const before = entities.get(ent.name);
    entities.put({
      ...(buildElement("entity", identifier(ent.name)) as EntityElement),
      ...(before ? { id: before.id, folderId: before.folderId } : {}),
      isStatic: Boolean(ent.isStatic),
      deleteMode: ent.deleteMode ?? "hard",
      trackTimes: false,
      attributes: [],
      records: before?.records ?? [],
    });
  }
  for (const ent of rawInput.entities ?? []) {
    if (!ent?.name) continue;
    const entity = entities.get(ent.name)!;
    const attrs: Attribute[] = [];
    const hasPk = (ent.attributes ?? []).some((a) => a.pk || nameKey(a.name) === "id");
    if (!hasPk) {
      const pk = createAttribute(attrs);
      attrs.push({
        ...pk,
        name: "Id",
        dataType: "longInteger",
        mandatory: true,
        autoNumber: true,
      });
    }
    for (const a of ent.attributes ?? []) {
      if (!a?.name) continue;
      const base = createAttribute(attrs);
      const isIdPk = Boolean(a.pk || nameKey(a.name) === "id");
      let dataType: DataTypeId;
      let refEntityId: string | undefined;
      if (a.ref) {
        const refEntity = entities.get(a.ref);
        if (!refEntity) {
          problems.push(`entity ${ent.name}.${a.name}: ref "${a.ref}" is not an entity.`);
          continue;
        }
        dataType = "identifier";
        refEntityId = refEntity.id;
      } else if (a.type === "entityId" || a.type === "identifier") {
        problems.push(`entity ${ent.name}.${a.name}: ${a.type} requires "ref" naming an entity.`);
        continue;
      } else if (!a.type) {
        problems.push(`entity ${ent.name}.${a.name}: type is required.`);
        continue;
      } else if (BASIC.has(a.type)) {
        dataType = a.type as DataTypeId;
      } else {
        const refEntity = entities.get(a.type);
        if (!refEntity) {
          problems.push(`entity ${ent.name}.${a.name}: unknown type "${a.type}".`);
          continue;
        }
        dataType = "identifier";
        refEntityId = refEntity.id;
      }
      attrs.push({
        ...base,
        name: identifier(a.name),
        dataType,
        mandatory: isIdPk || Boolean(a.required),
        unique: Boolean(a.unique),
        ...(isIdPk ? { autoNumber: true } : {}),
        ...(refEntityId ? { refEntityId } : {}),
      });
    }
    let nextEntity: EntityElement = { ...entity, attributes: attrs };
    if (ent.trackTimes && !nextEntity.isStatic) {
      nextEntity = setTrackTimes(nextEntity, true).entity;
    }
    keep(entities.put(nextEntity));
  }

  const typeOf = (raw: string | undefined, layer: StructureLayer, where: string): Omit<Parameter, "id" | "name"> | null => {
    const t = String(raw ?? "text").trim();
    const listMatch = /^list:(.+)$/i.exec(t);
    if (listMatch) {
      const item = typeOf(listMatch[1]!, layer, where);
      return item ? { dataType: "list", item } : null;
    }
    if (BASIC.has(t)) return { dataType: t as DataTypeId };
    const struct = (layer === "repository" ? repoStructures : logicStructures).get(t);
    if (struct) return { dataType: "structure", refStructureId: struct.id };
    const ent = entities.get(t);
    if (ent) return { dataType: "identifier", refEntityId: ent.id };
    problems.push(`${where}: unknown type "${raw}".`);
    return null;
  };

  const param = (f: BackendFieldSpec, layer: StructureLayer, where: string): Parameter | null => {
    const t = typeOf(f.type, layer, where);
    return t ? { id: createId(), name: identifier(f.name), ...t } : null;
  };
  const params = (fields: BackendFieldSpec[] | undefined, layer: StructureLayer, where: string): Parameter[] =>
    uniq(fields ?? [], (f) => identifier(f.name)).flatMap((f) => {
      const p = param(f, layer, `${where}.${f.name}`);
      return p ? [p] : [];
    });

  // 4. Structures (register names first so nested structures resolve)
  for (const s of rawInput.structures ?? []) {
    if (!s?.name) continue;
    const layer: StructureLayer = s.layer === "repository" ? "repository" : "logic";
    const map = layer === "repository" ? repoStructures : logicStructures;
    const scope = layer === "repository" ? "repository-structures" : "logic-structures";
    const before = map.get(s.name);
    const folderId = resolveFolder(scope, s.folder) ?? before?.folderId;
    map.put({
      ...(buildElement("structure", identifier(s.name)) as StructureElement),
      ...(before ? { id: before.id } : {}),
      ...(folderId ? { folderId } : {}),
      layer,
      attributes: [],
    });
  }
  for (const s of rawInput.structures ?? []) {
    if (!s?.name) continue;
    const layer: StructureLayer = s.layer === "repository" ? "repository" : "logic";
    const map = layer === "repository" ? repoStructures : logicStructures;
    const st = map.get(s.name)!;
    const attrs = params(s.fields, layer, `structure ${s.name}`);
    keep(map.put({ ...st, attributes: attrs }));
  }

  // 5. Register Repository Actions & Server Actions first so cross-calls resolve
  for (const a of rawInput.repositoryActions ?? []) {
    if (!a?.name) continue;
    const before = repoActions.get(a.name);
    const folderId = resolveFolder("repository-actions", a.folder) ?? before?.folderId;
    repoActions.put({
      ...(buildElement("repositoryAction", identifier(a.name)) as RepositoryActionElement),
      ...(before ? { id: before.id } : {}),
      ...(folderId ? { folderId } : {}),
    });
  }
  for (const a of rawInput.serverActions ?? []) {
    if (!a?.name) continue;
    const before = serverActions.get(a.name);
    const folderId = resolveFolder("server-actions", a.folder) ?? before?.folderId;
    serverActions.put({
      ...(buildElement("serverAction", identifier(a.name)) as ServerActionElement),
      ...(before ? { id: before.id } : {}),
      ...(folderId ? { folderId } : {}),
    });
  }

  const compileActionFlow = <T extends FlowElement>(
    spec: BackendActionSpec,
    base: T,
    layer: StructureLayer,
  ): T => {
    const where = `${base.kind} ${spec.name}`;
    const inputs = params(spec.inputs, layer, where);
    const outputs = params(spec.outputs, layer, where);
    const locals = params(spec.locals, layer, where);
    const allVars = [...locals, ...outputs, ...inputs];

    const exNodeIds = new Set(base.nodes.filter((n) => n.type === "exceptionHandler").map((n) => n.id));
    let flow: T = { ...base, inputs, outputs, locals, edges: base.edges.filter((e) => exNodeIds.has(e.from)) };
    const startNode = flow.nodes.find((n) => n.type === "start")!;
    const endNode = flow.nodes.find((n) => n.type === "end");
    let stepDepth = 0;

    type Tail = { id: string; port: string };
    const connectTails = (tails: Tail[], targetId: string) => {
      for (const t of tails) flow = connect(flow, t.id, t.port, targetId) as T;
    };

    const compileLeaf = (step: BackendStepSpec, idx: number): { type: NodeType; patch: NodePatch }[] => {
      const at = `${where} step ${idx + 1}`;
      if ("assign" in step) {
        const assignments = step.assign.flatMap((as) => {
          const val = String(as.value ?? "").trim();
          if (!val) {
            problems.push(`${at}: assign "${as.to}" has no value.`);
            problems.push(`${at}: unsupported step ${JSON.stringify(step)}.`);
      return [];
          }
          const [head, ...rest] = String(as.to ?? "").split(".");
          const target = allVars.find((v) => nameKey(v.name) === nameKey(head));
          if (!target) {
            problems.push(`${at}: assign target "${as.to}" is not an input, output, or local.`);
            problems.push(`${at}: unsupported step ${JSON.stringify(step)}.`);
      return [];
          }
          return [{ id: createId(), variableId: target.id, ...(rest.length ? { field: rest.join(".") } : {}), value: val }];
        });
        return assignments.length ? [{ type: "assign" as const, patch: { assignments } }] : [];
      }
      if ("checkRole" in step) {
        const r = roles.get(step.checkRole);
        if (!r) {
          problems.push(`${at}: role "${step.checkRole}" does not exist.`);
          problems.push(`${at}: unsupported step ${JSON.stringify(step)}.`);
      return [];
        }
        return [{ type: "checkRole" as const, patch: { props: { roleId: r.id } } }];
      }
      if ("entityAction" in step) {
        const ent = entities.get(step.entityAction.entity);
        if (!ent) {
          problems.push(`${at}: entity "${step.entityAction.entity}" does not exist.`);
          problems.push(`${at}: unsupported step ${JSON.stringify(step)}.`);
      return [];
        }
        const act = step.entityAction.action;
        if (!entityActions(ent).includes(act)) {
          problems.push(`${at}: entity "${ent.name}" does not support "${act}".`);
          problems.push(`${at}: unsupported step ${JSON.stringify(step)}.`);
      return [];
        }
        return [{ type: "entityAction" as const, patch: { props: { entityId: ent.id, action: act } } }];
      }
      if ("runRepositoryAction" in step) {
        const target = repoActions.get(step.runRepositoryAction);
        if (!target) {
          problems.push(`${at}: repositoryAction "${step.runRepositoryAction}" does not exist.`);
          problems.push(`${at}: unsupported step ${JSON.stringify(step)}.`);
      return [];
        }
        return [{ type: "runRepositoryAction" as const, patch: { props: { actionId: target.id } } }];
      }
      if ("runServerAction" in step) {
        const target = serverActions.get(step.runServerAction);
        if (!target) {
          problems.push(`${at}: serverAction "${step.runServerAction}" does not exist.`);
          problems.push(`${at}: unsupported step ${JSON.stringify(step)}.`);
      return [];
        }
        return [{ type: "runServerAction" as const, patch: { props: { actionId: target.id } } }];
      }
      if ("raiseException" in step) {
        const status = step.raiseException.status ?? 400;
        return [
          {
            type: "raiseException" as const,
            patch: {
              props: {
                status: String(status),
                message: step.raiseException.message || '"Request failed."',
                ...(status === 401 ? { challenge: "Bearer" } : {}),
              },
            },
          },
        ];
      }
      problems.push(`${at}: unsupported step ${JSON.stringify(step)}.`);
      return [];
    };

    const appendSteps = (steps: readonly BackendStepSpec[], incoming: Tail[], xOffset: number): Tail[] => {
      let tails = incoming;
      steps.forEach((step, idx) => {
        if ("if" in step) {
          if (!String(step.if ?? "").trim()) {
            problems.push(`${where} step ${idx + 1}: if step has no condition.`);
            return;
          }
          const y = 130 + stepDepth++ * 110;
          flow = addNode(flow, "if", xOffset, y) as T;
          const ifId = (flow.nodes[flow.nodes.length - 1] as FlowNode).id;
          flow = patchNode(flow, ifId, { props: { condition: step.if } }) as T;
          connectTails(tails, ifId);
          const thenTails = appendSteps(step.then ?? [], [{ id: ifId, port: "true" }], xOffset - 160);
          const elseTails = step.else?.length ? appendSteps(step.else, [{ id: ifId, port: "false" }], xOffset + 160) : [{ id: ifId, port: "false" }];
          tails = [...thenTails, ...elseTails];
          return;
        }
        for (const leaf of compileLeaf(step, idx)) {
          const y = 130 + stepDepth++ * 110;
          flow = addNode(flow, leaf.type, xOffset, y) as T;
          const id = (flow.nodes[flow.nodes.length - 1] as FlowNode).id;
          flow = patchNode(flow, id, leaf.patch) as T;
          connectTails(tails, id);
          if (leaf.type === "checkRole") {
            flow = addNode(flow, "raiseException", xOffset - 160, y + 60) as T;
            const denyId = (flow.nodes[flow.nodes.length - 1] as FlowNode).id;
            flow = patchNode(flow, denyId, {
              props: { status: "403", message: '"Forbidden."' },
            }) as T;
            flow = connect(flow, id, "denied", denyId) as T;
            tails = [{ id, port: "granted" }];
          } else if (leaf.type === "raiseException") {
            tails = [];
          } else {
            tails = [{ id, port: "out" }];
          }
        }
      });
      return tails;
    };

    const finalTails = appendSteps(spec.steps ?? [], [{ id: startNode.id, port: "out" }], 200);
    if (endNode) {
      connectTails(finalTails, endNode.id);
      flow = {
        ...flow,
        nodes: flow.nodes.map((n) => (n.id === endNode.id ? { ...n, y: 130 + stepDepth * 110 } : n)),
      };
    }
    return autoLayoutFlow(flow);
  };

  for (const a of rawInput.repositoryActions ?? []) {
    if (!a?.name) continue;
    const base = repoActions.get(a.name)!;
    keep(repoActions.put(compileActionFlow(a, base, "repository")));
  }
  for (const a of rawInput.serverActions ?? []) {
    if (!a?.name) continue;
    const base = serverActions.get(a.name)!;
    keep(serverActions.put(compileActionFlow(a, base, "logic")));
  }

  // 6. Exposed Services
  for (const svc of rawInput.exposedServices ?? []) {
    if (!svc?.name) continue;
    const before = exposedServices.get(svc.name);
    const auth: ServiceAuth = { ...defaultAuth() };
    if (svc.auth) {
      if (!SERVICE_AUTH_TYPES.has(svc.auth.type)) {
        problems.push(`exposedService ${svc.name}: invalid auth type "${svc.auth.type}".`);
        continue;
      }
      auth.type = svc.auth.type;
      if (svc.auth.keyName) auth.keyName = svc.auth.keyName;
      if (svc.auth.secretEnv) {
        const env = envs.get(svc.auth.secretEnv);
        if (env) {
          if (svc.auth.type === "jwt") auth.secrets = { signingSecret: env.id };
          else if (svc.auth.type === "apiKey" || svc.auth.type === "cookie") auth.secrets = { key: env.id };
          else if (svc.auth.type === "bearer") auth.secrets = { token: env.id };
        } else {
          problems.push(`exposedService ${svc.name}: secretEnv "${svc.auth.secretEnv}" is not an environment variable.`);
        }
      }
      if (svc.auth.authAction) {
        const act = serverActions.get(svc.auth.authAction);
        if (act) auth.authActionId = act.id;
        else problems.push(`exposedService ${svc.name}: authAction "${svc.auth.authAction}" is not a serverAction.`);
      }
    }
    const operations: ServiceOperation[] = [];
    for (const op of svc.operations ?? []) {
      const act = serverActions.get(op.action);
      if (!act) {
        problems.push(`exposedService ${svc.name}.${op.name}: action "${op.action}" is not a serverAction.`);
        continue;
      }
      if (!HTTP_METHODS.has(op.method)) {
        problems.push(`exposedService ${svc.name}.${op.name}: invalid HTTP method "${op.method}".`);
        continue;
      }
      operations.push({
        id: createId(),
        name: identifier(op.name),
        httpMethod: op.method,
        route: op.route.startsWith("/") ? op.route : `/${op.route}`,
        actionId: act.id,
        ...(op.allowAnonymous ? { allowAnonymous: true } : {}),
      });
    }
    keep(
      exposedServices.put({
        ...(buildElement("exposedService", identifier(svc.name)) as ExposedServiceElement),
        ...(before ? { id: before.id, folderId: before.folderId } : {}),
        protocol: "rest",
        auth,
        address: svc.address.startsWith("/") ? svc.address : `/${svc.address}`,
        operations,
      }),
    );
  }

  // 7. Timers
  for (const t of rawInput.timers ?? []) {
    if (!t?.name) continue;
    const before = timers.get(t.name);
    const act = serverActions.get(t.action);
    if (!act) {
      problems.push(`timer ${t.name}: action "${t.action}" is not a serverAction.`);
    }
    keep(
      timers.put({
        ...(buildElement("timer", identifier(t.name)) as TimerElement),
        ...(before ? { id: before.id, folderId: before.folderId } : {}),
        actionId: act?.id ?? "",
        schedule: t.schedule ?? "daily",
        time: t.time ?? "03:00",
        cron: t.cron ?? "",
      }),
    );
  }

  const replaced = new Set(made.map((e) => `${e.kind}:${nameKey(e.name)}:${e.kind === "structure" ? e.layer : ""}`));
  const rest = pool.filter(
    (e) => !replaced.has(`${e.kind}:${nameKey(e.name)}:${e.kind === "structure" ? e.layer : ""}`),
  );
  return { elements: [...rest, ...made], folders: nextFolders, problems };
}
