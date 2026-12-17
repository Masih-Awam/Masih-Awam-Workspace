import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type PointerEvent as ReactPointerEvent } from "react";
import { useLocation } from "react-router-dom";
import {
  GripVertical,
  Maximize2,
  MessageSquarePlus,
  Minimize2,
  X } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  activeProjectIdFromPath,
  routeBinding,
  SpecPhase } from "@/domain/assistant";
import { cn } from "@/lib/utils";
import { clampFloatingPosition } from "@/domain/ui-annotations";
import { kindLabel,  type ProjectKind } from "@/domain/project";
import {  useAnnotationStore } from "@/store/annotation-store";
import { useAssistantStore } from "@/store/assistant-store";
import { useProjectsStore } from "@/store/projects-store";

import { AssistantLogoMark, ConnectPrompt } from "./AssistantMessageParts";
import { Chat } from "./AssistantChatPanel";
import { AnnotateStrip, PanelMenu, SpecBar, SpecView } from "./AssistantSpecPanel";

export function AssistantLauncher() {
  const location = useLocation();
  const status = useAssistantStore((s) => s.status);
  const loadStatus = useAssistantStore((s) => s.loadStatus);
  const loadConversations = useAssistantStore((s) => s.loadConversations);
  const startNew = useAssistantStore((s) => s.startNew);
  const mode = useAssistantStore((s) => s.mode);
  const project = useAssistantStore((s) => s.project);
  const syncRouteProject = useAssistantStore((s) => s.syncRouteProject);
  const spec = useAssistantStore((s) => s.spec);
  const open = useAssistantStore((s) => s.panelOpen);
  const setOpen = useAssistantStore((s) => s.setPanelOpen);
  const projects = useProjectsStore((s) => s.projects);
  const projectsStatus = useProjectsStore((s) => s.status);
  const loadProjects = useProjectsStore((s) => s.load);
  const annotateMode = useAnnotationStore((s) => s.annotateMode);
  const annotationCount = useAnnotationStore((s) => s.annotations.length);

  const [showSpec, setShowSpec] = useState(false);
  const [specTab, setSpecTab] = useState<SpecPhase | null>(null);
  const [expanded, setExpanded] = useState(false);
  const [focusSignal, setFocusSignal] = useState(0);
  const [pillPosition, setPillPosition] = useState<{ x: number; y: number } | null>(null);
  const [panelPosition, setPanelPosition] = useState<{ x: number; y: number } | null>(null);
  const floatingRef = useRef<HTMLElement | null>(null);
  const dragRef = useRef({
    active: false,
    moved: false,
    kind: "pill" as "pill" | "panel",
    startX: 0,
    startY: 0,
    originX: 0,
    originY: 0,
    boxW: 0,
    boxH: 0,
  });

  useEffect(() => {
    void loadStatus();
  }, [loadStatus]);

  useEffect(() => {
    if (status?.connected) void loadConversations();
  }, [status?.connected, loadConversations]);

  const routeProjectId = activeProjectIdFromPath(location.pathname);

  useEffect(() => {
    if (status?.connected && (open || Boolean(routeProjectId))) void loadProjects();
  }, [open, routeProjectId, status?.connected, loadProjects]);

  useEffect(() => {
    if (!pillPosition && !panelPosition) return;
    const onResize = () => {
      const vw = window.innerWidth;
      const vh = window.innerHeight;
      setPillPosition((prev) =>
        prev ? clampFloatingPosition(prev, { width: 44, height: 44 }, { width: vw, height: vh }) : prev,
      );
      const panelW = Math.min(expanded ? 720 : 480, vw - 32);
      const panelH = Math.min(expanded ? 760 : 640, vh * (expanded ? 0.88 : 0.82));
      setPanelPosition((prev) =>
        prev ? clampFloatingPosition(prev, { width: panelW, height: panelH }, { width: vw, height: vh }) : prev,
      );
    };
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, [pillPosition, panelPosition, expanded]);

  const startDrag = useCallback(
    (e: ReactPointerEvent<HTMLElement>, kind: "pill" | "panel", allowInteractiveChild = false) => {
      if (e.button !== 0) return;
      if (
        !allowInteractiveChild &&
        (e.target as HTMLElement | null)?.closest("button, a, input, textarea, [role='menuitem']")
      ) {
        return;
      }
      const container = floatingRef.current;
      if (!container) return;
      const rect = container.getBoundingClientRect();
      e.currentTarget.setPointerCapture(e.pointerId);
      dragRef.current = {
        active: true,
        moved: false,
        kind,
        startX: e.clientX,
        startY: e.clientY,
        originX: rect.left,
        originY: rect.top,
        boxW: rect.width,
        boxH: rect.height,
      };
    },
    [],
  );

  const moveDrag = useCallback((e: ReactPointerEvent<HTMLElement>) => {
    const drag = dragRef.current;
    if (!drag.active) return;
    const dx = e.clientX - drag.startX;
    const dy = e.clientY - drag.startY;
    if (!drag.moved) {
      if (Math.hypot(dx, dy) <= 5) return;
      drag.moved = true;
    }
    const next = clampFloatingPosition(
      { x: drag.originX + dx, y: drag.originY + dy },
      { width: drag.boxW, height: drag.boxH },
      { width: window.innerWidth, height: window.innerHeight },
    );
    if (drag.kind === "pill") setPillPosition(next);
    else setPanelPosition(next);
  }, []);

  const endDrag = useCallback((e: ReactPointerEvent<HTMLElement>) => {
    if (!dragRef.current.active) return;
    try {
      e.currentTarget.releasePointerCapture(e.pointerId);
    } catch {
      // Ignore if pointer capture was already released.
    }
    dragRef.current.active = false;
  }, []);

  // In Studio the assistant follows the open project. Outside Studio it keeps the project the person chose from the
  // list, and drops it when they leave Studio or the project is gone.
  const wasInStudio = useRef(false);
  useEffect(() => {
    const decision = routeBinding({
      routeProjectId,
      wasInStudio: wasInStudio.current,
      projects,
      projectsReady: projectsStatus === "ready",
      current: useAssistantStore.getState().project,
    });
    wasInStudio.current = routeProjectId !== null;
    if (decision.action === "bind") syncRouteProject(decision.project);
    else if (decision.action === "clear") syncRouteProject(null);
  }, [routeProjectId, projects, projectsStatus, syncRouteProject]);

  // Keep the floating assistant launcher visible even before Nexus URL is configured.

  if (!open) {
    const pillStyle = pillPosition ? { left: `${pillPosition.x}px`, top: `${pillPosition.y}px` } : undefined;
    const pillAnchor = pillPosition ? "" : "right-4 bottom-4";
    return (
      <button
        ref={(el) => {
          floatingRef.current = el;
        }}
        type="button"
        data-mawam-assistant="true"
        style={{ ...pillStyle, touchAction: "none" }}
        onPointerDown={(e) => startDrag(e, "pill", true)}
        onPointerMove={moveDrag}
        onPointerUp={endDrag}
        onPointerCancel={endDrag}
        onClick={() => {
          if (dragRef.current.moved) {
            dragRef.current.moved = false;
            return;
          }
          if (panelPosition === null && pillPosition !== null) {
            const panelW = Math.min(expanded ? 720 : 480, window.innerWidth - 32);
            const panelH = Math.min(expanded ? 760 : 640, window.innerHeight * (expanded ? 0.88 : 0.82));
            setPanelPosition(
              clampFloatingPosition(
                { x: pillPosition.x + 44 - panelW, y: pillPosition.y + 44 - panelH },
                { width: panelW, height: panelH },
                { width: window.innerWidth, height: window.innerHeight },
              ),
            );
          }
          setOpen(true);
        }}
        className={cn(
          "fixed z-40 flex size-11 cursor-grab items-center justify-center rounded-full border border-ring/40 bg-[#064e3b] text-[#ddfcc5] shadow-lg ring-1 ring-black/10 transition-transform select-none hover:scale-105 hover:border-ring active:cursor-grabbing dark:border-mint/35 dark:bg-[#080d0b] dark:text-mint",
          annotateMode && "ring-2 ring-ring ring-offset-2",
          pillAnchor,
        )}
        aria-label="Open Masih Awam Assistant"
        title="Masih Awam Assistant (drag to move)"
      >
        <AssistantLogoMark className="size-6" />
        {annotationCount > 0 && (
          <span className="absolute -top-1 -right-1 flex min-w-4 items-center justify-center rounded-full bg-primary px-1 text-[10px] leading-4 font-bold text-primary-foreground shadow">
            {annotationCount}
          </span>
        )}
      </button>
    );
  }

  const plannerActive = mode === "planner" || spec !== null;
  const panelStyle = panelPosition ? { left: `${panelPosition.x}px`, top: `${panelPosition.y}px` } : undefined;
  const panelAnchor = panelPosition ? "" : "right-4 bottom-4";

  return (
    <section
      ref={(el) => {
        floatingRef.current = el;
      }}
      data-mawam-assistant="true"
      aria-label="Masih Awam assistant"
      style={panelStyle}
      className={cn(
        "fixed z-40 flex flex-col overflow-hidden rounded-2xl border border-border bg-card shadow-2xl transition-[width,height] duration-150 dark:shadow-[inset_0_1px_0_rgba(255,255,255,0.06),0_24px_80px_rgba(0,0,0,0.75)]",
        expanded
          ? "h-[min(760px,88vh)] w-[min(720px,calc(100vw-2rem))]"
          : "h-[min(640px,82vh)] w-[min(480px,calc(100vw-2rem))]",
        panelAnchor,
      )}
    >
      <header
        style={{ touchAction: "none" }}
        onPointerDown={(e) => startDrag(e, "panel", false)}
        onPointerMove={moveDrag}
        onPointerUp={endDrag}
        onPointerCancel={endDrag}
        className="flex cursor-grab items-center gap-1.5 border-b border-border bg-surface-2/60 px-3 py-2 select-none active:cursor-grabbing"
      >
        <GripVertical className="size-4 shrink-0 text-muted-foreground/70" aria-hidden="true" />
        <span className="grid min-w-0 flex-1">
          <span className="text-sm font-semibold">Assistant</span>
          {status?.configured && status.connected && (
            <span className="truncate text-xs text-muted-foreground">
              {project ? `${mode === "planner" ? "Plan" : "Chat"} · ${project.name}` : "No project"}
              {project?.kind ? ` (${kindLabel(project.kind as ProjectKind)})` : ""}
            </span>
          )}
        </span>
        {status?.configured && status.connected && (
          <>
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label="New chat"
              disabled={!project}
              onClick={() => {
                setShowSpec(false);
                startNew();
              }}
            >
              <MessageSquarePlus className="size-4" />
            </Button>
            <PanelMenu
              onOpenConversation={() => {
                setShowSpec(false);
              }}
            />
          </>
        )}
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label={expanded ? "Restore panel size" : "Expand panel"}
          title={expanded ? "Restore compact size" : "Expand panel for easier reading"}
          onClick={() => {
            const nextExpanded = !expanded;
            setExpanded(nextExpanded);
            if (panelPosition) {
              const panelW = Math.min(nextExpanded ? 720 : 480, window.innerWidth - 32);
              const panelH = Math.min(nextExpanded ? 760 : 640, window.innerHeight * (nextExpanded ? 0.88 : 0.82));
              setPanelPosition(
                clampFloatingPosition(panelPosition, { width: panelW, height: panelH }, { width: window.innerWidth, height: window.innerHeight }),
              );
            }
          }}
        >
          {expanded ? <Minimize2 className="size-4" /> : <Maximize2 className="size-4" />}
        </Button>
        <Button type="button" variant="ghost" size="icon-sm" aria-label="Close the assistant" onClick={() => setOpen(false)}>
          <X className="size-4" />
        </Button>
      </header>
      {!status?.configured || !status.connected ? (
        <ConnectPrompt />
      ) : (
        <>
          <AnnotateStrip onCollapsePanel={() => setOpen(false)} />
          {plannerActive && (
            <SpecBar
              showSpec={showSpec}
              onToggle={() => setShowSpec((v) => !v)}
              onApproveTriggered={() => setShowSpec(false)}
            />
          )}
          {plannerActive && showSpec ? (
            <SpecView
              key={specTab ?? "default"}
              spec={spec}
              title={project?.name ?? "New project"}
              initialPhase={specTab}
              onRequestChanges={() => {
                setShowSpec(false);
                setFocusSignal((n) => n + 1);
              }}
            />
          ) : (
            <Chat
              onOpenSpec={(phase) => {
                setSpecTab(phase);
                setShowSpec(true);
              }}
              focusSignal={focusSignal}
            />
          )}
        </>
      )}
    </section>
  );
}
