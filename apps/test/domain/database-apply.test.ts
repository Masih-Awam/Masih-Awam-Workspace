import { describe, expect, it } from "vitest";
import { buildApplyTables, parseApplyOutcome, tablesToCreate } from "../../src/domain/database-apply";
import { pointSharedDataAtSharedPostgres } from "../../src/domain/migrate";
import { SHARED_POSTGRES, seedProjects } from "../../src/domain/seed";
import type { EntityElement } from "../../src/domain/model";
import type { Project } from "../../src/domain/project";

const entities = (project: Project) => project.elements.filter((element): element is EntityElement => element.kind === "entity");

describe("buildApplyTables", () => {
  const backend = seedProjects().find((project) => project.id === "invoice-api")!;

  it("sends every table of the project with its columns, and nothing else", () => {
    const tables = buildApplyTables(backend.elements);
    expect(tables.map((table) => table.name)).toEqual(entities(backend).map((entity) => entity.name));
    for (const table of tables) expect(Object.keys(table).sort()).toEqual(["columns", "name"]);
  });

  it("resolves a reference to the name of the table it points at", () => {
    const tables = buildApplyTables(backend.elements);
    const references = tables.flatMap((table) => table.columns.filter((column) => column.type === "identifier"));
    expect(references.length).toBeGreaterThan(0);
    for (const column of references) {
      expect(tables.map((table) => table.name)).toContain(column.refTable);
      expect(["protect", "delete", "ignore"]).toContain(column.deleteRule);
    }
    // Columns that are not references point at nothing.
    expect(tables.flatMap((table) => table.columns).filter((column) => column.type !== "identifier").every((column) => column.refTable === "")).toBe(true);
  });

  it("carries the platform's columns as audit or softDelete, and nothing else as a system column", () => {
    const [entity] = entities(backend);
    const audit = { ...entity.attributes[0], id: "a", name: "CreatedAt", system: "audit" as const };
    const standard = { ...entity.attributes[0], id: "s", name: "Std", system: "staticStandard" as const };
    const soft = { ...entity.attributes[0], id: "d", name: "DeletedAt", system: "softDelete" as const };
    const [table] = buildApplyTables([{ ...entity, attributes: [audit, standard, soft] }]);
    expect(table.columns.map((column) => column.system)).toEqual(["audit", "", "softDelete"]);
  });

  it("ignores everything that is not a table", () => {
    const frontend = seedProjects().find((project) => project.kind === "frontend")!;
    expect(buildApplyTables(frontend.elements)).toEqual([]);
  });
});

describe("parseApplyOutcome", () => {
  it("reads a good answer", () => {
    const outcome = parseApplyOutcome({
      ok: true,
      applied: false,
      message: "2 tables will be created.",
      statements: [
        { table: "A", action: "create table", sql: "CREATE TABLE ..." },
        { table: "B", action: "skip", reason: "exists" },
        { table: "A", action: "add foreign key", sql: "ALTER TABLE ..." },
      ],
    });
    expect(outcome).toMatchObject({ ok: true, applied: false, message: "2 tables will be created." });
    expect(outcome.statements).toHaveLength(3);
    expect(outcome.statements[1]).toEqual({ table: "B", action: "skip", sql: "", reason: "exists" });
    expect(tablesToCreate(outcome.statements)).toBe(1);
  });

  it("never reports applied without ok, and drops statements it does not understand", () => {
    expect(parseApplyOutcome({ ok: false, applied: true, message: "x" }).applied).toBe(false);
    const outcome = parseApplyOutcome({
      ok: true,
      message: "m",
      statements: [{ table: "A", action: "drop table", sql: "DROP TABLE A" }, { table: 5, action: "skip" }, null, "x"],
    });
    expect(outcome.statements).toEqual([]);
  });

  it("treats anything that is not an object as a refusal", () => {
    for (const value of [null, undefined, "ok", 7, []]) {
      expect(parseApplyOutcome(value)).toMatchObject({ ok: false, applied: false, statements: [] });
    }
  });
});

describe("Shared Data and the shared PostgreSQL", () => {
  it("is seeded to connect to shared-postgres, with no password stored", () => {
    const shared = seedProjects().find((project) => project.id === "shared-data")!;
    expect(shared.database).toEqual(SHARED_POSTGRES);
    expect(shared.database).toMatchObject({ engine: "postgres", host: "shared-postgres", port: 5432, database: "shared", username: "postgres" });
    expect(JSON.stringify(shared.database)).not.toMatch(/password/i);
    expect(buildApplyTables(shared.elements).map((table) => table.name)).toEqual(["Country"]);
  });

  it("moves an untouched old Shared Data connection and leaves a changed one alone", () => {
    const old = seedProjects().map((project) =>
      project.id === "shared-data" ? { ...project, database: { ...SHARED_POSTGRES, host: "localhost", username: "" } } : project,
    );
    const moved = pointSharedDataAtSharedPostgres(old).find((project) => project.id === "shared-data")!;
    expect(moved.database).toEqual(SHARED_POSTGRES);

    const custom = { ...SHARED_POSTGRES, host: "db.company.internal", username: "me" };
    const kept = pointSharedDataAtSharedPostgres(
      old.map((project) => (project.id === "shared-data" ? { ...project, database: custom } : project)),
    ).find((project) => project.id === "shared-data")!;
    expect(kept.database).toEqual(custom);
    // Other projects are never touched.
    const others = pointSharedDataAtSharedPostgres(old).filter((project) => project.id !== "shared-data");
    expect(others).toEqual(old.filter((project) => project.id !== "shared-data"));
  });
});
