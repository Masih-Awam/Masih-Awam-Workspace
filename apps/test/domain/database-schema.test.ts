import { describe, expect, it } from "vitest";
import { changeEngine, chooseSchema, connectionSummary, defaultConnection, schemaOf, testPayload, validateConnection } from "../../src/domain/database";

const postgres = { ...defaultConnection("postgres"), host: "postgres", database: "app", username: "app" };

describe("database schemas", () => {
  it("only engines with a schema level get one", () => {
    expect(defaultConnection("postgres").schema).toBe("public");
    expect(defaultConnection("sqlserver").schema).toBe("dbo");
    for (const engine of ["sqlite", "mysql", "mariadb", "oracle"] as const) expect(defaultConnection(engine).schema).toBe("");
  });

  it("falls back to the default for an empty schema and for projects saved before schemas existed", () => {
    expect(schemaOf({ ...postgres, schema: "" })).toBe("public");
    expect(schemaOf({ ...postgres, schema: "  " })).toBe("public");
    const { schema: _schema, ...old } = postgres;
    expect(schemaOf(old)).toBe("public");
    expect(schemaOf({ ...postgres, schema: "billing" })).toBe("billing");
    expect(schemaOf({ ...defaultConnection("sqlite"), schema: "ignored" })).toBe("");
  });

  it("accepts any real schema name and rejects only what cannot be one", () => {
    for (const ok of ["public", "billing", "_internal", "Sales2", "My-Schema", "données", "a".repeat(63)]) {
      expect(validateConnection({ ...postgres, schema: ok }).schema).toBeUndefined();
    }
    for (const bad of ["a\nb", "a\u0000b", "a".repeat(64)]) {
      expect(validateConnection({ ...postgres, schema: bad }).schema).toBeDefined();
    }
    // SQLite has no schema level, so nothing is checked there.
    expect(validateConnection({ ...defaultConnection("sqlite"), schema: "a\nb" }).schema).toBeUndefined();
  });

  it("keeps a typed schema across engines that have schemas, and resets it otherwise", () => {
    expect(changeEngine({ ...postgres, schema: "billing" }, "sqlserver").schema).toBe("billing");
    expect(changeEngine(postgres, "sqlserver").schema).toBe("dbo");
    expect(changeEngine({ ...postgres, schema: "billing" }, "mysql").schema).toBe("");
    expect(changeEngine(defaultConnection("sqlite"), "postgres").schema).toBe("public");
  });

  it("mentions a schema in the summary only when it is not the default", () => {
    expect(connectionSummary(postgres)).toBe("PostgreSQL at postgres:5432/app");
    expect(connectionSummary({ ...postgres, schema: "billing" })).toBe("PostgreSQL at postgres:5432/app schema billing");
  });

  it("does not send a typed schema to the backend: the backend lists the real ones", () => {
    expect(testPayload({ ...postgres, schema: "billing" }, "pw")).not.toHaveProperty("schema");
  });

  it("selects only a schema that was really found", () => {
    const found = ["billing", "public", "sales"];
    expect(chooseSchema({ ...postgres, schema: "sales" }, found)).toBe("sales");
    // The one chosen before is gone, so fall back to the engine's default, then to the first.
    expect(chooseSchema({ ...postgres, schema: "old" }, found)).toBe("public");
    expect(chooseSchema({ ...postgres, schema: "old" }, ["billing", "sales"])).toBe("billing");
    // Nothing found: leave the choice alone, the form disables the list.
    expect(chooseSchema({ ...postgres, schema: "old" }, [])).toBe("old");
  });
});
