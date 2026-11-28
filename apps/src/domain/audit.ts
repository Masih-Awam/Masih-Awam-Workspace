import { lockedLast } from "./attributes";
import { createId } from "./ids";
import type { Attribute, EntityElement } from "./model";

const CREATED_COLUMN = "CreatedAt";
const UPDATED_COLUMN = "UpdatedAt";

function auditColumn(name: string): Attribute {
  return {
    id: createId(),
    name,
    dataType: "dateTime",
    // Every row has these from the moment it is created.
    mandatory: true,
    length: 50,
    defaultValue: "",
    autoNumber: false,
    deleteRule: "protect",
    system: "audit",
  };
}

export interface TrackTimesResult {
  entity: EntityElement;
  /** Set when the change was refused; the table is returned unchanged. */
  error: string | null;
}

/** Turns the CreatedAt and UpdatedAt columns on or off for a table. */
export function setTrackTimes(entity: EntityElement, on: boolean): TrackTimesResult {
  if (on === entity.trackTimes) return { entity, error: null };
  if (entity.isStatic) {
    return { entity, error: "A static table holds fixed values, so it does not track times." };
  }
  if (!on) {
    return {
      entity: {
        ...entity,
        trackTimes: false,
        attributes: entity.attributes.filter((attribute) => attribute.system !== "audit"),
      },
      error: null,
    };
  }
  const names = new Set(entity.attributes.map((attribute) => attribute.name.toLowerCase()));
  const clash = [CREATED_COLUMN, UPDATED_COLUMN].find((name) => names.has(name.toLowerCase()));
  if (clash) {
    return { entity, error: `This table already has a column named ${clash}. Rename it first.` };
  }
  return {
    entity: {
      ...entity,
      trackTimes: true,
      attributes: lockedLast([...entity.attributes, auditColumn(CREATED_COLUMN), auditColumn(UPDATED_COLUMN)]),
    },
    error: null,
  };
}
