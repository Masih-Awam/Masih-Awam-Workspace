import { describe, expect, it } from "vitest";
import {
  defaultConnection,
  entitySchema,
  projectSchemas,
  supportsSchemas,
  validateSchemaName,
} from "../../src/domain/database";
import { buildApplyTables } from "../../src/domain/database-apply";
import { parseMigrations, parsePublishOutcome, parseRollbackOutcome } from "../../src/domain/migrations";
import { buildElement } from "../../src/domain/factories";
import type { EntityElement } from "../../src/domain/model";
import type { Project } from "../../src/domain/project";
import { validateProject } from "../../src/domain/validate";

const pgDb = { ...defaultConnection("postgres"), host: "shared-postgres", database: "shared", username: "postgres" };

describe("PostgreSQL schemas and migration parsers", () => {
  it("tracks schemas per PostgreSQL project and validates schema names", () => {
    const project: Project = {
      id: "shared-postgres",
      name: "Shared Postgres",
      description: "",
      kind: "database",
      stackId: "postgres",
      colorId: "green",
      database: pgDb,
      schemas: ["public", "billing"],
      updatedAt: 1000,
      elements: [{ ...(buildElement("entity", "Invoice") as EntityElement), schema: "analytics" }],
    };

    expect(supportsSchemas(project)).toBe(true);
    expect(projectSchemas(project)).toEqual(["public", "billing", "analytics"]);
    expect(entitySchema({ schema: undefined }, project)).toBe("public");
    expect(entitySchema({ schema: "billing" }, project)).toBe("billing");

    expect(validateSchemaName("sales_2026", ["public", "billing"])).toBeNull();
    expect(validateSchemaName("Public", ["public"])).toContain("already exists");
    expect(validateSchemaName("pg_temp", ["public"])).toContain("reserved");
    expect(validateSchemaName("1bad", ["public"])).toContain("starting with a letter");

    const withoutPublic: Project = { ...project, schemas: ["billing"], elements: [] };
    expect(projectSchemas(withoutPublic)).toEqual(["billing"]);
  });

  it("allows same table name in different schemas during project validation", () => {
    const t1: EntityElement = { ...(buildElement("entity", "Users") as EntityElement), schema: "public" };
    const t2: EntityElement = { ...(buildElement("entity", "Users") as EntityElement), schema: "billing" };
    const project: Project = {
      id: "p1",
      name: "DB",
      description: "",
      kind: "database",
      stackId: "postgres",
      colorId: "green",
      database: pgDb,
      schemas: ["public", "billing"],
      updatedAt: 1000,
      elements: [t1, t2],
    };
    expect(validateProject(project, [project]).filter((i) => i.severity === "error")).toEqual([]);
  });

  it("builds apply tables with schema and cross-schema refSchema", () => {
    const customer: EntityElement = { ...(buildElement("entity", "Customer") as EntityElement), schema: "public" };
    const invoice: EntityElement = {
      ...(buildElement("entity", "Invoice") as EntityElement),
      schema: "billing",
      attributes: [
        {
          id: "a1",
          name: "CustomerId",
          dataType: "identifier",
          refEntityId: customer.id,
          mandatory: true,
          length: 0,
          defaultValue: "",
          autoNumber: false,
          deleteRule: "protect",
        },
      ],
    };
    const tables = buildApplyTables([customer, invoice], "public");
    expect(tables[1].schema).toBe("billing");
    expect(tables[1].columns[0].refSchema).toBe("public");
    expect(tables[1].columns[0].refTable).toBe("Customer");
  });

  it("parses migration entries, publish outcome, and rollback outcome", () => {
    const list = parseMigrations([
      {
        id: "m1",
        projectId: "p1",
        version: 1,
        status: "applied",
        summary: "Applied 1 change.",
        publishedBy: "admin@masihawam.com",
        engine: "postgres",
        statements: [{ schema: "billing", table: "", action: "create schema", sql: "CREATE SCHEMA \"billing\"", downSql: "DROP SCHEMA IF EXISTS \"billing\"" }],
        createdAt: "2026-11-30T00:00:00Z",
      },
    ]);
    expect(list).toHaveLength(1);
    expect(list[0].statements[0].action).toBe("create schema");

    const pub = parsePublishOutcome({
      ok: true,
      applied: true,
      hasChanges: true,
      hasDestructive: false,
      message: "Applied.",
      statements: [{ schema: "billing", table: "Invoice", action: "create table", sql: "CREATE TABLE ...", downSql: "DROP TABLE ..." }],
    });
    expect(pub.applied).toBe(true);
    expect(pub.hasChanges).toBe(true);

    const rb = parseRollbackOutcome({ ok: true, rolledBack: true, message: "Rolled back.", statements: [] });
    expect(rb.rolledBack).toBe(true);
  });

  it("retains all sync statement actions in parsePublishOutcome", () => {
    const actions = [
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
    ] as const;

    const outcome = parsePublishOutcome({
      ok: true,
      applied: false,
      hasChanges: true,
      hasDestructive: true,
      message: "10 statements",
      statements: actions.map((action, idx) => ({
        schema: "master",
        table: action.includes("schema") ? "" : "Company",
        action,
        sql: action === "skip" ? "" : `-- ${idx}`,
        destructive: action.startsWith("drop"),
        reason: "",
      })),
    });

    expect(outcome.statements.map((s) => s.action)).toEqual([...actions]);
    expect(outcome.hasChanges).toBe(true);
    expect(outcome.hasDestructive).toBe(true);
  });
});
