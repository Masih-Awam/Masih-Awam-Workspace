import { describe, expect, it } from "vitest";
import { defaultConnection } from "../../src/domain/database";
import { buildElement } from "../../src/domain/factories";
import type { EntityElement } from "../../src/domain/model";
import type { Project } from "../../src/domain/project";
import {
  buildSqlSchemaMap,
  detectDestructiveSql,
  exportRowsToCsv,
  exportRowsToJson,
  parseQueryExecutionResult,
  wrapExplainSql,
} from "../../src/domain/sql-query";

describe("sql-query domain", () => {
  it("detects destructive SQL while ignoring comments and quoted strings", () => {
    expect(detectDestructiveSql(`SELECT * FROM "master"."Company"`)).toEqual([]);
    expect(detectDestructiveSql(`-- DROP TABLE foo\nSELECT 'TRUNCATE TABLE bar' AS note`)).toEqual([]);
    expect(detectDestructiveSql(`DELETE FROM "Company" WHERE "Id" = 1`)).toEqual([]);
    expect(detectDestructiveSql(`UPDATE "Company" SET "Name" = 'X' WHERE "Id" = 1`)).toEqual([]);

    expect(detectDestructiveSql(`DROP TABLE "Company"`)).toEqual(["Contains DROP statement"]);
    expect(detectDestructiveSql(`TRUNCATE TABLE "Company"`)).toEqual(["Contains TRUNCATE statement"]);
    expect(detectDestructiveSql(`DELETE FROM "Company"`)).toEqual(["Contains DELETE without WHERE clause"]);
    expect(detectDestructiveSql(`UPDATE "Company" SET "Name" = 'X'`)).toEqual([
      "Contains UPDATE without WHERE clause",
    ]);
  });

  it("builds schema-aware autocomplete map with Id and modeled attributes", () => {
    const company: EntityElement = {
      ...(buildElement("entity", "Company") as EntityElement),
      schema: "master",
      attributes: [
        {
          id: "a1",
          name: "Code",
          dataType: "text",
          length: 20,
          mandatory: true,
          defaultValue: "",
          autoNumber: false,
          deleteRule: "protect",
        },
      ],
    };
    const project: Project = {
      id: "pg",
      name: "ERP",
      description: "",
      kind: "database",
      stackId: "postgres",
      colorId: "green",
      database: defaultConnection("postgres"),
      schemas: ["public", "master"],
      elements: [company],
      updatedAt: 1000,
    };

    const map = buildSqlSchemaMap(project);
    expect(map.Company).toEqual(["Id", "Code"]);
    expect(map["master.Company"]).toEqual(["Id", "Code"]);
  });

  it("exports CSV and JSON cleanly and wraps EXPLAIN per engine", () => {
    const cols = [
      { name: "Id", type: "int8", nullable: false, readOnly: true },
      { name: "Name", type: "text", nullable: true, readOnly: true },
    ];
    const rows = [
      ["1", 'Acme, "Corp"'],
      ["2", null],
    ];
    expect(exportRowsToCsv(cols, rows)).toBe('Id,Name\r\n1,"Acme, ""Corp"""\r\n2,');
    expect(JSON.parse(exportRowsToJson(cols, rows))).toEqual([
      { Id: "1", Name: 'Acme, "Corp"' },
      { Id: "2", Name: null },
    ]);

    expect(wrapExplainSql("SELECT 1;", "postgres", false)).toBe("EXPLAIN SELECT 1");
    expect(wrapExplainSql("SELECT 1;", "sqlite", false)).toBe("EXPLAIN QUERY PLAN SELECT 1");

    const parsed = parseQueryExecutionResult({
      ok: true,
      message: "Returned 1 row.",
      columns: cols,
      rows: [["1", null]],
      durationMs: 12,
      truncated: false,
      commandTag: "SELECT 1",
    });
    expect(parsed.ok).toBe(true);
    expect(parsed.rows[0][1]).toBeNull();
  });
});
