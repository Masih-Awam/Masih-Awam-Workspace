export type ProtoVarKind = "clientVariable" | "sessionVariable";

interface SeededProtoEntry {
  __mawamSeed: string;
  value: unknown;
}

function storageFor(kind: ProtoVarKind): Storage | null {
  if (typeof window === "undefined") return null;
  return kind === "sessionVariable" ? window.sessionStorage : window.localStorage;
}

function isSeededEntry(raw: unknown): raw is SeededProtoEntry {
  return (
    typeof raw === "object" &&
    raw !== null &&
    !Array.isArray(raw) &&
    "__mawamSeed" in raw &&
    typeof (raw as SeededProtoEntry).__mawamSeed === "string" &&
    "value" in raw
  );
}

/** Reads a cached prototype variable only if its stored seed matches the model's current `variable.value`. */
export function readProtoVar(
  projectId: string,
  kind: ProtoVarKind,
  varId: string,
  seedValue?: string,
): unknown {
  try {
    const store = storageFor(kind);
    if (!store) return undefined;
    const raw = store.getItem(`mawam:proto:${projectId}:${varId}`);
    if (!raw) return undefined;
    const parsed: unknown = JSON.parse(raw);
    if (!isSeededEntry(parsed)) return undefined;
    return parsed.__mawamSeed === (seedValue ?? "") ? parsed.value : undefined;
  } catch {
    return undefined;
  }
}

/** Persists a prototype variable tagged with the model's current `variable.value` seed. */
export function writeProtoVar(
  projectId: string,
  kind: ProtoVarKind,
  varId: string,
  value: unknown,
  seedValue?: string,
): void {
  try {
    const store = storageFor(kind);
    if (!store) return;
    const key = `mawam:proto:${projectId}:${varId}`;
    if (value === undefined) {
      store.removeItem(key);
      return;
    }
    const entry: SeededProtoEntry = { __mawamSeed: seedValue ?? "", value };
    store.setItem(key, JSON.stringify(entry));
  } catch {
    // Ignore storage quota/privacy errors in preview.
  }
}
