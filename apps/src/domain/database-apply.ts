import type { Attribute, EntityElement, ModelElement } from "./model";

/** One column as the backend's POST /api/v1/db/apply expects it. */
interface ApplyColumn {
  name: string;
  type: string;
  length: number;
  mandatory: boolean;
  default: string;
  autoNumber: boolean;
  unique: boolean;
  /** The schema of the target table, when different or multi-schema. */
  refSchema?: string;
  /** The table an identifier column points at, by name. */
  refTable: string;
  deleteRule: string;
  /** "audit" or "softDelete" for columns the platform manages. */
  system: string;
}

export interface ApplyTable {
  schema?: string;
  name: string;
  columns: ApplyColumn[];
}

export type ApplyStatementAction =
  | "create schema"
  | "drop schema"
  | "create table"
  | "drop table"
  | "add column"
  | "alter column"
  | "drop column"
  | "add foreign key"
  | "drop foreign key"
  | "skip";

export interface ApplyStatement {
  schema?: string;
  table: string;
  action: ApplyStatementAction;
  sql: string;
  downSql?: string;
  destructive?: boolean;
  reason: string;
}

export interface ApplyOutcome {
  ok: boolean;
  applied: boolean;
  message: string;
  statements: ApplyStatement[];
}

function isEntity(element: ModelElement): element is EntityElement {
  return element.kind === "entity";
}

function toColumn(attribute: Attribute, entities: readonly EntityElement[], defaultSchema: string): ApplyColumn {
  const target = attribute.refEntityId ? entities.find((entity) => entity.id === attribute.refEntityId) : undefined;
  const refSchema = target ? (target.schema?.trim() || defaultSchema) : "";
  return {
    name: attribute.name,
    type: attribute.dataType,
    length: attribute.length,
    mandatory: attribute.mandatory,
    default: attribute.defaultValue,
    autoNumber: attribute.autoNumber,
    unique: attribute.unique ?? false,
    ...(refSchema ? { refSchema } : {}),
    refTable: target?.name ?? "",
    deleteRule: attribute.deleteRule,
    system: attribute.system && attribute.system !== "staticStandard" ? attribute.system : "",
  };
}

/** The project's tables in the shape the backend turns into CREATE TABLE. The Id column is added by the backend. */
export function buildApplyTables(elements: readonly ModelElement[], defaultSchema = ""): ApplyTable[] {
  const entities = elements.filter(isEntity);
  return entities.map((entity) => {
    const schema = entity.schema?.trim() || defaultSchema;
    return {
      ...(schema ? { schema } : {}),
      name: entity.name,
      columns: entity.attributes
        .filter((attribute) => attribute.name.trim().toLowerCase() !== "id")
        .map((attribute) => toColumn(attribute, entities, defaultSchema)),
    };
  });
}

const APPLY_ACTIONS: readonly ApplyStatementAction[] = ["create table", "add foreign key", "skip"];

export function parseStatements(value: unknown, allowed: readonly ApplyStatementAction[]): ApplyStatement[] {
  if (!Array.isArray(value)) return [];
  return value.flatMap((entry): ApplyStatement[] => {
    if (typeof entry !== "object" || entry === null) return [];
    const item = entry as Record<string, unknown>;
    const action = allowed.find((candidate) => candidate === item.action);
    if (!action || typeof item.table !== "string") return [];
    return [{
      ...(typeof item.schema === "string" && item.schema ? { schema: item.schema } : {}),
      table: item.table,
      action,
      sql: typeof item.sql === "string" ? item.sql : "",
      ...(typeof item.downSql === "string" && item.downSql ? { downSql: item.downSql } : {}),
      ...(item.destructive === true ? { destructive: true } : {}),
      reason: typeof item.reason === "string" ? item.reason : "",
    }];
  });
}

/** Reads the backend's answer. Anything unexpected becomes a refusal, never a success. */
export function parseApplyOutcome(value: unknown): ApplyOutcome {
  const refused: ApplyOutcome = { ok: false, applied: false, message: "No answer from the backend.", statements: [] };
  if (typeof value !== "object" || value === null) return refused;
  const body = value as Record<string, unknown>;
  const statements = parseStatements(body.statements, APPLY_ACTIONS);
  return {
    ok: body.ok === true,
    applied: body.ok === true && body.applied === true,
    message: typeof body.message === "string" ? body.message : refused.message,
    statements,
  };
}

/** How many tables the plan would create. */
export function tablesToCreate(statements: readonly ApplyStatement[]): number {
  return statements.filter((statement) => statement.action === "create table").length;
}
