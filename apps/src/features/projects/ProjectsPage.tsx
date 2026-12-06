import { lazy, Suspense, useCallback, useEffect, useMemo, useState } from "react";
import { Loader2, Plus, Search } from "lucide-react";
import { saveConnection } from "@/adapters/data-api";
import { listRuntimeStatusesApi, stopRuntimeApi, type RuntimeStatus } from "@/adapters/runtime-api";
import { useNavigate } from "react-router-dom";
import { BrandMark } from "@/components/BrandMark";
import { ThemeToggle } from "@/components/theme-toggle";
import { UserMenu } from "@/components/user-menu";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import type { Project, ProjectKind } from "@/domain/project";
import { DatabaseDialog } from "@/features/studio/shell/DatabaseDialog";
import { useMigrationsStore } from "@/store/migrations-store";
import { useProjectsStore } from "@/store/projects-store";
import { NoticeDialog } from "@/components/notice-dialog";
import { importersOfProject } from "@/domain/sharing";
import { ConfirmDeleteDialog } from "./ConfirmDeleteDialog";
import { NameDialog } from "./NameDialog";
import { ProjectCard } from "./ProjectCard";

// Loaded on demand: it carries the stack logos.
const NewProjectWizard = lazy(() =>
  import("./NewProjectWizard").then((module) => ({ default: module.NewProjectWizard })),
);

type Filter = "all" | "running" | ProjectKind;

export function ProjectsPage() {
  const navigate = useNavigate();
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

  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<Filter>("all");
  const [wizardOpen, setWizardOpen] = useState(false);
  const [renaming, setRenaming] = useState<Project | null>(null);
  const [deleting, setDeleting] = useState<Project | null>(null);
  const [openingId, setOpeningId] = useState<string | null>(null);
  const [openErrors, setOpenErrors] = useState<Record<string, string>>({});
  const [configuringDb, setConfiguringDb] = useState<Project | null>(null);
  const [runtimes, setRuntimes] = useState<Record<string, RuntimeStatus>>({});
  const [stoppingIds, setStoppingIds] = useState<Record<string, boolean>>({});

  const refreshRuntimes = useCallback(async () => {
    const list = await listRuntimeStatusesApi();
    setRuntimes(Object.fromEntries(list.map((rt) => [rt.projectId, rt])));
  }, []);

  useEffect(() => {
    let active = true;
    const sync = () => {
      void listRuntimeStatusesApi().then((list) => {
        if (active) setRuntimes(Object.fromEntries(list.map((rt) => [rt.projectId, rt])));
      });
    };
    sync();
    const timer = window.setInterval(sync, 10_000);
    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, []);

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
    <div className="flex h-screen flex-col">
      <header className="flex h-14 shrink-0 items-center gap-3 border-b px-4">
        <BrandMark className="size-7" />
        <span className="font-semibold">Masih Awam Workspace</span>
        <div className="ml-auto flex items-center gap-2">
          <ThemeToggle />
          <UserMenu />
        </div>
      </header>

      <main className="flex-1 overflow-y-auto">
        <div className="mx-auto w-full max-w-5xl px-4 py-8">
          <div className="mb-6 flex flex-wrap items-center gap-3">
            <h1 className="mr-auto text-xl font-semibold sm:text-2xl">Projects</h1>
            <Button onClick={() => setWizardOpen(true)}>
              <Plus className="size-4" /> New Project
            </Button>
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
                  {runningCount > 0 && <span className="size-1.5 rounded-full bg-emerald-500" />}
                  Running{runningCount > 0 ? ` (${runningCount})` : ""}
                </TabsTrigger>
                <TabsTrigger value="frontend" className="h-7 min-w-fit">Frontend</TabsTrigger>
                <TabsTrigger value="backend" className="h-7 min-w-fit">Backend</TabsTrigger>
                <TabsTrigger value="fullstack" className="h-7 min-w-fit">Full-stack</TabsTrigger>
                <TabsTrigger value="database" className="h-7 min-w-fit">Database</TabsTrigger>
                <TabsTrigger value="uiux" className="h-7 min-w-fit">UI/UX</TabsTrigger>
              </TabsList>
            </Tabs>
          </div>

          {status === "unknown" || status === "loading" ? (
            <div className="flex items-center justify-center gap-2 py-16 text-sm text-muted-foreground">
              <Loader2 className="size-4 animate-spin" /> Loading projects...
            </div>
          ) : status === "error" ? (
            <div role="alert" className="flex flex-col items-center gap-3 py-16 text-center">
              <p className="text-sm text-destructive">{error ?? "Failed to load projects."}</p>
              <Button variant="outline" size="sm" onClick={() => void load(true)}>
                Retry
              </Button>
            </div>
          ) : visible.length === 0 ? (
            <p className="py-16 text-center text-sm text-muted-foreground">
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
        <Suspense fallback={null}>
          <NewProjectWizard
            databaseProjects={projects.filter((p) => p.kind === "database")}
            onClose={() => setWizardOpen(false)}
            onCreate={async (input, password) => {
              const result = await createProject(input);
              if (!result.ok) return result.message;
              // The connection goes to the sandbox (the password is kept there, encrypted); if that fails the
              // project still exists and its Data tab asks for the connection to be saved.
              if (input.database) await saveConnection(result.project.id, input.database, password);
              setWizardOpen(false);
              navigate(`/projects/${result.project.id}`);
              return null;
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
      )}
    </div>
  );
}
