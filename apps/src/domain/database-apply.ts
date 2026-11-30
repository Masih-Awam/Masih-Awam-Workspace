import type { Attribute, EntityElement, ModelElement } from "./model";

/** One column as the backend's POST /api/db/apply expects it. */
interface ApplyColumn {
  name: string;
  type: string;
  length: number;
  mandatory: boolean;
  default: string;
  autoNumber: boolean;
  unique: boolean;
  /** The table an identifier column points at, by name. */
  refTable: string;
  deleteRule: string;
  /** "audit" or "softDelete" for columns the platform manages. */
  system: string;
}

export interface ApplyTable {
  name: string;
  columns: ApplyColumn[];
}

export interface ApplyStatement {
  table: string;
  action: "create table" | "add foreign key" | "skip";
  sql: string;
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

function toColumn(attribute: Attribute, entities: readonly EntityElement[]): ApplyColumn {
  const target = attribute.refEntityId ? entities.find((entity) => entity.id === attribute.refEntityId) : undefined;
  return {
    name: attribute.name,
    type: attribute.dataType,
    length: attribute.length,
    mandatory: attribute.mandatory,
    default: attribute.defaultValue,
    autoNumber: attribute.autoNumber,
    unique: attribute.unique ?? false,
    refTable: target?.name ?? "",
    deleteRule: attribute.deleteRule,
    system: attribute.system && attribute.system !== "staticStandard" ? attribute.system : "",
  };
}

/** The project's tables in the shape the backend turns into CREATE TABLE. The Id column is added by the backend. */
export function buildApplyTables(elements: readonly ModelElement[]): ApplyTable[] {
  const entities = elements.filter(isEntity);
  return entities.map((entity) => ({
    name: entity.name,
    columns: entity.attributes.map((attribute) => toColumn(attribute, entities)),
  }));
}

const ACTIONS = ["create table", "add foreign key", "skip"] as const;

/** Reads the backend's answer. Anything unexpected becomes a refusal, never a success. */
export function parseApplyOutcome(value: unknown): ApplyOutcome {
  const refused: ApplyOutcome = { ok: false, applied: false, message: "No answer from the backend.", statements: [] };
  if (typeof value !== "object" || value === null) return refused;
  const body = value as Record<string, unknown>;
  const statements = Array.isArray(body.statements)
    ? body.statements.flatMap((entry): ApplyStatement[] => {
        if (typeof entry !== "object" || entry === null) return [];
        const item = entry as Record<string, unknown>;
        const action = ACTIONS.find((candidate) => candidate === item.action);
        if (!action || typeof item.table !== "string") return [];
        return [{
          table: item.table,
          action,
          sql: typeof item.sql === "string" ? item.sql : "",
          reason: typeof item.reason === "string" ? item.reason : "",
        }];
      })
    : [];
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
