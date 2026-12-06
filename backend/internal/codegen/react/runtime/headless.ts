import { type Frame, runAction } from "./flow";
import { Globals } from "./store";
import type { Model } from "./types";

const shared = new WeakMap<Model, Globals>();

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
