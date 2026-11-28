import { createId, uniqueName } from "./ids";
import type { CertFile } from "./database-ssl";
import { validatePemContent } from "./database-ssl";
import type { ExposedServiceElement, ExternalServiceElement, HttpMethod, ServiceOperation, ServiceProtocol, ServiceTls, ServiceTlsMode } from "./model";

export const HTTP_METHODS: readonly HttpMethod[] = ["GET", "POST", "PUT", "PATCH", "DELETE"];

/**
 * What each protocol needs. One registry holds the differences, so a new protocol is one new entry here
 * and the editor, the checks, and the nodes follow.
 */
export interface ProtocolDef {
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
  routeLabel: { exposed: string; external: string } | null;
  routePlaceholder: string;
  usesHttpMethod: boolean;
}

const PROTOCOLS: readonly ProtocolDef[] = [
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
  },
  {
    id: "grpc",
    label: "gRPC",
    exposable: true,
    addressLabel: { exposed: "Service name", external: "Host and port" },
    addressPlaceholder: { exposed: "invoices.InvoiceService", external: "billing.internal:50051" },
    routeKind: null,
    routeLabel: null,
    routePlaceholder: "",
    usesHttpMethod: false,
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
  return {
    ...service,
    protocol,
    address: defaultAddress(protocol, isExposed(service)),
    // Routes and methods mean different things per protocol, so they start over.
    operations: service.operations.map((operation) => ({ ...operation, route: def.routeLabel ? operation.route : "", httpMethod: "GET" })),
  };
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
  const value = address.trim();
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
export function routeProblem(protocol: ServiceProtocol, route: string): string | null {
  const def = protocolOf(protocol);
  if (!def.routeKind || !def.routeLabel) return null;
  if (def.routeKind === "path") return route.startsWith("/") ? null : 'needs a path starting with "/".';
  return route.trim() === "" ? `needs a ${def.routeLabel.exposed.toLowerCase()}.` : null;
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

/** What is missing or wrong in a service's TLS settings. Expose needs the CA that signs clients, calling needs a client certificate and key. */
export function tlsProblems(tls: ServiceTls, exposed: boolean): string[] {
  const problems: string[] = [];
  for (const slot of ["ca", "cert"] as const) {
    const file = tls.files[slot];
    const bad = file && file.content !== "" ? validatePemContent(slot, file.content) : null;
    if (bad) problems.push(bad);
  }
  if (tls.mode === "mtls") {
    if (exposed && !tls.files.ca) problems.push("needs the CA certificate that signs your clients' certificates.");
    if (!exposed && !tls.files.cert) problems.push("needs a client certificate for mutual TLS.");
    if (!exposed && !tls.files.key) problems.push("needs the client key for mutual TLS.");
  }
  return problems;
}
