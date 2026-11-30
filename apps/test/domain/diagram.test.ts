import { describe, expect, it } from "vitest";
import {
  OVERVIEW_SCOPE,
  autoLayoutOverview,
  autoLayoutSchema,
  buildSchemaOverview,
  buildSchemaSlice,
  clearSchemaPositions,
  withSchemaPosition,
} from "../../src/domain/diagram";
import { buildElement } from "../../src/domain/factories";
import type { DiagramElement, EntityElement } from "../../src/domain/model";

function fkAttr(id: string, name: string, refEntityId: string) {
  return {
    id,
    name,
    dataType: "identifier" as const,
    refEntityId,
    mandatory: true,
    length: 0,
    defaultValue: "",
    autoNumber: false,
    deleteRule: "protect" as const,
  };
}

describe("multi-schema diagram domain", () => {
  const customer: EntityElement = { ...(buildElement("entity", "Customer") as EntityElement), schema: "master" };
  const warehouse: EntityElement = { ...(buildElement("entity", "Warehouse") as EntityElement), schema: "master" };
  const order: EntityElement = {
    ...(buildElement("entity", "SalesOrder") as EntityElement),
    schema: "sales",
    attributes: [
      fkAttr("a1", "CustomerId", customer.id),
      fkAttr("a2", "WarehouseId", warehouse.id),
    ],
  };
  const orderLine: EntityElement = {
    ...(buildElement("entity", "SalesOrderLine") as EntityElement),
    schema: "sales",
    attributes: [fkAttr("a3", "OrderId", order.id)],
  };
  const invoice: EntityElement = {
    ...(buildElement("entity", "Invoice") as EntityElement),
    schema: "finance",
    attributes: [
      fkAttr("a4", "CustomerId", customer.id),
      fkAttr("a5", "SalesOrderId", order.id),
    ],
  };
  const all = [customer, warehouse, order, orderLine, invoice];
  const schemaOf = (e: EntityElement) => e.schema ?? "public";

  it("slices a schema into owned tables and deduplicated external stub tables", () => {
    const withExt = buildSchemaSlice(all, "sales", schemaOf, true);
    expect(withExt.owned.map((e) => e.name)).toEqual(["SalesOrder", "SalesOrderLine"]);
    expect(withExt.external.map((e) => e.name)).toEqual(["Customer", "Warehouse"]);

    const withoutExt = buildSchemaSlice(all, "sales", schemaOf, false);
    expect(withoutExt.owned.map((e) => e.name)).toEqual(["SalesOrder", "SalesOrderLine"]);
    expect(withoutExt.external).toEqual([]);
  });

  it("lays out external stubs to the left of owned tables", () => {
    const slice = buildSchemaSlice(all, "sales", schemaOf, true);
    const pos = autoLayoutSchema(slice.owned, slice.external);
    expect(pos[customer.id].x).toBeLessThan(pos[order.id].x);
    expect(pos[warehouse.id].x).toBeLessThan(pos[order.id].x);
    expect(pos[order.id].x).toBeLessThan(pos[orderLine.id].x);
  });

  it("builds schema overview nodes and aggregated cross-schema edges", () => {
    const { nodes, edges } = buildSchemaOverview(["master", "sales", "finance"], all, schemaOf);
    expect(nodes.find((n) => n.schema === "master")).toMatchObject({ tableCount: 2, incomingDeps: 3, outgoingDeps: 0 });
    expect(nodes.find((n) => n.schema === "sales")).toMatchObject({ tableCount: 2, outgoingDeps: 2, incomingDeps: 1 });
    expect(nodes.find((n) => n.schema === "finance")).toMatchObject({ tableCount: 1, outgoingDeps: 2, incomingDeps: 0 });

    expect(edges).toHaveLength(3);
    expect(edges.find((e) => e.id === "sales->master")?.relationCount).toBe(2);

    const overviewPos = autoLayoutOverview(nodes, edges);
    expect(overviewPos.master.x).toBeLessThan(overviewPos.sales.x);
    expect(overviewPos.sales.x).toBeLessThan(overviewPos.finance.x);
  });

  it("isolates and clears positions per scope", () => {
    let diagram = buildElement("entityDiagram", "MainDiagram") as DiagramElement;
    diagram = withSchemaPosition(diagram, "sales", order.id, { x: 100, y: 200 });
    diagram = withSchemaPosition(diagram, OVERVIEW_SCOPE, "sales", { x: 50, y: 50 });

    expect(diagram.schemaPositions?.sales[order.id]).toEqual({ x: 100, y: 200 });
    expect(diagram.schemaPositions?.[OVERVIEW_SCOPE].sales).toEqual({ x: 50, y: 50 });

    const cleared = clearSchemaPositions(diagram, "sales");
    expect(cleared.schemaPositions?.sales).toBeUndefined();
    expect(cleared.schemaPositions?.[OVERVIEW_SCOPE].sales).toEqual({ x: 50, y: 50 });
  });

  it("aligns autoLayoutSchema and autoLayoutOverview coordinates to the active gridSize", () => {
    const slice = buildSchemaSlice(all, "sales", schemaOf, true);
    for (const gridSize of [24, 32]) {
      const schemaPos = autoLayoutSchema(slice.owned, slice.external, gridSize);
      for (const pos of Object.values(schemaPos)) {
        expect(pos.x % gridSize).toBe(0);
        expect(pos.y % gridSize).toBe(0);
      }

      const { nodes, edges } = buildSchemaOverview(["master", "sales", "finance"], all, schemaOf);
      const overviewPos = autoLayoutOverview(nodes, edges, gridSize);
      for (const pos of Object.values(overviewPos)) {
        expect(pos.x % gridSize).toBe(0);
        expect(pos.y % gridSize).toBe(0);
      }
    }
  });
});
