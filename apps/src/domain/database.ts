import {
  SSL_MODES,
  defaultSsl,
  redactSsl,
  sslModeDef,
  validateSsl,
  type SslField,
  type SslSettings,
} from "./database-ssl";

export const DB_ENGINES = [
  { id: "sqlite", label: "SQLite", defaultPort: 0, databaseLabel: "Database file", server: false },
  { id: "postgres", label: "PostgreSQL", defaultPort: 5432, databaseLabel: "Database", server: true },
  { id: "mysql", label: "MySQL", defaultPort: 3306, databaseLabel: "Database", server: true },
  { id: "mariadb", label: "MariaDB", defaultPort: 3306, databaseLabel: "Database", server: true },
  { id: "sqlserver", label: "SQL Server", defaultPort: 1433, databaseLabel: "Database", server: true },
  { id: "oracle", label: "Oracle", defaultPort: 1521, databaseLabel: "Service name", server: true },
] as const;

const DEFAULT_SQLITE_FILE = "data/app.db";

export type DbEngineId = (typeof DB_ENGINES)[number]["id"];

/** The password is deliberately not part of this type: it is never stored in project data. */
export interface DbConnection {
  engine: DbEngineId;
  host: string;
  port: number;
  database: string;
  username: string;
  ssl: SslSettings;
}

export function engineOf(id: DbEngineId) {
  return DB_ENGINES.find((engine) => engine.id === id) ?? DB_ENGINES[0];
}

export function defaultConnection(engine: DbEngineId = "sqlite"): DbConnection {
  const server = engineOf(engine).server;
  return {
    engine,
    host: server ? "localhost" : "",
    port: engineOf(engine).defaultPort,
    database: server ? "" : DEFAULT_SQLITE_FILE,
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
  };
}

export type ConnectionField = "host" | "port" | "database" | "username" | SslField;
export type ConnectionErrors = Partial<Record<ConnectionField, string>>;

const HOST = /^[A-Za-z0-9._:-]+$/;

export function validateConnection(connection: DbConnection): ConnectionErrors {
  const engine = engineOf(connection.engine);
  const errors: ConnectionErrors = {};
  if (connection.database.trim() === "") {
    errors.database = `Enter the ${engine.databaseLabel.toLowerCase()}.`;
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
  const base = `${engine.label} at ${connection.host}:${connection.port}/${connection.database}`;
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
  /** True when no real connection was attempted. */
  simulated: boolean;
}

/** Port for checking a connection. The real implementation lives behind the backend. */
export type ConnectionTester = (
  connection: DbConnection,
  password: string,
) => Promise<ConnectionResult>;
