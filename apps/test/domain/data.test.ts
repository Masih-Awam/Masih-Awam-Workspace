import { describe, expect, it } from "vitest";
import {
  columnDrift,
  dataProblem,
  FIRST_PAGE,
  nextSort,
  pageRange,
  parseConnectionInfo,
  parseDataAnswer,
  PROBLEM_MESSAGES,
  writableValues,
  type DataColumn,
} from "../../src/domain/data";
import type { Attribute } from "../../src/domain/model";

const col = (name: string, over: Partial<DataColumn> = {}): DataColumn => ({ name, type: "text", nullable: true, readOnly: false, ...over });
const attr = (name: string) => ({ name }) as Attribute;

describe("parseConnectionInfo", () => {
  it("reads who the connection points at", () => {
    expect(parseConnectionInfo({ engine: "postgres", host: "shared-postgres", port: 5432, database: "shared", username: "postgres", schema: "public", hasPassword: true })).toEqual({
      engine: "postgres", host: "shared-postgres", port: 5432, database: "shared", username: "postgres", schema: "public", hasPassword: true,
    });
  });
  it("fills what a SQLite connection leaves out", () => {
    expect(parseConnectionInfo({ engine: "sqlite", database: "app.db", hasPassword: false })).toMatchObject({ host: "", port: 0, username: "", schema: "", hasPassword: false });
  });
  it("never reports a password it was not told about", () => {
    expect(parseConnectionInfo({ engine: "postgres", database: "d", hasPassword: "yes" })?.hasPassword).toBe(false);
  });
  it("refuses anything else", () => {
    for (const value of [null, "x", [], {}, { engine: 1, database: "d" }, { engine: "postgres" }]) expect(parseConnectionInfo(value)).toBeNull();
  });
});

describe("parseDataAnswer", () => {
  it("reads rows with NULLs and columns", () => {
    const answer = parseDataAnswer({
      ok: true,
      exists: true,
      writable: true,
      total: 2,
      columns: [{ name: "Id", type: "bigint", nullable: false, readOnly: true }, { name: "Name", type: "character varying", nullable: true }],
      rows: [["1", "Indonesia"], ["2", null]],
    });
    expect(answer.ok).toBe(true);
    expect(answer.data).toMatchObject({ exists: true, writable: true, total: 2 });
    expect(answer.data.columns[0]).toEqual({ name: "Id", type: "bigint", nullable: false, readOnly: true });
    expect(answer.data.columns[1].readOnly).toBe(false);
    expect(answer.data.rows).toEqual([["1", "Indonesia"], ["2", null]]);
  });
  it("keeps the id of a new row and the message of a refusal", () => {
    expect(parseDataAnswer({ ok: true, id: "7" }).id).toBe("7");
    expect(parseDataAnswer({ ok: false, message: '"Name" is required.' })).toMatchObject({ ok: false, message: '"Name" is required.' });
  });
  it("is a refusal for anything that is not an answer", () => {
    for (const value of [null, undefined, "ok", 5, []]) {
      expect(parseDataAnswer(value)).toMatchObject({ ok: false, data: { rows: [], columns: [], total: 0 } });
    }
  });
  it("drops malformed columns and rows instead of guessing", () => {
    const answer = parseDataAnswer({ ok: true, columns: [null, { name: 1 }, { name: "A", type: "text" }], rows: ["x", [1, "a", null]] });
    expect(answer.data.columns.map((c) => c.name)).toEqual(["A"]);
    expect(answer.data.rows).toEqual([[null, "a", null]]);
  });
});

describe("dataProblem", () => {
  it("names each reason the rows cannot show", () => {
    expect(dataProblem(401, "")).toBe("session");
    expect(dataProblem(409, "no_connection")).toBe("no-connection");
    expect(dataProblem(409, "not_installed")).toBe("not-installed");
    expect(dataProblem(503, "sandbox_unavailable")).toBe("sandbox");
    expect(dataProblem(500, "")).toBe("failed");
    expect(dataProblem(0, "")).toBe("failed");
  });
  it("has a message for every reason", () => {
    expect(PROBLEM_MESSAGES["no-connection"]).toMatch(/Properties/);
    expect(PROBLEM_MESSAGES["not-installed"]).toMatch(/install/);
    expect(PROBLEM_MESSAGES.sandbox).toMatch(/Workspace CLI|mawam doctor/);
  });
});

describe("columnDrift", () => {
  it("compares the model with the real table by name and leaves Id to the database", () => {
    expect(columnDrift([attr("Name"), attr("IsoCode")], [col("Id"), col("Name")])).toEqual({ missing: ["IsoCode"], extra: [] });
    expect(columnDrift([attr("Name")], [col("Id"), col("Name"), col("Legacy")])).toEqual({ missing: [], extra: ["Legacy"] });
    expect(columnDrift([attr("Name")], [col("Id"), col("Name")])).toEqual({ missing: [], extra: [] });
  });
});

describe("paging and sorting", () => {
  it("describes the visible range", () => {
    expect(pageRange({ ...FIRST_PAGE, offset: 0 }, 50, 120)).toBe("1-50 of 120");
    expect(pageRange({ ...FIRST_PAGE, offset: 100 }, 20, 120)).toBe("101-120 of 120");
    expect(pageRange(FIRST_PAGE, 0, 0)).toBe("No rows");
  });
  it("cycles a heading: ascending, descending, back to the table's own order", () => {
    const asc = nextSort(FIRST_PAGE, "Name");
    expect(asc).toEqual({ sort: "Name", desc: false });
    const desc = nextSort({ ...FIRST_PAGE, ...asc }, "Name");
    expect(desc).toEqual({ sort: "Name", desc: true });
    expect(nextSort({ ...FIRST_PAGE, ...desc }, "Name")).toEqual({ sort: "", desc: false });
    expect(nextSort({ ...FIRST_PAGE, ...desc }, "Other")).toEqual({ sort: "Other", desc: false });
  });
});

describe("writableValues", () => {
  it("takes the editable cells of a row, NULL as empty, and skips what the database fills in", () => {
    const columns = [col("Id", { readOnly: true }), col("Name"), col("IsoCode")];
    expect(writableValues(columns, ["1", "Peru", null])).toEqual({ Name: "Peru", IsoCode: "" });
  });
});
