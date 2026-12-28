import { lazy, Suspense, useEffect, useMemo, useState } from "react";
import { AlertCircle, ArrowLeft, Database, RotateCw } from "lucide-react";
import { Link, Navigate, useParams } from "react-router-dom";
import { DialogOverlaySkeleton, StudioShellSkeleton } from "@/components/PageSkeletons";
import { Button } from "@/components/ui/button";
import { TooltipProvider } from "@/components/ui/tooltip";
import { connectionSummary } from "@/domain/database";
import { simulatePublish } from "@/domain/publish";
import { databaseConnectionKey, databaseSchemaSignature, projectPublishSignature, resolvePublishButtonState } from "@/domain/publish-state";
import { authoringModeOf, techLabel } from "@/domain/project";
import { syncBackendServiceEnvs } from "@/domain/service-env";
import { getRuntimeStatusApi, listRuntimeStatusesApi, runAppApi } from "@/adapters/runtime-api";
import { tabsFor } from "@/domain/tree";
import { validateProject } from "@/domain/validate";
import { isUiElement } from "@/domain/model";
import { requestProjectSyncReconcile, subscribeProjectSync } from "@/lib/project-sync";
import { useLayout } from "@/lib/use-layout";
import { useMigrationsStore } from "@/store/migrations-store";
import { useProjectsStore } from "@/store/projects-store";
import { elementIdForTab, isDataTab, useStudioStore } from "@/store/studio-store";
import type { ExternalPublishState } from "./shell/CodegenPublishPanel";

const RunInputsDialog = lazy(() =>
  import("./shell/RunInputsDialog").then((module) => ({ default: module.RunInputsDialog })),
);

const DatabaseDialog = lazy(() =>
  import("./shell/DatabaseDialog").then((module) => ({ default: module.DatabaseDialog })),
);
const PublishDialog = lazy(() =>
  import("./shell/PublishDialog").then((module) => ({ default: module.PublishDialog })),
);

const StudioMobile = lazy(() =>
  import("./StudioMobile").then((module) => ({ default: module.StudioMobile })),
);
const InterfaceDesignerShell = lazy(() =>
  import("./editors/ui/designer/InterfaceDesignerShell").then((module) => ({ default: module.InterfaceDesignerShell })),
);
const LogicStudioShell = lazy(() =>
  import("./frontend/LogicStudioShell").then((module) => ({ default: module.LogicStudioShell })),
);
const DataStudioShell = lazy(() =>
  import("./frontend/DataStudioShell").then((module) => ({ default: module.DataStudioShell })),
);
const WorkspaceStudioShell = lazy(() =>
  import("./workspace/WorkspaceStudioShell").then((module) => ({ default: module.WorkspaceStudioShell })),
);
const ProjectIdePage = lazy(() =>
  import("@/features/ide/ProjectIdePage").then((module) => ({ default: module.ProjectIdePage })),
);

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
  const tab = useStudioStore((state) => state.tab);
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

  const hasProject = Boolean(project);
  useEffect(() => {
    if (!hasProject || !projectId) return;
    let lastConnected: { key: string; result: "synced" | "conflict" } | null = null;
    const headKey = (head: unknown) => {
      if (!head || typeof head !== "object") return "";
      const value = head as { version?: unknown; revision?: unknown; treeDigest?: unknown };
      return `${String(value.version ?? "")}:${String(value.revision ?? "")}:${String(value.treeDigest ?? "")}`;
    };
    const reconcile = () => {
      const store = useProjectsStore.getState();
      return typeof store.reconcileRemoteProject === "function"
        ? store.reconcileRemoteProject(projectId)
        : Promise.resolve("synced" as const);
    };
    return subscribeProjectSync(projectId, {
      onConnected: (head) => {
        const key = headKey(head);
        return reconcile().then((result) => {
          lastConnected = { key, result };
          return result;
        });
      },
      onReconcile: (head, reason) => {
        if (
          lastConnected &&
          head &&
          lastConnected.key === headKey(head) &&
          (reason === "connected" || reason === "reconnected" || reason === "reset")
        ) {
          return lastConnected.result;
        }
        return reconcile();
      },
      onProjectUpdated: reconcile,
      onResourceUpdated: (event) => {
        const resource = (event as { resource?: unknown } | null | undefined)?.resource;
        if (resource === "model" || resource === "base") return reconcile();
      },
      onDeleted: () => {
        const store = useProjectsStore.getState();
        if (typeof store.handleRemoteProjectEvent === "function") {
          void store.handleRemoteProjectEvent(projectId, { type: "deleted" });
        }
      },
    });
  }, [hasProject, projectId]);

  const pendingEdit = useProjectsStore((state) => state.pending?.[projectId]);
  const savingProject = useProjectsStore((state) => Boolean(state.saving?.includes(projectId)));
  const projectConflict = useProjectsStore((state) => Boolean(state.conflicts?.[projectId]));
  const remoteVersion = useProjectsStore((state) => state.remoteVersion?.[projectId]);
  useEffect(() => {
    if (!hasProject || !projectId || remoteVersion === undefined) return;
    if (pendingEdit || savingProject || projectConflict) return;
    requestProjectSyncReconcile(projectId);
  }, [hasProject, projectId, remoteVersion, pendingEdit, savingProject, projectConflict]);

  const selectedId = useStudioStore((state) => state.selectedId);
  useEffect(() => {
    if (!project) return;
    const ids = new Set(project.elements.map((element) => element.id));
    const studio = useStudioStore.getState();
    const openIds = Array.isArray(studio.openIds) ? studio.openIds : [];
    for (const openId of openIds) {
      if (!ids.has(elementIdForTab(openId))) studio.closeElement?.(openId);
    }
    const afterClose = useStudioStore.getState();
    const activeElementId = afterClose.activeId ? elementIdForTab(afterClose.activeId) : null;
    if (!activeElementId || !ids.has(activeElementId)) {
      const remaining = Array.isArray(afterClose.openIds) ? afterClose.openIds : [];
      const fallbackId = remaining.find((id) => ids.has(elementIdForTab(id)));
      if (fallbackId && isDataTab(fallbackId)) afterClose.openData?.(elementIdForTab(fallbackId));
      else if (fallbackId) afterClose.openElement?.(fallbackId);
      else if (project.elements[0]) afterClose.openElement?.(project.elements[0].id);
    }
    const latest = useStudioStore.getState();
    if (latest.selectedId && !ids.has(elementIdForTab(latest.selectedId))) {
      const activeElementNow = latest.activeId ? elementIdForTab(latest.activeId) : null;
      const fallback = activeElementNow && ids.has(activeElementNow) ? activeElementNow : project.elements[0]?.id;
      latest.select?.(fallback ?? null);
    }
  }, [project, activeId, selectedId]);

  // Auto-sync connected backend service URL & random port into FE Environments on open
  const serviceImportCount = project?.serviceImports?.length ?? 0;
  useEffect(() => {
    if (kind !== "frontend" || serviceImportCount === 0) return;
    const ac = new AbortController();
    void listRuntimeStatusesApi(ac.signal).then((statuses) => {
      if (ac.signal.aborted) return;
      const store = useProjectsStore.getState();
      const current = store.projects.find((p) => p.id === projectId);
      if (!current) return;
      const synced = syncBackendServiceEnvs(current, store.projects, statuses);
      if (synced !== current) {
        store.replaceProject(synced);
      }
    });
    return () => ac.abort();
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

  // A phone shows a Screen or Block at phone width.
  useEffect(() => {
    if (editingUi && layout === "mobile") setViewport("mobile");
  }, [editingUi, activeId, layout, setViewport]);

  const issues = useMemo(
    () => (project ? validateProject(project, projects, diagramNodeSizes, canvasGridSize) : []),
    [project, projects, diagramNodeSizes, canvasGridSize],
  );
  const errorCount = useMemo(
    () => issues.filter((issue) => issue.severity === "error").length,
    [issues],
  );
  const warningCount = useMemo(
    () => issues.filter((issue) => issue.severity === "warning").length,
    [issues],
  );
  const [publishingApp, setPublishingApp] = useState(false);
  const [appRuntime, setAppRuntime] = useState<{ projectId: string; running: boolean } | null>(null);

  const runtimeCheckId = project?.id ?? "";
  const runtimeCheckKind = project?.kind ?? "";
  const runtimeCheckStack = project?.stackId ?? "";

  useEffect(() => {
    if (!runtimeCheckId || runtimeCheckKind !== "frontend" || runtimeCheckStack !== "react") return;
    const ac = new AbortController();
    void getRuntimeStatusApi(runtimeCheckId, ac.signal).then((rt) => {
      if (ac.signal.aborted || !rt) return;
      setAppRuntime({ projectId: runtimeCheckId, running: Boolean(rt.running) });
      const latestProject = useProjectsStore.getState().projects.find((p) => p.id === runtimeCheckId);
      if (latestProject && rt.running && !useMigrationsStore.getState().simulatedPublished[runtimeCheckId] && !storedPublishedSignature(runtimeCheckId)) {
        const sig = projectPublishSignature(latestProject);
        markSimulatedPublished(runtimeCheckId, sig);
        rememberPublishedSignature(runtimeCheckId, sig);
      }
    });
    return () => ac.abort();
  }, [runtimeCheckId, runtimeCheckKind, runtimeCheckStack, markSimulatedPublished]);

  const publishState = useMemo(() => {
    if (!project) return { status: "checking" as const };
    if (publishingApp) return { status: "publishing" as const };
    const isReactApp = project.kind === "frontend" && project.stackId === "react";
    const stoppedApp = isReactApp && appRuntime?.projectId === project.id && !appRuntime.running;
    return resolvePublishButtonState({
      project,
      errorCount,
      warningCount,
      dbSync: publishCheck.projectId === project.id ? publishCheck : null,
      lastSimulatedSignature: stoppedApp ? null : (simulatedPublished[project.id] ?? storedPublishedSignature(project.id)),
    });
  }, [project, errorCount, warningCount, publishCheck, simulatedPublished, publishingApp, appRuntime]);

  if (!project) {
    if (projectsStatus === "unknown" || projectsStatus === "loading") {
      return <StudioShellSkeleton label="Loading project..." />;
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
  if (!ready) return <StudioShellSkeleton label="Loading studio..." />;

  if (authoringModeOf(project) === "highcode") {
    return (
      <TooltipProvider>
        <Suspense fallback={<StudioShellSkeleton label="Loading Project IDE..." />}>
          <ProjectIdePage />
        </Suspense>
      </TooltipProvider>
    );
  }

  if (project.database) {
    const dbCheck = publishCheck.projectId === project.id ? publishCheck : null;
    if (!dbCheck || dbCheck.status === "idle" || dbCheck.status === "checking") {
      return <StudioShellSkeleton label="Connecting to database..." />;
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
            <Suspense fallback={<DialogOverlaySkeleton />}>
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
            </Suspense>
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
    if ((project.kind === "frontend" && project.stackId === "react") || (project.kind === "fullstack" && project.stackId === "nextjs")) {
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
          const currentProj = useProjectsStore.getState().projects.find((p) => p.id === project.id) ?? project;
          const signature = projectPublishSignature(currentProj);
          if (!result.artifact.stale && result.artifact.verified !== false && result.artifact.publishReady !== false) {
            markSimulatedPublished(project.id, signature);
            rememberPublishedSignature(project.id, signature);
          }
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
    if (project.kind === "backend" && project.stackId === "nodejs") {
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

  const publishDialog = publishOpen ? (
    <Suspense fallback={<DialogOverlaySkeleton />}>
      <PublishDialog
        project={project}
        onClose={() => setPublishOpen(false)}
        onPublished={(steps, ok) => {
          setPublishLog(steps);
          showBottom(ok ? "migrations" : "publish");
        }}
      />
    </Suspense>
  ) : null;

  if (layout === "mobile") {
    return (
      <TooltipProvider>
        <Suspense fallback={<StudioShellSkeleton />}>
          <StudioMobile
            project={project}
            issues={issues}
            publishLog={publishLog}
            codegenTrigger={codegenTrigger}
            externalPublish={externalPublish}
            publishState={publishState}
            onPublish={publish}
          />
        </Suspense>
        {publishDialog}
        <Suspense fallback={null}>
          <RunInputsDialog />
        </Suspense>
      </TooltipProvider>
    );
  }

  const activeTab = tab ?? tabsFor(project.kind)[0];
  const sharedProps = {
    project,
    issues,
    publishLog,
    codegenTrigger,
    externalPublish,
    publishState,
    onPublish: publish,
    onMigrateDb: project.database ? () => setPublishOpen(true) : undefined,
  };

  return (
    <TooltipProvider>
      <Suspense fallback={<StudioShellSkeleton />}>
        {activeTab === "interface" ? (
          <InterfaceDesignerShell {...sharedProps} />
        ) : project.kind === "frontend" && activeTab === "logic" ? (
          <LogicStudioShell {...sharedProps} />
        ) : project.kind === "frontend" && activeTab === "data" ? (
          <DataStudioShell {...sharedProps} />
        ) : (
          <WorkspaceStudioShell
            {...sharedProps}
            tab={activeTab}
            onGenerateCode={() => {
              showBottom("publish");
              setCodegenTrigger((n) => n + 1);
            }}
          />
        )}
      </Suspense>
      {publishDialog}
      <Suspense fallback={null}>
        <RunInputsDialog />
      </Suspense>
    </TooltipProvider>
  );
}
