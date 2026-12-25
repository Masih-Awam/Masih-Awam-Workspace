import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { executeCrypto } from "@/adapters/crypto-executor";
import { executeEntityAction } from "@/adapters/entity-action-executor";
import { executeQuery } from "@/adapters/query-executor";
import type { ClientActionElement, Parameter, UiElement, VariableElement } from "@/domain/model";
import { runFlow, startingValue } from "@/domain/run";
import type { Project } from "@/domain/project";
import { structuresFor } from "@/domain/service-imports";
import { readProtoVar, writeProtoVar } from "./proto-storage";

/**
 * Self-contained interactive runtime for Studio In-App Preview (`InterfaceDesignerShell`) when a parent
 * doesn't supply `previewState`/`onPreviewRunAction`. Executes `clientAction`s via `runFlow` in memory
 * without opening the Studio Debugger.
 */
export function useLocalPreviewRuntime(
  project: Project,
  owner: UiElement,
  projects: readonly Project[],
  enabled: boolean,
  onFeedback: (message: string) => void,
  onOpenScreen: (elementId: string) => void,
) {
  const [state, setState] = useState<Map<string, unknown>>(() => new Map());
  const [tick, setTick] = useState(0);
  const stateRef = useRef<Map<string, unknown>>(new Map());
  const lastReadyActionRef = useRef<string | null>(null);

  const seedSig = useMemo(
    () =>
      [
        project.id,
        owner.id,
        ...owner.locals.map((v) => `${v.id}:${v.dataType}`),
        ...project.elements
          .filter((el): el is VariableElement => el.kind === "clientVariable" || el.kind === "sessionVariable")
          .map((v) => `${v.id}:${v.dataType}:${v.value}`),
      ].join("|"),
    [owner.id, owner.locals, project.elements, project.id],
  );

  useEffect(() => {
    if (!enabled) return;
    const structures = structuresFor(project, projects);
    const next = new Map<string, unknown>();
    for (const local of owner.locals) next.set(local.id, startingValue(local, structures));
    for (const el of project.elements) {
      if (el.kind === "clientVariable" || el.kind === "sessionVariable") {
        const variable = el as VariableElement;
        const stored = readProtoVar(project.id, variable.kind as "clientVariable" | "sessionVariable", variable.id, variable.value);
        next.set(variable.id, stored !== undefined ? stored : startingValue(variable, structures));
      }
    }
    stateRef.current = next;
    const raf = requestAnimationFrame(() => {
      setState(new Map(next));
      setTick((t) => t + 1);
    });
    return () => cancelAnimationFrame(raf);
  }, [enabled, owner.locals, project, projects, seedSig]);

  const persistGlobals = useCallback(() => {
    for (const el of project.elements) {
      if (el.kind === "clientVariable" || el.kind === "sessionVariable") {
        const variable = el as VariableElement;
        writeProtoVar(project.id, variable.kind as "clientVariable" | "sessionVariable", variable.id, stateRef.current.get(variable.id), variable.value);
      }
    }
  }, [project]);

  const runAction = useCallback(
    async (actionId: string | undefined, blockHandlers?: Record<string, string>, actionInputs?: Record<string, unknown>) => {
      const exec = async (targetId: string | undefined, handlers?: Record<string, string>, inputs?: Record<string, unknown>): Promise<void> => {
        if (!targetId) return;
        const action = project.elements.find((entry): entry is ClientActionElement => entry.kind === "clientAction" && entry.id === targetId);
        if (!action) return;
        let pendingNavigate: string | null = null;
        let triggeredEventId: string | null = null;
        try {
          await runFlow(project, action, {
            liveBackend: true,
            projects,
            state: stateRef.current,
            inputs,
            runEntityAction: executeEntityAction,
            runQuery: executeQuery,
            runCrypto: executeCrypto,
            onLine: () => {},
            onNavigate: (screenId) => {
              pendingNavigate = screenId;
            },
            onFeedback: (_kind, text) => {
              if (text) onFeedback(text);
            },
            onResult: (res) => {
              if (!res.ok) {
                onFeedback(res.errorMessage ?? (res.response ? `HTTP ${res.response.status}` : "Action failed"));
              }
            },
            onTriggerEvent: (eventId) => {
              triggeredEventId = eventId;
            },
          });
        } catch (err) {
          onFeedback(err instanceof Error ? err.message : "Action failed");
        }
        persistGlobals();
        setState(new Map(stateRef.current));
        setTick((t) => t + 1);
        if (triggeredEventId && handlers?.[triggeredEventId]) {
          await exec(handlers[triggeredEventId]);
        }
        if (pendingNavigate) onOpenScreen(pendingNavigate);
      };
      await exec(actionId, blockHandlers, actionInputs);
    },
    [onFeedback, onOpenScreen, persistGlobals, project, projects],
  );

  // The in-app designer owns its preview lifecycle (unlike the standalone preview page).
  // Initialize the active screen after the state map has been hydrated for this owner.
  useEffect(() => {
    if (!enabled || owner.kind !== "screen") {
      lastReadyActionRef.current = null;
      return;
    }
    const actionId = owner.handlers?.onReady ?? owner.handlers?.onInitialize;
    if (!actionId) {
      lastReadyActionRef.current = null;
      return;
    }
    const key = `${project.id}:${owner.id}:${actionId}`;
    if (lastReadyActionRef.current === key) return;
    lastReadyActionRef.current = key;
    void runAction(actionId);
  }, [enabled, owner, project.id, runAction]);

  const changeInput = useCallback(
    (variableExpr: string, rawValue: string, inputType?: string) => {
      const expr = variableExpr.trim();
      if (!expr) return;
      const dot = expr.indexOf(".");
      const rootName = dot === -1 ? expr : expr.slice(0, dot);
      const fieldPath = dot === -1 ? "" : expr.slice(dot + 1);
      const targetVar: (Parameter | VariableElement) | undefined = [
        ...owner.inputs,
        ...owner.locals,
        ...project.elements.filter((entry): entry is VariableElement => entry.kind === "clientVariable" || entry.kind === "sessionVariable"),
      ].find((entry) => entry.name === rootName);
      if (!targetVar) return;
      const coerced: unknown = inputType === "checkbox" ? rawValue === "true" : inputType === "number" ? (rawValue === "" ? 0 : Number(rawValue)) : rawValue;
      const next = new Map(stateRef.current);
      if (!fieldPath) {
        next.set(targetVar.id, coerced);
      } else {
        const current = next.get(targetVar.id);
        const baseObj = current && typeof current === "object" && !Array.isArray(current) ? structuredClone(current as Record<string, unknown>) : {};
        const parts = fieldPath.split(".");
        let cursor = baseObj;
        for (let i = 0; i < parts.length - 1; i++) {
          const k = parts[i];
          if (!cursor[k] || typeof cursor[k] !== "object") cursor[k] = {};
          cursor = cursor[k] as Record<string, unknown>;
        }
        cursor[parts[parts.length - 1]] = coerced;
        next.set(targetVar.id, baseObj);
      }
      stateRef.current = next;
      persistGlobals();
      setState(new Map(next));
      setTick((t) => t + 1);
    },
    [owner.inputs, owner.locals, persistGlobals, project.elements],
  );

  return { state, tick, runAction, changeInput };
}
