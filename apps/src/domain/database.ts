import {
  SSL_MODES,
  defaultSsl,
  redactSsl,
  sslModeDef,
  validateSsl,
  type SslField,
  type SslSettings,
} from "./database-ssl";

/**
 * `available` is false for engines the backend cannot connect to yet; the form lists them as coming soon.
 * `defaultSchema` is the schema tables go in when none is named; "" means the engine has no schema level between the
 * database and its tables (SQLite has one file, MySQL and MariaDB call the database the schema, Oracle uses the user).
 */
export const DB_ENGINES = [
  { id: "sqlite", label: "SQLite", defaultPort: 0, databaseLabel: "Database file", server: false, available: true, defaultSchema: "" },
  { id: "postgres", label: "PostgreSQL", defaultPort: 5432, databaseLabel: "Database", server: true, available: true, defaultSchema: "public" },
  { id: "mysql", label: "MySQL", defaultPort: 3306, databaseLabel: "Database", server: true, available: true, defaultSchema: "" },
  { id: "mariadb", label: "MariaDB", defaultPort: 3306, databaseLabel: "Database", server: true, available: true, defaultSchema: "" },
] as const;

const DEFAULT_SQLITE_FILE = "data/app.db";

export type DbEngineId = (typeof DB_ENGINES)[number]["id"];

/** The password is deliberately not part of this type: it is never stored in project data. */
export interface DbConnection {
  engine: DbEngineId;
  host: string;
  port: number;
  database: string;
  /** Schema inside the database, for engines that have one. Missing in projects saved before schemas were added. */
  schema?: string;
  username: string;
  ssl: SslSettings;
}

export function engineOf(id: DbEngineId) {
  return DB_ENGINES.find((engine) => engine.id === id) ?? DB_ENGINES[0];
}

/**
 * The schema to select once the server has listed the real ones: the one already chosen if it exists, else the
 * engine's default if it exists, else the first. Never a schema that is not in the list.
 */
export function chooseSchema(connection: DbConnection, found: readonly string[]): string {
  if (found.length === 0) return schemaOf(connection);
  const current = schemaOf(connection);
  if (found.includes(current)) return current;
  const fallback = engineOf(connection.engine).defaultSchema;
  return found.includes(fallback) ? fallback : found[0];
}

/** The schema a connection uses: the one entered, else the engine's default. "" when the engine has no schemas. */
export function schemaOf(connection: DbConnection): string {
  const { defaultSchema } = engineOf(connection.engine);
  return defaultSchema === "" ? "" : (connection.schema?.trim() || defaultSchema);
}

export function defaultConnection(engine: DbEngineId = "sqlite"): DbConnection {
  const server = engineOf(engine).server;
  return {
    engine,
    host: server ? "localhost" : "",
    port: engineOf(engine).defaultPort,
    database: server ? "" : DEFAULT_SQLITE_FILE,
    schema: engineOf(engine).defaultSchema,
    username: "",
    ssl: defaultSsl(engine),
  };
}

/** Switches engine and moves the port to the new default unless the user changed it. */
export function changeEngine(connection: DbConnection, engine: DbEngineId): DbConnection {
  const usesDefaultPort = connection.port === engineOf(connection.engine).defaultPort;
  // Engines that share the same modes (MySQL and MariaDB) keep the encryption settings.
  const sameModes = SSL_MODES[engine] === SSL_MODES[connection.engine];
  const next = engineOf(engine);
  const kindChanged = next.server !== engineOf(connection.engine).server;
  return {
    ...connection,
    engine,
    host: next.server ? connection.host || "localhost" : "",
    port: usesDefaultPort ? next.defaultPort : connection.port,
    // A file path and a database name are not interchangeable.
    database: kindChanged ? defaultConnection(engine).database : connection.database,
    ssl: sameModes ? connection.ssl : defaultSsl(engine),
    schema: schemaAfterSwitch(connection, next.defaultSchema),
  };
}

/** A schema the user typed is kept when the new engine has schemas too; the old engine's default is not. */
function schemaAfterSwitch(connection: DbConnection, nextDefault: string): string {
  if (nextDefault === "") return "";
  const typed = connection.schema?.trim() ?? "";
  return typed === "" || typed === engineOf(connection.engine).defaultSchema ? nextDefault : typed;
}

export type ConnectionField = "host" | "port" | "database" | "schema" | "username" | SslField;
type ConnectionErrors = Partial<Record<ConnectionField, string>>;

const HOST = /^[A-Za-z0-9._:-]+$/;
/** Schemas are picked from the list the server returned, so any real name is fine: only reject what cannot be a name. */
function isSchemaName(name: string): boolean {
  if (name.length < 1 || name.length > 63) return false;
  for (const char of name) {
    const code = char.codePointAt(0) ?? 0;
    if (code < 0x20 || code === 0x7f) return false;
  }
  return true;
}

export function validateConnection(connection: DbConnection): ConnectionErrors {
  const engine = engineOf(connection.engine);
  const errors: ConnectionErrors = {};
  if (connection.database.trim() === "") {
    errors.database = `Enter the ${engine.databaseLabel.toLowerCase()}.`;
  }
  if (engine.defaultSchema !== "" && !isSchemaName(schemaOf(connection))) {
    errors.schema = "Pick a schema from the list (63 characters at most).";
  }
  if (!engine.server) return errors;

  const host = connection.host.trim();
  if (host === "") errors.host = "Enter the server host.";
  else if (!HOST.test(host)) errors.host = "Use a host name or IP address, without spaces or slashes.";
  if (!Number.isInteger(connection.port) || connection.port < 1 || connection.port > 65535) {
    errors.port = "Enter a port between 1 and 65535.";
  }
  if (connection.username.trim() === "") errors.username = "Enter the user name.";
  return { ...errors, ...validateSsl(connection.engine, connection.ssl) };
}

export function connectionSummary(connection: DbConnection): string {
  const engine = engineOf(connection.engine);
  if (!engine.server) return `${engine.label} file ${connection.database}`;
  const schema = schemaOf(connection);
  const inSchema = schema !== "" && schema !== engine.defaultSchema ? ` schema ${schema}` : "";
  const base = `${engine.label} at ${connection.host}:${connection.port}/${connection.database}${inSchema}`;
  const mode = sslModeDef(connection.engine, connection.ssl.mode);
  return mode === SSL_MODES[connection.engine][0] ? base : `${base} (${mode.label})`;
}

/** Copy of the connection that is safe to store: private keys and wallets are removed. */
export function redactConnection(connection: DbConnection): DbConnection {
  return { ...connection, ssl: redactSsl(connection.ssl) };
}

export interface ConnectionResult {
  ok: boolean;
  message: string;
  /** The schemas the server reported after a successful test, for engines that have them. */
  schemas?: string[];
}

/** What the backend's POST /api/v1/db/test receives. The password is for this one test and is not stored. */
export interface ConnectionTestPayload {
  engine: DbEngineId;
  host: string;
  port: number;
  database: string;
  username: string;
  password: string;
  ssl: { mode: string; ca: string; cert: string; key: string };
  /** Existing project whose scoped SQLite preflight target must match execution. */
  projectId?: string;
}

export function testPayload(connection: DbConnection, password: string, projectId?: string): ConnectionTestPayload {
  const files = connection.ssl.files;
  const payload: ConnectionTestPayload = {
    engine: connection.engine,
    host: connection.host.trim(),
    port: connection.port,
    database: connection.database.trim(),
    username: connection.username.trim(),
    password,
    ssl: {
      mode: connection.ssl.mode,
      ca: files.ca?.content ?? "",
      cert: files.cert?.content ?? "",
      key: files.key?.content ?? "",
    },
  };
  if (projectId?.trim()) payload.projectId = projectId.trim();
  return payload;
}

/** What to tell the user when the backend answers with a status other than 200. */
export function testFailureMessage(status: number): string {
  if (status === 401) return "Your session has expired. Sign in again, then test the connection.";
  if (status === 429) return "Too many tests. Wait a minute and try again.";
  if (status === 404 || status === 405) return "This page is not served by the Masih Awam backend, so the connection cannot be tested.";
  if (status === 409) return "Install the connector for this database first.";
  if (status === 503) return "The sandbox is unavailable. Check `mawam doctor` or restart the Workspace CLI server.";
  if (status === 403 || status === 415) return "The backend refused the request.";
  return "Cannot reach the backend. Check that it is running.";
}

/** Port for checking a connection. The backend opens the connection, so it can reach the shared network. */
export type ConnectionTester = (
  connection: DbConnection,
  password: string,
  projectId?: string,
) => Promise<ConnectionResult>;

const SCHEMA_NAME_PATTERN = /^[A-Za-z_][A-Za-z0-9_]*$/;

/** True when the project's database engine supports multiple schemas (PostgreSQL). */
export function supportsSchemas(project: { database?: Pick<DbConnection, "engine"> }): boolean {
  return project.database?.engine === "postgres";
}

/** Ordered list of schemas for a PostgreSQL project, including any schema used by tables. */
export function projectSchemas(project: {
  database?: Pick<DbConnection, "engine" | "schema">;
  schemas?: readonly string[];
  elements: readonly { kind: string; schema?: string }[];
}): string[] {
  if (!supportsSchemas(project)) return [];
  const seen = new Set<string>();
  const list: string[] = [];
  const add = (name: string | undefined) => {
    const trimmed = name?.trim();
    if (!trimmed || seen.has(trimmed)) return;
    seen.add(trimmed);
    list.push(trimmed);
  };
  if (project.schemas === undefined) {
    add("public");
  } else {
    for (const s of project.schemas) add(s);
  }
  for (const el of project.elements) {
    if (el.kind === "entity") add(el.schema);
  }
  return list;
}

/** Effective schema of a table in a project ("" for engines without schemas). */
export function entitySchema(
  entity: { schema?: string },
  project: { database?: Pick<DbConnection, "engine" | "schema">; schemas?: readonly string[] },
): string {
  if (!supportsSchemas(project)) return "";
  return entity.schema?.trim() || project.schemas?.[0]?.trim() || "public";
}

/** Validates a new or renamed PostgreSQL schema name. Returns an error message, or null when valid. */
export function validateSchemaName(name: string, existing: readonly string[]): string | null {
  const trimmed = name.trim();
  if (!trimmed) return "Schema name cannot be empty.";
  if (trimmed.length > 63) return "Schema name must be 63 characters or less.";
  if (!SCHEMA_NAME_PATTERN.test(trimmed)) {
    return "Use letters, digits, and underscores, starting with a letter or underscore.";
  }
  const lower = trimmed.toLowerCase();
  if (lower.startsWith("pg_") || lower === "information_schema") {
    return "That schema name is reserved by PostgreSQL.";
  }
  if (existing.some((item) => item.toLowerCase() === lower)) {
    return `Schema "${trimmed}" already exists.`;
  }
  return null;
}
