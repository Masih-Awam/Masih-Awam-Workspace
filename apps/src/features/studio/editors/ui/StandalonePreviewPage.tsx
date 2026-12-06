import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useParams, useSearchParams } from "react-router-dom";
import { executeCrypto } from "@/adapters/crypto-executor";
import { executeEntityAction } from "@/adapters/entity-action-executor";
import { executeQuery } from "@/adapters/query-executor";
import { withDesignSystem } from "@/domain/design-system";
import type { ClientActionElement, Parameter, ScreenElement, UiElement, VariableElement } from "@/domain/model";
import { defaultOf, runFlow, startingValue } from "@/domain/run";
import { structuresFor } from "@/domain/service-imports";
import { extractElementTarget } from "@/domain/ui-annotations";
import { composeUiuxHtml } from "@/domain/uiux-shell";
import { useAnnotationStore } from "@/store/annotation-store";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { PreviewAnnotator } from "./PreviewAnnotator";
import { UiuxPreviewFrame } from "./UiuxPreviewFrame";
import { resolveUiuxScreenByHref } from "./uiux-navigation";
import { WidgetPreview } from "./WidgetPreview";

function readProtoVar(projectId: string, kind: "clientVariable" | "sessionVariable", varId: string): unknown {
  try {
    const store = kind === "sessionVariable" ? window.sessionStorage : window.localStorage;
    const raw = store.getItem(`mawam:proto:${projectId}:${varId}`);
    return raw ? JSON.parse(raw) : undefined;
  } catch {
    return undefined;
  }
}

function writeProtoVar(projectId: string, kind: "clientVariable" | "sessionVariable", varId: string, value: unknown): void {
  try {
    const store = kind === "sessionVariable" ? window.sessionStorage : window.localStorage;
    if (value === undefined) store.removeItem(`mawam:proto:${projectId}:${varId}`);
    else store.setItem(`mawam:proto:${projectId}:${varId}`, JSON.stringify(value));
  } catch {
    // Ignore storage quota/privacy errors in standalone preview.
  }
}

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
  const annotateMode = useAnnotationStore((s) => s.annotateMode);
  const setPendingTarget = useAnnotationStore((s) => s.setPendingTarget);
  const setPreviewContext = useAnnotationStore((s) => s.setPreviewContext);
  const [hoverRect, setHoverRect] = useState<{ x: number; y: number; width: number; height: number } | null>(null);
  const frontendRootRef = useRef<HTMLElement>(null);

  useEffect(() => {
    if (!project || !activeScreen) {
      setPreviewContext(null);
      return;
    }
    setPreviewContext({
      projectId: project.id,
      projectName: project.name,
      projectKind: project.kind === "uiux" ? "uiux" : "frontend",
      screenId: activeScreen.id,
      screenName: activeScreen.name,
      screenRoute: activeScreen.route || "/",
    });
    return () => setPreviewContext(null);
  }, [activeScreen, project, setPreviewContext]);
  const protoStateRef = useRef<Map<string, unknown>>(new Map());
  const hydratedProjectRef = useRef<string | null>(null);
  const lastReadyScreenRef = useRef<string | null>(null);

  const persistGlobals = useCallback(() => {
    if (!project) return;
    for (const el of project.elements) {
      if (el.kind === "clientVariable" || el.kind === "sessionVariable") {
        const variable = el as VariableElement;
        writeProtoVar(project.id, variable.kind as "clientVariable" | "sessionVariable", variable.id, protoStateRef.current.get(variable.id));
      }
    }
  }, [project]);

  const runAction = useCallback(
    async (actionId: string | undefined, blockHandlers?: Record<string, string>) => {
      if (!project || !actionId) return;
      const exec = async (targetId: string | undefined, handlers?: Record<string, string>): Promise<void> => {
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
      await exec(actionId, blockHandlers);
    },
    [persistGlobals, project, projects, setSearchParams],
  );

  // Hydrate browser variables once per project
  useEffect(() => {
    if (!project || hydratedProjectRef.current === project.id) return;
    hydratedProjectRef.current = project.id;
    const structures = structuresFor(project, projects);
    const next = new Map<string, unknown>();
    for (const el of project.elements) {
      if (el.kind === "clientVariable" || el.kind === "sessionVariable") {
        const variable = el as VariableElement;
        const stored = readProtoVar(project.id, variable.kind as "clientVariable" | "sessionVariable", variable.id);
        next.set(variable.id, stored !== undefined ? stored : startingValue(variable, structures));
      }
    }
    protoStateRef.current = next;
    const raf = requestAnimationFrame(() => {
      setProtoState(new Map(next));
      setProtoTick((t) => t + 1);
    });
    return () => cancelAnimationFrame(raf);
  }, [project, projects]);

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
      const coerced: unknown = inputType === "number" ? (rawValue === "" ? 0 : Number(rawValue)) : rawValue;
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

  // Capture-phase DOM inspection for Frontend projects when Annotate mode is active.
  useEffect(() => {
    if (!annotateMode || !project || project.kind === "uiux") return;
    const root = frontendRootRef.current;
    if (!root) return;

    const isAnnotateTarget = (target: EventTarget | null): target is Element => {
      if (!(target instanceof Element)) return false;
      if (!root.contains(target)) return false;
      return !target.closest("[data-mawam-annotator], [data-mawam-assistant]");
    };

    const onMouseMove = (e: MouseEvent) => {
      if (!isAnnotateTarget(e.target) || e.target === root) {
        setHoverRect(null);
        return;
      }
      const r = e.target.getBoundingClientRect();
      setHoverRect({ x: r.left, y: r.top, width: r.width, height: r.height });
    };

    const onMouseDown = (e: MouseEvent) => {
      if (!isAnnotateTarget(e.target)) return;
      e.preventDefault();
      e.stopPropagation();
    };

    const onClick = (e: MouseEvent) => {
      if (!isAnnotateTarget(e.target)) return;
      e.preventDefault();
      e.stopPropagation();
      e.stopImmediatePropagation();
      setHoverRect(null);
      setPendingTarget(
        extractElementTarget(e.target, e.clientX, e.clientY, window.innerWidth, window.innerHeight),
      );
    };

    const onSubmit = (e: SubmitEvent) => {
      if (!isAnnotateTarget(e.target)) return;
      e.preventDefault();
      e.stopPropagation();
    };

    root.addEventListener("mousemove", onMouseMove, true);
    root.addEventListener("mousedown", onMouseDown, true);
    root.addEventListener("click", onClick, true);
    root.addEventListener("submit", onSubmit, true);
    return () => {
      root.removeEventListener("mousemove", onMouseMove, true);
      root.removeEventListener("mousedown", onMouseDown, true);
      root.removeEventListener("click", onClick, true);
      root.removeEventListener("submit", onSubmit, true);
      setHoverRect(null);
    };
  }, [annotateMode, project, setPendingTarget]);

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

  if (!loaded || !project || !activeScreen) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-background text-sm text-muted-foreground">
        {!loaded ? "Loading preview..." : "Screen not found."}
      </div>
    );
  }

  if (project.kind === "uiux" && activeScreen.html?.trim()) {
    return (
      <main className="relative h-dvh w-full overflow-hidden bg-white">
        <UiuxPreviewFrame
          html={composeUiuxHtml(activeScreen, project.uiuxShell)}
          title={activeScreen.name}
          className="h-dvh w-full border-0"
          annotateMode={annotateMode}
          onAnnotatePick={(target) => setPendingTarget(target)}
          onNavigateHref={(href) => {
            const target = resolveUiuxScreenByHref(project, href);
            if (target) setSearchParams({ screen: target.id });
          }}
        />
        <PreviewAnnotator />
      </main>
    );
  }

  return (
    <main
      ref={frontendRootRef}
      className={annotateMode ? "relative min-h-screen w-full cursor-crosshair bg-background" : "relative min-h-screen w-full bg-background"}
    >
      <WidgetPreview
        project={project}
        owner={activeScreen as UiElement}
        mode="preview"
        viewport="desktop"
        frameless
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
        onPreviewRunAction={(actionId, blockHandlers) => void runAction(actionId, blockHandlers)}
      />
      {annotateMode && hoverRect && (
        <div
          data-mawam-annotator="true"
          style={{
            left: `${hoverRect.x}px`,
            top: `${hoverRect.y}px`,
            width: `${hoverRect.width}px`,
            height: `${hoverRect.height}px`,
          }}
          className="pointer-events-none fixed z-30 rounded border-2 border-blue-600 bg-blue-600/10 transition-all duration-75"
        />
      )}
      <PreviewAnnotator />
      {toast && (
        <div
          role="status"
          className={
            toast.kind === "error"
              ? "fixed right-4 bottom-4 z-50 max-w-sm rounded-lg border border-red-200 bg-red-50 px-4 py-2.5 text-xs font-medium text-red-800 shadow-md"
              : "fixed right-4 bottom-4 z-50 max-w-sm rounded-lg border border-zinc-200 bg-white px-4 py-2.5 text-xs font-medium text-zinc-900 shadow-md"
          }
        >
          {toast.text}
        </div>
      )}
    </main>
  );
}
