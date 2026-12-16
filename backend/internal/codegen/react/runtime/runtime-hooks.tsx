import { createContext, useCallback, useContext, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { type Frame, runAction } from "./flow";
import { defaultOf, type Globals } from "./store";
import type { ActionDef, Model, Param } from "./types";

export interface Runtime {
  model: Model;
  globals: Globals;
  navigate(screenId: string, inputs: Record<string, unknown>): void;
  feedback(kind: string, text: string): void;
}

const RuntimeContext = createContext<Runtime | null>(null);
export const RuntimeProvider = RuntimeContext.Provider;

export function useRuntime(): Runtime {
  const runtime = useContext(RuntimeContext);
  if (!runtime) throw new Error("The runtime is missing.");
  return runtime;
}

/** The values of a screen's or block's own inputs and locals, as a frame that actions can read and write. */
export function useFrame(runtime: Runtime, params: readonly Param[], given: Record<string, unknown>) {
  const [values, setValues] = useState<ReadonlyMap<string, unknown>>(() => {
    const out = new Map<string, unknown>();
    for (const param of params) out.set(param.name, param.name in given ? given[param.name] : defaultOf(param, runtime.model.structures));
    return out;
  });
  const latest = useRef(values);
  latest.current = values;
  const frame = useMemo<Frame>(
    () => ({
      get: (name) => latest.current.get(name),
      set: (name, value) => {
        const next = new Map(latest.current);
        next.set(name, value);
        latest.current = next;
        setValues(next);
      },
    }),
    [],
  );
  return { frame, values };
}

export interface Host {
  runtime: Runtime;
  ownerParams: readonly Param[];
  frame: Frame;
  /** Runs an action of this screen or block (or a shared one) by id. */
  run(actionId: string | undefined, inputs?: Record<string, unknown>, opts?: { ignoreAbort?: boolean }): Promise<void>;
  /** What runs in the parent for each event of this block, by event id. */
  handlers: Record<string, string>;
}

export function useHost(
  runtime: Runtime,
  ownerParams: readonly Param[],
  frame: Frame,
  handlers: Record<string, string>,
  parentRun?: (actionId: string | undefined, inputs?: Record<string, unknown>) => Promise<void>,
  onAfterFetch?: () => void,
  acRef?: { current: AbortController | null },
  instanceId?: string,
): Host {
  const run = useCallback(
    async (actionId: string | undefined, inputs: Record<string, unknown> = {}, opts?: { ignoreAbort?: boolean }): Promise<void> => {
      const signal = opts?.ignoreAbort ? undefined : acRef?.current?.signal;
      if (!actionId || signal?.aborted) return;
      const action: ActionDef | undefined = runtime.model.actions.find((entry) => entry.id === actionId);
      if (!action) return;
      try {
        await runAction(action, inputs, {
          model: runtime.model,
          globals: runtime.globals,
          frame,
          ownerParams,
          navigate: runtime.navigate,
          feedback: runtime.feedback,
          trigger: (eventId, args) => void parentRun?.(handlers[eventId], args),
          onAfterFetch,
          signal,
          instanceId,
        });
      } catch (error: unknown) {
        if (!signal?.aborted) runtime.feedback("error", error instanceof Error ? error.message : String(error));
      }
    },
    [runtime, frame, ownerParams, handlers, parentRun, onAfterFetch, acRef, instanceId],
  );
  return { runtime, ownerParams, frame, run, handlers };
}

export function useGlobalsVersion(globals: Globals): void {
  useSyncExternalStore(globals.subscribe, globals.getVersion, globals.getVersion);
}
