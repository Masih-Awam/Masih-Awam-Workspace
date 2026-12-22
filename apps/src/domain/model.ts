import type { DataTypeId } from "./data-types";
import type { EnvVisibility } from "./env-visibility";

export type { EnvVisibility };
import type { CertFile } from "./database-ssl";

export type ElementKind =
  | "entity"
  | "entityDiagram"
  | "sqlQuery"
  | "structure"
  | "siteProperty"
  | "serverVariable"
  | "clientVariable"
  | "sessionVariable"
  | "serverAction"
  | "workflow"
  | "repositoryAction"
  | "clientAction"
  | "exposedService"
  | "externalService"
  | "role"
  | "screen"
  | "block"
  | "uiComponent"
  | "designTokens"
  | "asset"
  | "timer"
  | "testSuite";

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
  /** PostgreSQL schema this table belongs to (defaults to "public"). */
  schema?: string;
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

/** Data, Logic, and Repository each have their own structures. Flow is strictly Data → Logic → Interface (never backwards). */
export type StructureLayer = "data" | "logic" | "repository";

/** A shape of data the user defines, such as an Address with a Street and a City. It is not a table. */
export interface StructureElement extends Base {
  kind: "structure";
  layer: StructureLayer;
  attributes: Parameter[];
}

/** Environments hold configuration, server variables belong to server logic, client variables (localStorage) and session variables (sessionStorage) belong to the browser UI. */
export type VariableKind = "siteProperty" | "serverVariable" | "clientVariable" | "sessionVariable";

/** What each kind of variable list is called in the tree and on its tab. */
export const VARIABLE_TITLES: Record<VariableKind, string> = {
  siteProperty: "Environments",
  serverVariable: "Server Variables",
  clientVariable: "Client Variables",
  sessionVariable: "Session Variables",
};

export function isVariableKind(kind: ElementKind): kind is VariableKind {
  return kind === "siteProperty" || kind === "serverVariable" || kind === "clientVariable" || kind === "sessionVariable";
}

/**
 * An Environment holds a configuration value of a basic type. A Server or Client Variable is a structure (or a
 * list of one) and has no value of its own: define the structure first, then the variable that uses it.
 */
export interface VariableElement extends Base, TypeRef {
  kind: VariableKind;
  item?: TypeRef;
  value: string;
  visibility?: EnvVisibility;
}

export interface DiagramElement extends Base {
  kind: "entityDiagram";
  positions: Record<string, { x: number; y: number }>;
  /** Per-scope node positions ("__overview__" or schema name) so stub positions never overwrite owned table positions. */
  schemaPositions?: Record<string, Record<string, { x: number; y: number }>>;
  relationshipRoutes?: Record<string, RelationshipRoute>;
}

export interface SqlQueryElement extends Base {
  kind: "sqlQuery";
  sql: string;
  schema?: string;
  readOnly?: boolean;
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
  | "exceptionHandler"
  | "end"
  | "assign"
  | "if"
  | "forEach"
  | "runServerAction"
  | "runRepositoryAction"
  | "runLater"
  | "wait"
  | "humanApproval"
  | "startWorkflow"
  | "runClientAction"
  | "triggerEvent"
  | "callServiceOperation"
  | "switch"
  | "navigate"
  | "feedbackMessage"
  | "checkRole"
  | "crypto"
  | "callExternalService"
  | "entityAction"
  | "aggregate"
  | "sql"
  | "raiseException"
  | "httpResponse"
  | "httpInformational"
  | "jsonSerialize"
  | "jsonDeserialize"
  | "log"
  | "comment"
  | ServiceNodeType;

export interface Assignment {
  id: string;
  /** Parameter id of the variable being assigned. */
  variableId: string;
  /** A field inside it, written as a path such as data.year, when only that part is set. */
  field?: string;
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
  /** Only how it is drawn: a node with two or more exits has them in the opposite order, so its lines can run without crossing. */
  flipped?: boolean;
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

/** Long-running stateful orchestration in Logic. Coordinates Server Actions, waits, and approvals. */
export interface WorkflowElement extends ActionBody {
  kind: "workflow";
}

/** Server-side logic entry points that Handlers (Exposed Services, Timers) can invoke. */
export type ServerLogicElement = ServerActionElement | WorkflowElement;

export function isServerLogicElement(element: { kind: ElementKind } | null | undefined): element is ServerLogicElement {
  return element?.kind === "serverAction" || element?.kind === "workflow";
}

/** Data access: the only place that works on tables directly. */
export interface RepositoryActionElement extends ActionBody {
  kind: "repositoryAction";
}

/**
 * Logic that runs in the browser: it changes client variables, goes to a screen, and asks the backend for what it
 * needs. One with an owner is a Screen Action or a Block Action: it reads and writes that screen's or block's own
 * inputs and local variables, which a shared one cannot see.
 */
export interface ClientActionElement extends ActionBody {
  kind: "clientAction";
  /** The Screen or Block this action belongs to. Absent for a shared Client Action. */
  ownerId?: string;
}

/** The moments in the life of a screen or block where a Client Action can run. On Parameters Changed is for blocks only. */
export type LifecycleEvent = "onInitialize" | "onReady" | "onRender" | "onAfterFetch" | "onDestroy" | "onParametersChanged";

/** What a block tells its parent: the event, and what it carries. A mandatory one must be handled wherever the block is used. */
export interface BlockEventDef {
  id: string;
  name: string;
  mandatory: boolean;
  params: Parameter[];
}

/** One piece of a screen: its type says what it is, its props what it shows and does, and it may hold others. */
export type WidgetType =
  | "container"
  | "folder"
  | "text"
  | "expression"
  | "button"
  | "link"
  | "form"
  | "input"
  | "list"
  | "if"
  | "image"
  | "video"
  | "svg"
  | "icon"
  | "dialog"
  | "blockInstance";

export interface Widget {
  id: string;
  type: WidgetType;
  name: string;
  /** Settings, keyed by the field keys the widget's type declares. A bound value is an expression, kept as text. */
  props: Record<string, string>;
  children: Widget[];
  /** Optional visual overrides. Missing values inherit from the project style defaults. */
  style?: BlockStyle;
  /**
   * What the widget looks like, in Tailwind classes: the one place the visual controls and the code both read and write.
   * A widget saved before this has none, and looks as its `style` and the project's defaults say until it is changed.
   */
  classes?: string;
  /** The UI Component this widget is a use of. What it does not set itself, the component sets. */
  componentId?: string;
}

export type Viewport = "desktop" | "tablet" | "mobile";
export type StyleValue = Partial<Record<Viewport, string>>;
export type StyleSides = Partial<Record<"top" | "right" | "bottom" | "left", string>>;

/** Visual settings shared by Screens, Blocks, and widgets. Values stay CSS-like for flexible design. */
export interface BlockStyle {
  padding?: Partial<Record<Viewport, StyleSides>>;
  margin?: Partial<Record<Viewport, StyleSides>>;
  gap?: StyleValue;
  width?: StyleValue;
  height?: StyleValue;
  minWidth?: StyleValue;
  minHeight?: StyleValue;
  maxWidth?: StyleValue;
  maxHeight?: StyleValue;
  overflow?: StyleValue;
  /** A friendly layout preset for a visual container: vertical stack, horizontal row, or grid. */
  layout?: StyleValue;
  display?: StyleValue;
  flexDirection?: StyleValue;
  columns?: StyleValue;
  wrap?: StyleValue;
  alignItems?: StyleValue;
  justifyContent?: StyleValue;
  color?: StyleValue;
  background?: StyleValue;
  fontFamily?: StyleValue;
  fontSize?: StyleValue;
  fontWeight?: StyleValue;
  lineHeight?: StyleValue;
  letterSpacing?: StyleValue;
  textAlign?: StyleValue;
  borderColor?: StyleValue;
  borderWidth?: StyleValue;
  borderStyle?: StyleValue;
  borderRadius?: StyleValue;
  objectFit?: StyleValue;
  aspectRatio?: StyleValue;
}

export interface ProjectDesign {
  palette: string[];
  spacingScale: string[];
  contentWidth: string;
  wideWidth: string;
  defaults: Partial<Record<WidgetType, BlockStyle>>;
}

/** What a Screen and a Block share. Neither gives anything back, so `outputs` stays empty. */
interface UiBody extends Base {
  inputs: Parameter[];
  outputs: Parameter[];
  locals: Parameter[];
  /** The Client Action each lifecycle event runs. */
  handlers: Partial<Record<LifecycleEvent, string>>;
  widgets: Widget[];
  /** Styles for the Screen or Block root, kept optional for older saved projects. */
  style?: BlockStyle;
}

/** A page: it has an address, can be navigated to, and takes its inputs from the address. */
export interface ScreenElement extends UiBody {
  kind: "screen";
  route: string;
  access: "anyone" | "signedIn";
  colorMode?: "light" | "dark";
  html?: string;
}

/** A reusable part of a screen: no address of its own. Data goes in as inputs and out as events. */
export interface BlockElement extends UiBody {
  kind: "block";
  events: BlockEventDef[];
}

/**
 * A widget with its look and settings decided once, so every one put on a screen follows it. It is one kind of
 * widget, with the classes and the settings it starts with. Change those and every use of it changes.
 */
export interface UiComponentElement extends Base {
  kind: "uiComponent";
  widget: WidgetType;
  /** Official shadcn/ui registry slug (e.g. "alert-dialog") when backed by shadcn/ui. */
  shadcn?: string;
  /** What the widgets that use it start with, such as a button's label. */
  props: Record<string, string>;
  classes: string;
}

export type AssetKind = "image" | "font" | "video" | "model" | "file";

/** A project resource: an uploaded binary file (stored on disk via storageKey or legacy dataUrl) or an external URL. */
export interface AssetElement extends Base {
  kind: "asset";
  assetKind: AssetKind;
  mimeType: string;
  fileName: string;
  storageKey?: string;
  size?: number;
  dataUrl?: string;
  url?: string;
}

/**
 * What a Design System decides for every project that uses it: its colors, its fonts, how round its corners are, and
 * how wide a page is. A Design System has one of these.
 */
export interface DesignTokensElement extends Base {
  kind: "designTokens";
  /** By the name the classes use: `primary` is what `bg-primary` is. */
  colors: Record<string, string>;
  fonts: { sans: string; serif: string; mono: string };
  /** How round `rounded-lg` is. The smaller and larger sizes are steps from it. */
  radius: string;
  contentWidth: string;
  wideWidth: string;
  /** Colors for dark mode, by the same names. A name left out keeps the derived dark value. */
  darkColors?: Record<string, string>;
  /** A name for the visual style (`data-style` on the page), such as `editorial-warm`. Lowercase letters, digits and dashes. */
  stylePreset?: string;
  /** How thick the border of a card, control, table and badge is, as a CSS length (`1px`). */
  borderWidth?: string;
  /** The shadow of a card, as a CSS box-shadow value. */
  shadowCard?: string;
  /** The shadow of a button and an input, as a CSS box-shadow value. */
  shadowControl?: string;
  /** How much a card, sidebar and navigation blur what is behind them, as a CSS length (`12px`). */
  backdropBlur?: string;
  /** A multiplier for control height and table row padding: 1 is as shadcn draws them, 0.8 is tighter, 1.2 is roomier. */
  density?: string;
  /** Icon pack id (`lucide`, `tabler`, `phosphor`, `remix`, `hugeicons`, `heroicons`, `material-symbols`). */
  iconLibrary?: string;
  /** Icon weight / variant (`thin`, `light`, `regular`, `medium`, `bold`, `fill`, `duotone`). */
  iconWeight?: string;
}

export type UiElement = ScreenElement | BlockElement;

export function isUiElement(element: { kind: ElementKind } | null | undefined): element is UiElement {
  return element?.kind === "screen" || element?.kind === "block";
}

/** An element edited in the flow editor. */
export type FlowElement = ServerActionElement | WorkflowElement | RepositoryActionElement | ExternalServiceElement | ClientActionElement;
export type FlowKind = FlowElement["kind"];

export function isFlowElement(element: { kind: ElementKind } | null | undefined): element is FlowElement {
  return element?.kind === "serverAction" || element?.kind === "workflow" || element?.kind === "repositoryAction" || element?.kind === "externalService" || element?.kind === "clientAction";
}

export type Schedule = "whenPublished" | "daily" | "cron";
/** A wait in seconds, minutes or hours, for Run Later. */
export type IntervalUnit = "seconds" | "minutes" | "hours";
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

/** The node that holds an External Service's connection settings. Its type is the protocol: a REST node, a gRPC node, and so on. */
export type ServiceNodeType = `${ServiceProtocol}Service`;

/** Where an operation's parameter travels: in the path as {name}, after the "?", in a header, or in a cookie. */
export type ParamLocation = "path" | "query" | "header" | "cookie";

/** Where an API key travels. A header is metadata for gRPC. */
export type KeyPlace = "header" | "query";

export interface OperationParam {
  id: string;
  name: string;
  in: ParamLocation;
  /** A basic type: a parameter is a single value, not a structure. */
  dataType: DataTypeId;
  required: boolean;
  /** An expression for what is sent, read from the service's own inputs, such as Key.id. */
  value?: string;
}

export interface ServiceOperation {
  id: string;
  name: string;
  /** Only for REST. */
  httpMethod: HttpMethod;
  /** A path (REST, HTTP stream), an event (WebSocket), a topic (MQTT), or a queue (AMQP). gRPC and MCP have none: the operation is named by its method or tool. */
  route: string;
  /** The Server Action an exposed operation runs. Its inputs and outputs are the request and the response. */
  actionId: string;
  /** For an exposed operation: when true, skips the service's default Authentication check (Public route). */
  allowAnonymous?: boolean;
  /** For a service we call: the values sent in the path, the query or the headers. */
  params?: OperationParam[];
  /**
   * For a service we call: what is sent as the body (or as the arguments, message or payload, by protocol), which is
   * the result of a JSON Serialize node in the service's flow, such as JSONSerialize1.JSON.
   */
  body?: string;
}

/**
 * Every call to a service uses TLS: there is no setting for plain connections. TLS checks the server's certificate
 * and needs nothing embedded. Mutual TLS (mTLS) also makes us prove who we are, so it needs certificates.
 * Only a service we call has this. A service we offer is reached through the reverse proxy in front of the app,
 * which ends TLS, so the app itself has nothing to set.
 */
export type ServiceTlsMode = "tls" | "mtls";

export interface ServiceTls {
  mode: ServiceTlsMode;
  /** The CA certificate, and for mTLS the client certificate and its key. The key's content is never kept. */
  files: Partial<Record<"ca" | "cert" | "key", CertFile>>;
}

/** How a call proves who it is: ours to a service we call, or a caller's to a service we offer. */
export type ServiceAuthType = "none" | "basic" | "bearer" | "apiKey" | "cookie" | "oauth2" | "jwt" | "action";

/** What a credential is: each is one Environment variable, so no secret is ever kept in the project. */
export type CredentialSlot = "username" | "password" | "token" | "key" | "cookie" | "clientId" | "clientSecret" | "signingSecret";

export interface ServiceAuth {
  type: ServiceAuthType;
  /** The Environment variable that holds each secret. */
  secrets: Partial<Record<CredentialSlot, string>>;
  /** Auth Action: the Server Action that verifies callers (session cookie, custom header, etc.) before protected operations run. */
  authActionId?: string;
  /** API key: the name of the header, query parameter or metadata entry, and where it is sent. For a cookie, only the name of the cookie. */
  keyName: string;
  keyIn: KeyPlace;
  /** OAuth 2.0 client credentials: where to get a token, and what it may do. */
  tokenUrl: string;
  scope: string;
}

/** A header, metadata entry or cookie sent with every call to a service. The value is typed, or read from an Environment variable. */
export interface ServiceValue {
  id: string;
  name: string;
  /** The text, or the id of the Environment variable when `fromEnvironment` is on. */
  value: string;
  fromEnvironment: boolean;
}

/** A service this project offers to others over an HTTP based protocol. Each operation runs a Server Action. TLS is the reverse proxy's job, not the app's. */
export interface ExposedServiceElement extends Base {
  kind: "exposedService";
  protocol: ServiceProtocol;
  /** What a caller must present. The values it is checked against are Environment variables. */
  auth: ServiceAuth;
  /** A base path (REST, HTTP stream), a path (MCP, WebSocket), or a gRPC service name. */
  address: string;
  operations: ServiceOperation[];
}

/**
 * A service outside this project that its Repository Actions call. It is drawn as a flow like an action:
 * Start, one node for the protocol (which holds the address, security and operations), and End.
 */
export interface ExternalServiceElement extends ActionBody {
  kind: "externalService";
  protocol: ServiceProtocol;
  tls: ServiceTls;
  auth: ServiceAuth;
  /** Sent with every call, for what is the same each time. What changes from call to call is a parameter of the operation. */
  headers: ServiceValue[];
  cookies: ServiceValue[];
  /** A base URL, a WebSocket URL, a gRPC host and port, or a broker URL. */
  address: string;
  operations: ServiceOperation[];
}

/** Elements that list inputs, outputs and local variables under them in the tree. */
export type ParameterOwner = FlowElement | UiElement;

export function hasParameters(element: { kind: ElementKind } | null | undefined): element is ParameterOwner {
  return isFlowElement(element) || isUiElement(element);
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
    | "sqlQuery"
    | "serverAction"
    | "workflow"
    | "repositoryAction"
    | "clientAction"
    | "screen"
    | "block"
    | "uiComponent"
    | "designTokens"
    | "asset"
    | "timer"
    | "exposedService"
    | "externalService"
    | "testSuite"
  >;
}

export type TestLayer = "interface" | "handlers" | "logic" | "repository";
export type TestMethodology = "whitebox" | "blackbox";
export type AssertionKind =
  | "httpStatus"
  | "headerContains"
  | "bodyField"
  | "outputField"
  | "variableField"
  | "feedbackContains"
  | "succeeded"
  | "errorContains"
  | "nodeExecuted"
  | "nodeNotExecuted"
  | "dbQueryCountMax"
  | "maxDurationMs";

export type AssertionOperator = "eq" | "neq" | "contains" | "gt" | "gte" | "lt" | "lte" | "exists";

export interface TestAssertion {
  id: string;
  kind: AssertionKind;
  target?: string;
  operator: AssertionOperator;
  expected: string;
}

export interface TestActionStub {
  id: string;
  calleeId: string;
  behavior: "return" | "throw";
  outputs?: Record<string, unknown>;
  errorMessage?: string;
}

export interface TestDbStub {
  behavior: "return" | "throw";
  rows?: Record<string, unknown>[];
  id?: string;
  errorMessage?: string;
}

export interface TestPreRequest {
  serviceId: string;
  operationId: string;
  inputs: Record<string, unknown>;
  extractCookie: string;
  assignToAuthPath?: string;
  assignToInputPath?: string;
}

export type PlaywrightStepAction = "goto" | "click" | "fill" | "expectVisible" | "expectText" | "expectUrl";

export interface PlaywrightStep {
  id: string;
  action: PlaywrightStepAction;
  target: string;
  value?: string;
}

export interface TestCase {
  id: string;
  name: string;
  roleId?: string;
  inputs: Record<string, unknown>;
  initialState?: Record<string, unknown>;
  authInputs?: Record<string, unknown>;
  stubs?: TestActionStub[];
  dbStub?: TestDbStub;
  preRequest?: TestPreRequest;
  steps?: PlaywrightStep[];
  assertions: TestAssertion[];
}

export interface TestSuiteElement extends Base {
  kind: "testSuite";
  layer: TestLayer;
  methodology: TestMethodology;
  targetId: string;
  operationId?: string;
  cases: TestCase[];
}

export type ModelElement =
  | EntityElement
  | StructureElement
  | VariableElement
  | DiagramElement
  | SqlQueryElement
  | ServerActionElement
  | WorkflowElement
  | RepositoryActionElement
  | ClientActionElement
  | ScreenElement
  | BlockElement
  | UiComponentElement
  | DesignTokensElement
  | AssetElement
  | TimerElement
  | ExposedServiceElement
  | ExternalServiceElement
  | TestSuiteElement
  | SimpleElement;

export const ELEMENT_LABELS: Record<ElementKind, string> = {
  entity: "Table",
  entityDiagram: "Table Diagram",
  sqlQuery: "SQL Query",
  structure: "Structure",
  siteProperty: "Environment Variable",
  serverVariable: "Server Variable",
  clientVariable: "Client Variable",
  sessionVariable: "Session Variable",
  serverAction: "Server Action",
  workflow: "Workflow",
  repositoryAction: "Repository Action",
  clientAction: "Client Action",
  exposedService: "Exposed Service",
  externalService: "External Service",
  role: "Role",
  screen: "Screen",
  block: "Block",
  uiComponent: "UI Component",
  designTokens: "Design Tokens",
  asset: "Asset",
  timer: "Timer",
  testSuite: "Test Suite",
};

export function entitiesOf(elements: readonly ModelElement[]): EntityElement[] {
  return elements.filter((element): element is EntityElement => element.kind === "entity");
}
