import { asText, evaluate, truthy, type Scope } from "./expression";
import { isServiceNode } from "./flow";
import type { ExternalServiceElement, FlowElement, FlowNode, Parameter, ServiceOperation, ServiceProtocol, StructureElement, TypeRef, VariableElement } from "./model";
import type { Project } from "./project";
import { amqpSimulated, httpExchange, mcpExchange, mqttExchange, RunError, streamExchange, websocketExchange, type Outgoing, type Wire } from "./transports";
import { authLabel, protocolOf, sendsBody } from "./services";

/** What a run writes: a step through a node, a Log Message, an HTTP call, how it ended, or what went wrong. */
export type RunLevel = "step" | "log" | "http" | "info" | "error";

export interface RunLine {
  level: RunLevel;
  text: string;
  depth: number;
  /** More to read under the line, such as a request or response body. */
  detail?: string;
}

interface RunOptions {
  onLine: (line: RunLine) => void;
  /** For a service run on its own: the operation to call. The first one when left out. */
  operationId?: string;
  /** How calls are made. The browser's fetch unless a test gives its own. */
  fetch?: typeof fetch;
  /** The WebSocket for WebSocket and MQTT calls. The browser's unless a test gives its own. */
  webSocket?: typeof WebSocket;
  signal?: AbortSignal;
}

const MAX_STEPS = 2000;
const MAX_DEPTH = 8;

type Typed = TypeRef & { item?: TypeRef };

/** What a variable holds before anything is assigned: empty text, zero, False, an empty list, a structure of those. */
export function defaultOf(type: Typed, structures: readonly StructureElement[], depth = 0): unknown {
  switch (type.dataType) {
    case "integer":
    case "longInteger":
    case "decimal":
    case "currency":
      return 0;
    case "boolean":
      return false;
    case "list":
      return [];
    case "record":
      return {};
    case "structure": {
      const structure = structures.find((entry) => entry.id === type.refStructureId);
      if (!structure || depth > 6) return {};
      return Object.fromEntries(structure.attributes.map((field) => [field.name, defaultOf(field, structures, depth + 1)]));
    }
    default:
      return "";
  }
}

/** Reads JSON into the shape a structure has: fields it names are filled, the rest start empty, extra keys are left out. */
export function fromJson(value: unknown, type: Typed, structures: readonly StructureElement[], depth = 0): unknown {
  switch (type.dataType) {
    case "integer":
    case "longInteger":
    case "decimal":
    case "currency": {
      const n = typeof value === "number" ? value : typeof value === "string" && value.trim() !== "" ? Number(value) : 0;
      if (Number.isNaN(n)) return 0;
      return type.dataType === "integer" || type.dataType === "longInteger" ? Math.trunc(n) : n;
    }
    case "boolean":
      return value === true || (typeof value === "string" && value.toLowerCase() === "true");
    case "list":
      return Array.isArray(value) ? value.map((entry) => fromJson(entry, type.item ?? { dataType: "text" }, structures, depth + 1)) : [];
    case "structure": {
      const structure = structures.find((entry) => entry.id === type.refStructureId);
      if (!structure || depth > 6) return value ?? {};
      const source = typeof value === "object" && value !== null && !Array.isArray(value) ? (value as Record<string, unknown>) : {};
      return Object.fromEntries(
        structure.attributes.map((field) => {
          const key = Object.keys(source).find((entry) => entry === field.name) ?? Object.keys(source).find((entry) => entry.toLowerCase() === field.name.toLowerCase());
          return [field.name, key === undefined ? defaultOf(field, structures, depth + 1) : fromJson(source[key], field, structures, depth + 1)];
        }),
      );
    }
    case "record":
      return typeof value === "object" && value !== null ? value : {};
    default:
      return value === undefined || value === null ? "" : typeof value === "object" ? JSON.stringify(value) : String(value);
  }
}

/** Sets data.year inside an object, making the objects on the way when they are not there. */
function setField(target: Record<string, unknown>, path: string, value: unknown): void {
  const parts = path.split(".").filter(Boolean);
  if (parts.length === 0) throw new RunError("A field needs a name.");
  let at: Record<string, unknown> = target;
  for (const part of parts.slice(0, -1)) {
    const key = Object.keys(at).find((entry) => entry === part) ?? Object.keys(at).find((entry) => entry.toLowerCase() === part.toLowerCase()) ?? part;
    const inner = at[key];
    if (typeof inner !== "object" || inner === null || Array.isArray(inner)) at[key] = {};
    at = at[key] as Record<string, unknown>;
  }
  const last = parts[parts.length - 1];
  const key = Object.keys(at).find((entry) => entry === last) ?? Object.keys(at).find((entry) => entry.toLowerCase() === last.toLowerCase()) ?? last;
  at[key] = value;
}

/**
 * Runs a flow from Start to End, the way the published backend would, and says what happens on the way.
 * REST and HTTP Stream calls are made for real from the browser; nothing here reaches a database. Resolves
 * true when the flow reaches an End.
 */
export async function runFlow(project: Project, action: FlowElement, options: RunOptions): Promise<boolean> {
  const structures = project.elements.filter((element): element is StructureElement => element.kind === "structure");
  const emit = (level: RunLevel, text: string, depth: number, detail?: string) => options.onLine({ level, text, depth, ...(detail ? { detail } : {}) });
  const doFetch = options.fetch ?? ((...args: Parameters<typeof fetch>) => globalThis.fetch(...args));
  let steps = 0;

  const secretOf = (service: ExternalServiceElement, slot: keyof ExternalServiceElement["auth"]["secrets"]): string => {
    const found = project.elements.find((element) => element.id === service.auth.secrets[slot]) as VariableElement | undefined;
    if (!found) throw new RunError(`${service.name} has no Environment variable for its ${slot}.`);
    return found.value;
  };

  /**
   * One call to an operation of a service we call, with its sign-in. What the operation's route, body and parameters
   * mean depends on the protocol, and how the call travels does too, so the rest is left to the protocol's transport.
   */
  const call = async (service: ExternalServiceElement, operation: ServiceOperation, scope: Scope, depth: number): Promise<{ status: number; body: string }> => {
    const def = protocolOf(service.protocol);
    if (service.tls.mode === "mtls") throw new RunError("Mutual TLS needs the backend: a browser cannot present a client certificate from here.");
    // Every service uses TLS, and a run does not wait for the checks, so what it sends is never sent in the clear.
    const secure = { rest: "https://", httpStream: "https://", mcp: "https://", websocket: "wss://" } as Partial<Record<ServiceProtocol, string>>;
    const scheme = secure[service.protocol];
    if (scheme && !service.address.toLowerCase().startsWith(scheme)) {
      throw new RunError(`${service.name} must start with ${scheme}. ${def.label} is only called over a secure connection.`);
    }
    const wire: Wire = {
      emit: (level, text, detail) => emit(level, text, depth, detail),
      fetch: doFetch,
      webSocket: options.webSocket ?? (typeof WebSocket === "undefined" ? undefined : WebSocket),
      signal: options.signal,
    };

    let route = operation.route;
    const query = new URLSearchParams();
    const headers: Record<string, string> = { Accept: "application/json" };
    for (const param of operation.params ?? []) {
      const expression = param.value ?? "";
      if (expression.trim() === "") continue;
      const value = asText(evaluate(expression, scope));
      if (param.in === "path") route = route.split(`{${param.name}}`).join(encodeURIComponent(value));
      else if (param.in === "query") query.set(param.name, value);
      else headers[param.name] = value;
    }

    const auth = service.auth;
    const hidden: string[] = [];
    let credentials: { username: string; password: string } | undefined;
    if (auth.type === "basic") {
      const username = secretOf(service, "username");
      const password = secretOf(service, "password");
      credentials = { username, password };
      headers.Authorization = `Basic ${btoa(`${username}:${password}`)}`;
      hidden.push("Authorization");
    } else if (auth.type === "bearer") {
      headers.Authorization = `Bearer ${secretOf(service, "token")}`;
      hidden.push("Authorization");
    } else if (auth.type === "apiKey") {
      if (auth.keyIn === "query") query.set(auth.keyName, secretOf(service, "key"));
      else headers[auth.keyName] = secretOf(service, "key");
      hidden.push(auth.keyName);
    } else if (auth.type === "oauth2") {
      if (!/^https:\/\//i.test(auth.tokenUrl.trim())) throw new RunError("The token URL must start with https://, since the client secret goes to it.");
      const form = new URLSearchParams({ grant_type: "client_credentials", client_id: secretOf(service, "clientId"), client_secret: secretOf(service, "clientSecret") });
      if (auth.scope.trim()) form.set("scope", auth.scope.trim());
      emit("http", `POST ${auth.tokenUrl} (get a token)`, depth);
      const tokenResponse = await doFetch(auth.tokenUrl, { method: "POST", headers: { "Content-Type": "application/x-www-form-urlencoded" }, body: form, signal: options.signal });
      const token = (await tokenResponse.json().catch(() => ({}))) as { access_token?: string };
      if (!tokenResponse.ok || !token.access_token) throw new RunError(`The token URL answered ${tokenResponse.status} and gave no access token.`);
      headers.Authorization = `Bearer ${token.access_token}`;
      hidden.push("Authorization");
    }

    const body = sendsBody(service.protocol, operation) && (operation.body ?? "").trim() !== "" ? asText(evaluate(operation.body ?? "", scope)) : undefined;
    const withQuery = (address: string) => {
      const url = new URL(address);
      for (const [key, value] of query) url.searchParams.set(key, value);
      const shown = new URL(url);
      if (auth.type === "apiKey" && auth.keyIn === "query") shown.searchParams.set(auth.keyName, "••••");
      return { url: url.toString(), shown: shown.toString() };
    };
    const outgoing = (method: string, address: string, extra: Record<string, string> = {}): Outgoing => {
      const where = withQuery(address);
      return { method, ...where, headers: { ...headers, ...extra, ...(body ? { "Content-Type": "application/json" } : {}) }, ...(body ? { body } : {}), hidden };
    };
    // A browser cannot put headers on a WebSocket, so only what travels in the address (a key in the query) can sign in.
    const needsHeaders = () => {
      if (auth.type !== "none" && !(auth.type === "apiKey" && auth.keyIn === "query")) {
        throw new RunError(`A browser cannot send ${authLabel(auth.type, service.protocol)} over a WebSocket, because it cannot set headers there. Use an API key sent in the query instead.`);
      }
    };
    const httpAddress = (path: string) => service.address.replace(/\/+$/, "") + path;

    switch (service.protocol) {
      case "rest":
        return httpExchange(wire, outgoing(def.usesHttpMethod ? operation.httpMethod : "POST", httpAddress(route)));
      case "httpStream":
        return streamExchange(wire, outgoing(def.usesHttpMethod ? operation.httpMethod : "GET", httpAddress(route)));
      case "mcp":
        return mcpExchange(wire, outgoing("POST", httpAddress("")), operation.name);
      case "grpc": {
        // A browser cannot speak gRPC itself, but it can speak Connect, which carries the same calls as JSON over HTTP.
        if (route.trim() === "") throw new RunError(`${operation.name} needs the method to call, such as connectrpc.eliza.v1.ElizaService/Say.`);
        const call = outgoing("POST", `https://${service.address}/${route.replace(/^\/+/, "")}`, { "Connect-Protocol-Version": "1", "Content-Type": "application/json" });
        return httpExchange(wire, { ...call, body: call.body ?? "{}" });
      }
      case "websocket": {
        needsHeaders();
        const where = withQuery(service.address);
        // With no body, the message is its type, such as "ping".
        return websocketExchange(wire, where.url, where.shown, body ?? route);
      }
      case "mqtt": {
        if (auth.type !== "none" && auth.type !== "basic") needsHeaders();
        if (!/^wss:\/\//.test(service.address)) throw new RunError("A browser reaches an MQTT broker over a WebSocket. Use an address like wss://broker.emqx.io:8084/mqtt.");
        const where = withQuery(service.address);
        return mqttExchange(wire, where.url, where.shown, route, body ?? "", credentials);
      }
      case "amqp":
        return amqpSimulated(wire, service.address, route, body ?? "");
    }
  };

  /** What a flow was asked to do by what runs it: the values its inputs were given and, for a service, which operation to call. */
  interface Binding {
    operationId?: string;
    inputs: ReadonlyMap<string, unknown>;
    /** For a service: whether a failed call lets the flow go on, so what follows can look at the status. */
    keepGoing?: boolean;
  }

  /** Runs one action in its own scope. Returns once it reaches an End, with what it ended with. */
  const runAction = async (current: FlowElement, depth: number, binding?: Binding): Promise<{ scope: Map<string, unknown>; last?: { status: number; body: string } }> => {
    if (depth > MAX_DEPTH) throw new RunError("Actions run each other too deeply.");
    let last: { status: number; body: string } | undefined;
    const scope = new Map<string, unknown>();
    for (const element of project.elements) {
      if (element.kind === "siteProperty") scope.set(element.name, (element as VariableElement).value);
      if (element.kind === "serverVariable") scope.set(element.name, defaultOf(element as VariableElement, structures));
    }
    const params: Parameter[] = [...current.inputs, ...current.outputs, ...current.locals];
    for (const parameter of params) scope.set(parameter.name, defaultOf(parameter, structures));
    for (const [name, value] of binding?.inputs ?? []) scope.set(name, value);
    /** The values a node hands to what it runs: what its Inputs say, by the name of the input. */
    const inputsFor = (node: FlowNode, callee: FlowElement): Map<string, unknown> => {
      const given = new Map<string, unknown>();
      for (const input of callee.inputs) {
        const expression = node.props[`in:${input.id}`] ?? "";
        if (expression.trim() !== "") given.set(input.name, withContext(node, () => evaluate(expression, scope)));
      }
      return given;
    };
    /** What a node takes back from what it ran: each output goes to the variable its Outputs name. */
    const takeOutputs = (node: FlowNode, callee: FlowElement, from: ReadonlyMap<string, unknown>) => {
      for (const output of callee.outputs) {
        const variable = params.find((entry) => entry.id === node.props[`out:${output.id}`]);
        if (variable) scope.set(variable.name, from.get(output.name));
      }
    };
    const byId = new Map(current.nodes.map((node) => [node.id, node]));
    const target = (node: FlowNode, port: string) => current.edges.find((edge) => edge.from === node.id && edge.port === port)?.to;
    const evalText = (node: FlowNode, key: string) => asText(evaluate(node.props[key] ?? "", scope));
    const withContext = <T,>(node: FlowNode, run: () => T): T => {
      try {
        return run();
      } catch (error) {
        if (error instanceof RunError) throw error;
        throw new RunError(`${node.name}: ${error instanceof Error ? error.message : String(error)}`);
      }
    };

    /** Follows the flow from a node. "back" means it came round to `stopAt` (the loop it is inside). */
    const runFrom = async (startId: string | undefined, stopAt?: string): Promise<"end" | "back" | "open"> => {
      let at = startId;
      while (at) {
        if (at === stopAt) return "back";
        const node = byId.get(at);
        if (!node) return "open";
        if (++steps > MAX_STEPS) throw new RunError("The flow ran more than 2000 steps, so it was stopped. Is there a loop that never ends?");
        if (options.signal?.aborted) throw new RunError("Stopped.");
        emit("step", `${node.name}`, depth);
        let next: string | undefined;

        switch (node.type) {
          case "start":
          case "comment":
            next = target(node, "out");
            break;
          case "end":
            return "end";
          case "if": {
            const holds = withContext(node, () => truthy(evaluate(node.props.condition ?? "", scope)));
            emit("info", `${node.name} is ${holds ? "True" : "False"}`, depth);
            next = target(node, holds ? "true" : "false");
            break;
          }
          case "forEach": {
            const list = withContext(node, () => evaluate(node.props.source ?? "", scope));
            if (!Array.isArray(list)) throw new RunError(`${node.name}: the record list is not a list.`);
            for (let index = 0; index < list.length; index += 1) {
              scope.set(node.name, { Current: list[index], Index: index });
              const result = await runFrom(target(node, "each"), node.id);
              if (result === "end") return "end";
            }
            next = target(node, "done");
            break;
          }
          case "assign":
            for (const assignment of node.assignments) {
              const variable = params.find((entry) => entry.id === assignment.variableId) ?? project.elements.find((entry) => entry.id === assignment.variableId);
              if (!variable) throw new RunError(`${node.name}: an assignment has no variable.`);
              const value = withContext(node, () => evaluate(assignment.value, scope));
              const field = assignment.field?.trim();
              if (!field) {
                scope.set(variable.name, value);
              } else {
                // Only the part named is set, inside a copy, so what the variable held before is not shared.
                const copy = structuredClone(scope.get(variable.name) ?? {}) as Record<string, unknown>;
                withContext(node, () => setField(copy, field, value));
                scope.set(variable.name, copy);
              }
            }
            next = target(node, "out");
            break;
          case "log": {
            emit("log", withContext(node, () => evalText(node, "message")), depth);
            next = target(node, "out");
            break;
          }
          case "jsonSerialize": {
            const variable = params.find((entry) => entry.id === node.props.data);
            if (!variable) throw new RunError(`${node.name} has no variable to turn into JSON.`);
            scope.set(`${node.name}.JSON`, JSON.stringify(scope.get(variable.name)));
            emit("info", `${variable.name} to JSON`, depth, JSON.stringify(scope.get(variable.name), null, 2));
            next = target(node, "out");
            break;
          }
          case "jsonDeserialize": {
            const variable = params.find((entry) => entry.id === node.props.target);
            if (!variable) throw new RunError(`${node.name} has no variable to put the data in.`);
            const source = withContext(node, () => evalText(node, "json"));
            let parsed: unknown;
            try {
              parsed = JSON.parse(source);
            } catch {
              throw new RunError(`${node.name}: the text is not valid JSON.`);
            }
            scope.set(variable.name, fromJson(parsed, variable, structures));
            emit("info", `JSON to ${variable.name}`, depth, JSON.stringify(scope.get(variable.name), null, 2));
            next = target(node, "out");
            break;
          }
          case "callExternalService": {
            const service = project.elements.find((entry) => entry.id === node.props.serviceId);
            if (service?.kind !== "externalService") throw new RunError(`${node.name} has no service to call.`);
            const operation = service.operations.find((entry) => entry.id === node.props.operationId);
            if (!operation) throw new RunError(`${node.name} has no operation to call.`);
            const inputs = inputsFor(node, service);
            emit("info", `Running ${service.name}.${operation.name}`, depth);
            const done = await runAction(service, depth + 1, { operationId: operation.id, inputs, keepGoing: node.props.keepGoing === "true" });
            if (!done.last) throw new RunError(`${service.name} never made its call. Its flow needs the ${protocolOf(service.protocol).label} node between Start and End.`);
            takeOutputs(node, service, done.scope);
            scope.set(`${node.name}.Response`, done.last.body);
            scope.set(`${node.name}.Status`, done.last.status);
            next = target(node, "out");
            break;
          }
          case "runServerAction":
          case "runRepositoryAction": {
            const callee = project.elements.find((entry) => entry.id === node.props.actionId);
            if (callee?.kind !== "serverAction" && callee?.kind !== "repositoryAction") throw new RunError(`${node.name} has no action to run.`);
            emit("info", `Running ${callee.name}`, depth);
            const done = await runAction(callee, depth + 1, { inputs: inputsFor(node, callee) });
            takeOutputs(node, callee, done.scope);
            next = target(node, "out");
            break;
          }
          case "raiseException": {
            const exception = project.elements.find((entry) => entry.id === node.props.exceptionId);
            throw new RunError(`${exception?.name ?? "Exception"}: ${withContext(node, () => evalText(node, "message"))}`);
          }
          case "entityAction":
            throw new RunError(`${node.name}: a Table Action needs the backend and its database, which are not connected yet.`);
          default:
            if (isServiceNode(node)) {
              // The protocol node is where a service makes its call. Run on its own, a service has no caller to say which one.
              if (current.kind === "externalService" && binding) {
                const operation = current.operations.find((entry) => entry.id === binding.operationId);
                if (!operation) throw new RunError(`${current.name} has no such operation.`);
                last = await withContext(node, () => call(current, operation, scope, depth));
                scope.set(`${node.name}.Response`, last.body);
                scope.set(`${node.name}.Status`, last.status);
                // A failed call stops the flow, as an exception would, so nothing after it works on an answer that is not there.
                // The Call node can choose to go on and look at the status itself.
                if (last.status >= 400 && !binding.keepGoing) {
                  throw new RunError(`${current.name}.${operation.name} failed with ${last.status}. The flow stopped; set the Call node to keep going to handle it yourself.`);
                }
              } else {
                emit("info", `${node.name} makes no call here: run it from an action that calls ${current.name}.`, depth);
              }
              next = target(node, "out");
            } else {
              throw new RunError(`${node.name} cannot run here.`);
            }
        }
        at = next;
        if (!at && node.type !== "forEach") return "open";
      }
      return "open";
    };

    const start = current.nodes.find((node) => node.type === "start");
    const result = await runFrom(start?.id);
    if (result === "open") throw new RunError(`${current.name} stopped before an End: a node does not lead anywhere.`);
    if (current.outputs.length > 0) {
      emit("info", `${current.name} output`, depth, current.outputs.map((output) => `${output.name} = ${JSON.stringify(scope.get(output.name), null, 2)}`).join("\n"));
    }
    return { scope, last };
  };

  // Run on its own, a service runs just its own flow: the one operation chosen, with its inputs empty, as if an action
  // had called it with nothing. Run from an action that calls it, it runs as part of that action instead.
  let binding: Binding | undefined;
  if (action.kind === "externalService") {
    const operation = action.operations.find((entry) => entry.id === options.operationId) ?? action.operations[0];
    if (!operation) {
      emit("error", `${action.name} has no operations to run. Add one in its settings.`, 0);
      return false;
    }
    binding = { operationId: operation.id, inputs: new Map() };
  }

  const operationName = binding && action.kind === "externalService" ? `.${action.operations.find((entry) => entry.id === binding?.operationId)?.name}` : "";
  emit("info", `Running ${action.name}${operationName}`, 0);
  try {
    await runAction(action, 0, binding);
    emit("info", `${action.name} finished.`, 0);
    return true;
  } catch (error) {
    emit("error", error instanceof Error ? error.message : String(error), 0);
    return false;
  }
}
