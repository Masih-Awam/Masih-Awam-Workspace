import type { ClientActionElement, LifecycleEvent, UiElement } from "./model";
import type { Project } from "./project";
import { structuresFor } from "./service-imports";
import { LIFECYCLE_EVENTS } from "./ui";
import { fromJson, toInputMap, type RunOptions } from "./run-types";
import { runFlow } from "./run";

/** The order a screen or block goes through when opening and closing. `onAfterFetch` fires only on fetch completion. */
const LIFECYCLE_ORDER: readonly LifecycleEvent[] = ["onInitialize", "onReady", "onRender", "onDestroy"];

/**
 * Runs what a screen or block's lifecycle events run, in the order they happen, as if it opened and then closed.
 * What the handlers set stays set for the ones after, as it does in the browser. Stops at the first that fails.
 */
export async function runLifecycle(project: Project, owner: UiElement, options: RunOptions): Promise<boolean> {
  const state = options.state ?? new Map<string, unknown>();
  const rawInputs = toInputMap(options.inputs);
  if (rawInputs && owner.inputs.length > 0) {
    const structures = structuresFor(project, options.projects ?? [project]);
    for (const param of owner.inputs) {
      if (rawInputs.has(param.name)) {
        state.set(param.id, fromJson(rawInputs.get(param.name), param, structures));
      }
    }
  }
  const label = (event: LifecycleEvent) => LIFECYCLE_EVENTS.find((entry) => entry.id === event)?.label ?? event;
  options.onLine({ level: "info", text: `Opening ${owner.name}`, depth: 0 });
  for (const event of LIFECYCLE_ORDER) {
    const action = project.elements.find((element): element is ClientActionElement => element.kind === "clientAction" && element.id === owner.handlers[event]);
    if (!action) continue;
    options.onLine({ level: "info", text: `${owner.name}: ${label(event)}`, depth: 0 });
    if (!(await runFlow(project, action, { ...options, state }))) return false;
  }
  options.onLine({ level: "info", text: `${owner.name} is done.`, depth: 0 });
  return true;
}

/** Runs a screen or block's `onAfterFetch` handler after a real fetch completes. */
export async function runAfterFetch(project: Project, owner: UiElement, options: RunOptions): Promise<boolean> {
  const action = project.elements.find(
    (element): element is ClientActionElement =>
      element.kind === "clientAction" && element.id === owner.handlers.onAfterFetch,
  );
  if (!action) return true;
  return runFlow(project, action, { ...options, state: options.state ?? new Map<string, unknown>() });
}

/** Runs a screen or block's `onDestroy` handler on unmount/navigation away. */
export async function runDestroy(project: Project, owner: UiElement, options: RunOptions): Promise<boolean> {
  const action = project.elements.find(
    (element): element is ClientActionElement =>
      element.kind === "clientAction" && element.id === owner.handlers.onDestroy,
  );
  if (!action) return true;
  return runFlow(project, action, { ...options, state: options.state ?? new Map<string, unknown>() });
}
export async function runParametersChanged(project: Project, owner: UiElement, options: RunOptions): Promise<boolean> {
  const action = project.elements.find(
    (element): element is ClientActionElement =>
      element.kind === "clientAction" && element.id === owner.handlers.onParametersChanged,
  );
  if (!action) return true;
  const state = options.state ?? new Map<string, unknown>();
  const rawInputs = toInputMap(options.inputs);
  if (rawInputs && owner.inputs.length > 0) {
    const structures = structuresFor(project, options.projects ?? [project]);
    for (const param of owner.inputs) {
      if (rawInputs.has(param.name)) {
        state.set(param.id, fromJson(rawInputs.get(param.name), param, structures));
      }
    }
  }
  options.onLine({ level: "info", text: `${owner.name}: On Parameters Changed`, depth: 0 });
  return runFlow(project, action, { ...options, state });
}
