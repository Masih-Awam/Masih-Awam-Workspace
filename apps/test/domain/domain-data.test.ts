import { describe, expect, it } from "vitest";
import { addAttribute, addRecord, addReference, moveAttribute, referencePatch, incomingReferences, moveRecord, patchRecordName, patchAttribute, patchRecordValue, removeAttribute } from "../../src/domain/attributes";
import {
  insertOnEdge } from "../../src/domain/flow";
import { defaultKind, resetIfInvalid, validateDefaultValue } from "../../src/domain/default-value";
import { setTrackTimes } from "../../src/domain/audit";
import { SOFT_DELETE_COLUMN, setDeleteMode } from "../../src/domain/delete-mode";
import { upgradeProjects } from "../../src/domain/migrate";
import { entityActions } from "../../src/domain/attributes";
import { buildElement, createElement, createProject } from "../../src/domain/factories";
import type { EntityElement,  RepositoryActionElement,  StructureElement, VariableElement } from "../../src/domain/model";
import { seedProjects } from "../../src/domain/seed";
import {  foldersFor } from "../../src/domain/tree";
import { validateProject } from "../../src/domain/validate";


describe("OutSystems-style data modeling", () => {
  it("creates a Static Entity with Label and Is_Active", () => {
    const entity = createElement("entity", [], "static");
    if (entity.kind !== "entity") throw new Error("unexpected kind");
    expect(entity).toMatchObject({ name: "StaticTable1", isStatic: true });
    expect(entity.attributes.map((a) => [a.name, a.dataType])).toEqual([
      ["Label", "text"],
      ["Is_Active", "boolean"],
    ]);
    expect(entity.attributes[0].mandatory).toBe(true);
    expect(createElement("entity", [entity], "static").name).toBe("StaticTable2");
  });
  it("creates a normal entity without attributes", () => {
    const entity = createElement("entity", []);
    // Only the platform's CreatedAt and UpdatedAt, which new tables start with.
    expect(entity).toMatchObject({ name: "Table1", isStatic: false, trackTimes: true });
    if (entity.kind !== "entity") throw new Error("unexpected kind");
    expect(entity.attributes.map((a) => a.name)).toEqual(["CreatedAt", "UpdatedAt"]);
  });
  it("offers Add Static Entity only for entities", () => {
    expect(foldersFor("data", "backend").find((f) => f.kind === "entity")?.variants?.map((v) => v.id)).toEqual(["static"]);
    expect(foldersFor("data", "backend").find((f) => f.kind === "structure")?.variants).toBeUndefined();
  });
  it("defaults auto number off and delete rule to Protect", () => {
    const e = addAttribute(buildElement("entity", "E") as EntityElement);
    expect(e.attributes[0]).toMatchObject({ autoNumber: false, deleteRule: "protect" });
  });
  it("resets auto number and delete rule when the data type no longer fits", () => {
    let e = addAttribute(buildElement("entity", "E") as EntityElement);
    const id = e.attributes[0].id;
    e = patchAttribute(e, id, { dataType: "integer", autoNumber: true });
    expect(e.attributes[0].autoNumber).toBe(true);
    e = patchAttribute(e, id, { dataType: "text" });
    expect(e.attributes[0].autoNumber).toBe(false);
    e = patchAttribute(e, id, { dataType: "identifier", refEntityId: "x", deleteRule: "delete" });
    expect(e.attributes[0].deleteRule).toBe("delete");
    e = patchAttribute(e, id, { dataType: "text" });
    expect(e.attributes[0]).toMatchObject({ deleteRule: "protect", refEntityId: undefined });
  });
  it("migrates saved projects that lack the new attribute settings", () => {
    const project = seedProjects()[1];
    const old = structuredClone(project);
    const mainDiagram = old.elements.find((element) => element.kind === "entityDiagram");
    if (mainDiagram?.kind !== "entityDiagram") throw new Error("missing main diagram");
    mainDiagram.positions = { retainedTable: { x: 140, y: 220 } };
    old.elements.push(buildElement("entityDiagram", "ExtraDiagram"));
    // A structure from before structures had a layer: the old table-like shape.
    const { layer: _layer, ...legacy } = buildElement("structure", "LegacyStructure") as StructureElement;
    void _layer;
    old.elements.push(legacy as unknown as StructureElement);
    for (const el of old.elements) {
      if (el.kind === "entity") {
        for (const a of el.attributes) {
          delete (a as Partial<typeof a>).autoNumber;
          delete (a as Partial<typeof a>).deleteRule;
        }
      }
    }
    const [migrated] = upgradeProjects([old]);
    expect(migrated.elements.some((element) => element.name === "LegacyStructure")).toBe(false);
    expect(migrated.elements.filter((element) => element.kind === "entityDiagram")).toHaveLength(1);
    expect(migrated.elements.find((element) => element.kind === "entityDiagram")).toMatchObject({
      id: mainDiagram.id,
      name: "MainDiagram",
      positions: { retainedTable: { x: 140, y: 220 } },
    });
  });
});

describe("soft delete", () => {
  const table = () => buildElement("entity", "Invoice") as EntityElement;

  it("adds a locked, nullable DeletedAt timestamp column", () => {
    const { entity, error } = setDeleteMode(addAttribute(table()), "soft");
    expect(error).toBeNull();
    expect(entity.deleteMode).toBe("soft");
    const column = entity.attributes[entity.attributes.length - 1];
    expect(column).toMatchObject({ name: SOFT_DELETE_COLUMN, dataType: "dateTime", mandatory: false, system: "softDelete" });
  });
  it("removes the column again when going back to hard delete, keeping the others", () => {
    const soft = setDeleteMode(addAttribute(table()), "soft").entity;
    const hard = setDeleteMode(soft, "hard").entity;
    expect(hard.deleteMode).toBe("hard");
    expect(hard.attributes.map((a) => a.name)).toEqual(["Column1"]);
  });
  it("does nothing when the mode is unchanged", () => {
    const entity = table();
    expect(setDeleteMode(entity, "hard").entity).toBe(entity);
  });
  it("refuses when a column named DeletedAt already exists", () => {
    let entity = addAttribute(table());
    entity = patchAttribute(entity, entity.attributes[0].id, { name: "deletedat" });
    const result = setDeleteMode(entity, "soft");
    expect(result.entity).toBe(entity);
    expect(result.error).toMatch(/already has a column named DeletedAt/);
  });
  it("refuses for static tables", () => {
    const entity = createElement("entity", [], "static") as EntityElement;
    expect(setDeleteMode(entity, "soft").error).toMatch(/static table/);
  });
  it("protects the system column from edits and removal", () => {
    const soft = setDeleteMode(table(), "soft").entity;
    const id = soft.attributes[0].id;
    expect(patchAttribute(soft, id, { name: "X" }).attributes[0]).toBe(soft.attributes[0]);
    expect(removeAttribute(soft, id)).toBe(soft);
  });
  it("offers Restore and DeletePermanently only on soft-delete tables", () => {
    const hard = table();
    const soft = setDeleteMode(hard, "soft").entity;
    expect(entityActions(hard)).not.toContain("Restore");
    expect(entityActions(soft)).toEqual(expect.arrayContaining(["Delete", "Restore", "DeletePermanently"]));
  });
  it("flags a Table Action that uses an action its table does not support", () => {
    const project = createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
    const invoice = table();
    let a = buildElement("repositoryAction", "Act") as RepositoryActionElement;
    a = insertOnEdge(a, a.edges[0].id, "entityAction", 200, 100);
    const node = a.nodes[a.nodes.length - 1];
    a = { ...a, nodes: a.nodes.map((n) => (n.id === node.id ? { ...n, props: { entityId: invoice.id, action: "Restore" } } : n)) };
    project.elements = [invoice, a];
    expect(validateProject(project).some((i) => /Restore, which Invoice does not support/.test(i.message))).toBe(true);
    project.elements = [setDeleteMode(invoice, "soft").entity, a];
    expect(validateProject(project).some((i) => /does not support/.test(i.message))).toBe(false);
  });
  it("seeds a soft-delete Invoice table and migrates older saves to hard delete", () => {
    const [, backend] = seedProjects();
    const invoice = backend.elements.find((e) => e.kind === "entity" && e.name === "Invoice");
    expect(invoice?.kind === "entity" && invoice.deleteMode).toBe("soft");
    const old = structuredClone(backend);
    for (const e of old.elements) if (e.kind === "entity") delete (e as Partial<typeof e>).deleteMode;
    const migrated = upgradeProjects([old])[0].elements.find((e) => e.kind === "entity");
    expect(migrated?.kind === "entity" && migrated.deleteMode).toBe("hard");
  });
});

describe("typed default values", () => {
  it("picks an input kind per data type", () => {
    expect(defaultKind("boolean")).toBe("boolean");
    expect(defaultKind("currency")).toBe("decimal");
    expect(defaultKind("longInteger")).toBe("integer");
    expect(defaultKind("phoneNumber")).toBe("phone");
    expect(defaultKind("binary")).toBe("none");
    expect(defaultKind("identifier")).toBe("none");
  });
  it("always accepts an empty default", () => {
    expect(validateDefaultValue("integer", "")).toBeNull();
    expect(validateDefaultValue("identifier", "")).toBeNull();
  });
  it("checks numbers", () => {
    expect(validateDefaultValue("integer", "-12")).toBeNull();
    expect(validateDefaultValue("integer", "1.5")).toMatch(/whole number/);
    expect(validateDefaultValue("decimal", "1.5")).toBeNull();
    expect(validateDefaultValue("currency", "abc")).toMatch(/not a number/);
  });
  it("checks True and False", () => {
    expect(validateDefaultValue("boolean", "True")).toBeNull();
    expect(validateDefaultValue("boolean", "yes")).toMatch(/True or False/);
  });
  it("checks dates, times and date times", () => {
    expect(validateDefaultValue("date", "2024-02-29")).toBeNull();
    expect(validateDefaultValue("date", "2023-02-29")).toMatch(/valid date/);
    expect(validateDefaultValue("time", "23:59")).toBeNull();
    expect(validateDefaultValue("time", "24:00")).toMatch(/valid time/);
    expect(validateDefaultValue("dateTime", "2024-05-01T08:30")).toBeNull();
    expect(validateDefaultValue("dateTime", "2024-05-01 08:30")).toMatch(/date and time/);
  });
  it("checks email, phone and text length", () => {
    expect(validateDefaultValue("email", "a@b.co")).toBeNull();
    expect(validateDefaultValue("email", "nope")).toMatch(/email/);
    expect(validateDefaultValue("phoneNumber", "+62 812-3456")).toBeNull();
    expect(validateDefaultValue("phoneNumber", "abc")).toMatch(/phone/);
    expect(validateDefaultValue("text", "hello", 3)).toMatch(/longer than the column length/);
    expect(validateDefaultValue("text", "hello", 50)).toBeNull();
  });
  it("refuses a default for binary and reference columns", () => {
    expect(validateDefaultValue("binary", "x")).toMatch(/cannot have a default/);
    expect(validateDefaultValue("identifier", "1")).toMatch(/cannot have a default/);
    expect(validateDefaultValue("integer", "x", 0, "value")).toBe("The value is not a whole number.");
    expect(validateDefaultValue("binary", "x", 0, "value")).toMatch(/variables cannot have a value/);
  });
  it("keeps a default only while it still fits", () => {
    expect(resetIfInvalid("integer", "5")).toBe("5");
    expect(resetIfInvalid("boolean", "5")).toBe("");
  });
  it("drops an old default when the data type changes and clears it for auto number", () => {
    let e = addAttribute(buildElement("entity", "E") as EntityElement);
    const id = e.attributes[0].id;
    e = patchAttribute(e, id, { defaultValue: "hello" });
    e = patchAttribute(e, id, { dataType: "integer" });
    expect(e.attributes[0].defaultValue).toBe("");
    e = patchAttribute(e, id, { defaultValue: "7" });
    e = patchAttribute(e, id, { dataType: "decimal" });
    expect(e.attributes[0].defaultValue).toBe("7");
    e = patchAttribute(e, id, { dataType: "integer" });
    e = patchAttribute(e, id, { autoNumber: true });
    expect(e.attributes[0].defaultValue).toBe("");
  });
  it("flags an invalid default on a column or a setting in TrueChange", () => {
    const project = createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
    let table = addAttribute(buildElement("entity", "T") as EntityElement);
    table = patchAttribute(table, table.attributes[0].id, { dataType: "integer" });
    table = { ...table, attributes: [{ ...table.attributes[0], defaultValue: "abc" }] };
    const setting = { ...(buildElement("siteProperty", "Limit") as VariableElement), dataType: "integer" as const, value: "x" };
    project.elements = [table, setting];
    const messages = validateProject(project).map((i) => i.message);
    expect(messages.some((m) => /Column "Column1" of T: .*whole number/.test(m))).toBe(true);
    expect(messages.some((m) => /Environment Variable "Limit": .*whole number/.test(m))).toBe(true);
  });
});

describe("static table records, like enum values", () => {
  const staticTable = () => createElement("entity", [], "static") as EntityElement;
  const label = (e: EntityElement) => e.attributes.find((a) => a.name === "Label")!;

  it("locks the standard Label and Is_Active columns", () => {
    const table = staticTable();
    expect(table.attributes.map((a) => a.system)).toEqual(["staticStandard", "staticStandard"]);
    const id = table.attributes[0].id;
    expect(patchAttribute(table, id, { dataType: "date" }).attributes[0].dataType).toBe("text");
    expect(removeAttribute(table, id).attributes).toHaveLength(2);
  });
  it("does not let a static table get extra columns", () => {
    const table = staticTable();
    expect(addAttribute(table)).toBe(table);
    expect(table.attributes).toHaveLength(2);
  });
  it("still lets normal tables and structures get columns", () => {
    expect(addAttribute(buildElement("entity", "E") as EntityElement).attributes).toHaveLength(1);
  });
  it("adds a named record with the Label and Is_Active filled in", () => {
    let table = addRecord(staticTable());
    table = addRecord(table);
    const [first, second] = table.records;
    expect([first.name, second.name]).toEqual(["Record1", "Record2"]);
    expect(first.values[label(table).id]).toBe("Record1");
    const active = table.attributes.find((a) => a.name === "Is_Active")!;
    expect(first.values[active.id]).toBe("True");
  });
  it("renames a record", () => {
    let table = addRecord(staticTable());
    table = patchRecordName(table, table.records[0].id, "Draft");
    expect(table.records[0].name).toBe("Draft");
  });
  it("uses the row position as the order and moves records around", () => {
    let table = staticTable();
    for (let i = 0; i < 4; i++) table = addRecord(table);
    const [a, b, c, d] = table.records.map((r) => r.id);
    const names = (e: EntityElement) => e.records.map((r) => r.name);
    expect(names(moveRecord(table, d, 0))).toEqual(["Record4", "Record1", "Record2", "Record3"]);
    expect(names(moveRecord(table, a, 3))).toEqual(["Record2", "Record3", "Record4", "Record1"]);
    expect(names(moveRecord(table, b, 2))).toEqual(["Record1", "Record3", "Record2", "Record4"]);
    // Out of range moves stop at the ends, and unknown ids change nothing.
    expect(names(moveRecord(table, c, 99))).toEqual(["Record1", "Record2", "Record4", "Record3"]);
    expect(moveRecord(table, a, 0)).toBe(table);
    expect(moveRecord(table, "nope", 1)).toBe(table);
  });
  it("flags bad record names, missing required values, and wrong value types", () => {
    const project = createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
    let table = addRecord(addRecord(staticTable()));
    table = patchRecordName(table, table.records[0].id, "Draft");
    table = patchRecordName(table, table.records[1].id, "draft");
    table = patchRecordValue(table, table.records[0].id, label(table).id, "");
    const active = table.attributes.find((a) => a.name === "Is_Active")!;
    table = patchRecordValue(table, table.records[1].id, active.id, "maybe");
    project.elements = [table];
    const messages = validateProject(project).map((i) => i.message);
    expect(messages.some((m) => /already defined/.test(m))).toBe(true);
    expect(messages.some((m) => /Label is required/.test(m))).toBe(true);
    expect(messages.some((m) => /Is_Active: .*True or False/.test(m))).toBe(true);
  });
  it("gives migrated records a name taken from their first value", () => {
    const [, backend] = seedProjects();
    const old = structuredClone(backend);
    const status = old.elements.find((e) => e.kind === "entity" && e.isStatic);
    if (status?.kind !== "entity") throw new Error("missing static table");
    for (const r of status.records) delete (r as Partial<typeof r>).name;
    const migrated = upgradeProjects([old])[0].elements.find((e) => e.kind === "entity" && e.isStatic);
    expect(migrated?.kind === "entity" && migrated.records.map((r) => r.name)).toEqual(["Draft", "Approved", "Paid"]);
  });
  it("seeds InvoiceStatus with named records and passes TrueChange", () => {
    const [, backend] = seedProjects();
    const status = backend.elements.find((e) => e.kind === "entity" && e.name === "InvoiceStatus");
    expect(status?.kind === "entity" && status.records.map((r) => r.name)).toEqual(["Draft", "Approved", "Paid"]);
    expect(validateProject(backend)).toEqual([]);
  });
});

describe("migrating static tables saved by older versions", () => {
  it("keeps only the standard columns, putting records in their old Order sequence", () => {
    const [, backend] = seedProjects();
    const old = structuredClone(backend);
    const status = old.elements.find((e) => e.kind === "entity" && e.isStatic);
    if (status?.kind !== "entity") throw new Error("missing static table");
    const labelId = status.attributes.find((a) => a.name === "Label")!.id;
    // What an old save could look like: Label turned into a Date, an Order and an extra column, no flags.
    const base = { ...status.attributes[0], system: undefined };
    status.attributes = [
      { ...base, dataType: "date" },
      { ...base, id: "order", name: "Order", dataType: "integer" },
      { ...base, id: "extra", name: "Column1", dataType: "text" },
    ];
    status.records[0].values.order = "3";
    status.records[1].values.order = "1";
    status.records[2].values.order = "2";
    status.records[0].values.extra = "x";
    const migrated = upgradeProjects([old])[0].elements.find((e) => e.kind === "entity" && e.isStatic);
    if (migrated?.kind !== "entity") throw new Error("missing static table");
    expect(migrated.attributes.map((a) => [a.name, a.dataType, a.system])).toEqual([
      ["Label", "text", "staticStandard"],
      ["Is_Active", "boolean", "staticStandard"],
    ]);
    expect(migrated.attributes[0].id).toBe(labelId);
    expect(migrated.records.map((r) => r.name)).toEqual(["Approved", "Paid", "Draft"]);
    expect(migrated.records.every((r) => !("order" in r.values) && !("extra" in r.values))).toBe(true);
    expect(validateProject({ ...old, elements: [migrated] })).toEqual([]);
  });
  it("keeps the saved order when there was no Order column, and fills missing values", () => {
    const table = createElement("entity", [], "static") as EntityElement;
    const withRecords = {
      ...table,
      records: [
        { id: "a", name: "Open", values: {} },
        { id: "b", name: "Closed", values: {} },
      ],
    };
    const project = { ...seedProjects()[1], elements: [withRecords] };
    const migrated = upgradeProjects([project])[0].elements[0];
    if (migrated.kind !== "entity") throw new Error("unexpected kind");
    expect(migrated.records.map((r) => r.name)).toEqual(["Open", "Closed"]);
    const byName = (n: string) => migrated.attributes.find((a) => a.name === n)!.id;
    expect(migrated.records[0].values[byName("Label")]).toBe("Open");
    expect(migrated.records[0].values[byName("Is_Active")]).toBe("True");
  });
});

describe("foreign keys", () => {
  const table = (name: string) => buildElement("entity", name) as EntityElement;

  it("adds a reference named after the target table, mandatory by default", () => {
    const invoice = table("Invoice");
    const customer = table("Customer");
    const next = addReference(invoice, customer);
    expect(next.attributes[0]).toMatchObject({
      name: "CustomerId",
      dataType: "identifier",
      refEntityId: customer.id,
      mandatory: true,
      deleteRule: "protect",
    });
  });
  it("names a second reference to the same table so they do not clash", () => {
    const invoice = table("Invoice");
    const customer = table("Customer");
    const twice = addReference(addReference(invoice, customer), customer);
    expect(twice.attributes.map((a) => a.name)).toEqual(["CustomerId", "CustomerId1"]);
  });
  it("makes a self reference optional and calls it Parent<Table>Id", () => {
    const customer = table("Customer");
    const next = addReference(customer, customer);
    expect(next.attributes[0]).toMatchObject({ name: "ParentCustomerId", mandatory: false, refEntityId: customer.id });
  });
  it("lists the columns that point at a table", () => {
    const customer = table("Customer");
    const invoice = addReference(table("Invoice"), customer);
    const other = table("Other");
    const refs = incomingReferences([customer, invoice, other], customer);
    expect(refs.map((r) => `${r.table.name}.${r.column.name}`)).toEqual(["Invoice.CustomerId"]);
    expect(incomingReferences([customer, invoice, other], other)).toEqual([]);
  });
  it("covers every relation case in the Invoice API seed", () => {
    const [, backend] = seedProjects();
    const tables = backend.elements.filter((e): e is EntityElement => e.kind === "entity");
    const columns = tables.flatMap((t) => t.attributes.filter((a) => a.dataType === "identifier").map((a) => ({ t, a })));
    const find = (table: string, column: string) => columns.find((c) => c.t.name === table && c.a.name === column)!;

    expect(find("Invoice", "CustomerId").a).toMatchObject({ mandatory: true, deleteRule: "protect" });
    // Self reference, optional, Ignore.
    const self = find("Customer", "ReferredById");
    expect(self.a.refEntityId).toBe(self.t.id);
    expect(self.a).toMatchObject({ mandatory: false, deleteRule: "ignore" });
    // Cascade delete.
    expect(find("InvoiceItem", "InvoiceId").a.deleteRule).toBe("delete");
    // Reference to a static table.
    const statusTable = tables.find((t) => t.name === "InvoiceStatus")!;
    expect(statusTable.isStatic).toBe(true);
    expect(find("Invoice", "StatusId").a.refEntityId).toBe(statusTable.id);
    // Junction table: exactly two references and nothing else.
    const junction = tables.find((t) => t.name === "InvoiceTag")!;
    expect(junction.attributes.filter((a) => !a.system).map((a) => a.dataType)).toEqual(["identifier", "identifier"]);
    // A soft-delete table that other tables depend on.
    const invoice = tables.find((t) => t.name === "Invoice")!;
    expect(invoice.deleteMode).toBe("soft");
    expect(incomingReferences(tables, invoice).map((r) => r.table.name).sort()).toEqual(["InvoiceItem", "InvoiceTag"]);
    // All three delete rules are used and nothing is broken.
    expect(new Set(columns.map((c) => c.a.deleteRule))).toEqual(new Set(["protect", "delete", "ignore"]));
    expect(validateProject(backend)).toEqual([]);
  });
});

describe("reference defaults and advice", () => {
  const table = (name: string) => buildElement("entity", name) as EntityElement;
  const project = () => createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });

  it("names a fresh column after the table and makes it mandatory", () => {
    expect(referencePatch({ name: "Column3" }, { id: "c", name: "Customer" }, "t")).toEqual({
      name: "CustomerId",
      mandatory: true,
    });
  });
  it("makes a fresh reference to its own table optional", () => {
    expect(referencePatch({ name: "Column1" }, { id: "t", name: "Customer" }, "t")).toEqual({
      name: "ParentCustomerId",
      mandatory: false,
    });
  });
  it("leaves a column the user already named alone", () => {
    expect(referencePatch({ name: "Owner" }, { id: "c", name: "Customer" }, "t")).toEqual({});
    expect(referencePatch({ name: "Column1" }, undefined, "t")).toEqual({});
  });
  it("warns about a required reference that is set to Ignore", () => {
    const customer = table("Customer");
    let invoice = addReference(table("Invoice"), customer);
    invoice = patchAttribute(invoice, invoice.attributes[0].id, { deleteRule: "ignore" });
    const p = project();
    p.elements = [customer, invoice];
    const issues = validateProject(p);
    expect(issues.map((i) => i.severity)).toEqual(["warning"]);
    expect(issues[0].message).toMatch(/required but set to Ignore/);
    // Making it optional clears the advice.
    invoice = patchAttribute(invoice, invoice.attributes[0].id, { mandatory: false });
    p.elements = [customer, invoice];
    expect(validateProject(p)).toEqual([]);
  });
  it("warns about a required reference to its own table", () => {
    let customer = table("Customer");
    customer = addReference(customer, customer);
    customer = patchAttribute(customer, customer.attributes[0].id, { mandatory: true });
    const p = project();
    p.elements = [customer];
    const messages = validateProject(p).map((i) => i.message);
    expect(messages.some((m) => /first row can never be created/.test(m))).toBe(true);
  });
  it("does not warn about the sensible combinations", () => {
    const customer = table("Customer");
    const p = project();
    p.elements = [customer, addReference(table("Invoice"), customer), addReference(customer, customer)];
    expect(validateProject(p).filter((i) => i.severity === "warning")).toEqual([]);
  });
});

describe("reordering columns", () => {
  const withColumns = (count: number) => {
    let table = buildElement("entity", "T") as EntityElement;
    for (let i = 0; i < count; i++) table = addAttribute(table);
    return table;
  };
  const names = (e: EntityElement) => e.attributes.map((a) => a.name);

  it("moves a column up, down, and to the ends", () => {
    const table = withColumns(4);
    const [a, b, , d] = table.attributes.map((x) => x.id);
    expect(names(moveAttribute(table, d, 0))).toEqual(["Column4", "Column1", "Column2", "Column3"]);
    expect(names(moveAttribute(table, a, 3))).toEqual(["Column2", "Column3", "Column4", "Column1"]);
    expect(names(moveAttribute(table, b, 0))).toEqual(["Column2", "Column1", "Column3", "Column4"]);
  });
  it("clamps out of range moves and ignores no-ops and unknown ids", () => {
    const table = withColumns(3);
    const [a, , c] = table.attributes.map((x) => x.id);
    expect(names(moveAttribute(table, a, 99))).toEqual(["Column2", "Column3", "Column1"]);
    expect(names(moveAttribute(table, c, -5))).toEqual(["Column3", "Column1", "Column2"]);
    expect(moveAttribute(table, a, 0)).toBe(table);
    expect(moveAttribute(table, "nope", 1)).toBe(table);
  });
  it("keeps the soft-delete column last and never moves it", () => {
    const soft = setDeleteMode(withColumns(3), "soft").entity;
    const [a, , c] = soft.attributes.map((x) => x.id);
    const moved = moveAttribute(soft, c, 0);
    expect(names(moved)).toEqual(["Column3", "Column1", "Column2", "DeletedAt"]);
    const lockedId = soft.attributes[3].id;
    expect(moveAttribute(soft, lockedId, 0)).toBe(soft);
    expect(names(moveAttribute(soft, a, 99))).toEqual(["Column2", "Column3", "Column1", "DeletedAt"]);
  });
});

describe("locked columns stay last (after the implicit Id)", () => {
  const soft = () => setDeleteMode(addAttribute(buildElement("entity", "T") as EntityElement), "soft").entity;
  const names = (e: EntityElement) => e.attributes.map((a) => a.name);

  it("adds a new column above DeletedAt, not below it", () => {
    expect(names(addAttribute(soft()))).toEqual(["Column1", "Column2", "DeletedAt"]);
  });
  it("adds a reference above DeletedAt too", () => {
    const customer = buildElement("entity", "Customer") as EntityElement;
    expect(names(addReference(soft(), customer))).toEqual(["Column1", "CustomerId", "DeletedAt"]);
  });
  it("keeps DeletedAt last after many additions and moves", () => {
    let table = soft();
    for (let i = 0; i < 3; i++) table = addAttribute(table);
    table = moveAttribute(table, table.attributes[0].id, 2);
    expect(names(table)[names(table).length - 1]).toBe("DeletedAt");
    expect(table.attributes.filter((a) => a.system)).toHaveLength(1);
  });
  it("repairs older saves where DeletedAt sits in the middle", () => {
    const [, backend] = seedProjects();
    const old = structuredClone(backend);
    const invoice = old.elements.find((e) => e.kind === "entity" && e.name === "Invoice");
    if (invoice?.kind !== "entity") throw new Error("missing table");
    // An old save with the locked columns in front, and out of order.
    const locked = invoice.attributes.filter((a) => a.system).reverse();
    invoice.attributes = [...locked, ...invoice.attributes.filter((a) => !a.system)];
    const fixed = upgradeProjects([old])[0].elements.find((e) => e.kind === "entity" && e.name === "Invoice");
    if (fixed?.kind !== "entity") throw new Error("missing table");
    expect(fixed.attributes.slice(-3).map((a) => a.name)).toEqual(["CreatedAt", "UpdatedAt", "DeletedAt"]);
  });
});

describe("created and updated times", () => {
  const plain = () => addAttribute(buildElement("entity", "T") as EntityElement);
  const names = (e: EntityElement) => e.attributes.map((a) => a.name);

  it("adds locked, mandatory CreatedAt and UpdatedAt date times", () => {
    const { entity, error } = setTrackTimes(plain(), true);
    expect(error).toBeNull();
    expect(entity.trackTimes).toBe(true);
    const [created, updated] = entity.attributes.slice(-2);
    expect(created).toMatchObject({ name: "CreatedAt", dataType: "dateTime", mandatory: true, system: "audit" });
    expect(updated).toMatchObject({ name: "UpdatedAt", dataType: "dateTime", mandatory: true, system: "audit" });
  });
  it("removes only its own columns when turned off", () => {
    const on = setDeleteMode(setTrackTimes(plain(), true).entity, "soft").entity;
    const off = setTrackTimes(on, false).entity;
    expect(off.trackTimes).toBe(false);
    expect(names(off)).toEqual(["Column1", "DeletedAt"]);
  });
  it("keeps soft delete when going back to hard delete while times stay on", () => {
    const both = setDeleteMode(setTrackTimes(plain(), true).entity, "soft").entity;
    const hard = setDeleteMode(both, "hard").entity;
    expect(names(hard)).toEqual(["Column1", "CreatedAt", "UpdatedAt"]);
  });
  it("always orders locked columns created, updated, deleted, whatever order they were added in", () => {
    const soft = setDeleteMode(plain(), "soft").entity;
    expect(names(setTrackTimes(soft, true).entity)).toEqual(["Column1", "CreatedAt", "UpdatedAt", "DeletedAt"]);
    const times = setTrackTimes(plain(), true).entity;
    expect(names(setDeleteMode(times, "soft").entity)).toEqual(["Column1", "CreatedAt", "UpdatedAt", "DeletedAt"]);
  });
  it("adds new columns above all locked columns", () => {
    const table = setDeleteMode(setTrackTimes(plain(), true).entity, "soft").entity;
    expect(names(addAttribute(table))).toEqual(["Column1", "Column2", "CreatedAt", "UpdatedAt", "DeletedAt"]);
  });
  it("protects the audit columns from edits and removal", () => {
    const table = setTrackTimes(plain(), true).entity;
    const created = table.attributes.find((a) => a.name === "CreatedAt")!;
    expect(patchAttribute(table, created.id, { name: "X" }).attributes.find((a) => a.id === created.id)).toBe(created);
    expect(removeAttribute(table, created.id)).toBe(table);
  });
  it("refuses when a column with the same name exists, and for static tables", () => {
    let table = plain();
    table = patchAttribute(table, table.attributes[0].id, { name: "createdat" });
    expect(setTrackTimes(table, true).error).toMatch(/already has a column named CreatedAt/);
    expect(setTrackTimes(createElement("entity", [], "static") as EntityElement, true).error).toMatch(/static table/);
  });
  it("is on for new tables and for every normal seed table, but not for static ones", () => {
    const [, backend] = seedProjects();
    const tables = backend.elements.filter((e): e is EntityElement => e.kind === "entity");
    for (const table of tables) expect(table.trackTimes).toBe(!table.isStatic);
    const invoice = tables.find((t) => t.name === "Invoice")!;
    expect(invoice.attributes.slice(-3).map((a) => a.name)).toEqual(["CreatedAt", "UpdatedAt", "DeletedAt"]);
    expect(validateProject(backend)).toEqual([]);
  });
  it("migrates older saves as not tracking times", () => {
    const [, backend] = seedProjects();
    const old = structuredClone(backend);
    for (const e of old.elements) if (e.kind === "entity") delete (e as Partial<typeof e>).trackTimes;
    const migrated = upgradeProjects([old])[0].elements.filter((e): e is EntityElement => e.kind === "entity");
    expect(migrated.every((e) => e.trackTimes === false)).toBe(true);
  });
});

