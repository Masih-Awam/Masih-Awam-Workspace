import { lockedLast } from "./attributes";
import { createId } from "./ids";
import type { Attribute, DeleteMode, EntityElement } from "./model";

/**
 * The column soft delete adds. This follows what Laravel, GORM, Sequelize and TypeORM do:
 * a nullable timestamp that is empty for live rows and set to the deletion time otherwise.
 */
export const SOFT_DELETE_COLUMN = "DeletedAt";

export const DELETE_MODES: readonly { id: DeleteMode; label: string; hint: string }[] = [
  { id: "hard", label: "Hard delete", hint: "Delete removes the row for good." },
  {
    id: "soft",
    label: "Soft delete",
    hint: `Delete only fills ${SOFT_DELETE_COLUMN} and keeps the row. Queries skip those rows, and they can be restored.`,
  },
];

function softDeleteColumn(): Attribute {
  return {
    id: createId(),
    name: SOFT_DELETE_COLUMN,
    dataType: "dateTime",
    mandatory: false,
    length: 50,
    defaultValue: "",
    autoNumber: false,
    deleteRule: "protect",
    system: "softDelete",
  };
}

export interface DeleteModeResult {
  entity: EntityElement;
  /** Set when the change was refused; the table is returned unchanged. */
  error: string | null;
}

/** Switches a table between hard and soft delete, adding or removing the DeletedAt column. */
export function setDeleteMode(entity: EntityElement, mode: DeleteMode): DeleteModeResult {
  if (mode === entity.deleteMode) return { entity, error: null };
  if (entity.isStatic) {
    return { entity, error: "A static table holds fixed values, so it always uses hard delete." };
  }
  if (mode === "hard") {
    return {
      entity: {
        ...entity,
        deleteMode: "hard",
        attributes: entity.attributes.filter((attribute) => attribute.system !== "softDelete"),
      },
      error: null,
    };
  }
  const taken = entity.attributes.some(
    (attribute) => attribute.name.toLowerCase() === SOFT_DELETE_COLUMN.toLowerCase(),
  );
  if (taken) {
    return {
      entity,
      error: `This table already has a column named ${SOFT_DELETE_COLUMN}. Rename it first.`,
    };
  }
  return {
    entity: {
      ...entity,
      deleteMode: "soft",
      attributes: lockedLast([...entity.attributes, softDeleteColumn()]),
    },
    error: null,
  };
}
