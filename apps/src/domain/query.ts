import type { EntityElement } from "./model";

export type JoinType = "INNER" | "LEFT" | "RIGHT";
export type AggregateFilterOp = "=" | "!=" | "<" | "<=" | ">" | ">=" | "LIKE" | "ILIKE" | "IN" | "IS NULL" | "IS NOT NULL";
export type AggregateMetricFn = "COUNT" | "SUM" | "AVG" | "MIN" | "MAX";
export type SortDirection = "ASC" | "DESC";

export const JOIN_TYPES: readonly JoinType[] = ["INNER", "LEFT", "RIGHT"];
export const FILTER_OPS: readonly AggregateFilterOp[] = ["=", "!=", "<", "<=", ">", ">=", "LIKE", "ILIKE", "IN", "IS NULL", "IS NOT NULL"];
export const METRIC_FNS: readonly AggregateMetricFn[] = ["COUNT", "SUM", "AVG", "MIN", "MAX"];

export interface AggregateJoin {
  id: string;
  entityId: string;
  alias: string;
  joinType: JoinType;
  onLeft: string;
  onRight: string;
}

export interface AggregateFilter {
  id: string;
  column: string;
  op: AggregateFilterOp;
  valueExpr: string;
}

export interface AggregateMetric {
  id: string;
  fn: AggregateMetricFn;
  column: string;
  alias: string;
}

export interface AggregateSort {
  id: string;
  column: string;
  direction: SortDirection;
}

export interface SqlParam {
  id: string;
  name: string;
  valueExpr: string;
}

function readJsonArray<T>(raw: string | undefined): T[] {
  if (!raw?.trim()) return [];
  try {
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? (parsed as T[]) : [];
  } catch {
    return [];
  }
}

export const readAggregateJoins = (props: Record<string, string>): AggregateJoin[] => readJsonArray<AggregateJoin>(props.joins);
export const readAggregateFilters = (props: Record<string, string>): AggregateFilter[] => readJsonArray<AggregateFilter>(props.filters);
export const readAggregateMetrics = (props: Record<string, string>): AggregateMetric[] => readJsonArray<AggregateMetric>(props.metrics);
export const readAggregateSorts = (props: Record<string, string>): AggregateSort[] => readJsonArray<AggregateSort>(props.sorts);
export const readSqlParams = (props: Record<string, string>): SqlParam[] => readJsonArray<SqlParam>(props.params);

const SAFE_IDENT = /^[A-Za-z_][A-Za-z0-9_]*$/;

export function isValidIdent(name: string): boolean {
  return SAFE_IDENT.test(name.trim());
}

export function quoteIdent(name: string, engine: string): string {
  const trimmed = name.trim();
  if (!SAFE_IDENT.test(trimmed)) {
    throw new Error(`Invalid SQL identifier "${name}". Use letters, numbers, and underscores only.`);
  }
  return engine === "mysql" || engine === "mariadb" ? `\`${trimmed}\`` : `"${trimmed}"`;
}

function quoteTableRef(schema: string, table: string, engine: string): string {
  const qTable = quoteIdent(table, engine);
  return schema.trim() ? `${quoteIdent(schema, engine)}.${qTable}` : qTable;
}

function quoteColRef(colRef: string, defaultAlias: string, engine: string): string {
  const trimmed = colRef.trim();
  if (trimmed === "*") return "*";
  const parts = trimmed.split(".");
  if (parts.length === 1) {
    return `${quoteIdent(defaultAlias, engine)}.${quoteIdent(parts[0], engine)}`;
  }
  if (parts.length === 2) {
    return `${quoteIdent(parts[0], engine)}.${quoteIdent(parts[1], engine)}`;
  }
  throw new Error(`Invalid column reference "${colRef}". Expected "Column" or "Alias.Column".`);
}

function toSqlParamValue(value: unknown): string | null {
  if (value === null || value === undefined) return null;
  if (typeof value === "boolean") return value ? "true" : "false";
  if (typeof value === "object") return JSON.stringify(value);
  return String(value);
}

export interface CompiledQuery {
  sql: string;
  params: (string | null)[];
  error?: string;
}

export interface AggregateCompileInput {
  entity: EntityElement;
  primarySchema: string;
  entityMap: ReadonlyMap<string, { entity: EntityElement; schema: string }>;
  props: Record<string, string>;
  engine: string;
  evaluateExpr?: (expr: string) => unknown;
}

/**
 * Compiles an Aggregate node's joins, filters, grouping, aggregations, sorting, and pagination
 * into a strictly parameterized SQL statement with zero string interpolation of runtime values.
 */
export function compileAggregateSql({
  entity,
  primarySchema,
  entityMap,
  props,
  engine,
  evaluateExpr,
}: AggregateCompileInput): CompiledQuery {
  try {
    const isPg = engine === "postgres" || engine === "postgresql";
    const primaryAlias = (props.alias?.trim() || entity.name).trim();
    const qPrimaryAlias = quoteIdent(primaryAlias, engine);
    const params: (string | null)[] = [];
    const bind = (val: string | null): string => {
      params.push(val);
      return isPg ? `$${params.length}` : "?";
    };

    const joins = readAggregateJoins(props);
    const filters = readAggregateFilters(props);
    const metrics = readAggregateMetrics(props);
    const sorts = readAggregateSorts(props);
    const groupCols = (props.groupBy ?? "")
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    const distinct = props.distinct === "true";
    const includeDeleted = props.includeDeleted === "true";

    // SELECT clause
    const selectParts: string[] = [];
    if (metrics.length > 0 || groupCols.length > 0) {
      for (const g of groupCols) {
        selectParts.push(quoteColRef(g, primaryAlias, engine));
      }
      for (const m of metrics) {
        const fn = METRIC_FNS.includes(m.fn) ? m.fn : "COUNT";
        const colExpr = m.column.trim() === "*" && fn === "COUNT" ? "*" : quoteColRef(m.column, primaryAlias, engine);
        const aliasExpr = m.alias.trim() ? ` AS ${quoteIdent(m.alias, engine)}` : "";
        selectParts.push(`${fn}(${colExpr})${aliasExpr}`);
      }
    } else {
      selectParts.push(`${qPrimaryAlias}.*`);
      for (const j of joins) {
        const jAlias = (j.alias || entityMap.get(j.entityId)?.entity.name || "").trim();
        if (jAlias) selectParts.push(`${quoteIdent(jAlias, engine)}.*`);
      }
    }

    const fromClause = `FROM ${quoteTableRef(primarySchema, entity.name, engine)} AS ${qPrimaryAlias}`;

    // JOIN clauses & soft-delete tracking
    const softDeletedAliases: string[] = [];
    if (!includeDeleted && entity.deleteMode === "soft") {
      softDeletedAliases.push(primaryAlias);
    }

    const joinClauses: string[] = [];
    for (const j of joins) {
      const target = entityMap.get(j.entityId);
      if (!target) {
        return { sql: "", params: [], error: `Joined table "${j.entityId}" no longer exists.` };
      }
      const jType: JoinType = JOIN_TYPES.includes(j.joinType) ? j.joinType : "INNER";
      const jAlias = (j.alias || target.entity.name).trim();
      const qJAlias = quoteIdent(jAlias, engine);
      const leftRef = quoteColRef(j.onLeft, primaryAlias, engine);
      const rightRef = quoteColRef(j.onRight, jAlias, engine);
      joinClauses.push(`${jType} JOIN ${quoteTableRef(target.schema, target.entity.name, engine)} AS ${qJAlias} ON ${leftRef} = ${rightRef}`);
      if (!includeDeleted && target.entity.deleteMode === "soft" && jType === "INNER") {
        softDeletedAliases.push(jAlias);
      }
    }

    // WHERE clauses
    const whereClauses: string[] = [];
    for (const alias of softDeletedAliases) {
      whereClauses.push(`${quoteIdent(alias, engine)}.${quoteIdent("DeletedAt", engine)} IS NULL`);
    }

    for (const f of filters) {
      const colSql = quoteColRef(f.column, primaryAlias, engine);
      const op: AggregateFilterOp = FILTER_OPS.includes(f.op) ? f.op : "=";
      if (op === "IS NULL" || op === "IS NOT NULL") {
        whereClauses.push(`${colSql} ${op}`);
        continue;
      }
      const rawVal = evaluateExpr ? evaluateExpr(f.valueExpr) : `@${f.valueExpr.trim() || "value"}`;
      if (op === "IN") {
        const items = Array.isArray(rawVal)
          ? rawVal
          : String(rawVal ?? "")
              .split(",")
              .map((s) => s.trim())
              .filter((s) => s !== "");
        if (items.length === 0) {
          whereClauses.push("1 = 0");
        } else {
          const placeholders = items.map((item) => bind(toSqlParamValue(item)));
          whereClauses.push(`${colSql} IN (${placeholders.join(", ")})`);
        }
        continue;
      }
      if (!isPg && op === "ILIKE") {
        whereClauses.push(`LOWER(${colSql}) LIKE LOWER(${bind(toSqlParamValue(rawVal))})`);
      } else {
        whereClauses.push(`${colSql} ${op} ${bind(toSqlParamValue(rawVal))}`);
      }
    }

    const parts: string[] = [
      `SELECT ${distinct ? "DISTINCT " : ""}${selectParts.join(", ")}`,
      fromClause,
      ...joinClauses,
    ];
    if (whereClauses.length > 0) parts.push(`WHERE ${whereClauses.join(" AND ")}`);
    if (groupCols.length > 0) {
      parts.push(`GROUP BY ${groupCols.map((g) => quoteColRef(g, primaryAlias, engine)).join(", ")}`);
    }
    if (sorts.length > 0) {
      parts.push(
        `ORDER BY ${sorts
          .map((s) => `${quoteColRef(s.column, primaryAlias, engine)} ${s.direction === "DESC" ? "DESC" : "ASC"}`)
          .join(", ")}`,
      );
    }
    if (props.maxRecords?.trim()) {
      const limit = Number(props.maxRecords.trim());
      if (!Number.isInteger(limit) || limit <= 0) {
        return { sql: "", params: [], error: "Max records must be a positive whole number." };
      }
      parts.push(`LIMIT ${limit}`);
    }
    if (props.offset?.trim()) {
      const offset = Number(props.offset.trim());
      if (!Number.isInteger(offset) || offset < 0) {
        return { sql: "", params: [], error: "Offset must be a non-negative whole number." };
      }
      parts.push(`OFFSET ${offset}`);
    }

    return { sql: parts.join("\n"), params };
  } catch (err) {
    return { sql: "", params: [], error: err instanceof Error ? err.message : String(err) };
  }
}

export interface CompiledRawSql {
  sql: string;
  params: (string | null)[];
  referencedParams: string[];
  missingParams: string[];
}

/**
 * Parses @paramName placeholders in a raw SQL template (skipping comments, string literals, and quoted identifiers)
 * and binds them to positional placeholders ($1..$n for Postgres, ? for SQLite/MySQL).
 */
export function compileRawSql(
  sqlTemplate: string,
  declaredParams: readonly SqlParam[],
  engine: string,
  evaluateExpr?: (expr: string) => unknown,
): CompiledRawSql {
  const isPg = engine === "postgres" || engine === "postgresql";
  const byName = new Map<string, SqlParam>();
  for (const p of declaredParams) {
    const key = p.name.trim();
    if (key) byName.set(key, p);
  }

  const out: string[] = [];
  const boundValues: (string | null)[] = [];
  const pgIndexByName = new Map<string, number>();
  const referenced = new Set<string>();
  const missing = new Set<string>();

  const n = sqlTemplate.length;
  let i = 0;
  while (i < n) {
    const ch = sqlTemplate[i];
    // -- line comment
    if (ch === "-" && i + 1 < n && sqlTemplate[i + 1] === "-") {
      const start = i;
      i += 2;
      while (i < n && sqlTemplate[i] !== "\n") i += 1;
      out.push(sqlTemplate.slice(start, i));
      continue;
    }
    // /* block comment */
    if (ch === "/" && i + 1 < n && sqlTemplate[i + 1] === "*") {
      const start = i;
      i += 2;
      while (i + 1 < n && !(sqlTemplate[i] === "*" && sqlTemplate[i + 1] === "/")) i += 1;
      i = i + 1 < n ? i + 2 : n;
      out.push(sqlTemplate.slice(start, i));
      continue;
    }
    // 'string', "identifier", `mysql_identifier`
    if (ch === "'" || ch === '"' || ch === "`") {
      const start = i;
      const quote = ch;
      i += 1;
      while (i < n) {
        if (sqlTemplate[i] === quote) {
          if (i + 1 < n && sqlTemplate[i + 1] === quote) {
            i += 2;
            continue;
          }
          i += 1;
          break;
        }
        i += 1;
      }
      out.push(sqlTemplate.slice(start, i));
      continue;
    }
    // @paramName placeholder (not @@)
    if (ch === "@" && (i === 0 || !/[A-Za-z0-9_@]/.test(sqlTemplate[i - 1]))) {
      const match = /^@([A-Za-z_][A-Za-z0-9_]*)/.exec(sqlTemplate.slice(i));
      if (match) {
        const paramName = match[1];
        referenced.add(paramName);
        const decl = byName.get(paramName);
        if (!decl) {
          missing.add(paramName);
          out.push(match[0]);
        } else {
          const val = evaluateExpr ? toSqlParamValue(evaluateExpr(decl.valueExpr)) : null;
          if (isPg) {
            let idx = pgIndexByName.get(paramName);
            if (idx === undefined) {
              boundValues.push(val);
              idx = boundValues.length;
              pgIndexByName.set(paramName, idx);
            }
            out.push(`$${idx}`);
          } else {
            boundValues.push(val);
            out.push("?");
          }
        }
        i += match[0].length;
        continue;
      }
    }
    out.push(ch);
    i += 1;
  }

  return {
    sql: out.join(""),
    params: boundValues,
    referencedParams: [...referenced],
    missingParams: [...missing],
  };
}

function stripSqlCommentsAndLiterals(sql: string, stripQuoted: boolean): string {
  const out: string[] = [];
  const n = sql.length;
  let i = 0;
  while (i < n) {
    const ch = sql[i];
    if (ch === "-" && i + 1 < n && sql[i + 1] === "-") {
      out.push(" ");
      i += 2;
      while (i < n && sql[i] !== "\n") i += 1;
      continue;
    }
    if (ch === "/" && i + 1 < n && sql[i + 1] === "*") {
      out.push(" ");
      i += 2;
      while (i + 1 < n && !(sql[i] === "*" && sql[i + 1] === "/")) i += 1;
      i = i + 1 < n ? i + 2 : n;
      continue;
    }
    if (stripQuoted && (ch === "'" || ch === '"' || ch === "`")) {
      const quote = ch;
      out.push(" ");
      i += 1;
      while (i < n) {
        if (sql[i] === quote) {
          if (i + 1 < n && sql[i + 1] === quote) {
            i += 2;
            continue;
          }
          i += 1;
          break;
        }
        i += 1;
      }
      continue;
    }
    out.push(ch);
    i += 1;
  }
  return out.join("");
}

/**
 * Checks raw SQL templates for OWASP A03 (Injection / Destructive DDL/DML) and A05 (Least Privilege) risks.
 */
export function sqlSecurityWarnings(sqlText: string, readOnly: boolean): string[] {
  const warnings: string[] = [];
  const withoutComments = stripSqlCommentsAndLiterals(sqlText, false);
  if (/\$\{[^}]+\}/.test(withoutComments)) {
    warnings.push("[OWASP A03] Avoid ${...} template interpolation in SQL; use @paramName bound parameters instead.");
  }

  const cleaned = stripSqlCommentsAndLiterals(sqlText, true);
  const stmts = cleaned.split(";").map((s) => s.trim()).filter(Boolean);
  let hasDrop = false;
  let hasTruncate = false;
  let hasAlter = false;
  let hasUnsafeDelete = false;
  let hasUnsafeUpdate = false;
  let allReadQueries = stmts.length > 0;

  for (const s of stmts) {
    if (/\bDROP\b/i.test(s)) hasDrop = true;
    if (/\bTRUNCATE\b/i.test(s)) hasTruncate = true;
    if (/\bALTER\b/i.test(s)) hasAlter = true;
    if (/\bDELETE\b/i.test(s) && !/\bWHERE\b/i.test(s)) hasUnsafeDelete = true;
    if (/\bUPDATE\b/i.test(s) && /\bSET\b/i.test(s) && !/\bWHERE\b/i.test(s)) hasUnsafeUpdate = true;
    if (!/^(SELECT|WITH|EXPLAIN)\b/i.test(s)) allReadQueries = false;
  }

  if (hasDrop || hasTruncate || hasAlter) {
    warnings.push("[OWASP A03] Avoid DROP/TRUNCATE/ALTER DDL inside Repository SQL nodes; manage schema changes via Data -> Migrations.");
  }
  if (hasUnsafeDelete) {
    warnings.push("[OWASP A03] DELETE statement without a WHERE clause risks wiping the entire table.");
  }
  if (hasUnsafeUpdate) {
    warnings.push("[OWASP A03] UPDATE statement without a WHERE clause risks overwriting every row in the table.");
  }
  if (!readOnly && allReadQueries) {
    warnings.push("[OWASP A05] Read-only transaction is disabled on a read-only SELECT/WITH query. Enable Read-only for least privilege.");
  }

  return warnings;
}
