import type { Model, StructureDef, TypeRef, VariableDef } from "./types";

/** What a variable holds before anything is assigned: empty text, zero, False, an empty list, a structure of those. */
export function defaultOf(type: TypeRef, structures: readonly StructureDef[], depth = 0): unknown {
  switch (type.dataType) {
    case "integer":
    case "longInteger":
    case "decimal":
    case "currency":
      return 0;
    case "boolean":
      return false;
    case "list":
      return [];
    case "record":
      return {};
    case "structure": {
      const structure = structures.find((entry) => entry.id === type.refStructureId);
      if (!structure || depth > 6) return {};
      return Object.fromEntries(structure.attributes.map((field) => [field.name, defaultOf(field, structures, depth + 1)]));
    }
    default:
      return "";
  }
}

/** Reads JSON into the shape a type has: fields it names are filled, the rest start empty, extra keys are left out. */
export function fromJson(value: unknown, type: TypeRef, structures: readonly StructureDef[], depth = 0): unknown {
  switch (type.dataType) {
    case "integer":
    case "longInteger":
    case "decimal":
    case "currency": {
      const n = typeof value === "number" ? value : typeof value === "string" && value.trim() !== "" ? Number(value) : 0;
      return Number.isFinite(n) ? n : 0;
    }
    case "boolean":
      return value === true || value === "true" || value === "True";
    case "list":
      return Array.isArray(value) && type.item ? value.map((entry) => fromJson(entry, type.item as TypeRef, structures, depth + 1)) : [];
    case "structure": {
      const structure = structures.find((entry) => entry.id === type.refStructureId);
      const source = value !== null && typeof value === "object" && !Array.isArray(value) ? (value as Record<string, unknown>) : {};
      if (!structure || depth > 6) return source;
      return Object.fromEntries(
        structure.attributes.map((field) => {
          const key = Object.keys(source).find((entry) => entry.toLowerCase() === field.name.toLowerCase());
          return [field.name, key === undefined ? defaultOf(field, structures, depth + 1) : fromJson(source[key], field, structures, depth + 1)];
        }),
      );
    }
    default:
      return typeof value === "string" ? value : value === null || value === undefined ? "" : String(value);
  }
}

/** A variable's starting value: the mock data it was given, otherwise the empty value of its type. */
export function startingValue(variable: VariableDef, structures: readonly StructureDef[]): unknown {
  const text = variable.value.trim();
  if (!text) return defaultOf(variable, structures);
  if (variable.dataType === "structure" || variable.dataType === "list") {
    try {
      return fromJson(JSON.parse(text), variable, structures);
    } catch {
      return defaultOf(variable, structures);
    }
  }
  if (
    variable.dataType === "boolean" ||
    variable.dataType === "integer" ||
    variable.dataType === "longInteger" ||
    variable.dataType === "decimal" ||
    variable.dataType === "currency"
  ) {
    try {
      return fromJson(JSON.parse(text), variable, structures);
    } catch {
      return fromJson(text, variable, structures);
    }
  }
  if (text.startsWith('"') && text.endsWith('"')) {
    try {
      return fromJson(JSON.parse(text), variable, structures);
    } catch {
      return text;
    }
  }
  return text;
}

/** The client/session variables: persisted to localStorage (client) or sessionStorage (session). */
export class Globals {
  private readonly values = new Map<string, unknown>();
  private readonly listeners = new Set<() => void>();
  private version = 0;

  constructor(
    private readonly model: Model,
    private readonly storage: Pick<Storage, "getItem" | "setItem"> | null,
    private readonly sessionStorageRef: Pick<Storage, "getItem" | "setItem"> | null = typeof window !== "undefined"
      ? (() => {
          try {
            return window.sessionStorage;
          } catch {
            return null;
          }
        })()
      : null,
  ) {
    for (const variable of model.variables) {
      const stored = this.read(variable);
      this.values.set(variable.name, stored !== undefined ? stored : startingValue(variable, model.structures));
    }
  }

  private backingFor(variable: VariableDef): Pick<Storage, "getItem" | "setItem"> | null {
    return variable.kind === "session" ? (this.sessionStorageRef ?? this.storage) : this.storage;
  }

  private key(variable: VariableDef): string {
    return `mawam:${this.model.projectId}:${variable.id}`;
  }

  private read(variable: VariableDef): unknown {
    try {
      const raw = this.backingFor(variable)?.getItem(this.key(variable));
      return raw ? JSON.parse(raw) : undefined;
    } catch {
      return undefined;
    }
  }

  has(name: string): boolean {
    return this.values.has(name);
  }

  get(name: string): unknown {
    return this.values.get(name);
  }

  set(name: string, value: unknown): void {
    const variable = this.model.variables.find((entry) => entry.name === name);
    if (!variable) return;
    this.values.set(name, value);
    try {
      this.backingFor(variable)?.setItem(this.key(variable), JSON.stringify(value));
    } catch {
      // A full or blocked storage keeps the value for this visit only.
    }
    this.version += 1;
    for (const listener of this.listeners) listener();
  }

  snapshot(): ReadonlyMap<string, unknown> {
    return new Map(this.values);
  }

  getVersion = (): number => this.version;

  subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  };
}
