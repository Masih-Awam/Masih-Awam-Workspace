import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useParams, useSearchParams } from "react-router-dom";
import { EditorCanvasSkeleton } from "@/components/PageSkeletons";
import { Button } from "@/components/ui/button";
import { executeCrypto } from "@/adapters/crypto-executor";
import { executeEntityAction } from "@/adapters/entity-action-executor";
import { executeQuery } from "@/adapters/query-executor";
import { withDesignSystem } from "@/domain/design-system";
import type { ClientActionElement, Parameter, ScreenElement, UiElement, VariableElement } from "@/domain/model";
import { defaultOf, runFlow, startingValue } from "@/domain/run";
import { structuresFor } from "@/domain/service-imports";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useStudioStore } from "@/features/studio/state/studio-store";
import { readProtoVar, writeProtoVar } from "./proto-storage";
import { WidgetPreview } from "./WidgetPreview";

const noop = () => {};

/**
 * Pure, frameless full-viewport interactive preview of a frontend project with zero Studio toolbars.
 * Accessible at /projects/:projectId/preview?screen=<id>.
 */
export function StandalonePreviewPage() {
  const { projectId = "" } = useParams();
  const [searchParams, setSearchParams] = useSearchParams();
  const projects = useProjectsStore((state) => state.projects);
  const status = useProjectsStore((state) => state.status);
  const projectsError = useProjectsStore((state) => state.error);
  const loaded = status === "ready";
  const load = useProjectsStore((state) => state.load);

  useEffect(() => {
    if (status === "unknown") void load();
  }, [load, status]);

  const own = useMemo(() => projects.find((entry) => entry.id === projectId), [projectId, projects]);
  const project = useMemo(() => (own ? withDesignSystem(own, projects) : undefined), [own, projects]);

  const requestedScreenId = searchParams.get("screen");
  const activeScreen = useMemo<ScreenElement | undefined>(() => {
    if (!project) return undefined;
    const screens = project.elements.filter((entry): entry is ScreenElement => entry.kind === "screen");
    if (requestedScreenId) {
      const match = screens.find((s) => s.id === requestedScreenId);
      if (match) return match;
    }
    return screens.find((s) => s.route === "/") ?? screens[0];
  }, [project, requestedScreenId]);

  const [protoState, setProtoState] = useState<Map<string, unknown>>(() => new Map());
  const [protoTick, setProtoTick] = useState(0);
  const [toast, setToast] = useState<{ kind: string; text: string } | null>(null);
  const protoStateRef = useRef<Map<string, unknown>>(new Map());
  const hydratedProjectRef = useRef<string | null>(null);
  const lastReadyScreenRef = useRef<string | null>(null);

  const persistGlobals = useCallback(() => {
    if (!project) return;
    for (const el of project.elements) {
      if (el.kind === "clientVariable" || el.kind === "sessionVariable") {
        const variable = el as VariableElement;
        writeProtoVar(project.id, variable.kind as "clientVariable" | "sessionVariable", variable.id, protoStateRef.current.get(variable.id), variable.value);
      }
    }
  }, [project]);

  const runAction = useCallback(
    async (actionId: string | undefined, blockHandlers?: Record<string, string>, actionInputs?: Record<string, unknown>) => {
      if (!project || !actionId) return;
      const exec = async (targetId: string | undefined, handlers?: Record<string, string>, inputs?: Record<string, unknown>): Promise<void> => {
        if (!targetId) return;
        const action = project.elements.find((entry): entry is ClientActionElement => entry.kind === "clientAction" && entry.id === targetId);
        if (!action) return;
        try {
          const studio = useStudioStore.getState();
          let pendingNavigate: { screenId: string; inputs: Record<string, unknown> } | null = null;
          let triggeredEventId: string | null = null;
          await runFlow(project, action, {
            liveBackend: true,
            projects,
            state: protoStateRef.current,
            inputs,
            runEntityAction: executeEntityAction,
            runQuery: executeQuery,
            runCrypto: executeCrypto,
            onLine: studio.pushDebugLine,
            onNavigate: (screenId, inputs) => {
              pendingNavigate = { screenId, inputs };
            },
            onFeedback: (kind, text) => {
              setToast({ kind, text });
            },
            onTriggerEvent: (eventId) => {
              triggeredEventId = eventId;
            },
          });
          persistGlobals();
          setProtoState(new Map(protoStateRef.current));
          setProtoTick((t) => t + 1);

          if (triggeredEventId && handlers?.[triggeredEventId]) {
            await exec(handlers[triggeredEventId]);
            return;
          }
          if (pendingNavigate) {
            const target: { screenId: string; inputs: Record<string, unknown> } = pendingNavigate;
            const nextScreen = project.elements.find((entry): entry is ScreenElement => entry.kind === "screen" && entry.id === target.screenId);
            if (nextScreen) {
              for (const input of nextScreen.inputs) {
                if (input.name in target.inputs) {
                  protoStateRef.current.set(input.id, target.inputs[input.name]);
                }
              }
              setProtoState(new Map(protoStateRef.current));
              setSearchParams({ screen: nextScreen.id });
            }
          }
        } catch (error) {
          setToast({ kind: "error", text: error instanceof Error ? error.message : String(error) });
        }
      };
      await exec(actionId, blockHandlers, actionInputs);
    },
    [persistGlobals, project, projects, setSearchParams],
  );

  const seedSig = useMemo(() => {
    if (!project) return "";
    return project.elements
      .filter((el): el is VariableElement => el.kind === "clientVariable" || el.kind === "sessionVariable")
      .map((v) => `${v.id}:${v.value ?? ""}`)
      .join("|");
  }, [project]);

  // Hydrate browser variables when the project or any variable's model seed changes
  useEffect(() => {
    const hydrateKey = project ? `${project.id}:${seedSig}` : "";
    if (!project || hydratedProjectRef.current === hydrateKey) return;
    hydratedProjectRef.current = hydrateKey;
    const structures = structuresFor(project, projects);
    const next = new Map<string, unknown>();
    for (const el of project.elements) {
      if (el.kind === "clientVariable" || el.kind === "sessionVariable") {
        const variable = el as VariableElement;
        const stored = readProtoVar(project.id, variable.kind as "clientVariable" | "sessionVariable", variable.id, variable.value);
        next.set(variable.id, stored !== undefined ? stored : startingValue(variable, structures));
      }
    }
    protoStateRef.current = next;
    const raf = requestAnimationFrame(() => {
      setProtoState(new Map(next));
      setProtoTick((t) => t + 1);
    });
    return () => cancelAnimationFrame(raf);
  }, [project, projects, seedSig]);

  // Run active screen's onReady/onInitialize lifecycle automatically
  useEffect(() => {
    if (!activeScreen || lastReadyScreenRef.current === activeScreen.id) return;
    const readyId = activeScreen.handlers?.onReady ?? activeScreen.handlers?.onInitialize;
    const raf = requestAnimationFrame(() => {
      lastReadyScreenRef.current = activeScreen.id;
      if (readyId) void runAction(readyId);
    });
    return () => cancelAnimationFrame(raf);
  }, [activeScreen, runAction]);

  // Auto-dismiss transient toast
  useEffect(() => {
    if (!toast) return;
    const timer = setTimeout(() => setToast(null), 4000);
    return () => clearTimeout(timer);
  }, [toast]);

  const handleInputChange = useCallback(
    (variableExpr: string, rawValue: string, inputType?: string) => {
      if (!project || !activeScreen) return;
      const expr = variableExpr.trim();
      if (!expr) return;
      const dot = expr.indexOf(".");
      const rootName = dot === -1 ? expr : expr.slice(0, dot);
      const fieldPath = dot === -1 ? "" : expr.slice(dot + 1);
      const targetVar: (Parameter | VariableElement) | undefined = [
        ...activeScreen.inputs,
        ...activeScreen.locals,
        ...project.elements.filter((entry): entry is VariableElement => entry.kind === "clientVariable" || entry.kind === "sessionVariable"),
      ].find((entry) => entry.name === rootName);
      if (!targetVar) return;
      const coerced: unknown = inputType === "checkbox" ? rawValue === "true" : inputType === "number" ? (rawValue === "" ? 0 : Number(rawValue)) : rawValue;
      const structures = structuresFor(project, projects);
      if (!fieldPath) {
        protoStateRef.current.set(targetVar.id, coerced);
      } else {
        const current = protoStateRef.current.has(targetVar.id) ? protoStateRef.current.get(targetVar.id) : defaultOf(targetVar, structures);
        const base = typeof current === "object" && current !== null && !Array.isArray(current) ? { ...(current as Record<string, unknown>) } : {};
        base[fieldPath] = coerced;
        protoStateRef.current.set(targetVar.id, base);
      }
      persistGlobals();
      setProtoState(new Map(protoStateRef.current));
      setProtoTick((t) => t + 1);
    },
    [activeScreen, persistGlobals, project, projects],
  );

  const handleNavigate = useCallback(
    (screenId: string, inputs: Record<string, unknown> = {}) => {
      if (!project) return;
      const targetScreen = project.elements.find((entry): entry is ScreenElement => entry.kind === "screen" && entry.id === screenId);
      if (!targetScreen) return;
      for (const input of targetScreen.inputs) {
        if (input.name in inputs) {
          protoStateRef.current.set(input.id, inputs[input.name]);
        }
      }
      setProtoState(new Map(protoStateRef.current));
      setSearchParams({ screen: targetScreen.id });
    },
    [project, setSearchParams],
  );

  if (status === "error") {
    return (
      <div role="alert" className="flex min-h-screen flex-col items-center justify-center gap-3 bg-background p-6 text-sm text-destructive">
        <span>{projectsError ?? "Failed to load preview."}</span>
        <Button type="button" size="sm" variant="outline" onClick={() => void load(true)}>
          Retry
        </Button>
      </div>
    );
  }

  if (!loaded) {
    return (
      <div className="flex min-h-screen flex-col bg-background">
        <EditorCanvasSkeleton />
      </div>
    );
  }

  if (!project || !activeScreen) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-background text-sm text-muted-foreground">
        Screen not found.
      </div>
    );
  }

  const vpParam = searchParams.get("viewport");
  const viewportMode: "desktop" | "tablet" | "mobile" =
    vpParam === "mobile" || vpParam === "tablet" || vpParam === "desktop"
      ? vpParam
      : typeof window !== "undefined" && window.innerWidth <= 430
        ? "mobile"
        : typeof window !== "undefined" && window.innerWidth <= 900
          ? "tablet"
          : "desktop";

  return (
    <main className="relative flex h-screen w-full flex-col overflow-hidden bg-background">
      <WidgetPreview
        project={project}
        owner={activeScreen as UiElement}
        mode="preview"
        viewport={viewportMode}
        frameless
        colorMode={activeScreen.colorMode ?? "light"}
        onSelectRoot={noop}
        onSelectParent={noop}
        onDuplicate={noop}
        onRemove={noop}
        onNudge={noop}
        editingTextId={null}
        onStartEditingText={noop}
        onChangeText={noop}
        onFinishEditingText={noop}
        onInsertAt={noop}
        onPlace={noop}
        previewState={protoState}
        previewTick={protoTick}
        onPreviewInputChange={handleInputChange}
        onPreviewNavigate={handleNavigate}
        onPreviewRunAction={(actionId, blockHandlers, inputs) => void runAction(actionId, blockHandlers, inputs)}
      />
      {toast && (
        <div
          role="status"
          className={
            toast.kind === "error"
              ? "fixed right-4 bottom-4 z-50 max-w-sm rounded-lg border border-destructive/40 bg-destructive/10 px-4 py-2.5 text-xs font-medium text-destructive shadow-md"
              : "fixed right-4 bottom-4 z-50 max-w-sm rounded-lg border border-border bg-card px-4 py-2.5 text-xs font-medium text-foreground shadow-md"
          }
        >
          {toast.text}
        </div>
      )}
    </main>
  );
}
