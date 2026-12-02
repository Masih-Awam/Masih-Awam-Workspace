package codegen

import (
	"fmt"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func emitNodeRepositories(ir IRProject) []toolchain.File {
	files := []toolchain.File{
		{Path: "src/repository/db.ts", Content: emitRepoDB(ir)},
		{Path: "src/repository/errors.ts", Content: emitRepoErrors()},
		{Path: "src/repository/services/index.ts", Content: generatedHeader + "export {};\n"},
	}

	var actionsExports strings.Builder
	actionsExports.WriteString(generatedHeader)
	if len(ir.RepositoryActions) == 0 {
		actionsExports.WriteString("export {};\n")
	} else {
		for _, ra := range ir.RepositoryActions {
			raPath := JoinFilePath("src/repository/actions", ir.FolderPath(ra.FolderID), ToKebab(ra.Name)+".repository.ts")
			files = append(files, toolchain.File{
				Path:    raPath,
				Content: emitRepoAction(ir, raPath, ra),
			})
			rel := RelativeImport("src/repository/actions/index.ts", strings.TrimSuffix(raPath, ".ts")+".js")
			actionsExports.WriteString(fmt.Sprintf("export { %s, type %sInput, type %sOutput } from %q;\n", ToCamel(ra.Name), ToPascal(ra.Name), ToPascal(ra.Name), rel))
		}
	}
	files = append(files, toolchain.File{Path: "src/repository/actions/index.ts", Content: actionsExports.String()})

	repoIndex := generatedHeader + `export { createDatabasePool, InMemoryDatabase, type DatabasePort, type QueryResult } from "./db.js";
export { RepositoryError, toRepositoryError } from "./errors.js";
export * from "./actions/index.js";
export * from "./structures/index.js";
export * from "./services/index.js";
`
	files = append(files, toolchain.File{Path: "src/repository/index.ts", Content: repoIndex})
	return files
}

func emitRepoErrors() string {
	return generatedHeader + `export class RepositoryError extends Error {
  public readonly code: string;
  public readonly statusCode: number;
  public readonly cause?: unknown;

  constructor(code: string, message: string, statusCode = 500, cause?: unknown) {
    super(message);
    this.name = "RepositoryError";
    this.code = code;
    this.statusCode = statusCode;
    this.cause = cause;
  }
}

export function toRepositoryError(err: unknown, code = "REPOSITORY_ERROR", statusCode = 500): RepositoryError {
  if (err instanceof RepositoryError) {
    return err;
  }
  const message = err instanceof Error ? err.message : String(err);
  return new RepositoryError(code, message, statusCode, err);
}
`
}

func emitRepoDB(ir IRProject) string {
	return generatedHeader + fmt.Sprintf(`export interface QueryResult<T = Record<string, unknown>> {
  rows: T[];
  rowCount: number;
}

export interface DatabasePort {
  query<T = Record<string, unknown>>(sql: string, params?: unknown[]): Promise<QueryResult<T>>;
  close(): Promise<void>;
}

/** In-memory DatabasePort for fast unit tests without a running database server. */
export class InMemoryDatabase implements DatabasePort {
  private readonly tables = new Map<string, Record<string, unknown>[]>();
  private seq = 1;

  public insert(table: string, row: Record<string, unknown>): Record<string, unknown> {
    const rows = this.tables.get(table) ?? [];
    const next = { id: this.seq++, ...row };
    rows.push(next);
    this.tables.set(table, rows);
    return next;
  }

  public all(table: string): Record<string, unknown>[] {
    return [...(this.tables.get(table) ?? [])];
  }

  public findById(table: string, id: unknown): Record<string, unknown> | undefined {
    return (this.tables.get(table) ?? []).find((r) => String(r.id) === String(id));
  }

  public updateById(table: string, id: unknown, patch: Record<string, unknown>): Record<string, unknown> | undefined {
    const rows = this.tables.get(table) ?? [];
    const idx = rows.findIndex((r) => String(r.id) === String(id));
    if (idx === -1) return undefined;
    rows[idx] = { ...rows[idx], ...patch };
    return rows[idx];
  }

  public deleteById(table: string, id: unknown): boolean {
    const rows = this.tables.get(table) ?? [];
    const next = rows.filter((r) => String(r.id) !== String(id));
    this.tables.set(table, next);
    return next.length !== rows.length;
  }

  public async query<T = Record<string, unknown>>(
    _sql: string,
    _params: unknown[] = [],
  ): Promise<QueryResult<T>> {
    return { rows: [], rowCount: 0 };
  }

  public async close(): Promise<void> {}
}

export async function createDatabasePool(): Promise<DatabasePort> {
  const engine = process.env.DB_ENGINE ?? %q;
  const dsn = process.env.DATABASE_URL;
  if (!dsn) {
    return new InMemoryDatabase();
  }
  if (engine === "mysql" || engine === "mariadb") {
    const mysql = await import("mysql2/promise");
    const pool = mysql.createPool(dsn);
    return {
      async query<T = Record<string, unknown>>(sql: string, params: unknown[] = []): Promise<QueryResult<T>> {
        const [rows] = await pool.execute(sql, params as (string | number | boolean | null)[]);
        const list = Array.isArray(rows) ? (rows as T[]) : [];
        return { rows: list, rowCount: list.length };
      },
      async close() {
        await pool.end();
      },
    };
  }
  const { Pool } = await import("pg");
  const pool = new Pool({ connectionString: dsn });
  return {
    async query<T = Record<string, unknown>>(sql: string, params: unknown[] = []): Promise<QueryResult<T>> {
      const res = await pool.query(sql, params);
      return { rows: res.rows as T[], rowCount: res.rowCount ?? res.rows.length };
    },
    async close() {
      await pool.end();
    },
  };
}
`, ir.DatabaseEngine)
}
