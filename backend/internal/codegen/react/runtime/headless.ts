import { type Frame, runAction } from "./flow";
import { defaultOf, Globals } from "./store";
import type { Model } from "./types";

const shared = new WeakMap<Model, Globals>();

export interface IsolatedActionRun {
  outputs: Record<string, unknown>;
  state: Record<string, unknown>;
  feedbacks: string[];
  navigations: string[];
}

function setNestedField(target: Record<string, unknown>, path: string[], value: unknown): void {
  let cursor: Record<string, unknown> = target;
  for (const part of path.slice(0, -1)) {
    const key = Object.keys(cursor).find((k) => k === part || k.toLowerCase() === part.toLowerCase()) ?? part;
    const next = cursor[key];
    if (typeof next !== "object" || next === null || Array.isArray(next)) {
      cursor[key] = {};
    }
    cursor = cursor[key] as Record<string, unknown>;
  }
  const last = path[path.length - 1];
  if (last) {
    const key = Object.keys(cursor).find((k) => k === last || k.toLowerCase() === last.toLowerCase()) ?? last;
    cursor[key] = value;
  }
}

/** Runs a client action in a fresh, isolated Globals store (AAA pattern) and captures outputs, state, and feedbacks. */
export async function runActionIsolated(
  model: Model,
  actionId: string,
  inputs: Record<string, unknown> = {},
  initialState?: Record<string, unknown>,
): Promise<IsolatedActionRun> {
  const globals = new Globals(model, null, null);
  const feedbacks: string[] = [];
  const navigations: string[] = [];
  const action = model.actions.find((entry) => entry.id === actionId);
  if (!action) {
    return { outputs: { ...inputs }, state: Object.fromEntries(globals.snapshot()), feedbacks, navigations };
  }
  const owner = [...model.screens, ...model.blocks].find((entry) => entry.id === action.ownerId);
  const ownerParams = owner ? [...owner.inputs, ...owner.locals] : [];
  const held = new Map<string, unknown>();
  for (const param of ownerParams) {
    held.set(param.name, defaultOf(param, model.structures));
  }
  if (initialState) {
    for (const [key, value] of Object.entries(initialState)) {
      const dotIdx = key.indexOf(".");
      if (dotIdx >= 0) {
        const varName = key.slice(0, dotIdx);
        const path = key.slice(dotIdx + 1).split(".").filter(Boolean);
        if (path.length > 0 && held.has(varName)) {
          const base = structuredClone((held.get(varName) ?? {}) as Record<string, unknown>);
          setNestedField(base, path, structuredClone(value));
          held.set(varName, base);
        } else if (globals.has(varName) && path.length > 0) {
          const base = structuredClone((globals.get(varName) ?? {}) as Record<string, unknown>);
          setNestedField(base, path, structuredClone(value));
          globals.set(varName, base);
        }
      } else if (held.has(key)) {
        const cur = held.get(key);
        if (
          value !== null &&
          typeof value === "object" &&
          !Array.isArray(value) &&
          cur !== null &&
          typeof cur === "object" &&
          !Array.isArray(cur)
        ) {
          held.set(key, { ...(cur as Record<string, unknown>), ...structuredClone(value as Record<string, unknown>) });
        } else {
          held.set(key, structuredClone(value));
        }
      } else if (globals.has(key)) {
        const cur = globals.get(key);
        if (
          value !== null &&
          typeof value === "object" &&
          !Array.isArray(value) &&
          cur !== null &&
          typeof cur === "object" &&
          !Array.isArray(cur)
        ) {
          globals.set(key, { ...(cur as Record<string, unknown>), ...structuredClone(value as Record<string, unknown>) });
        } else {
          globals.set(key, structuredClone(value));
        }
      }
    }
  }
  const frame: Frame = { get: (name) => held.get(name), set: (name, value) => void held.set(name, value) };
  const outputs = await runAction(action, inputs, {
    model,
    globals,
    frame,
    ownerParams,
    navigate: (screenId) => {
      navigations.push(String(screenId ?? ""));
    },
    feedback: (_kind, text) => {
      feedbacks.push(typeof text === "string" ? text : String(text ?? ""));
    },
    trigger: () => undefined,
  });
  return {
    outputs,
    state: { ...Object.fromEntries(globals.snapshot()), ...Object.fromEntries(held.entries()) },
    feedbacks,
    navigations,
  };
}

/** Runs a client action outside any screen (a test, a script): variables are kept in memory only. */
export async function runActionById(model: Model, actionId: string, inputs: Record<string, unknown> = {}): Promise<Record<string, unknown>> {
  const action = model.actions.find((entry) => entry.id === actionId);
  if (!action) return { ...inputs };
  let globals = shared.get(model);
  if (!globals) {
    globals = new Globals(model, null);
    shared.set(model, globals);
  }
  const owner = [...model.screens, ...model.blocks].find((entry) => entry.id === action.ownerId);
  const ownerParams = owner ? [...owner.inputs, ...owner.locals] : [];
  const held = new Map<string, unknown>();
  const frame: Frame = { get: (name) => held.get(name), set: (name, value) => void held.set(name, value) };
  return runAction(action, inputs, {
    model,
    globals,
    frame,
    ownerParams,
    navigate: () => undefined,
    feedback: () => undefined,
    trigger: () => undefined,
  });
}
