import { describe, expect, it } from "vitest";
import type { Project } from "@/domain/project";
import {
  buildSqlSchemaMap,
  detectDestructiveSql,
  exportRowsToCsv,
  exportRowsToJson,
  parseQueryExecutionResult,
  parseQueryHistoryEntry,
  parseQueryHistoryList,
  stripSqlCommentsAndLiterals,
} from "@/domain/sql-query";

describe("sql-query extra coverage", () => {
  it("parses query history entries, lists, and execution results with defaults and invalid inputs", () => {
    expect(parseQueryHistoryEntry(null)).toBeNull();
    expect(parseQueryHistoryEntry({ id: "1" })).toBeNull();
    expect(
      parseQueryHistoryEntry({
        id: "h1",
        projectId: "p1",
        sql: "SELECT 1",
        createdAt: "2026-01-01",
        status: "blocked",
        schema: "public",
        errorMessage: "denied",
      }),
    ).toMatchObject({ status: "blocked", schema: "public", errorMessage: "denied", readOnly: true });

    expect(parseQueryHistoryList("not-array")).toEqual([]);
    expect(parseQueryHistoryList([{ id: "bad" }])).toEqual([]);

    expect(parseQueryExecutionResult(null)).toMatchObject({ ok: false, message: "No answer from the backend." });
    expect(
      parseQueryExecutionResult({
        ok: true,
        columns: ["bad", { name: "id", nullable: false, readOnly: false }],
        rows: ["bad", [1, undefined]],
        rowsAffected: 1,
        truncated: true,
        durationMs: 3,
        commandTag: "SELECT",
      }),
    ).toMatchObject({
      ok: true,
      columns: [{ name: "id", type: "text", nullable: false, readOnly: false }],
      rows: [["1", null]],
    });
  });

  it("strips comments/quotes/brackets, detects destructive SQL, builds schema map, and exports CSV/JSON", () => {
    const stripped = stripSqlCommentsAndLiterals(
      "-- c\n/* block */ SELECT 'a''b', \"c\"\"d\", [col]]1], `t` FROM Users",
    );
    expect(stripped).not.toContain("block");
    expect(stripped).toContain("FROM Users");

    // Unterminated block comment
    expect(stripSqlCommentsAndLiterals("SELECT /* open")).toBe("SELECT  ");

    expect(detectDestructiveSql("; DROP TABLE a; TRUNCATE t; ALTER TABLE a ADD x int; DELETE FROM a; UPDATE a SET x=1")).toEqual([
      "Contains DROP statement",
      "Contains TRUNCATE statement",
      "Contains ALTER statement",
      "Contains DELETE without WHERE clause",
      "Contains UPDATE without WHERE clause",
    ]);

    const pgProject = {
      id: "p1",
      kind: "backend",
      database: { engine: "postgres" },
      elements: [{ id: "e1", kind: "entity", name: "User", schema: "auth", attributes: [{ id: "a1", name: "Email" }] }],
    } as unknown as Project;
    expect(buildSqlSchemaMap(pgProject)).toEqual({
      User: ["Id", "Email"],
      "auth.User": ["Id", "Email"],
    });

    const cols = [
      { name: "Name", type: "text", nullable: true, readOnly: false },
      { name: 'Note, "1"', type: "text", nullable: true, readOnly: false },
    ];
    expect(exportRowsToCsv(cols, [['a, "b"', null]])).toBe('Name,"Note, ""1"""\r\n"a, ""b""",');
    expect(JSON.parse(exportRowsToJson(cols, [["Alice"]]))).toEqual([{ Name: "Alice", 'Note, "1"': null }]);
  });
});
