import { projectSchemas, supportsSchemas } from "./database";
import { buildApplyTables } from "./database-apply";
import type { Project } from "./project";

export type PublishButtonState =
  | { status: "checking" }
  | { status: "up_to_date" }
  | { status: "changes"; changeCount?: number }
  | { status: "errors"; errorCount: number };

export interface PublishSyncSnapshot {
  status: "idle" | "checking" | "ready" | "error";
  serverHasChanges: boolean;
  serverChangeCount: number;
  checkedSignature: string | null;
  errorMessage?: string | null;
}

/** Stable identifier for the project's database connection target. */
export function databaseConnectionKey(project: Project): string {
  const db = project.database;
  if (!db) return "";
  return [
    db.engine,
    db.host ?? "",
    db.port ?? "",
    db.database ?? "",
    db.schema ?? "",
    db.username ?? "",
  ].join("|");
}

/**
 * Deterministic signature of the database schema model.
 * Purely visual changes (diagram positions, routes, folders, description) do not affect this signature.
 */
export function databaseSchemaSignature(project: Project): string {
  const defaultSchema = project.database?.engine === "postgres" ? project.database.schema?.trim() || "public" : "";
  const schemas = supportsSchemas(project) ? [...projectSchemas(project)].sort() : [];
  const tables = buildApplyTables(project.elements, defaultSchema)
    .map((table) => ({
      schema: table.schema ?? "",
      name: table.name,
      columns: table.columns.map((col) => ({
        name: col.name,
        type: col.type,
        length: col.length,
        mandatory: col.mandatory,
        default: col.default,
        autoNumber: col.autoNumber,
        unique: col.unique,
        refSchema: col.refSchema ?? "",
        refTable: col.refTable,
        deleteRule: col.deleteRule,
        system: col.system,
      })),
    }))
    .sort((a, b) => `${a.schema}.${a.name}`.localeCompare(`${b.schema}.${b.name}`));

  return JSON.stringify({
    conn: databaseConnectionKey(project),
    schemas,
    tables,
  });
}

/** Deterministic signature for non-database projects (app/library/service) used to track simulated publish state. */
export function projectPublishSignature(project: Project): string {
  return JSON.stringify({
    name: project.name,
    designSystemId: project.designSystemId ?? null,
    redis: project.redis ?? null,
    elements: project.elements,
    imports: project.imports ?? [],
    serviceImports: project.serviceImports ?? [],
  });
}

export function resolvePublishButtonState({
  project,
  errorCount,
  dbSync,
  lastSimulatedSignature,
}: {
  project: Project;
  errorCount: number;
  dbSync: PublishSyncSnapshot | null;
  lastSimulatedSignature: string | null;
}): PublishButtonState {
  if (errorCount > 0) {
    return { status: "errors", errorCount };
  }

  if (project.database) {
    if (!dbSync || dbSync.status === "idle" || dbSync.status === "checking") {
      return { status: "checking" };
    }
    if (dbSync.status === "error") {
      return { status: "changes" };
    }
    if (databaseSchemaSignature(project) !== dbSync.checkedSignature) {
      return { status: "changes" };
    }
    if (dbSync.serverHasChanges) {
      return { status: "changes", changeCount: dbSync.serverChangeCount };
    }
    return { status: "up_to_date" };
  }

  if (lastSimulatedSignature === projectPublishSignature(project)) {
    return { status: "up_to_date" };
  }
  return { status: "changes" };
}
