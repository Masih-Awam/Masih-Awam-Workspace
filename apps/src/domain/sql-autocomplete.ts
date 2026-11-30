import { entitySchema, projectSchemas, supportsSchemas } from "./database";
import { entitiesOf } from "./model";
import type { Project } from "./project";

export const SQL_DROP_MIME = "application/x-masih-awam-sql";

export interface SqlColumnMeta {
  name: string;
  dataType: string;
  isPk: boolean;
  refTable?: string;
}

export interface SqlTableMeta {
  id: string;
  schema: string;
  name: string;
  qualified: string;
  columns: SqlColumnMeta[];
}

export interface SqlForeignKeyMeta {
  fromTable: SqlTableMeta;
  fromColumn: string;
  toTable: SqlTableMeta;
  toColumn: string;
}

export interface SqlCatalog {
  engine: string;
  hasSchemas: boolean;
  schemas: string[];
  tables: SqlTableMeta[];
  foreignKeys: SqlForeignKeyMeta[];
}

export interface TableReference {
  table: SqlTableMeta;
  alias: string;
  isExplicitAlias: boolean;
}

export interface SqlSuggestionItem {
  label: string;
  apply: string;
  type: "table" | "column" | "schema" | "keyword" | "snippet";
  detail?: string;
  info?: string;
  boost?: number;
}

export interface SqlCompletionResult {
  from: number;
  items: SqlSuggestionItem[];
}

export type SqlDropPayload =
  | { kind: "table"; schema: string; table: string }
  | { kind: "column"; schema: string; table: string; column: string }
  | { kind: "schema"; schema: string };

export interface SqlDropResult {
  from: number;
  to: number;
  insert: string;
  cursorOffset: number;
}

const CLAUSE_KEYWORDS = new Set([
  "WHERE",
  "ON",
  "JOIN",
  "LEFT",
  "RIGHT",
  "INNER",
  "OUTER",
  "FULL",
  "CROSS",
  "NATURAL",
  "GROUP",
  "ORDER",
  "LIMIT",
  "OFFSET",
  "HAVING",
  "SET",
  "VALUES",
  "UNION",
  "INTERSECT",
  "EXCEPT",
  "RETURNING",
  "AND",
  "OR",
  "USING",
  "AS",
  "SELECT",
  "FROM",
  "INTO",
  "UPDATE",
  "DELETE",
]);

export function quoteSqlIdent(name: string, engine?: string): string {
  if (engine === "mysql" || engine === "mariadb") {
    return `\`${name.replace(/`/g, "``")}\``;
  }
  if (engine === "sqlserver") {
    return `[${name.replace(/\]/g, "]]")}]`;
  }
  return `"${name.replace(/"/g, '""')}"`;
}

export function formatSelectQuery(
  columnsExpr: string,
  tableQualified: string,
  limit: number,
  engine?: string,
): string {
  if (engine === "sqlserver") {
    return `SELECT TOP ${limit} ${columnsExpr}\nFROM ${tableQualified};`;
  }
  if (engine === "oracle") {
    return `SELECT ${columnsExpr}\nFROM ${tableQualified}\nFETCH FIRST ${limit} ROWS ONLY;`;
  }
  return `SELECT ${columnsExpr}\nFROM ${tableQualified}\nLIMIT ${limit};`;
}

function stripComments(sql: string): string {
  let out = "";
  const n = sql.length;
  for (let i = 0; i < n; ) {
    const ch = sql[i];
    if (ch === "-" && i + 1 < n && sql[i + 1] === "-") {
      out += " ";
      i += 2;
      while (i < n && sql[i] !== "\n") i++;
      continue;
    }
    if (ch === "/" && i + 1 < n && sql[i + 1] === "*") {
      out += " ";
      i += 2;
      while (i + 1 < n && !(sql[i] === "*" && sql[i + 1] === "/")) i++;
      i = i + 1 < n ? i + 2 : n;
      continue;
    }
    out += ch;
    i++;
  }
  return out;
}

export function buildSqlCatalog(project: Project): SqlCatalog {
  const engine = project.database?.engine ?? "";
  const hasSchemas = supportsSchemas(project);
  const schemas = hasSchemas ? projectSchemas(project) : [];
  const entities = entitiesOf(project.elements);
  const byId = new Map(entities.map((e) => [e.id, e]));

  const tables: SqlTableMeta[] = entities.map((entity) => {
    const schema = hasSchemas ? entitySchema(entity, project) : "";
    const qualified =
      hasSchemas && schema
        ? `${quoteSqlIdent(schema, engine)}.${quoteSqlIdent(entity.name, engine)}`
        : quoteSqlIdent(entity.name, engine);
    const columns: SqlColumnMeta[] = [
      { name: "Id", dataType: "identifier", isPk: true },
      ...entity.attributes.map((attr) => {
        const target = attr.refEntityId ? byId.get(attr.refEntityId) : undefined;
        return {
          name: attr.name,
          dataType: attr.dataType,
          isPk: false,
          ...(target ? { refTable: target.name } : {}),
        };
      }),
    ];
    return {
      id: entity.id,
      schema,
      name: entity.name,
      qualified,
      columns,
    };
  });

  const tableById = new Map(tables.map((t) => [t.id, t]));
  const foreignKeys: SqlForeignKeyMeta[] = [];

  for (const entity of entities) {
    const fromTable = tableById.get(entity.id);
    if (!fromTable) continue;
    for (const attr of entity.attributes) {
      if (attr.dataType !== "identifier" || !attr.refEntityId) continue;
      const toTable = tableById.get(attr.refEntityId);
      if (!toTable) continue;
      foreignKeys.push({
        fromTable,
        fromColumn: attr.name,
        toTable,
        toColumn: "Id",
      });
    }
  }

  return { engine, hasSchemas, schemas, tables, foreignKeys };
}

export function suggestAlias(tableName: string, usedAliases: ReadonlySet<string>): string {
  const capitals = tableName.match(/[A-Z]/g);
  let base = capitals && capitals.length >= 2 ? capitals.join("").toLowerCase() : tableName.slice(0, 2).toLowerCase();
  if (!base) base = "t";
  if (CLAUSE_KEYWORDS.has(base.toUpperCase())) {
    base = `${base}1`;
  }
  if (!usedAliases.has(base.toLowerCase())) return base;
  let n = 2;
  while (usedAliases.has(`${base}${n}`.toLowerCase())) {
    n++;
  }
  return `${base}${n}`;
}

function unquoteIdent(raw: string): string {
  const s = raw.trim();
  if (s.startsWith('"') && s.endsWith('"') && s.length >= 2) {
    return s.slice(1, -1).replace(/""/g, '"');
  }
  if (s.startsWith("`") && s.endsWith("`") && s.length >= 2) {
    return s.slice(1, -1).replace(/``/g, "`");
  }
  if (s.startsWith("[") && s.endsWith("]") && s.length >= 2) {
    return s.slice(1, -1).replace(/\]\]/g, "]");
  }
  return s;
}

function findCatalogTable(catalog: SqlCatalog, schemaRaw: string | undefined, tableRaw: string): SqlTableMeta | undefined {
  const tableName = unquoteIdent(tableRaw).toLowerCase();
  if (schemaRaw) {
    const schemaName = unquoteIdent(schemaRaw).toLowerCase();
    return catalog.tables.find(
      (t) => t.schema.toLowerCase() === schemaName && t.name.toLowerCase() === tableName,
    );
  }
  return catalog.tables.find((t) => t.name.toLowerCase() === tableName);
}

const IDENT_PATTERN = `(?:"[^"]+"|\`[^\`]+\`|\\[[^\\]]+\\]|[A-Za-z_][A-Za-z0-9_]*)`;
const TABLE_REF_RE = new RegExp(
  `\\b(?:FROM|JOIN)\\s+(?:(${IDENT_PATTERN})\\s*\\.\\s*)?(${IDENT_PATTERN})(?:\\s+(?:AS\\s+)?([A-Za-z_][A-Za-z0-9_]*))?`,
  "gi",
);

export function extractTableReferences(sql: string, catalog: SqlCatalog): TableReference[] {
  const cleaned = stripComments(sql);
  const refs: TableReference[] = [];
  TABLE_REF_RE.lastIndex = 0;
  let match: RegExpExecArray | null;
  while ((match = TABLE_REF_RE.exec(cleaned)) !== null) {
    const schemaPart = match[1];
    const tablePart = match[2];
    const aliasPart = match[3];
    const table = findCatalogTable(catalog, schemaPart, tablePart);
    if (!table) continue;

    const isValidAlias = Boolean(aliasPart && !CLAUSE_KEYWORDS.has(aliasPart.toUpperCase()));
    const alias = isValidAlias && aliasPart ? aliasPart : table.name;
    refs.push({
      table,
      alias,
      isExplicitAlias: isValidAlias,
    });
  }
  return refs;
}

export function inferQuerySchema(sql: string, catalog: SqlCatalog): string | undefined {
  const refs = extractTableReferences(sql, catalog);
  const first = refs.find((r) => Boolean(r.table.schema));
  return first?.table.schema || undefined;
}

function stripOpeningQuote(s: string): string {
  return s.replace(/^["`\[]/, "");
}

function filterByPrefix(items: SqlSuggestionItem[], prefix: string): SqlSuggestionItem[] {
  const p = stripOpeningQuote(prefix).toLowerCase();
  if (!p) return items;
  return items.filter((item) => {
    const label = item.label.toLowerCase();
    const apply = stripOpeningQuote(item.apply).toLowerCase();
    return label.startsWith(p) || apply.startsWith(p) || label.includes(p);
  });
}

function findJoinPairsBetween(
  tableA: SqlTableMeta,
  tableB: SqlTableMeta,
  catalog: SqlCatalog,
): { colA: string; colB: string; label: string }[] {
  const pairs: { colA: string; colB: string; label: string }[] = [];
  for (const fk of catalog.foreignKeys) {
    if (fk.fromTable.id === tableA.id && fk.toTable.id === tableB.id) {
      pairs.push({
        colA: fk.fromColumn,
        colB: fk.toColumn,
        label: `FK ${fk.fromTable.name}.${fk.fromColumn} -> ${fk.toTable.name}.${fk.toColumn}`,
      });
    } else if (fk.fromTable.id === tableB.id && fk.toTable.id === tableA.id) {
      pairs.push({
        colA: fk.toColumn,
        colB: fk.fromColumn,
        label: `FK ${fk.fromTable.name}.${fk.fromColumn} -> ${fk.toTable.name}.${fk.toColumn}`,
      });
    }
  }
  return pairs;
}

function buildSqlSnippets(catalog: SqlCatalog, defaultSchema?: string): SqlSuggestionItem[] {
  const primary =
    (defaultSchema ? catalog.tables.find((t) => t.schema === defaultSchema) : undefined) ?? catalog.tables[0];
  if (!primary) return [];
  const q = primary.qualified;
  const firstCol = primary.columns.find((c) => !c.isPk)?.name ?? "Id";
  const qCol = quoteSqlIdent(firstCol, catalog.engine);
  const qId = quoteSqlIdent("Id", catalog.engine);
  const qTotal = quoteSqlIdent("Total", catalog.engine);
  const qBase = quoteSqlIdent("Base", catalog.engine);

  return [
    {
      label: "sel",
      apply: formatSelectQuery("*", q, 100, catalog.engine),
      type: "snippet",
      detail: `SELECT * FROM ${primary.name}`,
      boost: 40,
    },
    {
      label: "cnt",
      apply: `SELECT COUNT(*) AS ${qTotal}\nFROM ${q};`,
      type: "snippet",
      detail: `COUNT(*) FROM ${primary.name}`,
      boost: 39,
    },
    {
      label: "grp",
      apply: `SELECT ${qCol}, COUNT(*) AS ${qTotal}\nFROM ${q}\nGROUP BY ${qCol}\nORDER BY ${qTotal} DESC;`,
      type: "snippet",
      detail: `GROUP BY ${firstCol}`,
      boost: 38,
    },
    {
      label: "cte",
      apply: `WITH ${qBase} AS (\n  ${formatSelectQuery("*", q, 100, catalog.engine).replace(/;$/, "").replace(/\n/g, "\n  ")}\n)\nSELECT *\nFROM ${qBase};`,
      type: "snippet",
      detail: "WITH CTE template",
      boost: 37,
    },
    {
      label: "ins",
      apply: `INSERT INTO ${q} (${qCol})\nVALUES ('value');`,
      type: "snippet",
      detail: `INSERT INTO ${primary.name}`,
      boost: 35,
    },
    {
      label: "upd",
      apply: `UPDATE ${q}\nSET ${qCol} = 'value'\nWHERE ${qId} = 1;`,
      type: "snippet",
      detail: `UPDATE ${primary.name}`,
      boost: 34,
    },
    {
      label: "del",
      apply: `DELETE FROM ${q}\nWHERE ${qId} = 1;`,
      type: "snippet",
      detail: `DELETE FROM ${primary.name}`,
      boost: 33,
    },
  ];
}

const DOT_COMPLETION_RE = new RegExp(
  `(?:^|[\\s,(])(${IDENT_PATTERN})\\s*\\.\\s*(["\`\\[]?[A-Za-z0-9_]*)$`,
);

export function computeSqlSuggestions(
  sql: string,
  cursorPos: number,
  catalog: SqlCatalog,
  defaultSchema?: string,
): SqlCompletionResult | null {
  const before = sql.slice(0, cursorPos);
  const refs = extractTableReferences(sql, catalog);

  // 1. Dot completion: alias., schema., "schema"., `table`., [table].
  const dotMatch = before.match(DOT_COMPLETION_RE);
  if (dotMatch) {
    const qualifier = unquoteIdent(dotMatch[1]);
    const prefix = dotMatch[2] ?? "";
    const from = cursorPos - prefix.length;

    const refMatch = refs.find(
      (r) =>
        r.alias.toLowerCase() === qualifier.toLowerCase() ||
        r.table.name.toLowerCase() === qualifier.toLowerCase(),
    );
    if (refMatch) {
      const items = refMatch.table.columns.map<SqlSuggestionItem>((col) => ({
        label: col.name,
        apply: quoteSqlIdent(col.name, catalog.engine),
        type: "column",
        detail: col.refTable ? `${col.dataType} -> ${col.refTable}` : col.dataType,
        boost: col.isPk ? 96 : 95,
      }));
      return { from, items: filterByPrefix(items, prefix) };
    }

    const schemaTables = catalog.tables.filter((t) => t.schema.toLowerCase() === qualifier.toLowerCase());
    if (schemaTables.length > 0) {
      const items = schemaTables.map<SqlSuggestionItem>((t) => ({
        label: t.name,
        apply: quoteSqlIdent(t.name, catalog.engine),
        type: "table",
        detail: `${t.columns.length} cols`,
        boost: 95,
      }));
      return { from, items: filterByPrefix(items, prefix) };
    }

    const directTable = catalog.tables.find((t) => t.name.toLowerCase() === qualifier.toLowerCase());
    if (directTable) {
      const items = directTable.columns.map<SqlSuggestionItem>((col) => ({
        label: col.name,
        apply: quoteSqlIdent(col.name, catalog.engine),
        type: "column",
        detail: col.refTable ? `${col.dataType} -> ${col.refTable}` : col.dataType,
        boost: 85,
      }));
      return { from, items: filterByPrefix(items, prefix) };
    }
    return null;
  }

  const wordMatch = before.match(/(["`\[]?[A-Za-z_][A-Za-z0-9_]*)$/);
  const prefix = wordMatch ? wordMatch[1] : "";
  const from = cursorPos - prefix.length;
  const beforeWord = before.slice(0, from);

  // 2. FK-aware JOIN completion: ... JOIN <prefix>
  if (/\b(?:(?:LEFT|RIGHT|INNER|FULL|CROSS)(?:\s+OUTER)?\s+)?JOIN\s+$/i.test(beforeWord)) {
    const items: SqlSuggestionItem[] = [];
    const usedAliases = new Set(refs.map((r) => r.alias.toLowerCase()));
    const seenJoin = new Set<string>();

    for (const ref of refs) {
      for (const candidate of catalog.tables) {
        if (candidate.id === ref.table.id) continue;
        const pairs = findJoinPairsBetween(candidate, ref.table, catalog);
        for (const pair of pairs) {
          const nextAlias = suggestAlias(candidate.name, usedAliases);
          const refQual = ref.isExplicitAlias ? ref.alias : ref.table.qualified;
          const qColA = quoteSqlIdent(pair.colA, catalog.engine);
          const qColB = quoteSqlIdent(pair.colB, catalog.engine);
          const apply = `${candidate.qualified} ${nextAlias} ON ${nextAlias}.${qColA} = ${refQual}.${qColB}`;
          if (seenJoin.has(apply)) continue;
          seenJoin.add(apply);
          items.push({
            label: `${candidate.schema ? `${candidate.schema}.` : ""}${candidate.name} (FK)`,
            apply,
            type: "snippet",
            detail: pair.label,
            boost: 99,
          });
        }
      }
    }

    for (const t of catalog.tables) {
      items.push({
        label: t.schema ? `${t.schema}.${t.name}` : t.name,
        apply: t.qualified,
        type: "table",
        detail: `${t.schema || "table"} · ${t.columns.length} cols`,
        boost: t.schema === defaultSchema ? 65 : 55,
      });
    }
    for (const s of catalog.schemas) {
      items.push({
        label: s,
        apply: `${quoteSqlIdent(s, catalog.engine)}.`,
        type: "schema",
        detail: "schema",
        boost: 40,
      });
    }
    return { from, items: filterByPrefix(items, prefix) };
  }

  // 3. ON clause FK completion: ... JOIN ... ON <prefix>
  if (/\bON\s+$/i.test(beforeWord) && refs.length >= 2) {
    const lastRef = refs[refs.length - 1];
    const items: SqlSuggestionItem[] = [];
    for (let i = 0; i < refs.length - 1; i++) {
      const prevRef = refs[i];
      const pairs = findJoinPairsBetween(lastRef.table, prevRef.table, catalog);
      for (const pair of pairs) {
        const leftQual = lastRef.isExplicitAlias ? lastRef.alias : lastRef.table.qualified;
        const rightQual = prevRef.isExplicitAlias ? prevRef.alias : prevRef.table.qualified;
        const qColA = quoteSqlIdent(pair.colA, catalog.engine);
        const qColB = quoteSqlIdent(pair.colB, catalog.engine);
        const expr = `${leftQual}.${qColA} = ${rightQual}.${qColB}`;
        items.push({
          label: expr,
          apply: expr,
          type: "snippet",
          detail: pair.label,
          boost: 98,
        });
      }
    }
    if (items.length > 0) {
      return { from, items: filterByPrefix(items, prefix) };
    }
  }

  // 4. Table clause: FROM / INTO / UPDATE / TABLE <prefix>
  if (/\b(?:FROM|INTO|UPDATE|TABLE)\s+$/i.test(beforeWord)) {
    const items: SqlSuggestionItem[] = [
      ...catalog.tables.map<SqlSuggestionItem>((t) => ({
        label: t.schema ? `${t.schema}.${t.name}` : t.name,
        apply: t.qualified,
        type: "table",
        detail: `${t.schema || "table"} · ${t.columns.length} cols`,
        boost: t.schema === defaultSchema ? 85 : 70,
      })),
      ...catalog.schemas.map<SqlSuggestionItem>((s) => ({
        label: s,
        apply: `${quoteSqlIdent(s, catalog.engine)}.`,
        type: "schema",
        detail: "schema",
        boost: 55,
      })),
    ];
    return { from, items: filterByPrefix(items, prefix) };
  }

  // 5. General column + snippet completion when typing or in SELECT / WHERE / ORDER BY / GROUP BY / SET / ,
  const inExpressionClause = /\b(?:SELECT|WHERE|AND|OR|ORDER\s+BY|GROUP\s+BY|HAVING|SET)\s+$|,\s*$/i.test(beforeWord);
  if (!prefix && !inExpressionClause) {
    return null;
  }

  const items: SqlSuggestionItem[] = [];
  if (refs.length > 0) {
    const multi = refs.length > 1;
    for (const ref of refs) {
      for (const col of ref.table.columns) {
        const qCol = quoteSqlIdent(col.name, catalog.engine);
        const qual = ref.isExplicitAlias ? `${ref.alias}.${qCol}` : `${ref.table.qualified}.${qCol}`;
        items.push({
          label: multi ? `${ref.alias}.${col.name}` : col.name,
          apply: multi ? qual : qCol,
          type: "column",
          detail: `${ref.table.name} · ${col.dataType}`,
          boost: 90,
        });
      }
    }
  }

  if (prefix) {
    items.push(...buildSqlSnippets(catalog, defaultSchema));
  }

  const filtered = filterByPrefix(items, prefix);
  return filtered.length > 0 ? { from, items: filtered } : null;
}

function isBlankOrCommentOnly(sql: string): boolean {
  return stripComments(sql).trim().length === 0;
}

function needsLeadingSpace(before: string): boolean {
  if (before.length === 0) return false;
  return !/[\s(,=]$/.test(before);
}

export function resolveSqlDropInsert(
  sql: string,
  dropPos: number,
  payload: SqlDropPayload,
  catalog: SqlCatalog,
  shiftKey: boolean,
): SqlDropResult {
  const pos = Math.max(0, Math.min(dropPos, sql.length));
  const before = sql.slice(0, pos);
  const pad = needsLeadingSpace(before) ? " " : "";

  if (payload.kind === "schema") {
    const insert = `${pad}${quoteSqlIdent(payload.schema, catalog.engine)}`;
    return { from: pos, to: pos, insert, cursorOffset: pos + insert.length };
  }

  const table = findCatalogTable(catalog, payload.schema || undefined, payload.table);
  if (!table) {
    const fallback = `${pad}${quoteSqlIdent(payload.table, catalog.engine)}`;
    return { from: pos, to: pos, insert: fallback, cursorOffset: pos + fallback.length };
  }

  if (payload.kind === "table") {
    if (shiftKey) {
      const insert = `${pad}${table.qualified}`;
      return { from: pos, to: pos, insert, cursorOffset: pos + insert.length };
    }
    if (isBlankOrCommentOnly(sql)) {
      const insert = formatSelectQuery("*", table.qualified, 100, catalog.engine);
      return { from: 0, to: sql.length, insert, cursorOffset: insert.length };
    }

    const refs = extractTableReferences(sql, catalog);
    const usedAliases = new Set(refs.map((r) => r.alias.toLowerCase()));
    const nextAlias = suggestAlias(table.name, usedAliases);

    // Dropped directly after JOIN ...
    if (/\b(?:(?:LEFT|RIGHT|INNER|FULL|CROSS)(?:\s+OUTER)?\s+)?JOIN\s*$/i.test(before)) {
      for (const ref of refs) {
        const pairs = findJoinPairsBetween(table, ref.table, catalog);
        if (pairs.length > 0) {
          const refQual = ref.isExplicitAlias ? ref.alias : ref.table.qualified;
          const qColA = quoteSqlIdent(pairs[0].colA, catalog.engine);
          const qColB = quoteSqlIdent(pairs[0].colB, catalog.engine);
          const insert = `${pad}${table.qualified} ${nextAlias} ON ${nextAlias}.${qColA} = ${refQual}.${qColB}`;
          return { from: pos, to: pos, insert, cursorOffset: pos + insert.length };
        }
      }
      const insert = `${pad}${table.qualified} ${nextAlias}`;
      return { from: pos, to: pos, insert, cursorOffset: pos + insert.length };
    }

    // Dropped directly after FROM / INTO / UPDATE / TABLE
    if (/\b(?:FROM|INTO|UPDATE|TABLE)\s*$/i.test(before)) {
      const insert = `${pad}${table.qualified}`;
      return { from: pos, to: pos, insert, cursorOffset: pos + insert.length };
    }

    // Dropped into a query that already references another FK-related table -> insert full JOIN clause
    const alreadyReferenced = refs.some((r) => r.table.id === table.id);
    if (!alreadyReferenced && refs.length > 0) {
      for (const ref of refs) {
        const pairs = findJoinPairsBetween(table, ref.table, catalog);
        if (pairs.length > 0) {
          const refQual = ref.isExplicitAlias ? ref.alias : ref.table.qualified;
          const qColA = quoteSqlIdent(pairs[0].colA, catalog.engine);
          const qColB = quoteSqlIdent(pairs[0].colB, catalog.engine);
          const prefixNl = before.endsWith("\n") || before.length === 0 ? "" : "\n";
          const insert = `${prefixNl}JOIN ${table.qualified} ${nextAlias} ON ${nextAlias}.${qColA} = ${refQual}.${qColB}`;
          return { from: pos, to: pos, insert, cursorOffset: pos + insert.length };
        }
      }
    }

    const insert = `${pad}${table.qualified}`;
    return { from: pos, to: pos, insert, cursorOffset: pos + insert.length };
  }

  // payload.kind === "column"
  const qCol = quoteSqlIdent(payload.column, catalog.engine);
  if (shiftKey) {
    const insert = `${pad}${table.qualified}.${qCol}`;
    return { from: pos, to: pos, insert, cursorOffset: pos + insert.length };
  }

  if (isBlankOrCommentOnly(sql)) {
    const insert = formatSelectQuery(qCol, table.qualified, 100, catalog.engine);
    return { from: 0, to: sql.length, insert, cursorOffset: insert.length };
  }

  const refs = extractTableReferences(sql, catalog);
  const matchingRef = refs.find((r) => r.table.id === table.id);
  let colExpr = qCol;
  if (matchingRef && matchingRef.isExplicitAlias) {
    colExpr = `${matchingRef.alias}.${qCol}`;
  } else if (refs.length > 1) {
    colExpr = `${table.qualified}.${qCol}`;
  }

  // If dropped inside SELECT list right after another column/identifier, add ", "
  const inSelectClause =
    /\bSELECT\b[\s\S]*$/i.test(before) &&
    !/\b(?:FROM|WHERE|GROUP\s+BY|ORDER\s+BY|HAVING)\b/i.test(before.slice(before.toUpperCase().lastIndexOf("SELECT")));
  if (inSelectClause && /["`\w\]]\s*$/.test(before) && !/\bSELECT\s+$/i.test(before)) {
    const trimmed = before.replace(/\s+$/, "");
    const delta = before.length - trimmed.length;
    const insert = `, ${colExpr}`;
    return { from: pos - delta, to: pos, insert, cursorOffset: pos - delta + insert.length };
  }

  const insert = `${pad}${colExpr}`;
  return { from: pos, to: pos, insert, cursorOffset: pos + insert.length };
}
