import { dataTypeLabel, type DataTypeId } from "./data-types";

/** Which kind of input suits a data type's default value. */
export type DefaultKind =
  | "none"
  | "text"
  | "email"
  | "phone"
  | "integer"
  | "decimal"
  | "boolean"
  | "date"
  | "time"
  | "dateTime";

const KINDS: Record<DataTypeId, DefaultKind> = {
  text: "text",
  integer: "integer",
  longInteger: "integer",
  decimal: "decimal",
  currency: "decimal",
  boolean: "boolean",
  date: "date",
  time: "time",
  dateTime: "dateTime",
  email: "email",
  phoneNumber: "phone",
  // A binary file or a reference to another row cannot have a typed-in default.
  binary: "none",
  identifier: "none",
  structure: "none",
  record: "none",
  list: "none",
  environment: "none",
};

export function defaultKind(dataType: DataTypeId): DefaultKind {
  return KINDS[dataType];
}

/** Stored as the text "True" or "False". An empty value means no default. */
export const BOOLEAN_VALUES = ["True", "False"] as const;

const INTEGER = /^-?\d+$/;
const DECIMAL = /^-?\d+(\.\d+)?$/;
const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const PHONE = /^\+?[\d\s\-()]{3,}$/;
const DATE = /^(\d{4})-(\d{2})-(\d{2})$/;
const TIME = /^(\d{2}):(\d{2})(?::(\d{2}))?$/;
const DATE_TIME = /^(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2}(?::\d{2})?)$/;

function validDate(value: string): boolean {
  const match = DATE.exec(value);
  if (!match) return false;
  const [, year, month, day] = match.map(Number);
  const date = new Date(Date.UTC(year, month - 1, day));
  return date.getUTCFullYear() === year && date.getUTCMonth() === month - 1 && date.getUTCDate() === day;
}

function validTime(value: string): boolean {
  const match = TIME.exec(value);
  if (!match) return false;
  const [, hours, minutes, seconds] = match;
  return Number(hours) < 24 && Number(minutes) < 60 && (seconds === undefined || Number(seconds) < 60);
}

/** What the value is called: a column has a default value, a variable has a value. */
export type ValueNoun = "default value" | "value";

/** Returns what is wrong with a value, or null when it fits the data type. */
export function validateDefaultValue(
  dataType: DataTypeId,
  value: string,
  length = 0,
  noun: ValueNoun = "default value",
): string | null {
  if (value === "") return null;
  const label = dataTypeLabel(dataType, undefined, []);
  switch (defaultKind(dataType)) {
    case "none":
      return `${label} ${noun === "value" ? "variables" : "columns"} cannot have a ${noun}.`;
    case "text":
      return length > 0 && value.length > length
        ? `The ${noun} is longer than the column length (${length}).`
        : null;
    case "email":
      return EMAIL.test(value) ? null : `The ${noun} is not a valid email address.`;
    case "phone":
      return PHONE.test(value) ? null : `The ${noun} is not a valid phone number.`;
    case "integer":
      return INTEGER.test(value) ? null : `The ${noun} is not a whole number.`;
    case "decimal":
      return DECIMAL.test(value) ? null : `The ${noun} is not a number.`;
    case "boolean":
      return (BOOLEAN_VALUES as readonly string[]).includes(value) ? null : `The ${noun} must be True or False.`;
    case "date":
      return validDate(value) ? null : `The ${noun} is not a valid date.`;
    case "time":
      return validTime(value) ? null : `The ${noun} is not a valid time.`;
    case "dateTime": {
      const match = DATE_TIME.exec(value);
      return match && validDate(match[1]) && validTime(match[2]) ? null : `The ${noun} is not a valid date and time.`;
    }
  }
}

/** Keeps a value only if it still fits (used when the data type changes). */
export function resetIfInvalid(dataType: DataTypeId, value: string, length = 0, noun: ValueNoun = "default value"): string {
  return validateDefaultValue(dataType, value, length, noun) === null ? value : "";
}
