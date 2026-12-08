import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { ArrowLeft, ChevronRight, Crosshair, ExternalLink, Eye, Loader2, Monitor, Pencil, Play, RotateCcw, Smartphone, Square, Tablet, Type } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { executeCrypto } from "@/adapters/crypto-executor";
import { executeEntityAction } from "@/adapters/entity-action-executor";
import { executeQuery } from "@/adapters/query-executor";
import { designSystemOf, withDesignSystem } from "@/domain/design-system";
import type { ClientActionElement, Parameter, ScreenElement, UiElement, VariableElement } from "@/domain/model";
import type { Project } from "@/domain/project";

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
    // Ignore storage quota/privacy errors in preview.
  }
}
import { defaultOf, runFlow, startingValue } from "@/domain/run";
import { structuresFor } from "@/domain/service-imports";
import { VIEWPORTS } from "@/domain/ui-styles";
import { WIDGET_DEFS, classesOf, findWidget, patchWidget, widgetPath } from "@/domain/widgets";
import { tailwindTheme } from "@/lib/tailwind-theme";
import { extractElementTarget } from "@/domain/ui-annotations";
import { useAnnotationStore } from "@/store/annotation-store";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { startRun, stopRun } from "../../debug";
import { EditableTitle } from "../EditableTitle";
import { BlockInserter } from "./BlockInserter";
import { PreviewAnnotator } from "./PreviewAnnotator";
import { WidgetPreview } from "./WidgetPreview";
import { useWidgetActions } from "./use-widget-actions";

/**
 * A screen or a block: in Edit mode, a WYSIWYG canvas with floating Figma/WordPress controls and a bottom
 * breadcrumb + live Tailwind bar; in Preview mode, an interactive prototype wired to live backend services.
 */
export function UiEditor({ project: own, element }: { project: Project; element: UiElement }) {
  const projects = useProjectsStore((state) => state.projects);
  // What the screen can use: the project's own UI Components, and those of its Design System.
  const project = useMemo(() => withDesignSystem(own, projects), [own, projects]);
  const running = useStudioStore((state) => state.debugRunning);
  const selectedId = useStudioStore((state) => state.selectedNodeId);
  const select = useStudioStore((state) => state.selectNode);
  const selectElement = useStudioStore((state) => state.select);
  const viewport = useStudioStore((state) => state.viewport);
  const setViewport = useStudioStore((state) => state.setViewport);
  const setTreePanel = useStudioStore((state) => state.setTreePanel);
  const updateElement = useProjectsStore((state) => state.updateElement);
  const actions = useWidgetActions(project, element);
  const annotateMode = useAnnotationStore((s) => s.annotateMode);
  const setAnnotateMode = useAnnotationStore((s) => s.setAnnotateMode);
  const setPendingTarget = useAnnotationStore((s) => s.setPendingTarget);
  const setPreviewContext = useAnnotationStore((s) => s.setPreviewContext);
  const annotations = useAnnotationStore((s) => s.annotations);

  const [mode, setMode] = useState<"edit" | "preview">("edit");
  // A Frontend project is previewed as the real app, which 1-Click Publish builds and starts; Studio has no preview of its own for it.
  const runsAsApp = project.kind === "frontend";
  const [inserterOpen, setInserterOpen] = useState(false);
  const [insertionPoint, setInsertionPoint] = useState<{ parentId: string | null; index: number }>({ parentId: null, index: element.widgets.length });
  const [editingTextId, setEditingTextId] = useState<string | null>(null);

  // Interactive Prototype State (used in Preview Mode)
  const [protoScreenId, setProtoScreenId] = useState<string>(element.id);
  const [protoHistory, setProtoHistory] = useState<string[]>([]);
  const [protoRunning, setProtoRunning] = useState(false);
  const [protoNotice, setProtoNotice] = useState<{ kind: string; text: string } | null>(null);
  const [protoTick, setProtoTick] = useState(0);
  const [protoState, setProtoState] = useState<Map<string, unknown>>(() => new Map());
  const protoStateRef = useRef<Map<string, unknown>>(new Map());
  const protoSeqRef = useRef(0);
  const canvasRef = useRef<HTMLDivElement>(null);
  const [hoverRect, setHoverRect] = useState<{ x: number; y: number; width: number; height: number } | null>(null);

  const activePreviewOwner = useMemo<UiElement>(() => {
    if (mode !== "preview") return element;
    const found = project.elements.find(
      (entry): entry is UiElement => (entry.kind === "screen" || entry.kind === "block") && entry.id === protoScreenId,
    );
    return found ?? element;
  }, [element, mode, project.elements, protoScreenId]);

  const hydratePrototypeGlobals = useCallback(() => {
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
    setProtoState(new Map(next));
    setProtoTick((t) => t + 1);
  }, [project, projects]);

  const persistPrototypeGlobals = useCallback(() => {
    for (const el of project.elements) {
      if (el.kind === "clientVariable" || el.kind === "sessionVariable") {
        const variable = el as VariableElement;
        writeProtoVar(project.id, variable.kind as "clientVariable" | "sessionVariable", variable.id, protoStateRef.current.get(variable.id));
      }
    }
  }, [project]);

  const runPrototypeAction = useCallback(
    async (actionId: string | undefined, blockHandlers?: Record<string, string>) => {
      const exec = async (targetId: string | undefined, handlers?: Record<string, string>, currentScreenId = protoScreenId): Promise<void> => {
        if (!targetId) return;
        const action = project.elements.find((entry): entry is ClientActionElement => entry.kind === "clientAction" && entry.id === targetId);
        if (!action) return;
        const runSeq = ++protoSeqRef.current;
        setProtoRunning(true);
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
              setProtoNotice({ kind, text });
            },
            onTriggerEvent: (eventId) => {
              triggeredEventId = eventId;
            },
          });
          persistPrototypeGlobals();
          if (protoSeqRef.current === runSeq) {
            setProtoState(new Map(protoStateRef.current));
            setProtoTick((t) => t + 1);
          }
          if (triggeredEventId && handlers?.[triggeredEventId]) {
            await exec(handlers[triggeredEventId], undefined, currentScreenId);
            return;
          }
          if (pendingNavigate) {
            const target: { screenId: string; inputs: Record<string, unknown> } = pendingNavigate;
            const targetScreen = project.elements.find(
              (entry): entry is ScreenElement => entry.kind === "screen" && entry.id === target.screenId,
            );
            if (targetScreen) {
              for (const input of targetScreen.inputs) {
                if (input.name in target.inputs) {
                  protoStateRef.current.set(input.id, target.inputs[input.name]);
                }
              }
              setProtoHistory((prev) => [...prev, currentScreenId]);
              setProtoScreenId(targetScreen.id);
              setProtoNotice(null);
              setProtoState(new Map(protoStateRef.current));
              setProtoTick((t) => t + 1);
              const readyActionId = targetScreen.handlers?.onReady ?? targetScreen.handlers?.onInitialize;
              if (readyActionId) {
                await exec(readyActionId, undefined, targetScreen.id);
              }
            }
          }
        } catch (error) {
          const message = error instanceof Error ? error.message : String(error);
          setProtoNotice({ kind: "error", text: message });
        } finally {
          if (protoSeqRef.current === runSeq) {
            setProtoRunning(false);
          }
        }
      };
      await exec(actionId, blockHandlers);
    },
    [persistPrototypeGlobals, project, projects, protoScreenId],
  );

  const startPrototype = useCallback(
    (startOwner: UiElement) => {
      setProtoScreenId(startOwner.id);
      setProtoHistory([]);
      setProtoNotice(null);
      hydratePrototypeGlobals();
      const startActionId = startOwner.handlers?.onReady ?? startOwner.handlers?.onInitialize;
      if (startOwner.kind === "screen" && startActionId) {
        void runPrototypeAction(startActionId);
      }
    },
    [hydratePrototypeGlobals, runPrototypeAction],
  );

  const navigatePrototype = useCallback(
    (screenId: string, inputs: Record<string, unknown> = {}) => {
      const targetScreen = project.elements.find(
        (entry): entry is ScreenElement => entry.kind === "screen" && entry.id === screenId,
      );
      if (!targetScreen) return;
      for (const input of targetScreen.inputs) {
        if (input.name in inputs) {
          protoStateRef.current.set(input.id, inputs[input.name]);
        }
      }
      setProtoHistory((prev) => [...prev, protoScreenId]);
      setProtoScreenId(targetScreen.id);
      setProtoNotice(null);
      setProtoTick((t) => t + 1);
      const readyActionId = targetScreen.handlers?.onReady ?? targetScreen.handlers?.onInitialize;
      if (readyActionId) {
        void runPrototypeAction(readyActionId);
      }
    },
    [project.elements, protoScreenId, runPrototypeAction],
  );

  const goBackPrototype = useCallback(() => {
    setProtoHistory((prev) => {
      if (prev.length === 0) return prev;
      const previousId = prev[prev.length - 1];
      setProtoScreenId(previousId);
      setProtoNotice(null);
      const prevScreen = project.elements.find((entry): entry is ScreenElement => entry.kind === "screen" && entry.id === previousId);
      const prevReadyId = prevScreen?.handlers?.onReady ?? prevScreen?.handlers?.onInitialize;
      if (prevReadyId) void runPrototypeAction(prevReadyId);
      return prev.slice(0, -1);
    });
  }, [project.elements, runPrototypeAction]);

  const handlePrototypeInputChange = useCallback(
    (variableExpr: string, rawValue: string, inputType?: string) => {
      const expr = variableExpr.trim();
      if (!expr) return;
      const dot = expr.indexOf(".");
      const rootName = dot === -1 ? expr : expr.slice(0, dot);
      const fieldPath = dot === -1 ? "" : expr.slice(dot + 1);
      const owner = activePreviewOwner;
      const targetVar: (Parameter | VariableElement) | undefined = [
        ...owner.inputs,
        ...owner.locals,
        ...project.elements.filter((entry): entry is VariableElement => entry.kind === "clientVariable" || entry.kind === "sessionVariable"),
      ].find((entry) => entry.name === rootName);
      if (!targetVar) return;
      const coerced: unknown = inputType === "number" ? (rawValue === "" ? 0 : Number(rawValue)) : rawValue;
      const structures = structuresFor(project, projects);
      if (!fieldPath) {
        protoStateRef.current.set(targetVar.id, coerced);
      } else {
        const current = protoStateRef.current.has(targetVar.id)
          ? protoStateRef.current.get(targetVar.id)
          : defaultOf(targetVar, structures);
        const base = typeof current === "object" && current !== null && !Array.isArray(current) ? { ...(current as Record<string, unknown>) } : {};
        base[fieldPath] = coerced;
        protoStateRef.current.set(targetVar.id, base);
      }
      persistPrototypeGlobals();
      setProtoState(new Map(protoStateRef.current));
      setProtoTick((t) => t + 1);
    },
    [activePreviewOwner, persistPrototypeGlobals, project, projects],
  );

  const selectedWidget = selectedId ? findWidget(element.widgets, selectedId) : undefined;
  const breadcrumbs = useMemo(
    () => (selectedId ? widgetPath(element.widgets, selectedId) : []),
    [element.widgets, selectedId],
  );
  const selectedClasses = selectedWidget ? classesOf(selectedWidget, project, tailwindTheme) : "";
  const selectedSupportsClasses = selectedWidget ? WIDGET_DEFS[selectedWidget.type].styleSupports.length > 0 : false;
  const defaultClasses = selectedWidget ? WIDGET_DEFS[selectedWidget.type].classes : "";

  const selectWidget = (id: string | null) => {
    select(id);
    if (id) setTreePanel("widgets");
  };

  useEffect(() => {
    if (selectedId && !findWidget(element.widgets, selectedId)) {
      select(null);
    }
  }, [element.widgets, selectedId, select]);

  // Sync active preview screen whenever the user switches screen tabs or double-clicks another screen
  useEffect(() => {
    const raf = requestAnimationFrame(() => {
      setProtoScreenId(element.id);
      setProtoHistory([]);
      setProtoNotice(null);
      if (mode === "preview") {
        hydratePrototypeGlobals();
        const readyId = element.handlers?.onReady ?? element.handlers?.onInitialize;
        if (readyId) void runPrototypeAction(readyId);
      }
    });
    return () => cancelAnimationFrame(raf);
  }, [element.id, element.handlers, hydratePrototypeGlobals, mode, runPrototypeAction]);

  // Auto-dismiss transient prototype feedback toast
  useEffect(() => {
    if (!protoNotice) return;
    const timer = setTimeout(() => setProtoNotice(null), 4000);
    return () => clearTimeout(timer);
  }, [protoNotice]);

  const openInserter = (parentId: string | null, index: number) => {
    setInsertionPoint({ parentId, index });
    setInserterOpen(true);
  };

  const insertBlock = (blockId: string) => actions.addBlock(blockId, insertionPoint.parentId, insertionPoint.index);
  const insertComponent = (componentId: string) => {
    actions.addComponent(componentId, insertionPoint.parentId, insertionPoint.index);
    setTreePanel("widgets");
  };
  const insertPattern = (patternId: string) => {
    actions.addPattern(patternId, insertionPoint.parentId, insertionPoint.index);
    setTreePanel("widgets");
  };
  const selectRoot = () => {
    selectElement(element.id);
    select(null);
  };
  const selectParent = (id: string) => {
    const path = widgetPath(element.widgets, id);
    const parent = path.at(-2);
    if (parent) selectWidget(parent.id);
    else selectRoot();
  };

  const annotationCount = useMemo(
    () => annotations.filter((a) => a.screenId === activePreviewOwner.id).length,
    [annotations, activePreviewOwner.id],
  );

  useEffect(() => {
    setPreviewContext({
      projectId: project.id,
      projectName: project.name,
      projectKind: project.kind === "uiux" ? "uiux" : "frontend",
      screenId: activePreviewOwner.id,
      screenName: activePreviewOwner.name,
      screenRoute: activePreviewOwner.kind === "screen" ? activePreviewOwner.route : `block:${activePreviewOwner.name}`,
    });
    return () => setPreviewContext(null);
  }, [activePreviewOwner, project.id, project.kind, project.name, setPreviewContext]);

  useEffect(() => {
    if (!annotateMode) return;
    const root = canvasRef.current;
    if (!root) return;

    const isElement = (target: EventTarget | null): target is Element =>
      Boolean(target && typeof target === "object" && "nodeType" in target && (target as Node).nodeType === 1);

    const iframe = root.querySelector("iframe");
    const doc = iframe?.contentDocument;

    if (iframe && doc) {
      const prevCursor = doc.body?.style.cursor ?? "";
      if (doc.body) doc.body.style.cursor = "crosshair";

      const isFrameTarget = (target: EventTarget | null): target is Element => {
        if (!isElement(target)) return false;
        if (target === doc.documentElement || target === doc.body) return false;
        return !target.closest("[data-mawam-annotator], [data-mawam-assistant]");
      };

      const onMouseMove = (e: MouseEvent) => {
        if (!isFrameTarget(e.target)) {
          setHoverRect(null);
          return;
        }
        const ir = iframe.getBoundingClientRect();
        const r = e.target.getBoundingClientRect();
        setHoverRect({ x: ir.left + r.left, y: ir.top + r.top, width: r.width, height: r.height });
      };

      const onMouseLeave = () => setHoverRect(null);

      const onMouseDown = (e: MouseEvent) => {
        if (!isFrameTarget(e.target)) return;
        e.preventDefault();
        e.stopPropagation();
      };

      const onClick = (e: MouseEvent) => {
        if (!isFrameTarget(e.target)) return;
        e.preventDefault();
        e.stopPropagation();
        e.stopImmediatePropagation();
        setHoverRect(null);
        const ir = iframe.getBoundingClientRect();
        setPendingTarget(
          extractElementTarget(e.target, ir.left + e.clientX, ir.top + e.clientY, window.innerWidth, window.innerHeight),
        );
      };

      const onSubmit = (e: SubmitEvent) => {
        if (!isFrameTarget(e.target)) return;
        e.preventDefault();
        e.stopPropagation();
      };

      doc.addEventListener("mousemove", onMouseMove, true);
      doc.addEventListener("mouseleave", onMouseLeave, true);
      doc.addEventListener("mousedown", onMouseDown, true);
      doc.addEventListener("click", onClick, true);
      doc.addEventListener("submit", onSubmit, true);
      return () => {
        if (doc.body) doc.body.style.cursor = prevCursor;
        doc.removeEventListener("mousemove", onMouseMove, true);
        doc.removeEventListener("mouseleave", onMouseLeave, true);
        doc.removeEventListener("mousedown", onMouseDown, true);
        doc.removeEventListener("click", onClick, true);
        doc.removeEventListener("submit", onSubmit, true);
        setHoverRect(null);
      };
    }

    const isAnnotateTarget = (target: EventTarget | null): target is Element => {
      if (!isElement(target)) return false;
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
      setPendingTarget(extractElementTarget(e.target, e.clientX, e.clientY, window.innerWidth, window.innerHeight));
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
  }, [annotateMode, activePreviewOwner.id, mode, setPendingTarget]);

  const hasLiveBackend = (own.serviceImports?.length ?? 0) > 0 || Boolean(designSystemOf(own, projects));

  return (
    <div className="relative flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-center gap-2 border-b px-3 py-1.5">
        <EditableTitle projectId={project.id} elementId={element.id} name={element.name} className="text-base" />
        <span className="text-xs text-muted-foreground">
          {mode === "preview"
            ? activePreviewOwner.kind === "screen"
              ? `Screen · ${activePreviewOwner.route}`
              : activePreviewOwner.name
            : element.kind === "screen"
              ? `Screen · ${element.route}`
              : "Block"}
        </span>
        {mode === "preview" && protoRunning && <Loader2 className="size-3.5 animate-spin text-muted-foreground" />}
        <div className="ml-auto flex flex-wrap items-center gap-1">
          <div role="group" className="flex items-center rounded-md border p-0.5" aria-label="Canvas size">
            {VIEWPORTS.map((item) => {
              const Icon = item.id === "desktop" ? Monitor : item.id === "tablet" ? Tablet : Smartphone;
              return (
                <Button
                  key={item.id}
                  type="button"
                  variant={viewport === item.id ? "secondary" : "ghost"}
                  size="icon-xs"
                  title={item.label}
                  aria-label={item.label}
                  aria-pressed={viewport === item.id}
                  onClick={() => setViewport(item.id)}
                >
                  <Icon className="size-3.5" />
                </Button>
              );
            })}
          </div>
          {selectedWidget?.type === "text" && mode === "edit" && editingTextId !== selectedWidget.id && (
            <Button type="button" variant="ghost" size="xs" onClick={() => setEditingTextId(selectedWidget.id)}>
              <Type className="size-3.5" /> Edit text
            </Button>
          )}
          {!runsAsApp && (
            <>
              <Button type="button" variant={mode === "edit" ? "secondary" : "ghost"} size="xs" aria-pressed={mode === "edit"} onClick={() => setMode("edit")}>
                <Pencil className="size-3.5" /> Edit
              </Button>
              <Button
                type="button"
                variant={mode === "preview" ? "secondary" : "ghost"}
                size="xs"
                aria-pressed={mode === "preview"}
                title={hasLiveBackend ? "Interactive Preview (Live Backend)" : "Interactive Preview"}
                onClick={() => {
                  setEditingTextId(null);
                  setInserterOpen(false);
                  setMode("preview");
                  startPrototype(element);
                }}
              >
                <Eye className="size-3.5" /> Preview
              </Button>
            </>
          )}
          {mode === "preview" && (
            <>
              {protoHistory.length > 0 && (
                <Button type="button" variant="ghost" size="xs" title="Back to previous screen" onClick={goBackPrototype}>
                  <ArrowLeft className="size-3.5" />
                </Button>
              )}
              <Button
                type="button"
                variant="outline"
                size="xs"
                title="Open pure full-UI preview in a new tab"
                onClick={() => window.open(`/projects/${project.id}/preview?screen=${activePreviewOwner.id}`, "_blank", "noopener,noreferrer")}
              >
                <ExternalLink className="size-3.5" /> Full UI
              </Button>
            </>
          )}
          {project.kind !== "uiux" && !runsAsApp && (
            <Button type="button" variant="outline" size="xs" onClick={() => (running ? stopRun() : void startRun(project, element))}>
              {running ? <Square className="size-3.5" /> : <Play className="size-3.5" />} {running ? "Stop" : "Run"}
            </Button>
          )}
          <Button
            type="button"
            variant={annotateMode ? "default" : "outline"}
            size="xs"
            aria-pressed={annotateMode}
            title={annotateMode ? "Exit Annotate mode (Esc)" : "Annotate UI elements"}
            className={annotateMode ? "bg-blue-600 text-white hover:bg-blue-700" : undefined}
            onClick={() => {
              const next = !annotateMode;
              setAnnotateMode(next);
              if (next) {
                setEditingTextId(null);
                setInserterOpen(false);
              }
            }}
          >
            <Crosshair className="size-3.5" />
            <span>{annotateMode ? "Annotating" : "Annotate"}</span>
            {annotationCount > 0 && (
              <span className="ml-0.5 rounded-full bg-background/20 px-1 text-[10px] font-semibold">
                {annotationCount}
              </span>
            )}
          </Button>
        </div>
      </div>

      <div ref={canvasRef} className={annotateMode ? "relative flex min-h-0 flex-1 flex-col cursor-crosshair" : "flex min-h-0 flex-1 flex-col"}>
        <WidgetPreview
          project={project}
          owner={activePreviewOwner}
          mode={mode}
          viewport={viewport}
          onSelectRoot={selectRoot}
          onSelectParent={selectParent}
          onDuplicate={actions.duplicate}
          onRemove={actions.remove}
          onNudge={actions.nudge}
          editingTextId={editingTextId}
          onStartEditingText={(id) => {
            selectWidget(id);
            setEditingTextId(id);
          }}
          onChangeText={(id, text) => updateElement<UiElement>(project.id, element.id, (current) => patchWidget(current, id, { props: { text } }))}
          onFinishEditingText={() => setEditingTextId(null)}
          onInsertAt={openInserter}
          onPlace={(data, parentId, index) => {
            actions.place(data, parentId, index);
            setTreePanel("widgets");
          }}
          previewState={protoState}
          previewTick={protoTick}
          onPreviewInputChange={handlePrototypeInputChange}
          onPreviewNavigate={navigatePrototype}
          onPreviewRunAction={(actionId, blockHandlers) => void runPrototypeAction(actionId, blockHandlers)}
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
      </div>

      {mode === "edit" && (
        <div className="flex flex-wrap items-center gap-2 border-t bg-background px-3 py-1.5 text-xs">
          <nav aria-label="Widget breadcrumb" className="flex flex-wrap items-center gap-0.5 text-muted-foreground">
            <button
              type="button"
              onClick={selectRoot}
              className={breadcrumbs.length === 0 ? "rounded px-1.5 py-0.5 font-medium text-foreground" : "rounded px-1.5 py-0.5 hover:bg-muted hover:text-foreground"}
            >
              {element.name}
            </button>
            {breadcrumbs.map((crumb, index) => (
              <span key={crumb.id} className="inline-flex items-center gap-0.5">
                <ChevronRight className="size-3 text-muted-foreground/60" />
                <button
                  type="button"
                  onClick={() => selectWidget(crumb.id)}
                  className={index === breadcrumbs.length - 1 ? "rounded px-1.5 py-0.5 font-medium text-blue-600 bg-blue-500/10" : "rounded px-1.5 py-0.5 hover:bg-muted hover:text-foreground"}
                >
                  {crumb.name}
                </button>
              </span>
            ))}
          </nav>
          {selectedWidget && selectedSupportsClasses && (
            <div className="ml-auto flex flex-1 min-w-[260px] max-w-2xl items-center gap-1.5">
              <span className="shrink-0 font-mono text-[11px] text-muted-foreground">className</span>
              <Input
                aria-label="Live Tailwind classes"
                spellCheck={false}
                value={selectedClasses}
                placeholder="Add Tailwind utility classes..."
                onChange={(event) =>
                  updateElement<UiElement>(project.id, element.id, (current) =>
                    patchWidget(current, selectedWidget.id, { classes: event.target.value }),
                  )
                }
                className="h-7 flex-1 font-mono text-xs"
              />
              {selectedClasses !== defaultClasses && (
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-xs"
                  title="Reset classes to widget default"
                  aria-label="Reset Tailwind classes"
                  onClick={() =>
                    updateElement<UiElement>(project.id, element.id, (current) =>
                      patchWidget(current, selectedWidget.id, { classes: defaultClasses }),
                    )
                  }
                >
                  <RotateCcw className="size-3.5" />
                </Button>
              )}
            </div>
          )}
        </div>
      )}
      <BlockInserter
        open={inserterOpen}
        project={project}
        owner={element}
        onOpenChange={setInserterOpen}
        onInsertBlock={insertBlock}
        onInsertComponent={insertComponent}
        onInsertPattern={insertPattern}
      />
      {mode === "preview" && protoNotice && (
        <div
          role="status"
          className={
            protoNotice.kind === "error"
              ? "fixed right-4 bottom-4 z-50 max-w-sm rounded-lg border border-red-200 bg-red-50 px-4 py-2.5 text-xs font-medium text-red-800 shadow-md"
              : "fixed right-4 bottom-4 z-50 max-w-sm rounded-lg border border-zinc-200 bg-white px-4 py-2.5 text-xs font-medium text-zinc-900 shadow-md"
          }
        >
          {protoNotice.text}
        </div>
      )}
    </div>
  );
}
