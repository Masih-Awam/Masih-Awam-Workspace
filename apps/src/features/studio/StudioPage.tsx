import { useEffect, useMemo, useRef, useState } from "react";
import { AlertCircle, ArrowLeft, Database, Loader2, RotateCw } from "lucide-react";
import { usePanelRef } from "react-resizable-panels";
import { Link, Navigate, useParams } from "react-router-dom";
import { Button } from "@/components/ui/button";
import { ResizableHandle, ResizablePanel, ResizablePanelGroup } from "@/components/ui/resizable";
import { TooltipProvider } from "@/components/ui/tooltip";
import { connectionSummary } from "@/domain/database";
import { simulatePublish } from "@/domain/publish";
import { databaseConnectionKey, databaseSchemaSignature, projectPublishSignature, resolvePublishButtonState } from "@/domain/publish-state";
import { techLabel } from "@/domain/project";
import { syncBackendServiceEnvs } from "@/domain/service-env";
import { getRuntimeStatusApi, listRuntimeStatusesApi } from "@/adapters/runtime-api";
import { hasToolbox, tabsFor } from "@/domain/tree";
import { validateProject } from "@/domain/validate";
import { isUiElement } from "@/domain/model";
import { useLayout } from "@/lib/use-layout";
import { useMigrationsStore } from "@/store/migrations-store";
import { useProjectsStore } from "@/store/projects-store";
import { useStudioStore } from "@/store/studio-store";
import { CollapsedRail } from "./shell/CollapsedRail";
import { useCollapsiblePanel } from "./shell/use-collapsible-panel";
import { BottomPanel } from "./shell/BottomPanel";
import { DatabaseDialog } from "./shell/DatabaseDialog";
import { EditorArea } from "./shell/EditorArea";
import { SideTreePanel } from "./shell/SideTreePanel";
import { PropertiesPanel } from "./shell/PropertiesPanel";
import { runAppApi } from "@/adapters/runtime-api";
import { PublishDialog } from "./shell/PublishDialog";
import type { ExternalPublishState } from "./shell/CodegenPublishPanel";
import { RunInputsDialog } from "./shell/RunInputsDialog";
import { Toolbox } from "./shell/Toolbox";
import { TopBar } from "./shell/TopBar";
import { StudioMobile } from "./StudioMobile";

/** Loads the Google Fonts a project's screens use, while it is open, so the canvas draws them as they will look. */
function useProjectFonts(urls: readonly string[] | undefined) {
  const key = (urls ?? []).join("\n");
  useEffect(() => {
    const links = key
      .split("\n")
      .filter((u) => u.startsWith("https://fonts.googleapis.com/"))
      .map((href) => {
        const link = document.createElement("link");
        link.rel = "stylesheet";
        link.href = href;
        document.head.appendChild(link);
        return link;
      });
    return () => links.forEach((l) => l.remove());
  }, [key]);
}

const SIGNATURE_KEY = (projectId: string) => `mawam:published-signature:${projectId}`;

/** What was last published for an app, kept in this browser so the button still says "View app" after a reload. */
function storedPublishedSignature(projectId: string): string | null {
  try {
    return window.localStorage.getItem(SIGNATURE_KEY(projectId));
  } catch {
    return null;
  }
}

function rememberPublishedSignature(projectId: string, signature: string): void {
  try {
    window.localStorage.setItem(SIGNATURE_KEY(projectId), signature);
  } catch {
    // Without storage the button simply asks to publish again after a reload.
  }
}

export function StudioPage() {
  const { projectId = "" } = useParams();
  const layout = useLayout();
  const projects = useProjectsStore((state) => state.projects);
  const projectsStatus = useProjectsStore((state) => state.status);
  const projectsError = useProjectsStore((state) => state.error);
  const loadProjects = useProjectsStore((state) => state.load);
  const setDatabase = useProjectsStore((state) => state.setDatabase);
  const saveProject = useProjectsStore((state) => state.saveProject);
  const project = projects.find((p) => p.id === projectId);
  useProjectFonts(project?.fontStylesheets);
  const enter = useStudioStore((state) => state.enter);
  const activeId = useStudioStore((state) => state.activeId);
  const showBottom = useStudioStore((state) => state.showBottom);
  const setViewport = useStudioStore((state) => state.setViewport);
  const ready = useStudioStore((state) => state.projectId === projectId);
  const [publishLog, setPublishLog] = useState<string[]>([]);
  const [publishOpen, setPublishOpen] = useState(false);
  const [codegenTrigger, setCodegenTrigger] = useState(0);
  const [externalPublish, setExternalPublish] = useState<ExternalPublishState | null>(null);
  const [editingDb, setEditingDb] = useState(false);

  // A publish run reported for one project is not shown for the next: it is cleared when the project changes, while rendering.
  const [publishProjectId, setPublishProjectId] = useState(projectId);
  if (publishProjectId !== projectId) {
    setPublishProjectId(projectId);
    setExternalPublish(null);
  }
  // On a tablet the side panels get what they need to show their tabs; the toolbox is collapsed on arrival.
  const sizes = layout === "tablet" ? { toolbox: "5%", editor: "53%", side: "42%" } : { toolbox: "18%", editor: "50%", side: "32%" };
  const toolbox = useCollapsiblePanel(sizes.toolbox === "5%" ? "18%" : sizes.toolbox);
  const autoCollapsedToolbox = useRef(false);
  const side = useCollapsiblePanel(sizes.side);
  const properties = useCollapsiblePanel("45%");
  const bottom = usePanelRef();
  const bottomOpen = useStudioStore((state) => state.bottomOpen);
  const setBottomOpen = useStudioStore((state) => state.setBottomOpen);
  const diagramNodeSizes = useStudioStore((state) => state.diagramNodeSizes);
  const canvasGridSize = useStudioStore((state) => state.canvasGridSize);
  const publishCheck = useMigrationsStore((state) => state.publishCheck);
  const simulatedPublished = useMigrationsStore((state) => state.simulatedPublished);
  const checkPublishStatus = useMigrationsStore((state) => state.checkPublishStatus);
  const markSimulatedPublished = useMigrationsStore((state) => state.markSimulatedPublished);

  const kind = project?.kind;
  const connectionKey = project ? databaseConnectionKey(project) : "";
  const activeElement = project?.elements.find((element) => element.id === activeId) ?? null;
  const editingUi = isUiElement(activeElement);
  useEffect(() => {
    if (projectsStatus === "unknown") void loadProjects();
  }, [projectsStatus, loadProjects]);

  useEffect(() => {
    if (!kind) return;
    enter(projectId, tabsFor(kind)[0]);
    // Undo history starts fresh for each project session.
    useProjectsStore.temporal.getState().clear();
  }, [enter, projectId, kind]);

  // Auto-sync connected backend service URL & random port into FE Environments on open
  const serviceImportCount = project?.serviceImports?.length ?? 0;
  useEffect(() => {
    if (kind !== "frontend" || serviceImportCount === 0) return;
    let active = true;
    void listRuntimeStatusesApi().then((statuses) => {
      if (!active) return;
      const store = useProjectsStore.getState();
      const current = store.projects.find((p) => p.id === projectId);
      if (!current) return;
      const synced = syncBackendServiceEnvs(current, store.projects, statuses);
      if (synced !== current) {
        store.replaceProject(synced);
      }
    });
    return () => {
      active = false;
    };
  }, [projectId, kind, serviceImportCount]);

  useEffect(() => {
    if (!ready || !project?.database) return;
    const saved = useProjectsStore.getState().pending[project.id];
    const currentCheck = useMigrationsStore.getState().publishCheck;
    const sig = databaseSchemaSignature(saved ?? project);
    if (
      currentCheck.projectId === project.id &&
      currentCheck.status === "ready" &&
      currentCheck.checkedSignature === sig
    ) {
      return;
    }
    void checkPublishStatus(project, saved);
    // Re-check only when opening a project or changing its connection target; model edits are tracked via signature.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ready, project?.id, connectionKey, checkPublishStatus]);

  useEffect(() => {
    if (!ready || layout === "mobile") return;
    const panel = toolbox.ref.current;
    if (!panel) return;
    if (!hasToolbox(activeElement) || project?.kind === "uiux") {
      if (!panel.isCollapsed()) {
        autoCollapsedToolbox.current = true;
        panel.collapse();
      }
    } else if (autoCollapsedToolbox.current && layout !== "tablet") {
      autoCollapsedToolbox.current = false;
      panel.expand();
    }
  }, [ready, activeElement, project?.kind, layout, toolbox.ref]);

  // A phone shows a Screen or Block at phone width.
  useEffect(() => {
    if (editingUi && layout === "mobile") setViewport("mobile");
  }, [editingUi, activeId, layout, setViewport]);

  // The store says whether the bottom panel should be open (Publish opens it); keep the panel in step.
  useEffect(() => {
    const panel = bottom.current;
    if (!panel || panel.isCollapsed() === !bottomOpen) return;
    if (bottomOpen) panel.expand();
    else panel.collapse();
  }, [bottom, bottomOpen]);

  // On a tablet the side panels start as slim rails so the editor keeps the width.
  useEffect(() => {
    if (layout !== "tablet") return;
    // The panels register with the group a moment after mount, so wait for that.
    const timer = setTimeout(() => {
      toolbox.ref.current?.collapse();
      properties.ref.current?.collapse();
    }, 100);
    return () => clearTimeout(timer);
  }, [layout, toolbox.ref, properties.ref]);

  const issues = useMemo(
    () => (project ? validateProject(project, projects, diagramNodeSizes, canvasGridSize) : []),
    [project, projects, diagramNodeSizes, canvasGridSize],
  );
  const errorCount = useMemo(
    () => issues.filter((issue) => issue.severity === "error").length,
    [issues],
  );
  const [publishingApp, setPublishingApp] = useState(false);
  const [appRuntime, setAppRuntime] = useState<{ projectId: string; running: boolean } | null>(null);

  useEffect(() => {
    if (!project || project.kind !== "frontend" || project.stackId !== "react") return;
    let active = true;
    void getRuntimeStatusApi(project.id).then((rt) => {
      if (!active || !rt) return;
      setAppRuntime({ projectId: project.id, running: Boolean(rt.running) });
      if (rt.running && !useMigrationsStore.getState().simulatedPublished[project.id] && !storedPublishedSignature(project.id)) {
        const sig = projectPublishSignature(project);
        markSimulatedPublished(project.id, sig);
        rememberPublishedSignature(project.id, sig);
      }
    });
    return () => {
      active = false;
    };
  }, [project, markSimulatedPublished]);

  const publishState = useMemo(() => {
    if (!project) return { status: "checking" as const };
    if (publishingApp) return { status: "publishing" as const };
    const isReactApp = project.kind === "frontend" && project.stackId === "react";
    const stoppedApp = isReactApp && appRuntime?.projectId === project.id && !appRuntime.running;
    return resolvePublishButtonState({
      project,
      errorCount,
      dbSync: publishCheck.projectId === project.id ? publishCheck : null,
      lastSimulatedSignature: stoppedApp ? null : (simulatedPublished[project.id] ?? storedPublishedSignature(project.id)),
    });
  }, [project, errorCount, publishCheck, simulatedPublished, publishingApp, appRuntime]);

  if (!project) {
    if (projectsStatus === "unknown" || projectsStatus === "loading") {
      return (
        <div className="flex h-dvh items-center justify-center gap-2 text-sm text-muted-foreground">
          <Loader2 className="size-4 animate-spin" /> Loading project...
        </div>
      );
    }
    if (projectsStatus === "error") {
      return (
        <div role="alert" className="flex h-dvh flex-col items-center justify-center gap-3 px-4 text-center">
          <p className="text-sm text-destructive">{projectsError ?? "Failed to load project."}</p>
          <div className="flex gap-2">
            <Button variant="outline" size="sm" onClick={() => void loadProjects(true)}>
              Retry
            </Button>
            <Button variant="ghost" size="sm" asChild>
              <Link to="/projects">Back to projects</Link>
            </Button>
          </div>
        </div>
      );
    }
    return <Navigate to="/projects" replace />;
  }
  if (!ready) return null;

  if (project.database) {
    const dbCheck = publishCheck.projectId === project.id ? publishCheck : null;
    if (!dbCheck || dbCheck.status === "idle" || dbCheck.status === "checking") {
      return (
        <div className="flex h-dvh flex-col items-center justify-center gap-3 px-4 text-center">
          <div className="flex items-center gap-2 text-sm text-muted-foreground">
            <Loader2 className="size-4 animate-spin" /> Connecting to database...
          </div>
          <Button variant="ghost" size="sm" asChild>
            <Link to="/projects">
              <ArrowLeft className="size-4" /> Back to projects
            </Link>
          </Button>
        </div>
      );
    }
    if (dbCheck.status === "error") {
      return (
        <>
          <div className="flex h-dvh items-center justify-center px-4">
            <div className="w-full max-w-md space-y-4 rounded-lg border bg-card p-6">
              <div className="flex items-start gap-3">
                <Database className="mt-0.5 size-5 shrink-0 text-muted-foreground" />
                <div className="min-w-0 flex-1 space-y-1">
                  <h1 className="text-base font-semibold">Cannot open {project.name}</h1>
                  <p className="font-mono text-xs text-muted-foreground break-words">
                    {connectionSummary(project.database)}
                  </p>
                </div>
              </div>
              <div
                role="alert"
                className="flex items-start gap-2 rounded-md border border-destructive/30 bg-destructive/5 px-3 py-2.5 text-sm text-destructive"
              >
                <AlertCircle className="mt-0.5 size-4 shrink-0" />
                <span className="min-w-0 break-words">
                  {dbCheck.errorMessage ?? "Cannot reach the database server. Make sure the server is running and accessible on the network."}
                </span>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <Button
                  size="sm"
                  onClick={() => void checkPublishStatus(project, useProjectsStore.getState().pending[project.id])}
                >
                  <RotateCw className="size-3.5" /> Retry
                </Button>
                <Button variant="outline" size="sm" onClick={() => setEditingDb(true)}>
                  <Database className="size-3.5" /> Configure DB
                </Button>
                <Button variant="ghost" size="sm" asChild className="ml-auto">
                  <Link to="/projects">
                    <ArrowLeft className="size-3.5" /> Back to projects
                  </Link>
                </Button>
              </div>
            </div>
          </div>
          {editingDb && (
            <DatabaseDialog
              projectId={project.id}
              initial={project.database}
              onClose={() => setEditingDb(false)}
              onSave={async (database) => {
                setDatabase(project.id, database);
                await saveProject(project.id);
                setEditingDb(false);
                const updated = useProjectsStore.getState().projects.find((p) => p.id === project.id);
                if (updated) {
                  void checkPublishStatus(updated, useProjectsStore.getState().pending[project.id]);
                }
              }}
            />
          )}
        </>
      );
    }
  }

  const publish = () => {
    if (errorCount > 0) {
      const result = simulatePublish(techLabel(project), issues);
      setPublishLog(result.steps);
      showBottom("truechange");
      return;
    }
    if (project.kind === "frontend" && project.stackId === "react") {
      // The app is generated, built and started; the button then says "View app" until the model changes.
      void (async () => {
        setPublishingApp(true);
        setPublishLog(["Saving the project…"]);
        setExternalPublish((prev) => ({
          running: true,
          error: null,
          needsToolchain: false,
          logs: undefined,
          revision: (prev?.revision ?? 0) + 1,
        }));
        showBottom("publish");
        const saved = useProjectsStore.getState();
        const result = await runAppApi(project.id, () => saved.saveProject(project.id));
        setPublishingApp(false);
        if (result.ok) {
          const signature = projectPublishSignature(useProjectsStore.getState().projects.find((p) => p.id === project.id) ?? project);
          markSimulatedPublished(project.id, signature);
          rememberPublishedSignature(project.id, signature);
          setAppRuntime({ projectId: project.id, running: true });
          setExternalPublish((prev) => ({
            running: false,
            artifact: result.artifact,
            runtime: result.runtime,
            error: null,
            needsToolchain: false,
            logs: undefined,
            revision: (prev?.revision ?? 0) + 1,
          }));
          setPublishLog(["Generated the app, built it and started it.", "Use Open app to open it."]);
        } else {
          if (result.runtime) {
            setAppRuntime({ projectId: project.id, running: Boolean(result.runtime.running) });
          }
          setExternalPublish((prev) => ({
            running: false,
            artifact: result.artifact ?? null,
            runtime: result.runtime ?? null,
            error: result.message,
            needsToolchain: result.code === "toolchain_not_installed",
            logs: result.logs,
            revision: (prev?.revision ?? 0) + 1,
          }));
          setPublishLog([result.message, ...(result.logs ?? [])]);
        }
      })();
      return;
    }
    if (
      (project.kind === "backend" && project.stackId === "nodejs") ||
      (project.kind === "uiux" && project.stackId === "html")
    ) {
      showBottom("publish");
      setCodegenTrigger((v) => v + 1);
      return;
    }
    if (!project.database) {
      const result = simulatePublish(techLabel(project), issues);
      if (result.ok) {
        markSimulatedPublished(project.id, projectPublishSignature(project));
      }
      setPublishLog(result.steps);
      showBottom(result.ok ? "publish" : "truechange");
      return;
    }
    setPublishOpen(true);
  };

  const active = project.elements.find((element) => element.id === activeId) ?? null;

  const publishDialog = publishOpen ? (
    <PublishDialog
      project={project}
      onClose={() => setPublishOpen(false)}
      onPublished={(steps, ok) => {
        setPublishLog(steps);
        showBottom(ok ? "migrations" : "publish");
      }}
    />
  ) : null;

  if (layout === "mobile") {
    return (
      <TooltipProvider>
        <StudioMobile
          project={project}
          issues={issues}
          publishLog={publishLog}
          codegenTrigger={codegenTrigger}
          externalPublish={externalPublish}
          publishState={publishState}
          onPublish={publish}
        />
        {publishDialog}
        <RunInputsDialog />
      </TooltipProvider>
    );
  }

  return (
    <TooltipProvider>
      <div className="flex h-dvh flex-col">
        <TopBar project={project} publishState={publishState} onPublish={publish} />
        <ResizablePanelGroup orientation="vertical" className="min-h-0 flex-1">
          <ResizablePanel defaultSize="78%" minSize="30%">
            <ResizablePanelGroup orientation="horizontal">
              <ResizablePanel
                panelRef={toolbox.ref}
                onResize={toolbox.onResize}
                collapsible
                collapsedSize="36px"
                defaultSize={sizes.toolbox}
                minSize="150px"
              >
                {toolbox.collapsed ? (
                  <CollapsedRail
                    label="Toolbox"
                    edge="left"
                    onExpand={() => {
                      autoCollapsedToolbox.current = false;
                      toolbox.expand();
                    }}
                  />
                ) : (
                  <Toolbox
                    project={project}
                    active={active}
                    onCollapse={() => {
                      autoCollapsedToolbox.current = false;
                      toolbox.collapse();
                    }}
                  />
                )}
              </ResizablePanel>
              <ResizableHandle />
              <ResizablePanel defaultSize={sizes.editor} minSize="25%">
                <EditorArea project={project} />
              </ResizablePanel>
              <ResizableHandle />
              <ResizablePanel
                panelRef={side.ref}
                onResize={side.onResize}
                collapsible
                collapsedSize="36px"
                defaultSize={sizes.side}
                minSize="240px"
              >
                {side.collapsed ? (
                  <CollapsedRail label="Elements" edge="right" onExpand={side.expand} />
                ) : (
                  <ResizablePanelGroup orientation="vertical">
                    <ResizablePanel defaultSize="55%" minSize="25%">
                      <SideTreePanel project={project} issues={issues} onCollapse={side.collapse} />
                    </ResizablePanel>
                    <ResizableHandle />
                    <ResizablePanel
                      panelRef={properties.ref}
                      onResize={properties.onResize}
                      collapsible
                      collapsedSize="36px"
                      defaultSize="45%"
                      minSize="120px"
                    >
                      {properties.collapsed ? (
                        <CollapsedRail label="Properties" edge="bottom" onExpand={properties.expand} />
                      ) : (
                        <PropertiesPanel project={project} onCollapse={properties.collapse} />
                      )}
                    </ResizablePanel>
                  </ResizablePanelGroup>
                )}
              </ResizablePanel>
            </ResizablePanelGroup>
          </ResizablePanel>
          <ResizableHandle />
          <ResizablePanel
            panelRef={bottom}
            onResize={() => setBottomOpen(!bottom.current?.isCollapsed())}
            collapsible
            collapsedSize="37px"
            defaultSize="22%"
            minSize="120px"
          >
            <BottomPanel
              project={project}
              issues={issues}
              publishLog={publishLog}
              codegenTrigger={codegenTrigger}
              externalPublish={externalPublish}
              onRetryAppPublish={publish}
              onMigrateDb={project.database ? () => setPublishOpen(true) : undefined}
              onGenerateCode={() => {
                showBottom("publish");
                setCodegenTrigger((n) => n + 1);
              }}
            />
          </ResizablePanel>
        </ResizablePanelGroup>
      </div>
      {publishDialog}
      <RunInputsDialog />
    </TooltipProvider>
  );
}
