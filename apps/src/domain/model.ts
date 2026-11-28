import type { DataTypeId } from "./data-types";

export type ElementKind =
  | "entity"
  | "entityDiagram"
  | "structure"
  | "siteProperty"
  | "clientVariable"
  | "serverAction"
  | "clientAction"
  | "restConsumed"
  | "restExposed"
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
}

export interface EntityElement extends Base {
  kind: "entity";
  isStatic: boolean;
  deleteMode: DeleteMode;
  /** Whether the table keeps CreatedAt and UpdatedAt columns, filled in by the platform. */
  trackTimes: boolean;
  attributes: Attribute[];
  records: StaticRecord[];
}

export interface StructureElement extends Base {
  kind: "structure";
  attributes: Attribute[];
}

export interface VariableElement extends Base {
  kind: "siteProperty" | "clientVariable";
  dataType: DataTypeId;
  refEntityId?: string;
  defaultValue: string;
}

export interface DiagramElement extends Base {
  kind: "entityDiagram";
  positions: Record<string, { x: number; y: number }>;
}

export interface Parameter {
  id: string;
  name: string;
  dataType: DataTypeId;
  refEntityId?: string;
}

export type ParameterGroup = "inputs" | "outputs" | "locals";

export type NodeType =
  | "start"
  | "end"
  | "assign"
  | "if"
  | "forEach"
  | "runServerAction"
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

export interface ServerActionElement extends Base {
  kind: "serverAction";
  inputs: Parameter[];
  outputs: Parameter[];
  locals: Parameter[];
  nodes: FlowNode[];
  edges: FlowEdge[];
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

export interface RestMethod {
  id: string;
  name: string;
  httpMethod: HttpMethod;
  path: string;
  /** Server Action behind an exposed method; unused for consumed APIs. */
  actionId: string;
}

export interface RestExposedElement extends Base {
  kind: "restExposed";
  basePath: string;
  methods: RestMethod[];
}

export interface RestConsumedElement extends Base {
  kind: "restConsumed";
  baseUrl: string;
  methods: RestMethod[];
}

interface SimpleElement extends Base {
  kind: Exclude<
    ElementKind,
    | "entity"
    | "structure"
    | "siteProperty"
    | "clientVariable"
    | "entityDiagram"
    | "serverAction"
    | "timer"
    | "restExposed"
    | "restConsumed"
  >;
}

export type ModelElement =
  | EntityElement
  | StructureElement
  | VariableElement
  | DiagramElement
  | ServerActionElement
  | TimerElement
  | RestExposedElement
  | RestConsumedElement
  | SimpleElement;

export type WithAttributes = EntityElement | StructureElement;

export const ELEMENT_LABELS: Record<ElementKind, string> = {
  entity: "Table",
  entityDiagram: "Table Diagram",
  structure: "Structure",
  siteProperty: "Site Property",
  clientVariable: "Client Variable",
  serverAction: "Server Action",
  clientAction: "Client Action",
  restConsumed: "Consumed REST API",
  restExposed: "Exposed REST API",
  role: "Role",
  exception: "Exception",
  screen: "Screen",
  block: "Block",
  timer: "Timer",
};

export function entitiesOf(elements: readonly ModelElement[]): EntityElement[] {
  return elements.filter((element): element is EntityElement => element.kind === "entity");
}
