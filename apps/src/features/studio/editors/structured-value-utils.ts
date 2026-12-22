import type { DataTypeId } from "@/domain/data-types";
import type { StructureElement } from "@/domain/model";

export function isNumericType(dataType?: DataTypeId): boolean {
  return dataType === "integer" || dataType === "longInteger" || dataType === "decimal" || dataType === "currency";
}

export function defaultValueForType(dataType: DataTypeId): unknown {
  if (isNumericType(dataType)) return 0;
  if (dataType === "boolean") return false;
  if (dataType === "list") return [];
  if (dataType === "structure" || dataType === "record") return {};
  return "";
}

export function buildStructureTemplate(structure?: StructureElement): Record<string, unknown> {
  const record: Record<string, unknown> = {};
  if (!structure) return record;
  for (const attr of structure.attributes) {
    record[attr.name] = defaultValueForType(attr.dataType);
  }
  return record;
}

export function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function formatCellTitle(value: unknown): string {
  if (value === undefined || value === null) return "";
  if (typeof value === "string") return value;
  if (typeof value === "number" || typeof value === "boolean") return String(value);
  try {
    return JSON.stringify(value);
  } catch {
    return String(value);
  }
}
