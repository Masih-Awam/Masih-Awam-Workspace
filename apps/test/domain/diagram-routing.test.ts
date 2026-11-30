import { describe, expect, it } from "vitest";
import { defaultConnection } from "../../src/domain/database";
import { withRelationshipRoutes } from "../../src/domain/diagram";
import {
  computeAutoRoutes,
  detectOccludedEdges,
  diagramSizeKey,
  findDiagramOcclusions,
  orthogonalRoutePoints,
  type Rect,
  type RoutableEdge,
} from "../../src/domain/diagram-routing";
import { buildElement, createProject } from "../../src/domain/factories";
import type { Attribute, DiagramElement, EntityElement } from "../../src/domain/model";
import type { Project } from "../../src/domain/project";
import { validateProject } from "../../src/domain/validate";

const companyRect: Rect = { id: "company", label: "master.Company", x: 40, y: 40, width: 210, height: 74 };
const statusRect: Rect = { id: "status", label: "SalesOrderStatus", x: 370, y: 40, width: 250, height: 140 };
const orderRect: Rect = { id: "order", label: "SalesOrder", x: 700, y: 40, width: 250, height: 340 };

describe("diagram-routing occlusion detection and auto-route", () => {
  it("reports zero occluded edges when a line runs cleanly between adjacent nodes", () => {
    const cleanEdge: RoutableEdge = {
      id: "e_status",
      sourceId: "order",
      targetId: "status",
      label: "SalesOrder.StatusId",
      sourceX: orderRect.x,
      sourceY: 160,
      targetX: statusRect.x + statusRect.width,
      targetY: 98,
      sourceSide: "left",
      targetSide: "right",
      laneOffset: 0,
      route: { axis: "x", offset: 0 },
    };

    expect(detectOccludedEdges([cleanEdge], [companyRect, statusRect, orderRect])).toEqual([]);
  });

  it("flags an edge that cuts horizontally behind an intervening node", () => {
    const occludedEdge: RoutableEdge = {
      id: "e_company",
      sourceId: "order",
      targetId: "company",
      label: "SalesOrder.CompanyId",
      sourceX: orderRect.x,
      sourceY: 130,
      targetX: companyRect.x + companyRect.width,
      targetY: 94,
      sourceSide: "left",
      targetSide: "right",
      laneOffset: 0,
      route: { axis: "y", offset: 0 },
    };

    const occluded = detectOccludedEdges([occludedEdge], [companyRect, statusRect, orderRect]);
    expect(occluded).toHaveLength(1);
    expect(occluded[0].edgeId).toBe("e_company");
    expect(occluded[0].blockedBy).toEqual(["SalesOrderStatus"]);
  });

  it("auto-routes an occluded edge cleanly around the blocking node", () => {
    const occludedEdge: RoutableEdge = {
      id: "e_company",
      sourceId: "order",
      targetId: "company",
      label: "SalesOrder.CompanyId",
      sourceX: orderRect.x,
      sourceY: 130,
      targetX: companyRect.x + companyRect.width,
      targetY: 94,
      sourceSide: "left",
      targetSide: "right",
      laneOffset: 0,
      route: { axis: "y", offset: 0 },
    };

    const rects = [companyRect, statusRect, orderRect];
    const updates = computeAutoRoutes([occludedEdge], rects);
    expect(updates.e_company).toBeDefined();

    const rerouted: RoutableEdge = { ...occludedEdge, route: updates.e_company };
    expect(detectOccludedEdges([rerouted], rects)).toEqual([]);
  });

  it("spreads multiple auto-routed edges onto distinct corridors without stacking", () => {
    const edge1: RoutableEdge = {
      id: "e1",
      sourceId: "order",
      targetId: "company",
      label: "SalesOrder.CompanyId",
      sourceX: orderRect.x,
      sourceY: 130,
      targetX: companyRect.x + companyRect.width,
      targetY: 94,
      sourceSide: "left",
      targetSide: "right",
      laneOffset: 0,
      route: { axis: "y", offset: 0 },
    };
    const edge2: RoutableEdge = {
      id: "e2",
      sourceId: "order",
      targetId: "company",
      label: "SalesOrder.ParentCompanyId",
      sourceX: orderRect.x,
      sourceY: 154,
      targetX: companyRect.x + companyRect.width,
      targetY: 94,
      sourceSide: "left",
      targetSide: "right",
      laneOffset: 0,
      route: { axis: "y", offset: 0 },
    };

    const rects = [companyRect, statusRect, orderRect];
    const updates = computeAutoRoutes([edge1, edge2], rects);
    expect(updates.e1).toBeDefined();
    expect(updates.e2).toBeDefined();

    const rerouted1 = { ...edge1, route: updates.e1 };
    const rerouted2 = { ...edge2, route: updates.e2 };
    expect(detectOccludedEdges([rerouted1, rerouted2], rects)).toEqual([]);

    const geom1 = orthogonalRoutePoints(rerouted1);
    const geom2 = orthogonalRoutePoints(rerouted2);
    expect(Math.hypot(geom1.routePoint.x - geom2.routePoint.x, geom1.routePoint.y - geom2.routePoint.y)).toBeGreaterThanOrEqual(14);
  });

  it("leaves already-clean edges untouched when computing auto-routes", () => {
    const cleanEdge: RoutableEdge = {
      id: "e_clean",
      sourceId: "order",
      targetId: "status",
      label: "SalesOrder.StatusId",
      sourceX: orderRect.x,
      sourceY: 160,
      targetX: statusRect.x + statusRect.width,
      targetY: 98,
      sourceSide: "left",
      targetSide: "right",
      laneOffset: 0,
      route: { axis: "x", offset: 0 },
    };
    const occludedEdge: RoutableEdge = {
      id: "e_company",
      sourceId: "order",
      targetId: "company",
      label: "SalesOrder.CompanyId",
      sourceX: orderRect.x,
      sourceY: 130,
      targetX: companyRect.x + companyRect.width,
      targetY: 94,
      sourceSide: "left",
      targetSide: "right",
      laneOffset: 0,
      route: { axis: "y", offset: 0 },
    };

    const updates = computeAutoRoutes([cleanEdge, occludedEdge], [companyRect, statusRect, orderRect]);
    expect(updates.e_clean).toBeUndefined();
    expect(updates.e_company).toBeDefined();
  });

  it("surfaces diagram overlap warnings in validateProject without opening the diagram and clears them after Auto-route", () => {
    const fk = (id: string, name: string, refEntityId: string): Attribute => ({
      id,
      name,
      dataType: "identifier",
      refEntityId,
      mandatory: true,
      length: 0,
      defaultValue: "",
      autoNumber: false,
      deleteRule: "protect",
    });

    const company: EntityElement = { ...(buildElement("entity", "Company") as EntityElement), schema: "master" };
    const status: EntityElement = { ...(buildElement("entity", "SalesOrderStatus") as EntityElement), schema: "sales" };
    const order: EntityElement = {
      ...(buildElement("entity", "SalesOrder") as EntityElement),
      schema: "sales",
      attributes: [
        fk("fk_company", "CompanyId", company.id),
        fk("fk_status", "StatusId", status.id),
      ],
    };

    const base = createProject({
      name: "TestERP",
      description: "",
      kind: "database",
      stackId: "postgres",
      colorId: "blue",
      database: defaultConnection("postgres"),
    });
    const baseDiagram = base.elements.find((e): e is DiagramElement => e.kind === "entityDiagram")!;
    const diagram: DiagramElement = {
      ...baseDiagram,
      // Route Payment.InvoiceId along x=678 then horizontally at y=264 right below ChartOfAccount (bottom=263).
      relationshipRoutes: { pay_inv: { axis: "x", offset: 183 } },
    };
    const positionedDiagram: DiagramElement = {
      ...diagram,
      schemaPositions: {
        sales: {
          [company.id]: { x: 40, y: 40 },
          [status.id]: { x: 370, y: 40 },
          [order.id]: { x: 700, y: 40 },
        },
      },
    };
    const project: Project = {
      ...base,
      schemas: ["master", "sales"],
      elements: [positionedDiagram, company, status, order],
    };

    const occlusions = findDiagramOcclusions(project);
    expect(occlusions).toHaveLength(1);
    expect(occlusions[0].scope).toBe("sales");
    expect(occlusions[0].occluded[0].label).toBe("SalesOrder.CompanyId");
    expect(occlusions[0].occluded[0].blockedBy).toContain("SalesOrderStatus");

    const issues = validateProject(project);
    expect(issues).toHaveLength(1);
    expect(issues[0].severity).toBe("warning");
    expect(issues[0].elementId).toBe(diagram.id);
    expect(issues[0].diagramScope).toBe("sales");
    expect(issues[0].message).toContain("SalesOrder.CompanyId");
    expect(issues[0].message).toContain("SalesOrderStatus");

    // Applying computeAutoRoutes clears the TrueChange warning.
    const nextRoutes = computeAutoRoutes(
      [
        {
          id: "fk_company",
          sourceId: order.id,
          targetId: company.id,
          label: "SalesOrder.CompanyId",
          sourceX: 700,
          sourceY: 130,
          targetX: 250,
          targetY: 94,
          sourceSide: "left",
          targetSide: "right",
          laneOffset: 0,
          route: { axis: "y", offset: 0 },
        },
      ],
      [
        { id: company.id, label: "master.Company", x: 40, y: 40, width: 210, height: 74 },
        { id: status.id, label: "SalesOrderStatus", x: 370, y: 40, width: 250, height: 106 },
        { id: order.id, label: "SalesOrder", x: 700, y: 40, width: 250, height: 130 },
      ],
    );
    const fixedProject: Project = {
      ...project,
      elements: [withRelationshipRoutes(positionedDiagram, nextRoutes), company, status, order],
    };
    expect(validateProject(fixedProject)).toEqual([]);
  });

  it("does not report a false-positive overlap when a line clears the bottom border of a taller node", () => {
    const attr = (id: string, name: string): Attribute => ({
      id,
      name,
      dataType: "text",
      mandatory: true,
      length: 50,
      defaultValue: "",
      autoNumber: false,
      deleteRule: "protect",
    });
    const fk = (id: string, name: string, refEntityId: string): Attribute => ({
      id,
      name,
      dataType: "identifier",
      refEntityId,
      mandatory: true,
      length: 0,
      defaultValue: "",
      autoNumber: false,
      deleteRule: "protect",
    });

    const accountType: EntityElement = {
      ...(buildElement("entity", "AccountType") as EntityElement),
      schema: "finance",
      attributes: [attr("at_1", "Label"), attr("at_2", "Is_Active")],
    };
    const invoice: EntityElement = {
      ...(buildElement("entity", "Invoice") as EntityElement),
      schema: "finance",
      attributes: [attr("inv_1", "InvoiceNumber"), attr("inv_2", "TotalAmount")],
    };
    const chartOfAccount: EntityElement = {
      ...(buildElement("entity", "ChartOfAccount") as EntityElement),
      schema: "finance",
      attributes: [
        attr("coa_1", "Code"),
        attr("coa_2", "Name"),
        fk("coa_at", "AccountTypeId", accountType.id),
        attr("coa_3", "CreatedAt"),
        attr("coa_4", "UpdatedAt"),
        attr("coa_5", "DeletedAt"),
      ],
    };
    const payment: EntityElement = {
      ...(buildElement("entity", "Payment") as EntityElement),
      schema: "finance",
      attributes: [
        fk("pay_inv", "InvoiceId", invoice.id),
        fk("pay_coa", "AccountId", chartOfAccount.id),
      ],
    };

    const base = createProject({
      name: "FinanceTest",
      description: "",
      kind: "database",
      stackId: "postgres",
      colorId: "blue",
      database: defaultConnection("postgres"),
    });
    const baseDiagram = base.elements.find((e): e is DiagramElement => e.kind === "entityDiagram")!;
    const diagram: DiagramElement = {
      ...baseDiagram,
      // Route Payment.InvoiceId along x=678 then horizontally at y=264 right below ChartOfAccount (bottom=263).
      relationshipRoutes: { pay_inv: { axis: "x", offset: 183 } },
    };
    const project: Project = {
      ...base,
      schemas: ["finance"],
      elements: [diagram, accountType, invoice, chartOfAccount, payment],
    };

    expect(findDiagramOcclusions(project)).toEqual([]);
    expect(validateProject(project)).toEqual([]);
    expect(
      validateProject(project, [project], {
        [diagramSizeKey("entity", chartOfAccount.id)]: { width: 250, height: 223 },
      }),
    ).toEqual([]);
  });

  it("isolates measured entity sizes from compact stub sizes across schemas", () => {
    const fk = (id: string, name: string, refEntityId: string): Attribute => ({
      id,
      name,
      dataType: "identifier",
      refEntityId,
      mandatory: true,
      length: 0,
      defaultValue: "",
      autoNumber: false,
      deleteRule: "protect",
    });

    const company: EntityElement = { ...(buildElement("entity", "Company") as EntityElement), schema: "master" };
    const salesOrder: EntityElement = { ...(buildElement("entity", "SalesOrder") as EntityElement), schema: "sales" };
    const invoice: EntityElement = {
      ...(buildElement("entity", "Invoice") as EntityElement),
      schema: "finance",
      attributes: [
        fk("inv_comp", "CompanyId", company.id),
        fk("inv_so", "SalesOrderId", salesOrder.id),
      ],
    };

    const base = createProject({
      name: "CrossSchemaSizeTest",
      description: "",
      kind: "database",
      stackId: "postgres",
      colorId: "blue",
      database: defaultConnection("postgres"),
    });
    const diagram = base.elements.find((e): e is DiagramElement => e.kind === "entityDiagram")!;
    const project: Project = {
      ...base,
      schemas: ["master", "sales", "finance"],
      elements: [diagram, company, salesOrder, invoice],
    };

    // Even when SalesOrder has a tall measured entity size (from the `sales` view),
    // its compact stub in `finance` must not inherit that height and trigger a false overlap.
    const measuredSizes = {
      [diagramSizeKey("entity", salesOrder.id)]: { width: 241.3, height: 318.4 },
      [diagramSizeKey("stub", company.id)]: { width: 192, height: 61.4 },
      [diagramSizeKey("stub", salesOrder.id)]: { width: 192, height: 61.4 },
    };
    expect(findDiagramOcclusions(project, measuredSizes)).toEqual([]);
    expect(validateProject(project, [project], measuredSizes)).toEqual([]);
  });

  it("snaps computeAutoRoutes corridors to the active gridSize", () => {
    const occludedEdge: RoutableEdge = {
      id: "e_company",
      sourceId: "order",
      targetId: "company",
      label: "SalesOrder.CompanyId",
      sourceX: orderRect.x,
      sourceY: 130,
      targetX: companyRect.x + companyRect.width,
      targetY: 94,
      sourceSide: "left",
      targetSide: "right",
      laneOffset: 0,
      route: { axis: "y", offset: 0 },
    };
    const rects = [companyRect, statusRect, orderRect];

    for (const gridSize of [24, 32]) {
      const updates = computeAutoRoutes([occludedEdge], rects, gridSize);
      const geom = orthogonalRoutePoints({ ...occludedEdge, route: updates.e_company });
      const coord = updates.e_company.axis === "y" ? geom.routePoint.y : geom.routePoint.x;
      expect(coord % gridSize).toBe(0);
    }
  });
});
