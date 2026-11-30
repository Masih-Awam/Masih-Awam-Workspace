import { lazy, Suspense, useMemo, useState } from "react";
import { Plus, Search } from "lucide-react";
import { saveConnection } from "@/adapters/data-api";
import { useNavigate } from "react-router-dom";
import { BrandMark } from "@/components/BrandMark";
import { ThemeToggle } from "@/components/theme-toggle";
import { UserMenu } from "@/components/user-menu";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import type { Project, ProjectKind } from "@/domain/project";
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

type Filter = "all" | ProjectKind;

export function ProjectsPage() {
  const navigate = useNavigate();
  const projects = useProjectsStore((state) => state.projects);
  const createProject = useProjectsStore((state) => state.createProject);
  const renameProject = useProjectsStore((state) => state.renameProject);
  const deleteProject = useProjectsStore((state) => state.deleteProject);

  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<Filter>("all");
  const [wizardOpen, setWizardOpen] = useState(false);
  const [renaming, setRenaming] = useState<Project | null>(null);
  const [deleting, setDeleting] = useState<Project | null>(null);

  const visible = useMemo(
    () =>
      projects
        .filter((p) => filter === "all" || p.kind === filter)
        .filter((p) => p.name.toLowerCase().includes(query.trim().toLowerCase()))
        .sort((a, b) => b.updatedAt - a.updatedAt),
    [projects, filter, query],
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
                <TabsTrigger value="frontend" className="h-7 min-w-fit">Frontend</TabsTrigger>
                <TabsTrigger value="backend" className="h-7 min-w-fit">Backend</TabsTrigger>
                <TabsTrigger value="fullstack" className="h-7 min-w-fit">Full-stack</TabsTrigger>
                <TabsTrigger value="database" className="h-7 min-w-fit">Database</TabsTrigger>
                <TabsTrigger value="design" className="h-7 min-w-fit">Design System</TabsTrigger>
              </TabsList>
            </Tabs>
          </div>

          {visible.length === 0 ? (
            <p className="py-16 text-center text-sm text-muted-foreground">
              {projects.length === 0
                ? "No projects yet. Create your first one."
                : "No projects match your search."}
            </p>
          ) : (
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {visible.map((project) => (
                <ProjectCard
                  key={project.id}
                  project={project}
                  onOpen={() => navigate(`/projects/${project.id}`)}
                  onRename={() => setRenaming(project)}
                  onDelete={() => setDeleting(project)}
                />
              ))}
            </div>
          )}
        </div>
      </main>

      {wizardOpen && (
        <Suspense fallback={null}>
          <NewProjectWizard
            onClose={() => setWizardOpen(false)}
            onCreate={(input, password) => {
              const project = createProject(input);
              // The connection goes to the sandbox (the password is kept there, encrypted); if that fails the
              // project still exists and its Data tab asks for the connection to be saved.
              if (input.database) void saveConnection(project.id, input.database, password);
              navigate(`/projects/${project.id}`);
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
          onSubmit={(name) => {
            renameProject(renaming.id, name);
            setRenaming(null);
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
          onConfirm={() => {
            deleteProject(deleting.id);
            setDeleting(null);
          }}
        />
      )}
    </div>
  );
}
