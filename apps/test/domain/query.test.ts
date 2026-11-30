import { describe, expect, it } from "vitest";
import { defaultConnection } from "../../src/domain/database";
import { buildElement, createProject } from "../../src/domain/factories";
import { compileAggregateSql, compileRawSql, sqlSecurityWarnings } from "../../src/domain/query";
import { TraceRecorder } from "../../src/domain/profiler";
import { runFlow, type QueryExecutionRequest, type RunLine } from "../../src/domain/run";
import { validateProject } from "../../src/domain/validate";
import type { EntityElement, ExposedServiceElement, RepositoryActionElement, ServerActionElement, VariableElement } from "../../src/domain/model";

function makeEntities() {
  const user: EntityElement = {
    ...(buildElement("entity", "User") as EntityElement),
    id: "ent-user",
    schema: "auth",
    deleteMode: "soft",
  };
  const role: EntityElement = {
    ...(buildElement("entity", "Role") as EntityElement),
    id: "ent-role",
    schema: "auth",
    deleteMode: "hard",
  };
  const map = new Map([
    [user.id, { entity: user, schema: "auth" }],
    [role.id, { entity: role, schema: "auth" }],
  ]);
  return { user, role, map };
}

describe("compileAggregateSql", () => {
  it("builds parameterized JOIN, WHERE (ILIKE, IN, IS NULL), GROUP BY, COUNT, ORDER BY, LIMIT/OFFSET for Postgres and SQLite", () => {
    const { user, role, map } = makeEntities();
    const props = {
      entityId: user.id,
      alias: "u",
      joins: JSON.stringify([
        { id: "j1", entityId: role.id, alias: "r", joinType: "LEFT", onLeft: "u.RoleId", onRight: "Id" },
      ]),
      filters: JSON.stringify([
        { id: "f1", column: "u.Email", op: "ILIKE", valueExpr: '"@corp.com"' },
        { id: "f2", column: "r.Code", op: "IN", valueExpr: '"HRAdmin, Manager"' },
        { id: "f3", column: "u.LockedAt", op: "IS NULL", valueExpr: "" },
      ]),
      groupBy: "r.Code",
      metrics: JSON.stringify([
        { id: "m1", fn: "COUNT", column: "*", alias: "UserCount" },
      ]),
      sorts: JSON.stringify([
        { id: "s1", column: "r.Code", direction: "ASC" },
      ]),
      maxRecords: "25",
      offset: "5",
    };

    const pg = compileAggregateSql({
      entity: user,
      primarySchema: "auth",
      entityMap: map,
      props,
      engine: "postgres",
      evaluateExpr: (expr) => expr.replace(/^"|"$/g, ""),
    });
    expect(pg.error).toBeUndefined();
    expect(pg.sql).toContain('SELECT "r"."Code", COUNT(*) AS "UserCount"');
    expect(pg.sql).toContain('FROM "auth"."User" AS "u"');
    expect(pg.sql).toContain('LEFT JOIN "auth"."Role" AS "r" ON "u"."RoleId" = "r"."Id"');
    expect(pg.sql).toContain('"u"."DeletedAt" IS NULL');
    expect(pg.sql).toContain('"u"."Email" ILIKE $1');
    expect(pg.sql).toContain('"r"."Code" IN ($2, $3)');
    expect(pg.sql).toContain('"u"."LockedAt" IS NULL');
    expect(pg.sql).toContain('GROUP BY "r"."Code"');
    expect(pg.sql).toContain('ORDER BY "r"."Code" ASC');
    expect(pg.sql).toContain("LIMIT 25");
    expect(pg.sql).toContain("OFFSET 5");
    expect(pg.params).toEqual(["@corp.com", "HRAdmin", "Manager"]);

    const sq = compileAggregateSql({
      entity: user,
      primarySchema: "",
      entityMap: new Map([[user.id, { entity: user, schema: "" }], [role.id, { entity: role, schema: "" }]]),
      props,
      engine: "sqlite",
      evaluateExpr: (expr) => expr.replace(/^"|"$/g, ""),
    });
    expect(sq.error).toBeUndefined();
    expect(sq.sql).toContain('LOWER("u"."Email") LIKE LOWER(?)');
    expect(sq.sql).toContain('"r"."Code" IN (?, ?)');
    expect(sq.params).toEqual(["@corp.com", "HRAdmin", "Manager"]);
  });

  it("rejects SQL injection attempts in identifiers", () => {
    const { user, map } = makeEntities();
    const bad = compileAggregateSql({
      entity: user,
      primarySchema: "auth",
      entityMap: map,
      props: {
        entityId: user.id,
        alias: "u; DROP TABLE auth.User--",
      },
      engine: "postgres",
    });
    expect(bad.error).toMatch(/Invalid SQL identifier/);
  });
});

describe("compileRawSql", () => {
  it("ignores @tokens inside strings and comments, reuses $n in Postgres, and detects missing bindings", () => {
    const template = `
      -- @ignoredComment
      /* @ignoredBlock */
      SELECT u."Id", '@literalEmail' AS sample
      FROM "auth"."User" u
      WHERE (u."Email" ILIKE @email OR u."BackupEmail" ILIKE @email)
        AND u."Status" = @status
    `;
    const pg = compileRawSql(
      template,
      [
        { id: "p1", name: "email", valueExpr: '"alice@erp.local"' },
        { id: "p2", name: "status", valueExpr: '"Active"' },
      ],
      "postgres",
      (expr) => expr.replace(/^"|"$/g, ""),
    );
    expect(pg.missingParams).toEqual([]);
    expect(pg.referencedParams).toEqual(["email", "status"]);
    expect(pg.sql).toContain("'@literalEmail'");
    expect(pg.sql).toContain("u.\"Email\" ILIKE $1 OR u.\"BackupEmail\" ILIKE $1");
    expect(pg.sql).toContain("u.\"Status\" = $2");
    expect(pg.params).toEqual(["alice@erp.local", "Active"]);

    const sq = compileRawSql(
      template,
      [
        { id: "p1", name: "email", valueExpr: '"alice@erp.local"' },
        { id: "p2", name: "status", valueExpr: '"Active"' },
      ],
      "sqlite",
      (expr) => expr.replace(/^"|"$/g, ""),
    );
    expect(sq.params).toEqual(["alice@erp.local", "alice@erp.local", "Active"]);

    const missing = compileRawSql("SELECT * FROM t WHERE id = @id", [], "postgres");
    expect(missing.missingParams).toEqual(["id"]);
  });
});

describe("runFlow Aggregate and SQL execution", () => {
  it("executes Aggregate and SQL nodes through runQuery and exposes List, Current, Count, Empty", async () => {
    const project = createProject({ name: "Test", description: "", kind: "backend", stackId: "express", colorId: "blue" });
    project.database = { ...defaultConnection("postgres"), database: "erp", username: "app", schema: "auth" };
    const { user } = makeEntities();
    project.elements.push(user);

    const repo: RepositoryActionElement = {
      id: "repo-agg",
      kind: "repositoryAction",
      name: "FindUser",
      inputs: [],
      outputs: [
        { id: "out-count", name: "Count", dataType: "integer" },
        { id: "out-hash", name: "PasswordHash", dataType: "text" },
      ],
      locals: [{ id: "loc-email", name: "Email", dataType: "text" }],
      nodes: [
        { id: "s", type: "start", name: "Start", x: 100, y: 40, props: {}, assignments: [] },
        {
          id: "set",
          type: "assign",
          name: "SetEmail",
          x: 100,
          y: 120,
          props: {},
          assignments: [{ id: "s1", variableId: "loc-email", value: '"admin@erp.local"' }],
        },
        {
          id: "agg",
          type: "aggregate",
          name: "QueryUser",
          x: 100,
          y: 220,
          props: {
            entityId: user.id,
            filters: JSON.stringify([{ id: "f1", column: "Email", op: "ILIKE", valueExpr: "Email" }]),
            maxRecords: "1",
          },
          assignments: [],
        },
        {
          id: "sql",
          type: "sql",
          name: "RawCount",
          x: 100,
          y: 320,
          props: {
            entityId: user.id,
            sql: 'SELECT COUNT(*) AS total FROM "auth"."User" WHERE "Email" = @email',
            params: JSON.stringify([{ id: "p1", name: "email", valueExpr: "Email" }]),
            readOnly: "true",
          },
          assignments: [],
        },
        {
          id: "a",
          type: "assign",
          name: "AssignOut",
          x: 100,
          y: 420,
          props: {},
          assignments: [
            { id: "a1", variableId: "out-count", value: "QueryUser.Count" },
            { id: "a2", variableId: "out-hash", value: "QueryUser.Current.PasswordHash" },
          ],
        },
        { id: "e", type: "end", name: "End", x: 100, y: 520, props: {}, assignments: [] },
      ],
      edges: [
        { id: "e1", from: "s", to: "set", port: "out" },
        { id: "e1b", from: "set", to: "agg", port: "out" },
        { id: "e2", from: "agg", to: "sql", port: "out" },
        { id: "e3", from: "sql", to: "a", port: "out" },
        { id: "e4", from: "a", to: "e", port: "out" },
      ],
    };
    project.elements.push(repo);

    const calls: QueryExecutionRequest[] = [];
    const lines: RunLine[] = [];
    const profiler = new TraceRecorder();
    const ok = await runFlow(project, repo, {
      onLine: (line) => lines.push(line),
      profiler,
      runQuery: async (req) => {
        calls.push(req);
        return {
          ok: true,
          rows: [{ Id: "1", Email: "admin@erp.local", PasswordHash: "$argon2id$secret" }],
          count: 1,
          rowsAffected: 0,
          truncated: false,
          durationMs: 4,
        };
      },
    });
    expect(ok).toBe(true);
    expect(calls).toHaveLength(2);
    expect(calls[0].params).toEqual(["admin@erp.local"]);
    expect(calls[1].sql).toContain("WHERE \"Email\" = $1");
    expect(calls[1].params).toEqual(["admin@erp.local"]);

    // Audit-safe logging: never leak SQL queries, DB rows, or PasswordHash into default logs or trace spans
    const combinedLogs = lines.map((l) => `${l.text}\n${l.detail ?? ""}`).join("\n");
    expect(combinedLogs).not.toContain("SELECT ");
    expect(combinedLogs).not.toContain("$argon2id$");
    expect(combinedLogs).not.toContain("admin@erp.local");
    expect(combinedLogs).toContain("[REDACTED]");

    const report = profiler.finish("FindUser");
    for (const span of report.spans) {
      expect(span.detail ?? "").not.toContain("SELECT ");
      expect(span.signature ?? "").not.toContain("SELECT ");
    }
  });
});

describe("N+1 query static analyzer", () => {
  it("warns when a Table Action, Aggregate, or SQL node runs inside a ForEach loop", () => {
    const project = createProject({ name: "Test", description: "", kind: "backend", stackId: "express", colorId: "blue" });
    const { user } = makeEntities();
    project.elements.push(user);

    const repo: RepositoryActionElement = {
      id: "repo-nplus1",
      kind: "repositoryAction",
      name: "BadLoopRepo",
      inputs: [{ id: "in-list", name: "Ids", dataType: "list", item: { dataType: "text" } }],
      outputs: [],
      locals: [],
      nodes: [
        { id: "s", type: "start", name: "Start", x: 100, y: 40, props: {}, assignments: [] },
        { id: "l", type: "forEach", name: "LoopIds", x: 100, y: 120, props: { source: "Ids" }, assignments: [] },
        {
          id: "q",
          type: "aggregate",
          name: "FetchInLoop",
          x: 40,
          y: 220,
          props: { entityId: user.id },
          assignments: [],
        },
        { id: "e", type: "end", name: "End", x: 100, y: 340, props: {}, assignments: [] },
      ],
      edges: [
        { id: "e1", from: "s", to: "l", port: "out" },
        { id: "e2", from: "l", to: "q", port: "each" },
        { id: "e3", from: "q", to: "l", port: "out" },
        { id: "e4", from: "l", to: "e", port: "done" },
      ],
    };
    project.elements.push(repo);

    const warnings = validateProject(project).filter((i) => i.severity === "warning" && i.elementId === repo.id);
    expect(warnings.some((w) => w.message.includes("Possible N+1 query"))).toBe(true);
  });
});

describe("OWASP security linter", () => {
  it("flags OWASP A03 and A05 risks in SQL nodes while allowing safe parameterized queries", () => {
    expect(sqlSecurityWarnings('SELECT * FROM users WHERE email = "${email}"', true).join()).toMatch(/OWASP A03/);
    expect(sqlSecurityWarnings('DROP TABLE "User"', false).join()).toMatch(/OWASP A03/);
    expect(sqlSecurityWarnings('DELETE FROM "User"', false).join()).toMatch(/OWASP A03/);
    expect(sqlSecurityWarnings('SELECT "Id" FROM "User" WHERE "Id" = @id', false).join()).toMatch(/OWASP A05/);
    expect(sqlSecurityWarnings('SELECT "Id" FROM "User" WHERE "Id" = @id', true)).toEqual([]);
    expect(sqlSecurityWarnings('UPDATE "auth"."UserSession" SET "RevokedAt" = NOW() WHERE "Id" = @id', false)).toEqual([]);
  });

  it("flags OWASP A01 unprotected ExposedService and OWASP A02 weak JWT secret or insecure auth cookie", () => {
    const project = createProject({ name: "SecTest", description: "", kind: "backend", stackId: "express", colorId: "blue" });
    const weakSecret: VariableElement = {
      ...(buildElement("siteProperty", "WEAK_JWT") as VariableElement),
      dataType: "text",
      value: "short-secret",
    };
    const api = buildElement("exposedService", "OpenApi") as ExposedServiceElement;
    const jwtApi: ExposedServiceElement = {
      ...(buildElement("exposedService", "JwtApi") as ExposedServiceElement),
      auth: { type: "jwt", secrets: { signingSecret: weakSecret.id }, keyName: "", keyIn: "header", tokenUrl: "", scope: "" },
    };
    let srv = buildElement("serverAction", "Login") as ServerActionElement;
    srv = {
      ...srv,
      nodes: [
        ...srv.nodes.slice(0, 1),
        {
          id: "n-resp",
          type: "httpResponse",
          name: "Respond200",
          x: 200,
          y: 200,
          props: {
            status: "200",
            cookies: JSON.stringify([{ name: "erp_session", value: '"tok"', httpOnly: false, secure: false, sameSite: "Lax", path: "/", domain: "", maxAge: "3600" }]),
          },
          assignments: [],
        },
      ],
      edges: [{ id: "e-1", from: srv.nodes[0].id, to: "n-resp", port: "out" }],
    };
    project.elements.push(weakSecret, api, jwtApi, srv);

    const warnings = validateProject(project).filter((i) => i.severity === "warning").map((i) => i.message);
    expect(warnings.some((m) => m.includes("[OWASP A01]") && m.includes("OpenApi"))).toBe(true);
    expect(warnings.some((m) => m.includes("[OWASP A02]") && m.includes("WEAK_JWT"))).toBe(true);
    expect(warnings.some((m) => m.includes("[OWASP A02]") && m.includes("erp_session"))).toBe(true);
  });
});
