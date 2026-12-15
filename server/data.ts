import { createHash, randomUUID } from "node:crypto";
import type { EntityElement } from "../apps/src/domain/model.ts";
import type { Project } from "../apps/src/domain/project.ts";
import type { DataColumn, DataRow } from "../apps/src/domain/data.ts";
import type { ApplyStatement } from "../apps/src/domain/database-apply.ts";
import type { MigrationEntry, PublishOutcome, RollbackOutcome } from "../apps/src/domain/migrations.ts";
import type { QueryExecutionResult, QueryHistoryEntry, SqlColumn } from "../apps/src/domain/sql-query.ts";
import { state, type TableRowRecord } from "./state.ts";

function entitiesOf(project: Project): EntityElement[] {
  return project.elements.filter((el): el is EntityElement => el.kind === "entity");
}

function columnsForEntity(entity: EntityElement): DataColumn[] {
  const cols: DataColumn[] = [{ name: "Id", type: "text", nullable: false, readOnly: true }];
  for (const attr of entity.attributes) {
    cols.push({
      name: attr.name,
      type: attr.dataType,
      nullable: !attr.mandatory,
      readOnly: false,
    });
  }
  if (entity.trackTimes) {
    cols.push({ name: "CreatedAt", type: "datetime", nullable: false, readOnly: true });
    cols.push({ name: "UpdatedAt", type: "datetime", nullable: false, readOnly: true });
  }
  return cols;
}

function rowToArray(columns: DataColumn[], row: TableRowRecord): DataRow {
  return columns.map((c) => (row[c.name] !== undefined ? row[c.name] : null));
}

export function handleDataRequest(
  project: Project,
  body: {
    action?: string;
    schema?: string;
    table?: string;
    limit?: number;
    offset?: number;
    search?: string;
    sort?: string;
    desc?: boolean;
    values?: Record<string, string>;
    id?: string;
    tables?: Array<{ table?: string; name?: string; columns?: Array<{ name: string; type?: string }> }>;
    dryRun?: boolean;
  },
): Record<string, unknown> {
  state.seedRowsForProject(project);
  const projectTables = state.tableRows.get(project.id) ?? new Map<string, TableRowRecord[]>();
  const entities = entitiesOf(project);

  if (body.action === "schemas") {
    const schemas = project.schemas && project.schemas.length > 0 ? project.schemas : ["public"];
    return { ok: true, message: "Schemas loaded.", schemas };
  }

  if (body.action === "apply") {
    const tables = body.tables ?? [];
    const statements: ApplyStatement[] = tables.map((t) => {
      const name = t.table ?? t.name ?? "table";
      return {
        table: name,
        action: "create table",
        sql: `CREATE TABLE IF NOT EXISTS "${name}" ("Id" TEXT PRIMARY KEY);`,
        reason: "Ensures table exists in workspace store.",
      };
    });
    if (!body.dryRun) {
      for (const t of tables) {
        const name = (t.table ?? t.name ?? "").toLowerCase();
        if (name && !projectTables.has(name)) {
          projectTables.set(name, []);
        }
      }
    }
    return {
      ok: true,
      applied: !body.dryRun,
      message: body.dryRun ? "Preview ready." : "Tables applied to workspace store.",
      statements,
    };
  }

  const tableName = (body.table ?? "").trim();
  const entity = entities.find((e) => e.name.toLowerCase() === tableName.toLowerCase());
  if (!entity) {
    return { ok: true, message: "Table not modeled yet.", exists: false, writable: false, columns: [], rows: [], total: 0 };
  }
  const columns = columnsForEntity(entity);
  const rows = projectTables.get(entity.name.toLowerCase()) ?? [];

  if (body.action === "insert") {
    const id = body.values?.Id?.trim() || randomUUID().slice(0, 8);
    const now = new Date().toISOString();
    const record: TableRowRecord = { Id: id, ...(body.values ?? {}) };
    if (entity.trackTimes) {
      record.CreatedAt = now;
      record.UpdatedAt = now;
    }
    rows.push(record);
    projectTables.set(entity.name.toLowerCase(), rows);
    return { ok: true, message: "Row inserted.", id, exists: true, writable: true, columns, rows: [], total: rows.length };
  }

  if (body.action === "update") {
    const target = rows.find((r) => r.Id === body.id);
    if (!target) {
      return { ok: false, message: "Row not found.", exists: true, writable: true, columns, rows: [], total: rows.length };
    }
    Object.assign(target, body.values ?? {});
    if (entity.trackTimes) target.UpdatedAt = new Date().toISOString();
    return { ok: true, message: "Row updated.", id: target.Id ?? "", exists: true, writable: true, columns, rows: [], total: rows.length };
  }

  if (body.action === "delete") {
    const next = rows.filter((r) => r.Id !== body.id);
    projectTables.set(entity.name.toLowerCase(), next);
    return { ok: true, message: "Row deleted.", id: body.id ?? "", exists: true, writable: true, columns, rows: [], total: next.length };
  }

  const search = (body.search ?? "").trim().toLowerCase();
  let filtered = search
    ? rows.filter((r) => Object.values(r).some((v) => v !== null && v.toLowerCase().includes(search)))
    : [...rows];

  if (body.sort) {
    const sortCol = body.sort;
    const dir = body.desc ? -1 : 1;
    filtered.sort((a, b) => (a[sortCol] ?? "").localeCompare(b[sortCol] ?? "") * dir);
  }
  const total = filtered.length;
  const offset = Math.max(0, Number(body.offset) || 0);
  const limit = Math.min(200, Math.max(1, Number(body.limit) || 50));
  filtered = filtered.slice(offset, offset + limit);

  return {
    ok: true,
    message: "Loaded.",
    exists: true,
    writable: true,
    columns,
    rows: filtered.map((r) => rowToArray(columns, r)),
    total,
    id: "",
  };
}

function buildStatements(project: Project): ApplyStatement[] {
  const entities = entitiesOf(project);
  return entities.map((entity) => {
    const cols = columnsForEntity(entity)
      .map((c) => `  "${c.name}" ${c.type.toUpperCase()}${c.nullable ? "" : " NOT NULL"}`)
      .join(",\n");
    return {
      table: entity.name,
      action: "create table",
      sql: `CREATE TABLE IF NOT EXISTS "${entity.name}" (\n${cols}\n);`,
      reason: `Synchronize entity ${entity.name}`,
    };
  });
}

export function handlePublish(
  project: Project,
  options: { dryRun?: boolean; confirmDestructive?: boolean; planFingerprint?: string },
  publishedBy: string,
): PublishOutcome {
  const statements = buildStatements(project);
  const sig = createHash("sha256")
    .update(JSON.stringify(statements.map((s) => s.sql)))
    .digest("hex")
    .slice(0, 16);
  const prevSig = state.publishedSignatures.get(project.id);
  const hasChanges = prevSig !== sig && statements.length > 0;

  if (options.dryRun) {
    return {
      ok: true,
      applied: false,
      hasChanges,
      hasDestructive: false,
      planFingerprint: sig,
      message: hasChanges
        ? `${statements.length} schema statement(s) ready to publish.`
        : "Database schema is up to date.",
      statements,
    };
  }

  state.publishedSignatures.set(project.id, sig);
  state.seedRowsForProject(project);
  const existing = state.migrations.get(project.id) ?? [];
  const version = (existing[0]?.version ?? 0) + 1;
  const entry: MigrationEntry = {
    id: randomUUID(),
    projectId: project.id,
    version,
    status: "applied",
    summary: `Published ${statements.length} table(s)`,
    publishedBy,
    engine: project.database?.engine ?? "sqlite",
    statements,
    createdAt: new Date().toISOString(),
  };
  state.migrations.set(project.id, [entry, ...existing]);

  return {
    ok: true,
    applied: true,
    hasChanges,
    hasDestructive: false,
    planFingerprint: sig,
    message: `Applied migration v${version}.`,
    statements,
    migration: entry,
  };
}

export function handleRollback(
  project: Project,
  migrationId: string,
  options: { dryRun?: boolean; restoreModel?: boolean },
  userEmail: string,
): { status: number; body: RollbackOutcome | Record<string, unknown> } {
  const list = state.migrations.get(project.id) ?? [];
  const target = list.find((m) => m.id === migrationId);
  if (!target) {
    return { status: 404, body: { error: "not_found" } };
  }
  if (target.status !== "applied") {
    return { status: 409, body: { error: "not_applied" } };
  }
  const statements: ApplyStatement[] = target.statements.map((s) => ({
    table: s.table,
    action: "drop table",
    sql: `DROP TABLE IF EXISTS "${s.table}";`,
    reason: `Rollback v${target.version}`,
  }));
  if (options.dryRun) {
    return {
      status: 200,
      body: { ok: true, rolledBack: false, message: `Dry-run rollback for v${target.version}.`, statements, migration: target },
    };
  }
  target.status = "rolled_back";
  target.rolledBackBy = userEmail;
  target.rolledBackAt = new Date().toISOString();
  state.publishedSignatures.delete(project.id);
  return {
    status: 200,
    body: { ok: true, rolledBack: true, message: `Rolled back migration v${target.version}.`, statements, migration: target },
  };
}

export function handleSqlQuery(
  project: Project,
  payload: { sql?: string; schema?: string; readOnly?: boolean; maxRows?: number; confirmDestructive?: boolean },
  executedBy: string,
): { status: number; body: QueryExecutionResult | Record<string, unknown> } {
  const sql = (payload.sql ?? "").trim();
  if (!sql) {
    return { status: 400, body: { error: "empty_sql" } };
  }
  const start = Date.now();
  state.seedRowsForProject(project);
  const projectTables = state.tableRows.get(project.id) ?? new Map<string, TableRowRecord[]>();
  const entities = entitiesOf(project);

  const selectMatch = /^select\s+\*\s+from\s+"?([A-Za-z0-9_]+)"?/i.exec(sql);
  const showTables = /^show\s+tables/i.test(sql) || /information_schema\.tables/i.test(sql);

  let columns: SqlColumn[] = [];
  let rows: (string | null)[][] = [];
  let message = "Query executed.";
  let commandTag = "SELECT 0";

  if (showTables) {
    columns = [{ name: "table_name", type: "text", nullable: false, readOnly: true }];
    rows = entities.map((e) => [e.name]);
    commandTag = `SELECT ${rows.length}`;
  } else if (selectMatch) {
    const targetName = selectMatch[1];
    const entity = entities.find((e) => e.name.toLowerCase() === targetName.toLowerCase());
    if (entity) {
      const entityCols = columnsForEntity(entity);
      columns = entityCols.map((c) => ({ name: c.name, type: c.type, nullable: c.nullable, readOnly: c.readOnly }));
      const stored = projectTables.get(entity.name.toLowerCase()) ?? [];
      const limit = Math.min(500, Math.max(1, Number(payload.maxRows) || 100));
      rows = stored.slice(0, limit).map((r) => rowToArray(entityCols, r));
      commandTag = `SELECT ${rows.length}`;
    } else {
      message = `Table "${targetName}" was not found in project entities.`;
    }
  } else {
    columns = [{ name: "result", type: "text", nullable: false, readOnly: true }];
    rows = [["ok"]];
    commandTag = "OK";
  }

  const durationMs = Math.max(1, Date.now() - start);
  const historyEntry: QueryHistoryEntry = {
    id: randomUUID(),
    projectId: project.id,
    executedBy,
    engine: project.database?.engine ?? "sqlite",
    schema: payload.schema,
    sql,
    readOnly: payload.readOnly !== false,
    status: "ok",
    rowCount: rows.length,
    rowsAffected: 0,
    durationMs,
    createdAt: new Date().toISOString(),
  };
  const existing = state.queryHistory.get(project.id) ?? [];
  state.queryHistory.set(project.id, [historyEntry, ...existing].slice(0, 50));

  return {
    status: 200,
    body: {
      ok: true,
      message,
      columns,
      rows,
      rowsAffected: 0,
      truncated: false,
      durationMs,
      commandTag,
      history: historyEntry,
    },
  };
}
