import { TOKEN_NAME } from "./cookies";
import { createId, uniqueName } from "./ids";
import type { CertFile } from "./database-ssl";
import { validatePemContent } from "./database-ssl";
import type {
  CredentialSlot,
  FlowNode,
  Parameter,
  StructureElement,
  ExposedServiceElement,
  ExternalServiceElement,
  HttpMethod,
  KeyPlace,
  OperationParam,
  ParamLocation,
  ServiceAuth,
  ServiceAuthType,
  ServiceOperation,
  ServiceProtocol,
  ServiceTls,
  ServiceTlsMode,
  ServiceValue,
} from "./model";

export const HTTP_METHODS: readonly HttpMethod[] = ["GET", "POST", "PUT", "PATCH", "DELETE"];

/**
 * What each protocol needs. One registry holds the differences, so a new protocol is one new entry here
 * and the editor, the checks, and the nodes follow.
 */
interface ProtocolDef {
  id: ServiceProtocol;
  label: string;
  /**
   * Whether a project can expose it. A server can offer a service over HTTP in several ways, but MQTT and
   * AMQP go through a broker that someone else runs, so a project only publishes to or reads from one.
   */
  exposable: boolean;
  /** What the service's address is called, for a service we expose and for one we call. */
  addressLabel: { exposed: string; external: string };
  addressPlaceholder: { exposed: string; external: string };
  /**
   * What an operation's route is: a path that starts with "/", a name that must not be empty, or nothing
   * because the operation is named by its method or tool (gRPC, MCP).
   */
  routeKind: "path" | "name" | null;
  routeLabel: { exposed: string | null; external: string | null } | null;
  routePlaceholder: string;
  usesHttpMethod: boolean;
  /** How a call to it can prove who we are. Each protocol takes the schemes that exist for it. */
  auth: readonly ServiceAuthType[];
  /** Where an API key can go, and what that place is called. None when it cannot carry one. */
  keyPlaces: readonly { id: KeyPlace; label: string }[];
  /** What a header sent with every call is called ("Header", or "Metadata" for gRPC), or null when the protocol has none. */
  headerLabel: string | null;
  /** Whether a call can carry cookies. Only the protocols that travel over HTTP and keep a session in one. */
  cookies: boolean;
  /** Whether an operation has parameters in the path, query or headers. Only HTTP calls do. */
  usesParams: boolean;
  /** What the thing sent is called (body, arguments, message, payload), or null when nothing is sent. */
  requestLabel: string | null;
}

export const PROTOCOLS: readonly ProtocolDef[] = [
  {
    id: "rest",
    label: "REST",
    exposable: true,
    addressLabel: { exposed: "Base path", external: "Base URL" },
    addressPlaceholder: { exposed: "/api", external: "https://api.example.com" },
    routeKind: "path",
    routeLabel: { exposed: "Path", external: "Path" },
    routePlaceholder: "/invoices",
    usesHttpMethod: true,
    auth: ["none", "basic", "bearer", "apiKey", "cookie", "oauth2", "jwt", "action"],
    keyPlaces: [{ id: "header", label: "Header" }, { id: "query", label: "Query parameter" }],
    headerLabel: "Header",
    cookies: true,
    usesParams: true,
    requestLabel: "Body",
  },
  {
    id: "grpc",
    label: "gRPC",
    exposable: true,
    addressLabel: { exposed: "Service name", external: "Host and port" },
    addressPlaceholder: { exposed: "invoices.InvoiceService", external: "billing.internal:50051" },
    // A service we expose is named once, in its address, and each operation is a method of it. A service we call
    // needs the whole method as well, since a call goes to Service/Method on the host.
    routeKind: "name",
    routeLabel: { exposed: null, external: "Method" },
    routePlaceholder: "connectrpc.eliza.v1.ElizaService/Say",
    usesHttpMethod: false,
    auth: ["none", "bearer", "apiKey", "jwt", "action", "oauth2"],
    keyPlaces: [{ id: "header", label: "Metadata" }],
    headerLabel: "Metadata",
    cookies: false,
    usesParams: false,
    requestLabel: "Request message",
  },
  {
    id: "mcp",
    label: "MCP",
    exposable: true,
    addressLabel: { exposed: "Endpoint path", external: "Server URL" },
    addressPlaceholder: { exposed: "/mcp", external: "https://tools.example.com/mcp" },
    routeKind: null,
    routeLabel: null,
    routePlaceholder: "",
    usesHttpMethod: false,
    auth: ["none", "bearer", "apiKey", "jwt", "action", "oauth2"],
    keyPlaces: [{ id: "header", label: "Header" }],
    headerLabel: "Header",
    cookies: false,
    usesParams: false,
    requestLabel: "Arguments",
  },
  {
    id: "httpStream",
    label: "HTTP Stream",
    exposable: true,
    addressLabel: { exposed: "Base path", external: "Base URL" },
    addressPlaceholder: { exposed: "/stream", external: "https://stream.example.com" },
    routeKind: "path",
    routeLabel: { exposed: "Path", external: "Path" },
    routePlaceholder: "/events",
    usesHttpMethod: true,
    auth: ["none", "basic", "bearer", "apiKey", "cookie", "oauth2", "jwt", "action"],
    keyPlaces: [{ id: "header", label: "Header" }, { id: "query", label: "Query parameter" }],
    headerLabel: "Header",
    cookies: true,
    usesParams: true,
    requestLabel: "Body",
  },
  {
    id: "websocket",
    label: "WebSocket",
    exposable: true,
    addressLabel: { exposed: "Endpoint path", external: "WebSocket URL" },
    addressPlaceholder: { exposed: "/ws", external: "wss://live.example.com" },
    routeKind: "name",
    routeLabel: { exposed: "Message type", external: "Message type" },
    routePlaceholder: "invoice.created",
    usesHttpMethod: false,
    auth: ["none", "basic", "bearer", "apiKey", "cookie", "jwt", "action"],
    keyPlaces: [{ id: "header", label: "Header" }, { id: "query", label: "Query parameter" }],
    headerLabel: "Header",
    cookies: true,
    usesParams: false,
    requestLabel: "Message sent",
  },
  {
    id: "mqtt",
    label: "MQTT",
    exposable: false,
    addressLabel: { exposed: "Topic prefix", external: "Broker URL" },
    addressPlaceholder: { exposed: "invoices", external: "mqtt://broker.example.com:1883" },
    routeKind: "name",
    routeLabel: { exposed: "Topic", external: "Topic" },
    routePlaceholder: "invoices/created",
    usesHttpMethod: false,
    auth: ["none", "basic"],
    keyPlaces: [],
    headerLabel: null,
    cookies: false,
    usesParams: false,
    requestLabel: "Payload",
  },
  {
    id: "amqp",
    label: "AMQP",
    exposable: false,
    addressLabel: { exposed: "Exchange", external: "Broker URL" },
    addressPlaceholder: { exposed: "invoices", external: "amqp://broker.example.com:5672" },
    routeKind: "name",
    routeLabel: { exposed: "Queue", external: "Exchange or queue" },
    routePlaceholder: "invoice.created",
    usesHttpMethod: false,
    auth: ["none", "basic"],
    keyPlaces: [],
    headerLabel: null,
    cookies: false,
    usesParams: false,
    requestLabel: "Message",
  },
];

/** The protocols a service of this kind can use: every HTTP based one to expose, all of them to call. */
export function protocolsFor(exposed: boolean): ProtocolDef[] {
  return PROTOCOLS.filter((protocol) => !exposed || protocol.exposable);
}

export function protocolOf(id: ServiceProtocol): ProtocolDef {
  return PROTOCOLS.find((protocol) => protocol.id === id) ?? PROTOCOLS[0];
}

type Service = ExposedServiceElement | ExternalServiceElement;

const isExposed = (service: Service): service is ExposedServiceElement => service.kind === "exposedService";

/** What an address starts as when the protocol is chosen. Calling out always starts from a secure scheme. */
function defaultAddress(protocol: ServiceProtocol, exposed: boolean): string {
  if (exposed) return ({ rest: "/api", mcp: "/mcp", httpStream: "/stream", websocket: "/ws" } as Partial<Record<ServiceProtocol, string>>)[protocol] ?? "";
  return ({ rest: "https://", mcp: "https://", httpStream: "https://", websocket: "wss://", mqtt: "mqtts://", amqp: "amqps://" } as Partial<Record<ServiceProtocol, string>>)[protocol] ?? "";
}

export function changeProtocol<T extends Service>(service: T, protocol: ServiceProtocol): T {
  if (service.protocol === protocol) return service;
  const def = protocolOf(protocol);
  const before = protocolOf(service.protocol);
  const next = {
    ...service,
    protocol,
    address: defaultAddress(protocol, isExposed(service)),
    // Routes and methods mean different things per protocol, so they start over, and so do the
    // parameters and the structure that comes back when the new protocol has no place for them.
    operations: service.operations.map((operation) => ({
      ...operation,
      // A path stays a path and a name stays a name; between the two, what was written means nothing, so it starts over.
      route: def.routeKind === before.routeKind ? operation.route : def.routeKind === "path" ? "/" : "",
      httpMethod: "GET" as const,
      ...(operation.params ? { params: def.usesParams ? operation.params : [] } : {}),
      ...(def.requestLabel ? {} : { body: undefined }),
    })),
  };
  // A way of signing in that the new protocol does not have is dropped, not kept in a form it cannot use.
  const kept = !authTypesFor(protocol, isExposed(service)).includes(next.auth.type) ? { ...next, auth: defaultAuth() } : next;
  // An API key that cannot travel the way it did over the new protocol starts over, and so do headers and cookies it has no place for.
  const places = def.keyPlaces.map((place) => place.id);
  const auth = places.includes(kept.auth.keyIn) ? kept.auth : { ...kept.auth, keyIn: places[0] ?? "header" };
  if (isExposed(service)) return { ...kept, auth } as T;
  const external = kept as ExternalServiceElement;
  return { ...external, auth, headers: def.headerLabel ? external.headers : [], cookies: def.cookies ? external.cookies : [] } as unknown as T;
}

export function addOperation<T extends Service>(service: T): T {
  const operation: ServiceOperation = {
    id: createId(),
    name: uniqueName("Operation", service.operations.map((entry) => entry.name)),
    httpMethod: "GET",
    route: protocolOf(service.protocol).routeKind === "path" ? "/" : "",
    actionId: "",
  };
  return { ...service, operations: [...service.operations, operation] };
}

export function patchOperation<T extends Service>(service: T, id: string, patch: Partial<Omit<ServiceOperation, "id">>): T {
  return { ...service, operations: service.operations.map((operation) => (operation.id === id ? { ...operation, ...patch } : operation)) };
}

export function removeOperation<T extends Service>(service: T, id: string): T {
  return { ...service, operations: service.operations.filter((operation) => operation.id !== id) };
}

/** What is wrong with a service's address, or null when it fits the protocol. */
export function addressProblem(protocol: ServiceProtocol, exposed: boolean, address: string): string | null {
  const value = String(address ?? "").trim();
  if (exposed) {
    if (protocol === "grpc") return /^[A-Za-z][\w.]*$/.test(value) ? null : "needs a service name, such as invoices.InvoiceService.";
    return value.startsWith("/") ? null : `needs a ${protocolOf(protocol).addressLabel.exposed.toLowerCase()} starting with "/".`;
  }
  // Plain connections are not allowed, so only the secure scheme of each protocol is accepted.
  if (protocol === "grpc") return /^[\w.-]+:\d+$/.test(value) ? null : "needs a host and port, such as billing.internal:50051. gRPC always uses TLS.";
  if (protocol === "websocket") return /^wss:\/\/\S+$/.test(value) ? null : "needs a WebSocket URL starting with wss://. Plain ws:// is not allowed.";
  if (protocol === "mqtt") return /^(mqtts|wss):\/\/\S+$/.test(value) ? null : "needs a broker URL starting with mqtts:// or wss://. Plain mqtt:// is not allowed.";
  if (protocol === "amqp") return /^amqps:\/\/\S+$/.test(value) ? null : "needs a broker URL starting with amqps://. Plain amqp:// is not allowed.";
  return /^https:\/\/\S+$/.test(value) ? null : "needs a URL starting with https://. Plain http:// is not allowed.";
}

/** What is wrong with one operation's route, or null. A path starts with "/", a name must not be empty. */
export function routeProblem(protocol: ServiceProtocol, route: string, exposed = false): string | null {
  const def = protocolOf(protocol);
  const label = def.routeLabel?.[exposed ? "exposed" : "external"];
  if (!def.routeKind || !label) return null;
  const safeRoute = String(route ?? "");
  if (def.routeKind === "path") return safeRoute.startsWith("/") ? null : 'needs a path starting with "/".';
  return safeRoute.trim() === "" ? `needs a ${label.toLowerCase()}.` : null;
}

/** Why a service cannot use its protocol, or null. A project cannot expose a broker protocol. */
export function protocolProblem(protocol: ServiceProtocol, exposed: boolean): string | null {
  const def = protocolOf(protocol);
  return exposed && !def.exposable ? `cannot be exposed over ${def.label}: it goes through a broker. Call it from an External Service instead.` : null;
}

export function defaultTls(): ServiceTls {
  return { mode: "tls", files: {} };
}

/**
 * Switches between TLS and mutual TLS. TLS keeps only an optional CA (to call a server on a private CA, or
 * nothing at all to trust the platform's store), so the client certificate and key are dropped.
 */
export function changeTlsMode(tls: ServiceTls, mode: ServiceTlsMode): ServiceTls {
  return { mode, files: mode === "tls" ? (tls.files.ca ? { ca: tls.files.ca } : {}) : tls.files };
}

/** Sets or clears one certificate file. A private key's content is dropped: only its name is kept. */
export function setTlsFile(tls: ServiceTls, slot: "ca" | "cert" | "key", file: CertFile | undefined): ServiceTls {
  const files = { ...tls.files };
  if (file) files[slot] = slot === "key" ? { name: file.name, content: "" } : file;
  else delete files[slot];
  return { ...tls, files };
}

/** What is missing or wrong in the TLS settings of a service we call: mutual TLS needs a client certificate and key. */
export function tlsProblems(tls: ServiceTls): string[] {
  const problems: string[] = [];
  for (const slot of ["ca", "cert"] as const) {
    const file = tls.files[slot];
    const bad = file && file.content !== "" ? validatePemContent(slot, file.content) : null;
    if (bad) problems.push(bad);
  }
  if (tls.mode === "mtls") {
    if (!tls.files.cert) problems.push("needs a client certificate for mutual TLS.");
    if (!tls.files.key) problems.push("needs the client key for mutual TLS.");
  }
  return problems;
}

// ---- Authentication

export function defaultAuth(): ServiceAuth {
  return { type: "none", secrets: {}, keyName: "", keyIn: "header", tokenUrl: "", scope: "" };
}

/**
 * The ways a call can sign in over a protocol. A caller of a service we offer presents a credential we check, so
 * OAuth 2.0 client credentials, which is how we get a token from someone else, is only there for calling out.
 */
export function authTypesFor(protocol: ServiceProtocol, exposed: boolean): readonly ServiceAuthType[] {
  const types = protocolOf(protocol).auth;
  return exposed
    ? types.filter((type) => type !== "oauth2")
    : types.filter((type) => type !== "jwt" && type !== "action");
}

/** The credentials each way of signing in asks for, in the order they are shown. */
export const AUTH_SLOTS: Record<ServiceAuthType, readonly CredentialSlot[]> = {
  none: [],
  basic: ["username", "password"],
  bearer: ["token"],
  apiKey: ["key"],
  cookie: ["cookie"],
  oauth2: ["clientId", "clientSecret"],
  jwt: ["signingSecret"],
  action: [],
};

export const SLOT_LABELS: Record<CredentialSlot, string> = {
  username: "Username",
  password: "Password",
  token: "Token",
  key: "Key value",
  cookie: "Cookie value",
  clientId: "Client ID",
  clientSecret: "Client secret",
  signingSecret: "Signing secret",
};

/** What a way of signing in is called for a protocol: a broker takes a username and password, not "Basic". */
export function authLabel(type: ServiceAuthType, protocol: ServiceProtocol): string {
  if (type === "basic") return protocol === "mqtt" || protocol === "amqp" ? "Username and password" : "Basic";
  return {
    none: "None",
    basic: "Basic",
    bearer: "Bearer token",
    apiKey: "API key",
    cookie: "Cookie",
    oauth2: "OAuth 2.0 (client credentials)",
    jwt: "JWT Bearer",
    action: "Auth Action (Session / Custom)",
  }[type];
}

/** Starts a way of signing in with nothing filled in, since each takes different credentials. */
export function changeAuthType(auth: ServiceAuth, type: ServiceAuthType, protocol: ServiceProtocol): ServiceAuth {
  if (auth.type === type) return auth;
  const place = protocolOf(protocol).keyPlaces[0]?.id ?? "header";
  return { ...defaultAuth(), type, keyIn: place };
}

export function setSecret(auth: ServiceAuth, slot: CredentialSlot, environmentId: string): ServiceAuth {
  return { ...auth, secrets: { ...auth.secrets, [slot]: environmentId } };
}

/** What is missing or wrong in how a service signs in. Secrets are Environment variables that must exist. */
export function authProblems(
  auth: ServiceAuth,
  protocol: ServiceProtocol,
  environmentIds: ReadonlySet<string>,
  exposed = false,
  actionIds?: ReadonlySet<string>,
): string[] {
  const def = protocolOf(protocol);
  if (!authTypesFor(protocol, exposed).includes(auth.type)) return [`cannot ${exposed ? "ask callers to sign in" : "sign in"} with ${authLabel(auth.type, protocol)} over ${def.label}.`];
  const problems: string[] = [];
  for (const slot of AUTH_SLOTS[auth.type]) {
    const id = auth.secrets[slot];
    if (!id) problems.push(`needs an Environment variable for the ${SLOT_LABELS[slot].toLowerCase()}.`);
    else if (!environmentIds.has(id)) problems.push(`takes its ${SLOT_LABELS[slot].toLowerCase()} from an Environment variable that no longer exists.`);
  }
  if (auth.type === "action") {
    if (!auth.authActionId) problems.push("needs a Server Action to verify callers.");
    else if (actionIds && !actionIds.has(auth.authActionId)) problems.push("uses an Auth Action that no longer exists.");
  }
  if (auth.type === "apiKey") {
    if (!/^[A-Za-z0-9_.-]+$/.test(String(auth.keyName ?? "").trim())) problems.push("needs a name for the API key, such as X-API-Key, with no spaces.");
    if (!def.keyPlaces.some((place) => place.id === auth.keyIn)) problems.push(`cannot send an API key that way over ${def.label}.`);
  }
  if (auth.type === "cookie" && !TOKEN_NAME.test(String(auth.keyName ?? "").trim())) problems.push("needs the name of the cookie, such as session, with no spaces.");
  if (auth.type === "oauth2" && !/^https:\/\/\S+$/.test(String(auth.tokenUrl ?? "").trim())) problems.push("needs a token URL starting with https://.");
  return problems;
}

// ---- Parameters, body and response of an operation

export const PARAM_LOCATIONS: readonly { id: ParamLocation; label: string }[] = [
  { id: "path", label: "Path" },
  { id: "query", label: "Query" },
  { id: "header", label: "Header" },
  { id: "cookie", label: "Cookie" },
];

// ---- Headers and cookies sent with every call

/** Headers the transport or another setting owns, so they are not set by hand. */
const OWNED_HEADERS: Record<string, string> = {
  authorization: "Use Authentication for it.",
  cookie: "Use Cookies for it.",
  host: "The address sets it.",
  "content-length": "The body sets it.",
  connection: "The transport sets it.",
  "transfer-encoding": "The transport sets it.",
  upgrade: "The transport sets it.",
};

export function addServiceValue<T extends ExternalServiceElement>(service: T, group: "headers" | "cookies"): T {
  const entry: ServiceValue = { id: createId(), name: "", value: "", fromEnvironment: false };
  return { ...service, [group]: [...service[group], entry] };
}

export function patchServiceValue<T extends ExternalServiceElement>(service: T, group: "headers" | "cookies", id: string, patch: Partial<Omit<ServiceValue, "id">>): T {
  return { ...service, [group]: service[group].map((entry) => (entry.id === id ? { ...entry, ...patch } : entry)) };
}

export function removeServiceValue<T extends ExternalServiceElement>(service: T, group: "headers" | "cookies", id: string): T {
  return { ...service, [group]: service[group].filter((entry) => entry.id !== id) };
}

/** What is wrong with the headers or cookies a service sends with every call. */
export function serviceValueProblems(service: Pick<ExternalServiceElement, "protocol" | "headers" | "cookies">, environmentIds: ReadonlySet<string>): string[] {
  const def = protocolOf(service.protocol);
  const problems: string[] = [];
  for (const group of ["headers", "cookies"] as const) {
    const entries = service[group] ?? [];
    const noun = group === "cookies" ? "cookie" : (def.headerLabel ?? "header").toLowerCase();
    if (entries.length > 0 && (group === "cookies" ? !def.cookies : !def.headerLabel)) {
      problems.push(`cannot send ${noun}s over ${def.label}.`);
      continue;
    }
    const seen = new Set<string>();
    for (const entry of entries) {
      const name = String(entry?.name ?? "").trim();
      const where = name ? `The ${noun} "${name}"` : `A ${noun}`;
      const owned = group === "headers" ? OWNED_HEADERS[name.toLowerCase()] : undefined;
      if (!TOKEN_NAME.test(name)) problems.push(`${where} needs a name without spaces, quotes, ";", "=" or ",".`);
      else if (owned) problems.push(`${where} is not set here. ${owned}`);
      else if (seen.has(name.toLowerCase())) problems.push(`${where} is set twice.`);
      seen.add(name.toLowerCase());
      if (entry.fromEnvironment) {
        if (!entry.value) problems.push(`${where} needs an Environment variable for its value.`);
        else if (!environmentIds.has(entry.value)) problems.push(`${where} takes its value from an Environment variable that no longer exists.`);
      } else if (String(entry?.value ?? "").trim() === "") problems.push(`${where} needs a value.`);
      else if (/[\r\n]/.test(entry.value)) problems.push(`${where} needs a value on one line.`);
    }
  }
  return problems;
}

/** The single values a parameter can be. A parameter is one value, so structures and lists are left out. */
export const PARAM_TYPES = ["text", "integer", "longInteger", "decimal", "boolean", "date", "dateTime"] as const;

export function addParam<T extends Service>(service: T, operationId: string): T {
  return patchOperationParams(service, operationId, (params) => [
    ...params,
    {
      id: createId(),
      name: uniqueName("param", params.map((entry) => entry.name)),
      in: "query",
      dataType: "text",
      required: false,
    },
  ]);
}

export function patchParam<T extends Service>(service: T, operationId: string, id: string, patch: Partial<Omit<OperationParam, "id">>): T {
  return patchOperationParams(service, operationId, (params) => params.map((param) => (param.id === id ? { ...param, ...patch } : param)));
}

export function removeParam<T extends Service>(service: T, operationId: string, id: string): T {
  return patchOperationParams(service, operationId, (params) => params.filter((param) => param.id !== id));
}

function patchOperationParams<T extends Service>(service: T, operationId: string, change: (params: OperationParam[]) => OperationParam[]): T {
  return patchOperation(service, operationId, { params: change(service.operations.find((operation) => operation.id === operationId)?.params ?? []) });
}

/** The names written as {name} in a route. */
export function pathNames(route: string): string[] {
  return [...route.matchAll(/\{([^{}/]+)\}/g)].map((match) => match[1]);
}

/** Whether an operation sends a body. A GET never does, and a protocol with nothing to send has none. */
export function sendsBody(protocol: ServiceProtocol, operation: Pick<ServiceOperation, "httpMethod">): boolean {
  const def = protocolOf(protocol);
  return def.requestLabel !== null && !(def.usesHttpMethod && operation.httpMethod === "GET");
}

/**
 * Where an operation's parameters can take their value from: the fields of the service's inputs, such as Key.id
 * or Body.data.year, down to the single values. A list has no one value, so it is left out.
 */
export function valuePaths(inputs: readonly Parameter[], structures: readonly StructureElement[]): string[] {
  const paths: string[] = [];
  const walk = (prefix: string, type: Pick<Parameter, "dataType" | "refStructureId">, depth: number) => {
    if (type.dataType === "list") return;
    if (type.dataType !== "structure") {
      paths.push(prefix);
      return;
    }
    const structure = structures.find((entry) => entry.id === type.refStructureId);
    if (!structure || depth > 4) return;
    for (const field of structure.attributes) walk(`${prefix}.${field.name}`, field, depth + 1);
  };
  for (const input of inputs) walk(input.name, input, 0);
  return paths;
}

/** The JSON a service's flow builds, which an operation can send as its body: the result of each JSON Serialize node, by the node's name. */
export function serializedBodies(service: Pick<ExternalServiceElement, "nodes">): { value: string; label: string }[] {
  return service.nodes.filter((node: FlowNode) => node.type === "jsonSerialize").map((node) => ({ value: `${node.name}.JSON`, label: node.name }));
}
