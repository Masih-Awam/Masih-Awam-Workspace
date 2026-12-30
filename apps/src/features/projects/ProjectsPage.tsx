import { lazy, Suspense, useCallback, useEffect, useMemo, useState } from "react";
import { GitBranch, Plus, Search } from "lucide-react";
import { saveConnection } from "@/adapters/data-api";
import { listRuntimeStatusesApi, stopRuntimeApi, type RuntimeStatus } from "@/adapters/runtime-api";
import { useNavigate } from "react-router-dom";
import { BrandMark } from "@/components/BrandMark";
import { DialogOverlaySkeleton, ProjectsGridSkeleton } from "@/components/PageSkeletons";
import { ThemeToggle } from "@/components/theme-toggle";
import { useIsDark } from "@/components/use-is-dark";
import { UserMenu } from "@/components/user-menu";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import type { Project, ProjectKind } from "@/domain/project";
import { subscribeCatalogSync } from "@/lib/project-sync";
import { useVisibilityPoll } from "@/lib/use-visibility-poll";
import { useMigrationsStore } from "@/store/migrations-store";
import { useProjectsStore } from "@/shared/state/projects-store";
import { NoticeDialog } from "@/components/notice-dialog";
import { importersOfProject } from "@/domain/sharing";
import { CatalogSyncStatus } from "./CatalogSyncStatus";
import { ConfirmDeleteDialog } from "./ConfirmDeleteDialog";
import { NameDialog } from "./NameDialog";
import { ProjectCard } from "./ProjectCard";

// Loaded on demand: it carries the stack logos.
const NewProjectWizard = lazy(() =>
  import("./NewProjectWizard").then((module) => ({ default: module.NewProjectWizard })),
);
const DatabaseDialog = lazy(() =>
  import("@/shared/components/database/DatabaseDialog").then((module) => ({ default: module.DatabaseDialog })),
);
const GitHubImportDialog = lazy(() =>
  import("./GitHubImportDialog").then((module) => ({ default: module.GitHubImportDialog })),
);

type Filter = "all" | "running" | ProjectKind;

export function ProjectsPage() {
  const navigate = useNavigate();
  const dark = useIsDark();
  const bannerSrc = dark ? "/assets/projects-workspace-banner.jpg" : "/assets/projects-workspace-banner-light.webp";
  const projects = useProjectsStore((state) => state.projects);
  const status = useProjectsStore((state) => state.status);
  const error = useProjectsStore((state) => state.error);
  const load = useProjectsStore((state) => state.load);
  const createProject = useProjectsStore((state) => state.createProject);
  const renameProjectImmediately = useProjectsStore((state) => state.renameProjectImmediately);
  const deleteProject = useProjectsStore((state) => state.deleteProject);
  const setDatabase = useProjectsStore((state) => state.setDatabase);
  const saveProject = useProjectsStore((state) => state.saveProject);

  useEffect(() => {
    if (status === "unknown") void load();
  }, [status, load]);

  useEffect(() => {
    let connectedReconcile: Promise<"synced" | "skipped"> | null = null;
    let inFlight: Promise<"synced"> | null = null;
    const reconcile = (): Promise<"synced" | "skipped"> => {
      if (typeof document !== "undefined" && document.hidden) return Promise.resolve("skipped" as const);
      if (inFlight) return inFlight;
      const store = useProjectsStore.getState();
      if (typeof store.reconcileCatalog !== "function") return Promise.resolve("skipped" as const);
      const promise = store.reconcileCatalog().then((result) => {
        if (!result.ok) throw new Error(result.message);
        return "synced" as const;
      }).finally(() => {
        if (inFlight === promise) inFlight = null;
      });
      inFlight = promise;
      return promise;
    };
    const unsub = subscribeCatalogSync({
      onConnected: () => {
        const promise = reconcile();
        connectedReconcile = promise;
        void promise.catch(() => {});
        return promise;
      },
      onReconcile: (reason) => {
        if (
          connectedReconcile &&
          (reason === "connected" || reason === "reconnected" || reason === "reset")
        ) {
          const pending = connectedReconcile;
          connectedReconcile = null;
          return pending;
        }
        return reconcile();
      },
      onUpdated: () => reconcile(),
    });
    const onVisibility = () => {
      if (!document.hidden) void reconcile().catch(() => {});
    };
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      unsub();
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, []);

  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<Filter>("all");
  const [wizardOpen, setWizardOpen] = useState(false);
  const [githubImportOpen, setGithubImportOpen] = useState(false);
  const [renaming, setRenaming] = useState<Project | null>(null);
  const [deleting, setDeleting] = useState<Project | null>(null);
  const [openingId, setOpeningId] = useState<string | null>(null);
  const [openErrors, setOpenErrors] = useState<Record<string, string>>({});
  const [configuringDb, setConfiguringDb] = useState<Project | null>(null);
  const [runtimes, setRuntimes] = useState<Record<string, RuntimeStatus>>({});
  const [stoppingIds, setStoppingIds] = useState<Record<string, boolean>>({});

  const refreshRuntimes = useCallback(async (signal?: AbortSignal) => {
    const list = await listRuntimeStatusesApi(signal);
    if (signal?.aborted) return;
    setRuntimes(Object.fromEntries(list.map((rt) => [rt.projectId, rt])));
  }, []);

  useEffect(() => {
    if (projects.length === 0) return;
    const ac = new AbortController();
    let cancelled = false;
    void Promise.resolve().then(() => {
      if (!cancelled) void refreshRuntimes(ac.signal);
    });
    return () => {
      cancelled = true;
      ac.abort();
    };
  }, [projects.length, refreshRuntimes]);

  useVisibilityPoll(refreshRuntimes, 10_000, projects.length > 0);

  const handleStop = async (projectId: string) => {
    if (stoppingIds[projectId]) return;
    setStoppingIds((prev) => ({ ...prev, [projectId]: true }));
    const res = await stopRuntimeApi(projectId);
    setStoppingIds((prev) => {
      const next = { ...prev };
      delete next[projectId];
      return next;
    });
    if (res.ok) {
      setRuntimes((prev) => ({ ...prev, [projectId]: res.status }));
    } else {
      void refreshRuntimes();
    }
  };

  const handleOpen = async (project: Project) => {
    if (!project.database) {
      navigate(`/projects/${project.id}`);
      return;
    }
    if (openingId === project.id) return;
    setOpenErrors((prev) => {
      if (!(project.id in prev)) return prev;
      const next = { ...prev };
      delete next[project.id];
      return next;
    });
    setOpeningId(project.id);
    const savedProject = useProjectsStore.getState().pending[project.id];
    const res = await useMigrationsStore.getState().checkPublishStatus(project, savedProject);
    setOpeningId((cur) => (cur === project.id ? null : cur));
    if (res.ok) {
      navigate(`/projects/${project.id}`);
      return;
    }
    setOpenErrors((prev) => ({ ...prev, [project.id]: res.message }));
  };

  const runningCount = useMemo(
    () => projects.filter((p) => Boolean(runtimes[p.id]?.running)).length,
    [projects, runtimes],
  );

  const visible = useMemo(
    () =>
      projects
        .filter((p) => filter === "all" || (filter === "running" ? Boolean(runtimes[p.id]?.running) : p.kind === filter))
        .filter((p) => p.name.toLowerCase().includes(query.trim().toLowerCase()))
        .sort((a, b) => b.updatedAt - a.updatedAt),
    [projects, filter, query, runtimes],
  );

  return (
    <div className="flex h-dvh flex-col bg-background">
      <header className="sticky top-0 z-30 h-14 shrink-0 border-b border-border bg-background/85 backdrop-blur-xl">
        <div className="mx-auto flex h-full max-w-6xl items-center gap-3 px-4 sm:px-6 lg:px-8">
          <BrandMark className="size-7 shrink-0" />
          <span className="min-w-0 truncate font-medium tracking-[-0.02em]">Masih Awam Workspace</span>
          <div className="ml-auto flex items-center gap-2">
            <ThemeToggle />
            <UserMenu />
          </div>
        </div>
      </header>

      <main className="flex-1 overflow-y-auto">
        <div className="mx-auto min-h-full w-full max-w-6xl border-x border-border/60 px-4 py-6 sm:px-6 lg:px-8">
          <div className="relative mb-6 flex flex-wrap items-center justify-between gap-4 overflow-hidden rounded-2xl border border-border bg-card px-6 py-7 text-foreground dark:bg-[#040807] dark:text-white">
            <img
              src={bannerSrc}
              alt=""
              aria-hidden="true"
              decoding="async"
              className="pointer-events-none absolute inset-0 size-full object-cover object-center opacity-85"
            />
            {dark && (
              <div
                aria-hidden="true"
                className="pointer-events-none absolute inset-0 bg-gradient-to-r from-[#020202]/95 via-[#020202]/75 to-[#020202]/30"
              />
            )}
            <div className="relative z-10">
              <h1 className="text-2xl font-medium tracking-[-0.03em] text-foreground sm:text-3xl">Projects</h1>
              {status === "ready" && (
                <p className="mt-1 font-mono text-xs text-muted-foreground tabular-nums">
                  {projects.length} total · {runningCount} running
                </p>
              )}
            </div>
            <div className="relative z-10 flex flex-wrap items-center gap-2">
              <Button
                variant="outline"
                onClick={() => setGithubImportOpen(true)}
                className="rounded-full px-4 dark:border-white/25 dark:bg-white/10 dark:text-white dark:hover:border-white/25 dark:hover:bg-white/20"
              >
                <GitBranch className="size-4" /> Import from GitHub
              </Button>
              <Button
                onClick={() => setWizardOpen(true)}
                className="rounded-full px-5 font-medium"
              >
                <Plus className="size-4" /> New Project
              </Button>
            </div>
          </div>

          <div className="mb-6 flex flex-wrap items-center gap-3">
            <div className="relative w-full max-w-xs">
              <Search className="absolute top-2.5 left-2.5 size-4 text-muted-foreground" />
              <Input
                aria-label="Search projects"
                placeholder="Search projects"
                className="pl-8"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
            </div>
            <Tabs value={filter} onValueChange={(value) => setFilter(value as Filter)} className="max-w-full">
              <TabsList className="h-auto flex-wrap justify-start gap-1 p-1 group-data-[orientation=horizontal]/tabs:h-auto">
                <TabsTrigger value="all" className="h-7 min-w-fit">All</TabsTrigger>
                <TabsTrigger value="running" className="h-7 min-w-fit gap-1.5">
                  {runningCount > 0 && <span className="size-1.5 rounded-full bg-success" />}
                  Running{runningCount > 0 ? ` (${runningCount})` : ""}
                </TabsTrigger>
                <TabsTrigger value="frontend" className="h-7 min-w-fit">Frontend</TabsTrigger>
                <TabsTrigger value="backend" className="h-7 min-w-fit">Backend</TabsTrigger>
                <TabsTrigger value="fullstack" className="h-7 min-w-fit">Full-stack</TabsTrigger>
                <TabsTrigger value="database" className="h-7 min-w-fit">Database</TabsTrigger>
              </TabsList>
            </Tabs>
            <div className="ml-auto">
              <CatalogSyncStatus />
            </div>
          </div>

          {status === "unknown" || status === "loading" ? (
            <ProjectsGridSkeleton />
          ) : status === "error" ? (
            <div role="alert" className="flex flex-col items-center gap-3 rounded-2xl border border-destructive/30 bg-destructive/5 py-16 text-center">
              <p className="text-sm text-destructive">{error ?? "Failed to load projects."}</p>
              <Button variant="outline" size="sm" onClick={() => void load(true)}>
                Retry
              </Button>
            </div>
          ) : visible.length === 0 ? (
            <p className="workspace-dot-grid rounded-2xl border border-dashed border-border py-16 text-center text-sm text-muted-foreground">
              {projects.length === 0
                ? "No projects yet. Create your first one."
                : filter === "running"
                  ? "No projects are currently running."
                  : "No projects match your search."}
            </p>
          ) : (
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {visible.map((project) => (
                <ProjectCard
                  key={project.id}
                  project={project}
                  checking={openingId === project.id}
                  openError={openErrors[project.id] ?? null}
                  runtime={runtimes[project.id] ?? null}
                  stopping={Boolean(stoppingIds[project.id])}
                  onOpen={() => void handleOpen(project)}
                  onInspectCode={() => navigate(`/projects/${project.id}/code`)}
                  onRename={() => setRenaming(project)}
                  onDelete={() => setDeleting(project)}
                  onConfigureDatabase={project.database ? () => setConfiguringDb(project) : undefined}
                  onStop={() => void handleStop(project.id)}
                />
              ))}
            </div>
          )}
        </div>
      </main>

      {wizardOpen && (
        <Suspense fallback={<DialogOverlaySkeleton />}>
          <NewProjectWizard
            onClose={() => setWizardOpen(false)}
            onOpenProject={(projectId) => {
              setWizardOpen(false);
              navigate(`/projects/${projectId}`);
            }}
            onRetryConnection={async (projectId, database, password) => {
              const connResult = await saveConnection(projectId, database, password);
              if (!connResult.ok) return { ok: false, message: connResult.message };
              setWizardOpen(false);
              navigate(`/projects/${projectId}`);
              return { ok: true };
            }}
            onCreate={async (input, password) => {
              const result = await createProject(input);
              if (!result.ok) return { kind: "error", message: result.message };
              if (input.database) {
                const connResult = await saveConnection(result.project.id, input.database, password);
                if (!connResult.ok) {
                  return {
                    kind: "partial",
                    projectId: result.project.id,
                    message: connResult.message,
                  };
                }
              }
              setWizardOpen(false);
              navigate(`/projects/${result.project.id}`);
              return { kind: "created" };
            }}
          />
        </Suspense>
      )}
      {renaming && (
        <NameDialog
          title="Rename project"
          initialName={renaming.name}
          submitLabel="Rename"
          onClose={() => setRenaming(null)}
          onSubmit={async (name) => {
            const result = await renameProjectImmediately(renaming.id, name);
            if (!result.ok) return result.message;
            setRenaming(null);
            return null;
          }}
        />
      )}
      {deleting && importersOfProject(projects, deleting.id).length > 0 && (
        <NoticeDialog
          title={`Cannot delete ${deleting.name}`}
          description="These projects import its tables. Remove the imports there first:"
          items={importersOfProject(projects, deleting.id).map((user) => user.name)}
          onClose={() => setDeleting(null)}
        />
      )}
      {deleting && importersOfProject(projects, deleting.id).length === 0 && (
        <ConfirmDeleteDialog
          projectName={deleting.name}
          onClose={() => setDeleting(null)}
          onConfirm={async () => {
            const result = await deleteProject(deleting.id);
            if (!result.ok) return result.message;
            setDeleting(null);
            return null;
          }}
        />
      )}
      {configuringDb && (
        <Suspense fallback={<DialogOverlaySkeleton />}>
          <DatabaseDialog
            projectId={configuringDb.id}
            initial={configuringDb.database}
            onClose={() => setConfiguringDb(null)}
            onSave={async (database) => {
              const targetId = configuringDb.id;
              setDatabase(targetId, database);
              await saveProject(targetId);
              setOpenErrors((prev) => {
                if (!(targetId in prev)) return prev;
                const next = { ...prev };
                delete next[targetId];
                return next;
              });
              setConfiguringDb(null);
            }}
          />
        </Suspense>
      )}
      {githubImportOpen && (
        <Suspense fallback={<DialogOverlaySkeleton />}>
          <GitHubImportDialog
            open={githubImportOpen}
            onClose={() => setGithubImportOpen(false)}
            onImported={(id, mode) => {
              setGithubImportOpen(false);
              void load(true).then(() => navigate(mode === "highcode" ? `/projects/${id}/code` : `/projects/${id}`));
            }}
          />
        </Suspense>
      )}
    </div>
  );
}
