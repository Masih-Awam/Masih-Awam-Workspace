import { describe, expect, it } from "vitest";
import { defaultConnection } from "../../src/domain/database";
import { analyzeDatabaseCycles } from "../../src/domain/db-cycles";
import { buildElement, createProject } from "../../src/domain/factories";
import type { Attribute, EntityElement } from "../../src/domain/model";
import type { Project } from "../../src/domain/project";
import { validateProject } from "../../src/domain/validate";

function fkAttr(id: string, name: string, refEntityId: string, mandatory: boolean): Attribute {
  return {
    id,
    name,
    dataType: "identifier",
    refEntityId,
    mandatory,
    length: 0,
    defaultValue: "",
    autoNumber: false,
    deleteRule: "protect",
  };
}

function pgProject(elements: EntityElement[], schemas = ["public"]): Project {
  const base = createProject({
    name: "TestDB",
    description: "",
    kind: "database",
    stackId: "postgres",
    colorId: "blue",
    database: defaultConnection("postgres"),
  });
  const diagram = base.elements.find((e) => e.kind === "entityDiagram")!;
  return {
    ...base,
    schemas,
    elements: [diagram, ...elements],
  };
}

function sqliteProject(elements: EntityElement[]): Project {
  const base = createProject({
    name: "TestSQLite",
    description: "",
    kind: "database",
    stackId: "sqlite",
    colorId: "blue",
    database: defaultConnection("sqlite"),
  });
  const diagram = base.elements.find((e) => e.kind === "entityDiagram")!;
  return {
    ...base,
    elements: [diagram, ...elements],
  };
}

describe("analyzeDatabaseCycles & TrueChange cycle rules", () => {
  it("reports zero cycles for a clean multi-schema DAG and optional self-reference", () => {
    const account: EntityElement = {
      ...(buildElement("entity", "Account") as EntityElement),
      schema: "master",
    };
    account.attributes = [fkAttr("acc_parent", "ParentAccountId", account.id, false)];

    const order: EntityElement = {
      ...(buildElement("entity", "SalesOrder") as EntityElement),
      schema: "sales",
      attributes: [fkAttr("ord_acc", "AccountId", account.id, true)],
    };

    const project = pgProject([account, order], ["master", "sales"]);
    const analysis = analyzeDatabaseCycles(project);

    expect(analysis.mandatoryTableCycles).toEqual([]);
    expect(analysis.optionalTableCycles).toEqual([]);
    expect(analysis.schemaCycles).toEqual([]);
    expect(validateProject(project)).toEqual([]);
  });

  it("treats mandatory self-reference as an Error that blocks publish", () => {
    const employee: EntityElement = {
      ...(buildElement("entity", "Employee") as EntityElement),
      schema: "master",
    };
    employee.attributes = [fkAttr("emp_mgr", "ManagerId", employee.id, true)];

    const project = pgProject([employee], ["master"]);
    const analysis = analyzeDatabaseCycles(project);

    expect(analysis.mandatoryTableCycles).toHaveLength(1);
    expect(analysis.edgeSeverityByAttributeId.get("emp_mgr")).toBe("error");
    expect(analysis.entitySeverityById.get(employee.id)).toBe("error");

    const issues = validateProject(project);
    expect(issues).toHaveLength(1);
    expect(issues[0].severity).toBe("error");
    expect(issues[0].message).toMatch(/first row can never be created/);
  });

  it("detects mandatory 2-table and 3-table cycles as deduplicated Errors", () => {
    const a: EntityElement = { ...(buildElement("entity", "Alpha") as EntityElement), schema: "public" };
    const b: EntityElement = { ...(buildElement("entity", "Beta") as EntityElement), schema: "public" };
    const c: EntityElement = { ...(buildElement("entity", "Gamma") as EntityElement), schema: "public" };

    a.attributes = [fkAttr("ab", "BetaId", b.id, true)];
    b.attributes = [fkAttr("bc", "GammaId", c.id, true)];
    c.attributes = [fkAttr("ca", "AlphaId", a.id, true)];

    const project = pgProject([a, b, c]);
    const analysis = analyzeDatabaseCycles(project);

    expect(analysis.mandatoryTableCycles).toHaveLength(1);
    expect(analysis.optionalTableCycles).toHaveLength(0);
    expect(analysis.edgeSeverityByAttributeId.get("ab")).toBe("error");
    expect(analysis.edgeSeverityByAttributeId.get("bc")).toBe("error");
    expect(analysis.edgeSeverityByAttributeId.get("ca")).toBe("error");

    const issues = validateProject(project);
    const errors = issues.filter((i) => i.severity === "error");
    expect(errors).toHaveLength(1);
    expect(errors[0].message).toMatch(/Circular required reference:/);
  });

  it("detects optional multi-table cycles as Warnings", () => {
    const dept: EntityElement = { ...(buildElement("entity", "Department") as EntityElement), schema: "master" };
    const emp: EntityElement = { ...(buildElement("entity", "Employee") as EntityElement), schema: "master" };

    dept.attributes = [fkAttr("dept_mgr", "ManagerId", emp.id, false)];
    emp.attributes = [fkAttr("emp_dept", "DepartmentId", dept.id, true)];

    const project = pgProject([dept, emp], ["master"]);
    const analysis = analyzeDatabaseCycles(project);

    expect(analysis.mandatoryTableCycles).toHaveLength(0);
    expect(analysis.optionalTableCycles).toHaveLength(1);
    expect(analysis.edgeSeverityByAttributeId.get("dept_mgr")).toBe("warning");
    expect(analysis.edgeSeverityByAttributeId.get("emp_dept")).toBe("warning");
    expect(analysis.entitySeverityById.get(dept.id)).toBe("warning");
    expect(analysis.entitySeverityById.get(emp.id)).toBe("warning");

    const issues = validateProject(project);
    expect(issues.filter((i) => i.severity === "error")).toEqual([]);
    const warnings = issues.filter((i) => i.severity === "warning");
    expect(warnings).toHaveLength(1);
    expect(warnings[0].message).toMatch(/Circular table reference:/);
  });

  it("does not emit duplicate optional warning when parallel FKs already form a mandatory cycle", () => {
    const a: EntityElement = { ...(buildElement("entity", "Alpha") as EntityElement), schema: "public" };
    const b: EntityElement = { ...(buildElement("entity", "Beta") as EntityElement), schema: "public" };

    a.attributes = [
      fkAttr("ab_req", "PrimaryBetaId", b.id, true),
      fkAttr("ab_opt", "SecondaryBetaId", b.id, false),
    ];
    b.attributes = [fkAttr("ba_req", "AlphaId", a.id, true)];

    const project = pgProject([a, b]);
    const analysis = analyzeDatabaseCycles(project);

    expect(analysis.mandatoryTableCycles).toHaveLength(1);
    expect(analysis.optionalTableCycles).toHaveLength(0);
  });

  it("detects cross-schema cycles as Warnings even when there is no table-level cycle", () => {
    const customer: EntityElement = { ...(buildElement("entity", "Customer") as EntityElement), schema: "sales" };
    const invoice: EntityElement = { ...(buildElement("entity", "Invoice") as EntityElement), schema: "finance" };
    const order: EntityElement = {
      ...(buildElement("entity", "SalesOrder") as EntityElement),
      schema: "sales",
      attributes: [fkAttr("ord_inv", "InvoiceId", invoice.id, true)],
    };
    const payment: EntityElement = {
      ...(buildElement("entity", "Payment") as EntityElement),
      schema: "finance",
      attributes: [fkAttr("pay_cust", "CustomerId", customer.id, true)],
    };

    const project = pgProject([customer, order, invoice, payment], ["sales", "finance"]);
    const analysis = analyzeDatabaseCycles(project);

    expect(analysis.mandatoryTableCycles).toHaveLength(0);
    expect(analysis.optionalTableCycles).toHaveLength(0);
    expect(analysis.schemaCycles).toHaveLength(1);
    expect(analysis.cyclicSchemas).toEqual(new Set(["sales", "finance"]));
    expect(analysis.cyclicSchemaEdgeIds).toEqual(new Set(["sales->finance", "finance->sales"]));
    expect(analysis.edgeSeverityByAttributeId.get("ord_inv")).toBe("warning");
    expect(analysis.edgeSeverityByAttributeId.get("pay_cust")).toBe("warning");

    const issues = validateProject(project);
    expect(issues.filter((i) => i.severity === "error")).toEqual([]);
    const warnings = issues.filter((i) => i.severity === "warning");
    expect(warnings).toHaveLength(1);
    expect(warnings[0].elementId).toBe(project.elements.find((e) => e.kind === "entityDiagram")!.id);
    expect(warnings[0].message).toMatch(/Circular schema dependency:/);
  });

  it("does not emit schema cycles on SQLite projects", () => {
    const a: EntityElement = { ...(buildElement("entity", "A") as EntityElement), schema: "sales" };
    const b: EntityElement = { ...(buildElement("entity", "B") as EntityElement), schema: "finance" };
    a.attributes = [fkAttr("ab", "BId", b.id, false)];

    const project = sqliteProject([a, b]);
    const analysis = analyzeDatabaseCycles(project);
    expect(analysis.schemaCycles).toEqual([]);
  });
});
