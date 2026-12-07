import { asText, evaluate, type Scope } from "./expression";
import { traceHttp, type FlowSpan } from "./flow-telemetry";
import type { ExternalServiceElement, FlowElement, FlowNode, ServiceOperation, ServiceProtocol, VariableElement } from "./model";
import type { Project } from "./project";
import { authLabel, protocolOf, sendsBody } from "./services";
import { backendUrlEnvName, runtimeProxyUrl } from "./service-env";
import { operationTarget } from "./service-imports";
import {
  amqpSimulated, fetchUpstream, httpExchange, mcpExchange, mqttExchange, readUpstreamBody,
  RunError, streamExchange, UpstreamError, websocketExchange, type Outgoing, type Wire,
} from "./transports";
import { isPlainObject, type RunLevel, type RunOptions } from "./run-types";

export interface ServiceCallDeps {
  project: Project;
  options: RunOptions;
  doFetch: typeof fetch;
  emit: (level: RunLevel, text: string, depth: number, detail?: string) => void;
  secretOf: (service: ExternalServiceElement, slot: keyof ExternalServiceElement["auth"]["secrets"]) => string;
}

export async function executeServiceCall(
  deps: ServiceCallDeps,
  service: ExternalServiceElement,
  operation: ServiceOperation,
  scope: Scope,
  depth: number,
  span?: FlowSpan,
): Promise<{ status: number; body: string }> {
  const { project, options, doFetch, emit, secretOf } = deps;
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
    fetch: span ? traceHttp(doFetch, span, options.signal) : doFetch,
    webSocket: options.webSocket ?? (typeof WebSocket === "undefined" ? undefined : WebSocket),
    signal: options.signal,
  };

  let route = operation.route;
  const query = new URLSearchParams();
  const headers: Record<string, string> = { Accept: "application/json" };
  const hidden: string[] = [];
  const cookies: string[] = [];
  const environmentValue = (id: string, what: string): string => {
    const found = project.elements.find((element) => element.id === id) as VariableElement | undefined;
    if (!found) throw new RunError(`${service.name} has no Environment variable for ${what}.`);
    return found.value;
  };
  // What goes with every call, then what this operation adds. A value read from an Environment variable stays out of the log.
  for (const entry of service.headers) {
    headers[entry.name.trim()] = entry.fromEnvironment ? environmentValue(entry.value, `the ${entry.name} header`) : entry.value;
    if (entry.fromEnvironment) hidden.push(entry.name.trim());
  }
  for (const entry of service.cookies) cookies.push(`${entry.name.trim()}=${encodeURIComponent(entry.fromEnvironment ? environmentValue(entry.value, `the ${entry.name} cookie`) : entry.value)}`);
  for (const param of operation.params ?? []) {
    const expression = param.value ?? "";
    if (expression.trim() === "") continue;
    const value = asText(evaluate(expression, scope));
    if (param.in === "path") route = route.split(`{${param.name}}`).join(encodeURIComponent(value));
    else if (param.in === "query") query.set(param.name, value);
    else if (param.in === "cookie") cookies.push(`${param.name}=${encodeURIComponent(value)}`);
    else headers[param.name] = value;
  }

  const auth = service.auth;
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
  } else if (auth.type === "cookie") {
    cookies.push(`${auth.keyName}=${encodeURIComponent(secretOf(service, "cookie"))}`);
  } else if (auth.type === "oauth2") {
    if (!/^https:\/\//i.test(auth.tokenUrl.trim())) throw new RunError("The token URL must start with https://, since the client secret goes to it.");
    const form = new URLSearchParams({ grant_type: "client_credentials", client_id: secretOf(service, "clientId"), client_secret: secretOf(service, "clientSecret") });
    if (auth.scope.trim()) form.set("scope", auth.scope.trim());
    emit("http", `POST ${auth.tokenUrl} (get a token)`, depth);
    const tokenResponse = await fetchUpstream(wire, auth.tokenUrl, { method: "POST", headers: { "Content-Type": "application/x-www-form-urlencoded" }, body: form });
    if (!tokenResponse.ok) throw new UpstreamError(`The token URL returned HTTP ${tokenResponse.status}.`, tokenResponse.status, true);
    const text = await readUpstreamBody(wire, tokenResponse);
    let token: { access_token?: unknown } | null = null;
    try {
      token = JSON.parse(text);
    } catch {
      // An unreadable token response is a bad response from the upstream.
    }
    if (typeof token?.access_token !== "string" || !token.access_token) {
      throw new UpstreamError(`The token URL answered ${tokenResponse.status} and gave no access token.`, 502);
    }
    headers.Authorization = `Bearer ${token.access_token}`;
    hidden.push("Authorization");
  }

  // A browser keeps the Cookie header to itself, so a call with cookies can only be tried against the backend.
  if (cookies.length > 0) throw new RunError("A browser cannot send cookies: it sets the Cookie header itself. This call needs the backend, which is not connected yet.");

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
    if (service.headers.length > 0) throw new RunError(`A browser cannot send headers over a WebSocket. Remove the ${service.headers[0].name} header to try it here.`);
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
}

export interface CallServiceOperationDeps {
  project: Project;
  projects: readonly Project[];
  options: RunOptions;
  depth: number;
  span?: FlowSpan;
  emit: (level: RunLevel, text: string, depth: number, detail?: string) => void;
  inputsFor: (node: FlowNode, callee: FlowElement) => Map<string, unknown>;
  takeOutputs: (node: FlowNode, callee: FlowElement, doneScope: ReadonlyMap<string, unknown>) => void;
  runAction: (current: FlowElement, depth: number, binding?: { inputs: ReadonlyMap<string, unknown> }, parentSpan?: FlowSpan) => Promise<{ scope: Map<string, unknown> }>;
}

export async function executeCallServiceOperation(deps: CallServiceOperationDeps, node: FlowNode): Promise<void> {
  const { project, projects, options, depth, span, emit, inputsFor, takeOutputs, runAction } = deps;
const found = operationTarget(project, projects, node.props.serviceId, node.props.operationId);
if (!found) throw new RunError(`${node.name} has no operation to call.`);
const verb = protocolOf(found.service.protocol).usesHttpMethod ? `${found.operation.httpMethod} ` : "";
const where = `${verb}${found.service.address}${found.operation.route}`;
if (found.own && found.action) {
  emit("info", `Calling ${found.service.name}.${found.operation.name} (${where})`, depth);
  const done = await runAction(found.action, depth + 1, { inputs: inputsFor(node, found.action) }, span);
  takeOutputs(node, found.action, done.scope);
} else if (options.liveBackend && !found.own) {
  const envVarName = backendUrlEnvName(found.source);
  const envVarEl = project.elements.find(
    (entry): entry is VariableElement => entry.kind === "siteProperty" && entry.name === envVarName,
  );
  const baseUrl = (envVarEl?.value?.trim() || runtimeProxyUrl(found.source.id)).replace(/\/+$/, "");
  const method = (protocolOf(found.service.protocol).usesHttpMethod ? found.operation.httpMethod : "POST").toUpperCase();
  const inputMap = found.action ? inputsFor(node, found.action) : new Map<string, unknown>();
  const firstInput = inputMap.size > 0 ? inputMap.values().next().value : undefined;
  const inputObj = isPlainObject(firstInput) ? firstInput : undefined;
  let resolvedRoute = found.operation.route.replace(/\{([^}]+)\}/g, (_m, key: string) => {
    if (inputObj) {
      for (const [k, v] of Object.entries(inputObj)) {
        if (k.toLowerCase() === key.toLowerCase() && v !== undefined && v !== null) {
          return encodeURIComponent(String(v));
        }
      }
    }
    return encodeURIComponent(key);
  });
  if (!resolvedRoute.startsWith("/")) resolvedRoute = "/" + resolvedRoute;
  const serviceAddr = found.service.address.startsWith("/") ? found.service.address.replace(/\/+$/, "") : "/" + found.service.address.replace(/\/+$/, "");
  const targetUrl = `${baseUrl}${serviceAddr}${resolvedRoute}`;
  emit("http", `${method} ${targetUrl}`, depth);

  const fetchFn = options.fetch ?? fetch;
  const hasBody = method !== "GET" && method !== "HEAD" && firstInput !== undefined;
  const res = await fetchFn(targetUrl, {
    method,
    credentials: "include",
    headers: hasBody ? { "Content-Type": "application/json" } : undefined,
    body: hasBody ? JSON.stringify(firstInput) : undefined,
    signal: options.signal,
  });
  const rawText = await res.text();
  let parsedBody: unknown = undefined;
  if (rawText.trim()) {
    try {
      parsedBody = JSON.parse(rawText);
    } catch {
      parsedBody = rawText;
    }
  }
  if (!res.ok) {
    const errObj = isPlainObject(parsedBody) ? parsedBody : undefined;
    if (res.status === 503 && errObj?.error === "runtime_stopped") {
      throw new RunError(`Server "${found.source.name}" sedang mati. Nyalakan server di 1-Click Publish -> Start Server.`);
    }
    const errMsg =
      (typeof errObj?.detail === "string" && errObj.detail) ||
      (typeof errObj?.message === "string" && errObj.message) ||
      (typeof errObj?.title === "string" && errObj.title) ||
      `HTTP ${res.status}`;
    throw new RunError(errMsg);
  }
  if (found.action) {
    const outScope = new Map<string, unknown>();
    for (const output of found.action.outputs) {
      outScope.set(output.name, parsedBody);
    }
    takeOutputs(node, found.action, outScope);
  }
} else {
  // The service belongs to another project, and nothing here runs it. The call is shown and the outputs keep their defaults.
  emit("info", `Would call ${found.service.name}.${found.operation.name} (${where}) of ${found.source.name}. That backend is not connected here, so the outputs keep their defaults.`, depth);
}
}
