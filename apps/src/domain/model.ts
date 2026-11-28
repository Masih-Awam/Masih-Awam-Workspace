import type { DataTypeId } from "./data-types";
import type { CertFile } from "./database-ssl";

export type ElementKind =
  | "entity"
  | "entityDiagram"
  | "structure"
  | "siteProperty"
  | "serverVariable"
  | "clientVariable"
  | "serverAction"
  | "repositoryAction"
  | "clientAction"
  | "exposedService"
  | "externalService"
  | "role"
  | "exception"
  | "screen"
  | "block"
  | "timer";

/** Why a column is managed by the platform and locked for the user. */
export type SystemColumn = "softDelete" | "staticStandard" | "audit";

/** Hard delete removes the row. Soft delete keeps it and marks it as deleted. */
export type DeleteMode = "hard" | "soft";

/** What happens to rows that reference a deleted record. */
export type DeleteRule = "protect" | "delete" | "ignore";
export type TableAccess = "read-only" | "read-write";

/** Side of a table card where a relationship connector attaches. */
export type RelationshipSide = "left" | "right";
type RelationshipSideMode = "auto" | "manual";
type RelationshipRouteAxis = "x" | "y";

/** Visual-only relationship routing, stored on a diagram instead of the table relationship. */
export interface RelationshipRoute {
  axis: RelationshipRouteAxis;
  offset: number;
}

export interface Attribute {
  id: string;
  name: string;
  dataType: DataTypeId;
  /** Target entity when dataType is "identifier". */
  refEntityId?: string;
  mandatory: boolean;
  length: number;
  defaultValue: string;
  /** Only for Integer and Long Integer attributes. */
  autoNumber: boolean;
  /** Only for Identifier (reference) attributes. */
  deleteRule: DeleteRule;
  /** A unique foreign key limits a target to at most one referencing row (1:1). */
  unique?: boolean;
  /** How ERD connector sides are chosen. Legacy/missing values use the automatic closest sides. */
  relationshipSideMode?: RelationshipSideMode;
  /** Optional manual ERD connector anchor sides. */
  sourceSide?: RelationshipSide;
  targetSide?: RelationshipSide;
  /** Added and managed by the platform (for example by soft delete): read-only for the user. */
  system?: SystemColumn;
}

export interface StaticRecord {
  id: string;
  /** The name used to refer to the record in logic, like an enum value. */
  name: string;
  /** Cell values keyed by attribute id. */
  values: Record<string, string>;
}

interface Base {
  id: string;
  name: string;
  /** The folder it sits in within its tree section. Missing means top level. */
  folderId?: string;
}

export interface EntityElement extends Base {
  kind: "entity";
  isStatic: boolean;
  /** Design-time access setting. Enforcement is provided by the eventual runtime. */
  access?: TableAccess;
  deleteMode: DeleteMode;
  /** Whether the table keeps CreatedAt and UpdatedAt columns, filled in by the platform. */
  trackTimes: boolean;
  attributes: Attribute[];
  records: StaticRecord[];
  /** Editable example rows for regular tables, used to preview a seeded application. */
  sampleRecords?: StaticRecord[];
}

/** Logic and Repository each have their own structures, and neither can use the other's. */
export type StructureLayer = "logic" | "repository";

/** A shape of data the user defines, such as an Address with a Street and a City. It is not a table. */
export interface StructureElement extends Base {
  kind: "structure";
  layer: StructureLayer;
  attributes: Parameter[];
}

/** Environments hold configuration, server variables belong to server logic, client variables to the UI. */
export type VariableKind = "siteProperty" | "serverVariable" | "clientVariable";

/** What each kind of variable list is called in the tree and on its tab. */
export const VARIABLE_TITLES: Record<VariableKind, string> = {
  siteProperty: "Environments",
  serverVariable: "Server Variables",
  clientVariable: "Client Variables",
};

export function isVariableKind(kind: ElementKind): kind is VariableKind {
  return kind === "siteProperty" || kind === "serverVariable" || kind === "clientVariable";
}

/**
 * An Environment holds a configuration value of a basic type. A Server or Client Variable is a structure (or a
 * list of one) and has no value of its own: define the structure first, then the variable that uses it.
 */
export interface VariableElement extends Base, TypeRef {
  kind: VariableKind;
  item?: TypeRef;
  value: string;
}

export interface DiagramElement extends Base {
  kind: "entityDiagram";
  positions: Record<string, { x: number; y: number }>;
  relationshipRoutes?: Record<string, RelationshipRoute>;
}

/** A data type: a basic one, or a reference to a table, a structure, or (inside a list) one of them again. */
export interface TypeRef {
  dataType: DataTypeId;
  /** The table, for an Identifier or a Record. */
  refEntityId?: string;
  /** The structure, for a Structure. */
  refStructureId?: string;
  /** The Environment variable a field takes its value from. */
  refEnvironmentId?: string;
}

export interface Parameter extends TypeRef {
  id: string;
  name: string;
  /** What a List holds. A list of lists is not allowed. */
  item?: TypeRef;
}

export type ParameterGroup = "inputs" | "outputs" | "locals";

export type NodeType =
  | "start"
  | "end"
  | "assign"
  | "if"
  | "forEach"
  | "runServerAction"
  | "runRepositoryAction"
  | "callExternalService"
  | "entityAction"
  | "raiseException"
  | "comment";

export interface Assignment {
  id: string;
  /** Parameter id of the variable being assigned. */
  variableId: string;
  value: string;
}

export interface FlowNode {
  id: string;
  type: NodeType;
  name: string;
  x: number;
  y: number;
  /** Scalar settings, keyed by the field keys declared for the node type. */
  props: Record<string, string>;
  assignments: Assignment[];
}

interface FlowEdge {
  id: string;
  from: string;
  port: string;
  to: string;
}

interface ActionBody extends Base {
  inputs: Parameter[];
  outputs: Parameter[];
  locals: Parameter[];
  nodes: FlowNode[];
  edges: FlowEdge[];
}

/** Business logic. It reaches data only through Repository Actions. */
export interface ServerActionElement extends ActionBody {
  kind: "serverAction";
}

/** Data access: the only place that works on tables directly. */
export interface RepositoryActionElement extends ActionBody {
  kind: "repositoryAction";
}

/** An element edited in the flow editor. */
export type FlowElement = ServerActionElement | RepositoryActionElement;
export type FlowKind = FlowElement["kind"];

export function isFlowElement(element: { kind: ElementKind } | null | undefined): element is FlowElement {
  return element?.kind === "serverAction" || element?.kind === "repositoryAction";
}

export type Schedule = "whenPublished" | "daily" | "weekly" | "cron";
export type HttpMethod = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

export interface TimerElement extends Base {
  kind: "timer";
  /** Server Action to run; empty when not chosen yet. */
  actionId: string;
  schedule: Schedule;
  time: string;
  cron: string;
  timeoutMinutes: number;
}

/** HTTP based: rest, grpc, mcp, httpStream, websocket. Broker based: mqtt, amqp. */
export type ServiceProtocol = "rest" | "grpc" | "mcp" | "httpStream" | "websocket" | "mqtt" | "amqp";

export interface ServiceOperation {
  id: string;
  name: string;
  /** Only for REST. */
  httpMethod: HttpMethod;
  /** A path (REST, HTTP stream), an event (WebSocket), a topic (MQTT), or a queue (AMQP). gRPC and MCP have none: the operation is named by its method or tool. */
  route: string;
  /** The Server Action an exposed operation runs. Its inputs and outputs are the request and the response. */
  actionId: string;
}

/**
 * Every service uses TLS: there is no setting for plain connections. TLS checks the server's certificate and
 * needs nothing embedded. Mutual TLS (mTLS) also makes the other side prove who it is, so it needs certificates.
 */
export type ServiceTlsMode = "tls" | "mtls";

export interface ServiceTls {
  mode: ServiceTlsMode;
  /** The CA certificate, and for mTLS the client certificate and its key. The key's content is never kept. */
  files: Partial<Record<"ca" | "cert" | "key", CertFile>>;
}

/** A service this project offers to others over an HTTP based protocol. Each operation runs a Server Action. */
export interface ExposedServiceElement extends Base {
  kind: "exposedService";
  protocol: ServiceProtocol;
  tls: ServiceTls;
  /** A base path (REST, HTTP stream), a path (MCP, WebSocket), or a gRPC service name. */
  address: string;
  operations: ServiceOperation[];
}

/** A service outside this project that its Repository Actions call. */
export interface ExternalServiceElement extends Base {
  kind: "externalService";
  protocol: ServiceProtocol;
  tls: ServiceTls;
  /** A base URL, a WebSocket URL, a gRPC host and port, or a broker URL. */
  address: string;
  operations: ServiceOperation[];
  /** What a Repository Action hands it, what it gives back, and what it keeps. All are structures, like an action's. */
  inputs: Parameter[];
  outputs: Parameter[];
  locals: Parameter[];
}

/** Elements that list inputs, outputs and local variables under them in the tree. */
export type ParameterOwner = FlowElement | ExternalServiceElement;

export function hasParameters(element: { kind: ElementKind } | null | undefined): element is ParameterOwner {
  return isFlowElement(element) || element?.kind === "externalService";
}

interface SimpleElement extends Base {
  kind: Exclude<
    ElementKind,
    | "entity"
    | "structure"
    | "siteProperty"
    | "serverVariable"
    | "clientVariable"
    | "entityDiagram"
    | "serverAction"
    | "repositoryAction"
    | "timer"
    | "exposedService"
    | "externalService"
  >;
}

export type ModelElement =
  | EntityElement
  | StructureElement
  | VariableElement
  | DiagramElement
  | ServerActionElement
  | RepositoryActionElement
  | TimerElement
  | ExposedServiceElement
  | ExternalServiceElement
  | SimpleElement;

export const ELEMENT_LABELS: Record<ElementKind, string> = {
  entity: "Table",
  entityDiagram: "Table Diagram",
  structure: "Structure",
  siteProperty: "Environment Variable",
  serverVariable: "Server Variable",
  clientVariable: "Client Variable",
  serverAction: "Server Action",
  repositoryAction: "Repository Action",
  clientAction: "Client Action",
  exposedService: "Exposed Service",
  externalService: "External Service",
  role: "Role",
  exception: "Exception",
  screen: "Screen",
  block: "Block",
  timer: "Timer",
};

export function entitiesOf(elements: readonly ModelElement[]): EntityElement[] {
  return elements.filter((element): element is EntityElement => element.kind === "entity");
}
