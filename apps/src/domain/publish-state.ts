import { projectSchemas, supportsSchemas } from "./database";
import { buildApplyTables } from "./database-apply";
import type { Project } from "./project";

export type PublishButtonState =
  | { status: "checking" }
  | { status: "publishing" }
  | { status: "up_to_date" }
  | { status: "changes"; changeCount?: number; warningCount?: number }
  | { status: "errors"; errorCount: number; warningCount?: number };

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

/** JSON with its keys in order, so the same project reads the same whichever side wrote it. */
export function stableStringify(value: unknown): string {
  return JSON.stringify(value, (_key, v: unknown) =>
    v && typeof v === "object" && !Array.isArray(v) ? Object.fromEntries(Object.entries(v as Record<string, unknown>).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0))) : v,
  );
}

/** Deterministic signature for non-database projects (app/library/service) used to track simulated publish state. */
/** Changes whenever the code generated from a project changes in kind, so an app built by an older generator asks to be published again. */
const GENERATOR_VERSION = 2;

export function projectPublishSignature(project: Project): string {
  const text = stableStringify({
    generator: GENERATOR_VERSION,
    name: project.name,
    designSystemId: project.designSystemId ?? null,
    redis: project.redis ?? null,
    elements: project.elements,
    imports: project.imports ?? [],
    serviceImports: project.serviceImports ?? [],
  });
  return `${text.length}:${fnv1a(text, 0x811c9dc5)}${fnv1a(text, 0x01000193)}`;
}

/** A short fingerprint of a long text (32 bits, two seeds), enough to tell one saved project from another. */
function fnv1a(text: string, seed: number): string {
  let hash = seed >>> 0;
  for (let i = 0; i < text.length; i += 1) {
    hash ^= text.charCodeAt(i);
    hash = Math.imul(hash, 0x01000193) >>> 0;
  }
  return hash.toString(16).padStart(8, "0");
}

export function resolvePublishButtonState({
  project,
  errorCount,
  warningCount = 0,
  dbSync,
  lastSimulatedSignature,
}: {
  project: Project;
  errorCount: number;
  warningCount?: number;
  dbSync: PublishSyncSnapshot | null;
  lastSimulatedSignature: string | null;
}): PublishButtonState {
  if (errorCount > 0) {
    return { status: "errors", errorCount, ...(warningCount > 0 ? { warningCount } : {}) };
  }

  if (project.database) {
    if (!dbSync || dbSync.status === "idle" || dbSync.status === "checking") {
      return { status: "checking" };
    }
    if (dbSync.status === "error") {
      return { status: "changes", ...(warningCount > 0 ? { warningCount } : {}) };
    }
    if (databaseSchemaSignature(project) !== dbSync.checkedSignature) {
      return { status: "changes", ...(warningCount > 0 ? { warningCount } : {}) };
    }
    if (dbSync.serverHasChanges) {
      return { status: "changes", changeCount: dbSync.serverChangeCount, ...(warningCount > 0 ? { warningCount } : {}) };
    }
    return { status: "up_to_date" };
  }

  if (lastSimulatedSignature === projectPublishSignature(project)) {
    return { status: "up_to_date" };
  }
  return { status: "changes", ...(warningCount > 0 ? { warningCount } : {}) };
}
