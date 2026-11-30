import { describe, expect, it } from "vitest";
import { defaultConnection } from "../../src/domain/database";
import { buildElement } from "../../src/domain/factories";
import type { EntityElement } from "../../src/domain/model";
import type { Project } from "../../src/domain/project";
import {
  buildSqlCatalog,
  computeSqlSuggestions,
  inferQuerySchema,
  resolveSqlDropInsert,
} from "../../src/domain/sql-autocomplete";

function makeSampleProject(): Project {
  const customer: EntityElement = {
    ...(buildElement("entity", "Customer") as EntityElement),
    schema: "master",
    attributes: [
      {
        id: "cust-name",
        name: "Name",
        dataType: "text",
        length: 100,
        mandatory: true,
        defaultValue: "",
        autoNumber: false,
        deleteRule: "protect",
      },
    ],
  };
  const salesOrder: EntityElement = {
    ...(buildElement("entity", "SalesOrder") as EntityElement),
    schema: "sales",
    attributes: [
      {
        id: "so-cust",
        name: "CustomerId",
        dataType: "identifier",
        refEntityId: customer.id,
        mandatory: true,
        length: 0,
        defaultValue: "",
        autoNumber: false,
        deleteRule: "protect",
      },
      {
        id: "so-date",
        name: "OrderDate",
        dataType: "date",
        mandatory: true,
        length: 0,
        defaultValue: "",
        autoNumber: false,
        deleteRule: "protect",
      },
    ],
  };
  const salesOrderLine: EntityElement = {
    ...(buildElement("entity", "SalesOrderLine") as EntityElement),
    schema: "sales",
    attributes: [
      {
        id: "sol-so",
        name: "SalesOrderId",
        dataType: "identifier",
        refEntityId: salesOrder.id,
        mandatory: true,
        length: 0,
        defaultValue: "",
        autoNumber: false,
        deleteRule: "delete",
      },
    ],
  };

  return {
    id: "erp",
    name: "ERP",
    description: "",
    kind: "database",
    stackId: "postgres",
    colorId: "green",
    database: defaultConnection("postgres"),
    schemas: ["master", "sales"],
    elements: [customer, salesOrder, salesOrderLine],
    updatedAt: 1000,
  };
}

describe("sql-autocomplete (zero-LLM)", () => {
  const catalog = buildSqlCatalog(makeSampleProject());

  it("provides alias-aware dot completion", () => {
    const sql = 'SELECT o. FROM "sales"."SalesOrder" o';
    const cursor = 'SELECT o.'.length;
    const res = computeSqlSuggestions(sql, cursor, catalog, "sales");
    expect(res).not.toBeNull();
    expect(res?.items.map((i) => i.label)).toEqual(["Id", "CustomerId", "OrderDate"]);
    expect(res?.items[1].apply).toBe('"CustomerId"');
  });

  it("provides schema dot completion for tables in that schema", () => {
    const sql = "SELECT * FROM master.";
    const res = computeSqlSuggestions(sql, sql.length, catalog, "sales");
    expect(res?.items.map((i) => i.label)).toEqual(["Customer"]);
    expect(res?.items[0].apply).toBe('"Customer"');
  });

  it("suggests FK-aware JOINs in both parent and child directions", () => {
    const sql = 'SELECT * FROM "sales"."SalesOrder" so JOIN ';
    const res = computeSqlSuggestions(sql, sql.length, catalog, "sales");
    const fkItems = res?.items.filter((i) => i.type === "snippet") ?? [];
    expect(fkItems.map((i) => i.apply)).toContain(
      '"master"."Customer" cu ON cu."Id" = so."CustomerId"',
    );
    expect(fkItems.map((i) => i.apply)).toContain(
      '"sales"."SalesOrderLine" sol ON sol."SalesOrderId" = so."Id"',
    );
  });

  it("suggests FK condition inside ON clause", () => {
    const sql = 'SELECT * FROM "sales"."SalesOrder" so JOIN "master"."Customer" c ON ';
    const res = computeSqlSuggestions(sql, sql.length, catalog, "sales");
    expect(res?.items[0].apply).toBe('c."Id" = so."CustomerId"');
  });

  it("prioritizes defaultSchema tables in FROM and includes SQL snippets", () => {
    const fromSql = "SELECT * FROM ";
    const fromRes = computeSqlSuggestions(fromSql, fromSql.length, catalog, "sales");
    const salesOrderItem = fromRes?.items.find((i) => i.label === "sales.SalesOrder");
    const customerItem = fromRes?.items.find((i) => i.label === "master.Customer");
    expect((salesOrderItem?.boost ?? 0)).toBeGreaterThan(customerItem?.boost ?? 0);

    const snipRes = computeSqlSuggestions("sel", 3, catalog, "sales");
    expect(snipRes?.items[0].label).toBe("sel");
    expect(snipRes?.items[0].apply).toContain('FROM "sales"."SalesOrder"');
  });

  it("handles smart context-aware drag-and-drop for tables and columns", () => {
    // 1. Empty editor + table drop -> full SELECT template
    const emptyDrop = resolveSqlDropInsert(
      "",
      0,
      { kind: "table", schema: "sales", table: "SalesOrder" },
      catalog,
      false,
    );
    expect(emptyDrop.insert).toBe('SELECT *\nFROM "sales"."SalesOrder"\nLIMIT 100;');

    // 2. Existing SalesOrder query + drop FK-related Customer -> auto-JOIN
    const existing = 'SELECT *\nFROM "sales"."SalesOrder" so';
    const joinDrop = resolveSqlDropInsert(
      existing,
      existing.length,
      { kind: "table", schema: "master", table: "Customer" },
      catalog,
      false,
    );
    expect(joinDrop.insert).toBe('\nJOIN "master"."Customer" cu ON cu."Id" = so."CustomerId"');

    // 3. Shift+Drop table -> raw qualified identifier
    const shiftDrop = resolveSqlDropInsert(
      existing,
      existing.length,
      { kind: "table", schema: "master", table: "Customer" },
      catalog,
      true,
    );
    expect(shiftDrop.insert).toBe(' "master"."Customer"');

    // 4. Empty editor + column drop -> SELECT "Col" FROM table
    const colEmpty = resolveSqlDropInsert(
      "",
      0,
      { kind: "column", schema: "sales", table: "SalesOrder", column: "OrderDate" },
      catalog,
      false,
    );
    expect(colEmpty.insert).toBe('SELECT "OrderDate"\nFROM "sales"."SalesOrder"\nLIMIT 100;');

    // 5. Column drop into aliased SELECT query -> alias."Col"
    const selQuery = 'SELECT so."Id" FROM "sales"."SalesOrder" so';
    const colSelect = resolveSqlDropInsert(
      selQuery,
      'SELECT so."Id"'.length,
      { kind: "column", schema: "sales", table: "SalesOrder", column: "OrderDate" },
      catalog,
      false,
    );
    expect(colSelect.insert).toBe(', so."OrderDate"');
  });

  it("auto-infers target schema from qualified or unqualified SQL queries", () => {
    expect(inferQuerySchema('SELECT * FROM "sales"."SalesOrder"', catalog)).toBe("sales");
    expect(inferQuerySchema('SELECT * FROM "Customer"', catalog)).toBe("master");
    expect(inferQuerySchema("SELECT 1", catalog)).toBeUndefined();
  });

  it("adapts identifier quoting and SELECT limits per database dialect (MySQL, SQL Server)", () => {
    const base = makeSampleProject();
    const mysqlCatalog = buildSqlCatalog({
      ...base,
      database: { ...defaultConnection("mysql") },
    });

    const mysqlDrop = resolveSqlDropInsert(
      "",
      0,
      { kind: "table", schema: "", table: "SalesOrder" },
      mysqlCatalog,
      false,
    );
    expect(mysqlDrop.insert).toBe("SELECT *\nFROM `SalesOrder`\nLIMIT 100;");

    const mysqlDot = computeSqlSuggestions(
      "SELECT o. FROM `SalesOrder` o",
      "SELECT o.".length,
      mysqlCatalog,
    );
    expect(mysqlDot?.items[1].apply).toBe("`CustomerId`");

    const mssqlCatalog = buildSqlCatalog({
      ...base,
      database: { ...defaultConnection("sqlserver") },
    });
    const mssqlDrop = resolveSqlDropInsert(
      "",
      0,
      { kind: "table", schema: "dbo", table: "SalesOrder" },
      mssqlCatalog,
      false,
    );
    expect(mssqlDrop.insert).toBe("SELECT TOP 100 *\nFROM [SalesOrder];");
  });
});
