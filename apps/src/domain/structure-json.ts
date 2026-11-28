import type { DataTypeId } from "./data-types";
import type { EntityElement, StructureElement, TypeRef } from "./model";

interface Source {
  structures: readonly StructureElement[];
  entities: readonly EntityElement[];
  environments: readonly { id: string; name: string }[];
}

const SAMPLES: Partial<Record<DataTypeId, unknown>> = {
  text: "text",
  integer: 0,
  longInteger: 0,
  decimal: 0,
  currency: 0,
  boolean: false,
  date: "2025-01-31",
  time: "13:45:00",
  dateTime: "2025-01-31T13:45:00Z",
  email: "name@example.com",
  phoneNumber: "+10000000000",
  binary: "<base64>",
  identifier: 0,
};

function sampleOf(type: TypeRef & { item?: TypeRef }, source: Source, seen: readonly string[]): unknown {
  switch (type.dataType) {
    case "structure": {
      const target = source.structures.find((entry) => entry.id === type.refStructureId);
      // A structure that contains itself would never end, so it stops at the second visit.
      if (!target || seen.includes(target.id)) return {};
      return shapeOf(target.attributes, source, [...seen, target.id]);
    }
    case "record": {
      const table = source.entities.find((entry) => entry.id === type.refEntityId);
      return table ? shapeOf(table.attributes, source, seen) : {};
    }
    case "environment":
      return `<${source.environments.find((entry) => entry.id === type.refEnvironmentId)?.name ?? "Environment"}>`;
    case "list":
      return type.item ? [sampleOf(type.item, source, seen)] : [];
    default:
      return SAMPLES[type.dataType] ?? null;
  }
}

function shapeOf(fields: readonly (TypeRef & { name: string; item?: TypeRef })[], source: Source, seen: readonly string[]): Record<string, unknown> {
  return Object.fromEntries(fields.map((field) => [field.name, sampleOf(field, source, seen)]));
}

/** An example of the data a structure describes, as JSON text. Values are placeholders of each field's type. */
export function structureJson(structure: StructureElement, source: Source): string {
  return JSON.stringify(shapeOf(structure.attributes, source, [structure.id]), null, 2);
}
