import { resetIfInvalid } from "./default-value";
import { createId, uniqueName } from "./ids";
import type { Attribute, DeleteRule, EntityElement } from "./model";

type WithAttributes = EntityElement;

export const ENTITY_ACTIONS = ["List", "Create", "CreateOrUpdate", "Update", "Get", "GetForUpdate", "Delete"] as const;
const STATIC_ENTITY_ACTIONS = ["List", "Get"] as const;
/** Extra actions of a soft-delete table, like restore() and forceDelete() in Laravel. */
const SOFT_DELETE_ACTIONS = ["Restore", "DeletePermanently"] as const;

export const DELETE_RULES: readonly { id: DeleteRule; label: string; hint: string }[] = [
  { id: "protect", label: "Protect", hint: "Block deleting a row while other rows still point to it." },
  { id: "delete", label: "Delete", hint: "Delete this row too when the row it points to is deleted." },
  { id: "ignore", label: "Ignore", hint: "Do nothing. The reference is left pointing at a missing row." },
];

export function entityActions(entity: EntityElement): readonly string[] {
  if (entity.isStatic) return STATIC_ENTITY_ACTIONS;
  return entity.deleteMode === "soft" ? [...ENTITY_ACTIONS, ...SOFT_DELETE_ACTIONS] : ENTITY_ACTIONS;
}

export function createAttribute(existing: readonly Attribute[]): Attribute {
  return {
    id: createId(),
    name: uniqueName(
      "Column",
      existing.map((attribute) => attribute.name),
    ),
    dataType: "text",
    mandatory: false,
    length: 50,
    defaultValue: "",
    autoNumber: false,
    deleteRule: "protect",
    unique: false,
  };
}

// Platform columns sit after the user's, in the usual order: created, updated, deleted.
const LOCKED_RANK: Record<string, number> = { CreatedAt: 0, UpdatedAt: 1, DeletedAt: 2 };

/** Puts the columns the platform manages (CreatedAt, UpdatedAt, DeletedAt) after the ones the user manages. */
export function lockedLast(attributes: readonly Attribute[]): Attribute[] {
  const locked = attributes
    .filter((attribute) => attribute.system)
    .sort((a, b) => (LOCKED_RANK[a.name] ?? 3) - (LOCKED_RANK[b.name] ?? 3));
  return [...attributes.filter((attribute) => !attribute.system), ...locked];
}

export function addAttribute<T extends WithAttributes>(element: T): T {
  // A static table only has its standard columns; its content is the records.
  if (element.kind === "entity" && element.isStatic) return element;
  return { ...element, attributes: lockedLast([...element.attributes, createAttribute(element.attributes)]) };
}

export type AttributePatch = Partial<Omit<Attribute, "id">>;

export function patchAttribute<T extends WithAttributes>(
  element: T,
  attributeId: string,
  patch: AttributePatch,
): T {
  const currentAttribute = element.attributes.find((attribute) => attribute.id === attributeId);
  const clearSampleValue = Boolean(
    currentAttribute &&
    ((patch.dataType !== undefined && patch.dataType !== currentAttribute.dataType) ||
      (patch.refEntityId !== undefined && patch.refEntityId !== currentAttribute.refEntityId)),
  );
  const next: T = {
    ...element,
    attributes: element.attributes.map((attribute) => {
      if (attribute.id !== attributeId || attribute.system) return attribute;
      const next = { ...attribute, ...patch };
      // Settings that only make sense for some data types are reset when the type changes.
      if (patch.dataType !== undefined) {
        if (patch.dataType !== "identifier") {
          next.refEntityId = undefined;
          next.deleteRule = "protect";
          next.unique = false;
          next.relationshipSideMode = undefined;
          next.sourceSide = undefined;
          next.targetSide = undefined;
        }
        if (patch.dataType !== "integer" && patch.dataType !== "longInteger") next.autoNumber = false;
        // A default value typed for the old data type is dropped if it no longer fits.
        next.defaultValue = resetIfInvalid(next.dataType, next.defaultValue, next.length);
      }
      // An auto number column fills itself, so it has no default.
      if (patch.autoNumber) next.defaultValue = "";
      return next;
    }),
  };
  if (element.kind === "entity" && clearSampleValue) {
    return {
      ...next,
      sampleRecords: element.sampleRecords?.map((record) => {
        const values = { ...record.values };
        delete values[attributeId];
        return { ...record, values };
      }),
    } as T;
  }
  return next;
}

/**
 * Adds a column that points at another table, named after it (CustomerId). A table that points at itself
 * (a parent, a referrer) gets "Parent" in front and is optional, since the first row has nothing to point at.
 */
export function addReference(entity: EntityElement, target: EntityElement): EntityElement {
  const self = target.id === entity.id;
  const base = self ? `Parent${target.name}Id` : `${target.name}Id`;
  const names = entity.attributes.map((attribute) => attribute.name);
  const taken = names.some((name) => name.toLowerCase() === base.toLowerCase());
  const column: Attribute = {
    ...createAttribute(entity.attributes),
    name: taken ? uniqueName(base, names) : base,
    dataType: "identifier",
    refEntityId: target.id,
    mandatory: !self,
  };
  return { ...entity, attributes: lockedLast([...entity.attributes, column]) };
}

/**
 * What changes when a column is turned into a reference to a table. A fresh column (still named
 * Column1, Column2...) is named after the table and, like Add reference, becomes mandatory,
 * except for a reference to its own table. A column the user already set up keeps its name and settings.
 */
export function referencePatch(
  attribute: Pick<Attribute, "name">,
  target: { id: string; name: string } | undefined,
  tableId: string,
): AttributePatch {
  if (!target || !/^Column\d+$/.test(attribute.name)) return {};
  const self = target.id === tableId;
  return { name: self ? `Parent${target.name}Id` : `${target.name}Id`, mandatory: !self };
}

interface IncomingReference {
  table: EntityElement;
  column: Attribute;
}

/** The columns, in any table, that point at the given table. */
export function incomingReferences(
  tables: readonly EntityElement[],
  target: EntityElement,
): IncomingReference[] {
  return tables.flatMap((table) =>
    table.attributes
      .filter((column) => column.dataType === "identifier" && column.refEntityId === target.id)
      .map((column) => ({ table, column })),
  );
}

/**
 * Moves a column to a new position among the columns the user manages. Locked columns, such as the
 * soft-delete DeletedAt, stay at the end.
 */
export function moveAttribute<T extends WithAttributes>(element: T, attributeId: string, toIndex: number): T {
  const movable = element.attributes.filter((attribute) => !attribute.system);
  const locked = element.attributes.filter((attribute) => attribute.system);
  const from = movable.findIndex((attribute) => attribute.id === attributeId);
  if (from === -1) return element;
  const to = Math.max(0, Math.min(movable.length - 1, toIndex));
  if (to === from) return element;
  const next = [...movable];
  const [moved] = next.splice(from, 1);
  next.splice(to, 0, moved);
  return { ...element, attributes: [...next, ...locked] };
}

export function removeAttribute<T extends WithAttributes>(element: T, attributeId: string): T {
  if (element.attributes.some((a) => a.id === attributeId && a.system)) return element;
  const next = { ...element, attributes: element.attributes.filter((a) => a.id !== attributeId) };
  if (next.kind !== "entity") return next;
  return {
    ...next,
    records: next.records.map((record) => {
      const values = { ...record.values };
      delete values[attributeId];
      return { ...record, values };
    }),
    ...(next.sampleRecords
      ? {
          sampleRecords: next.sampleRecords.map((record) => {
            const values = { ...record.values };
            delete values[attributeId];
            return { ...record, values };
          }),
        }
      : {}),
  };
}

/** Adds a record named Record1, Record2 and so on, with the column defaults filled in. */
export function addRecord(entity: EntityElement): EntityElement {
  const name = uniqueName(
    "Record",
    entity.records.map((record) => record.name),
  );
  const values: Record<string, string> = {};
  for (const attribute of entity.attributes) {
    if (attribute.defaultValue !== "") values[attribute.id] = attribute.defaultValue;
    // The first text column is the label people read, so it starts as the record name.
    if (attribute.name === "Label" && attribute.system === "staticStandard") values[attribute.id] = name;
  }
  return { ...entity, records: [...entity.records, { id: createId(), name, values }] };
}

/** Moves a record to a new position. The order of the records is the order they are shown in. */
export function moveRecord(entity: EntityElement, recordId: string, toIndex: number): EntityElement {
  const from = entity.records.findIndex((record) => record.id === recordId);
  if (from === -1) return entity;
  const to = Math.max(0, Math.min(entity.records.length - 1, toIndex));
  if (to === from) return entity;
  const records = [...entity.records];
  const [moved] = records.splice(from, 1);
  records.splice(to, 0, moved);
  return { ...entity, records };
}

export function patchRecordName(entity: EntityElement, recordId: string, name: string): EntityElement {
  return {
    ...entity,
    records: entity.records.map((record) => (record.id === recordId ? { ...record, name } : record)),
  };
}

export function patchRecordValue(
  entity: EntityElement,
  recordId: string,
  attributeId: string,
  value: string,
): EntityElement {
  return {
    ...entity,
    records: entity.records.map((record) =>
      record.id === recordId
        ? { ...record, values: { ...record.values, [attributeId]: value } }
        : record,
    ),
  };
}

export function removeRecord(entity: EntityElement, recordId: string): EntityElement {
  return { ...entity, records: entity.records.filter((record) => record.id !== recordId) };
}
