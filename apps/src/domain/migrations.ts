import { parseStatements, type ApplyStatement, type ApplyStatementAction } from "./database-apply";
import { parseProject } from "./projects-api";
import type { Project } from "./project";

export type MigrationStatus = "applied" | "failed" | "rolled_back";

export interface MigrationEntry {
  id: string;
  projectId: string;
  version: number;
  status: MigrationStatus;
  summary: string;
  publishedBy: string;
  engine: string;
  statements: ApplyStatement[];
  errorMessage?: string;
  rolledBackBy?: string;
  rolledBackAt?: string;
  createdAt: string;
}

export interface PublishOutcome {
  ok: boolean;
  applied: boolean;
  hasChanges: boolean;
  hasDestructive: boolean;
  planFingerprint?: string;
  message: string;
  statements: ApplyStatement[];
  migration?: MigrationEntry;
}

export interface RollbackOutcome {
  ok: boolean;
  rolledBack: boolean;
  message: string;
  statements: ApplyStatement[];
  migration?: MigrationEntry;
  project?: Project;
}

const STATUSES: readonly MigrationStatus[] = ["applied", "failed", "rolled_back"];

const SYNC_ACTIONS: readonly ApplyStatementAction[] = [
  "create schema",
  "drop schema",
  "create table",
  "drop table",
  "add column",
  "alter column",
  "drop column",
  "add foreign key",
  "drop foreign key",
  "skip",
];

function parseSyncStatements(raw: unknown): ApplyStatement[] {
  if (!Array.isArray(raw)) return [];
  // Ensure table is a string even for schema-level statements where Go omits empty table.
  const normalized = raw.map((item) =>
    typeof item === "object" && item !== null && !("table" in item) ? { ...item, table: "" } : item,
  );
  return parseStatements(normalized, SYNC_ACTIONS);
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function parseMigrationEntry(raw: unknown): MigrationEntry | null {
  if (!isRecord(raw)) return null;
  const status = STATUSES.find((s) => s === raw.status);
  if (
    typeof raw.id !== "string" ||
    typeof raw.projectId !== "string" ||
    typeof raw.version !== "number" ||
    !status ||
    typeof raw.summary !== "string" ||
    typeof raw.publishedBy !== "string" ||
    typeof raw.createdAt !== "string"
  ) {
    return null;
  }
  const parsedStatements = parseSyncStatements(raw.statements);
  return {
    id: raw.id,
    projectId: raw.projectId,
    version: raw.version,
    status,
    summary: raw.summary,
    publishedBy: raw.publishedBy,
    engine: typeof raw.engine === "string" ? raw.engine : "",
    statements: parsedStatements,
    errorMessage: typeof raw.errorMessage === "string" ? raw.errorMessage : undefined,
    rolledBackBy: typeof raw.rolledBackBy === "string" ? raw.rolledBackBy : undefined,
    rolledBackAt: typeof raw.rolledBackAt === "string" ? raw.rolledBackAt : undefined,
    createdAt: raw.createdAt,
  };
}

export function parseMigrations(raw: unknown): MigrationEntry[] {
  if (!Array.isArray(raw)) return [];
  return raw.map(parseMigrationEntry).filter((entry): entry is MigrationEntry => entry !== null);
}

export function parsePublishOutcome(raw: unknown): PublishOutcome {
  if (!isRecord(raw)) {
    return {
      ok: false,
      applied: false,
      message: "No answer from the backend.",
      statements: [],
      hasChanges: false,
      hasDestructive: false,
    };
  }
  const statements = parseSyncStatements(raw.statements);
  const ok = raw.ok === true;
  const migration = parseMigrationEntry(raw.migration) ?? undefined;
  return {
    ok,
    applied: ok && raw.applied === true,
    message: typeof raw.message === "string" ? raw.message : "No answer from the backend.",
    statements,
    hasChanges: raw.hasChanges === true || statements.some((s) => s.sql !== "" && s.action !== "skip"),
    hasDestructive: raw.hasDestructive === true || statements.some((s) => s.destructive === true),
    planFingerprint: typeof raw.planFingerprint === "string" ? raw.planFingerprint : undefined,
    migration,
  };
}

export function parseRollbackOutcome(raw: unknown): RollbackOutcome {
  if (!isRecord(raw)) {
    return { ok: false, rolledBack: false, message: "No answer from the backend.", statements: [] };
  }
  const parsedStatements = parseSyncStatements(raw.statements);
  return {
    ok: raw.ok === true,
    rolledBack: raw.ok === true && raw.rolledBack === true,
    message: typeof raw.message === "string" ? raw.message : "No answer from the backend.",
    statements: parsedStatements,
    migration: parseMigrationEntry(raw.migration) ?? undefined,
    project: parseProject(raw.project) ?? undefined,
  };
}
