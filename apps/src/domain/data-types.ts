export const DATA_TYPES = [
  { id: "text", label: "Text" },
  { id: "integer", label: "Integer" },
  { id: "longInteger", label: "Long Integer" },
  { id: "decimal", label: "Decimal" },
  { id: "currency", label: "Currency" },
  { id: "boolean", label: "Boolean" },
  { id: "date", label: "Date" },
  { id: "time", label: "Time" },
  { id: "dateTime", label: "Date Time" },
  { id: "email", label: "Email" },
  { id: "phoneNumber", label: "Phone Number" },
  { id: "binary", label: "Binary Data" },
  { id: "identifier", label: "Identifier" },
] as const;

/**
 * Beyond the basic types: a Structure (a shape the user defines), a Record (one row of a table), a List of
 * those, and an Environment (a value taken from the Environment tab). Only structures and what is made of
 * them use these, and an Environment or Record only as a structure's field.
 */
const COMPLEX_TYPES = [
  { id: "structure", label: "Structure" },
  { id: "record", label: "Record" },
  { id: "list", label: "List" },
  { id: "environment", label: "Environment" },
] as const;

export type DataTypeId = (typeof DATA_TYPES)[number]["id"] | (typeof COMPLEX_TYPES)[number]["id"];

export function dataTypeLabel(
  dataType: DataTypeId,
  refEntityId: string | undefined,
  entities: readonly { id: string; name: string }[],
): string {
  if (dataType !== "identifier") {
    return [...DATA_TYPES, ...COMPLEX_TYPES].find((type) => type.id === dataType)?.label ?? dataType;
  }
  const target = entities.find((entity) => entity.id === refEntityId);
  return target ? `${target.name} Identifier` : "Identifier";
}
