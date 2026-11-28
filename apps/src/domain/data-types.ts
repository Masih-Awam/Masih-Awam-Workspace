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

export type DataTypeId = (typeof DATA_TYPES)[number]["id"];

export function dataTypeLabel(
  dataType: DataTypeId,
  refEntityId: string | undefined,
  entities: readonly { id: string; name: string }[],
): string {
  if (dataType !== "identifier") {
    return DATA_TYPES.find((type) => type.id === dataType)?.label ?? dataType;
  }
  const target = entities.find((entity) => entity.id === refEntityId);
  return target ? `${target.name} Identifier` : "Identifier";
}
