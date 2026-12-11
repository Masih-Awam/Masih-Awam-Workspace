import {
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import {
  Check,
  ChevronDown,
  Eye,
  FolderKanban,
  Lock,
  Search } from "lucide-react";
import { Input } from "@/components/ui/input";
import {
  filterProjectsForPicker } from "@/domain/assistant";
import { kindLabel, techLabel, type ProjectKind } from "@/domain/project";
import { useAssistantStore } from "@/store/assistant-store";
import { useProjectsStore } from "@/store/projects-store";

export function ProjectContextChip() {
  const project = useAssistantStore((s) => s.project);
  const referenceProjects = useAssistantStore((s) => s.referenceProjects);
  const toggleReferenceProject = useAssistantStore((s) => s.toggleReferenceProject);
  const projects = useProjectsStore((s) => s.projects);
  const loadProjects = useProjectsStore((s) => s.load);

  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const rootRef = useRef<HTMLDivElement>(null);

  const resolvedProject = project
    ? { ...project, kind: project.kind ?? projects.find((p) => p.id === project.id)?.kind }
    : null;

  useEffect(() => {
    void loadProjects();
  }, [loadProjects]);

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", onPointerDown);
    return () => document.removeEventListener("mousedown", onPointerDown);
  }, [open]);

  const syncRouteProject = useAssistantStore((s) => s.syncRouteProject);
  const choices = useMemo(() => filterProjectsForPicker("chat", projects, query), [projects, query]);
  const { items, total, truncated } = useMemo(
    () =>
      filterProjectsForPicker(
        "chat",
        projects.filter((p) => p.id !== project?.id),
        query,
      ),
    [project?.id, projects, query],
  );

  if (!resolvedProject) {
    return (
      <div ref={rootRef} className="relative">
        <button
          type="button"
          onClick={() => {
            setQuery("");
            setOpen((v) => !v);
          }}
          className="inline-flex max-w-[235px] items-center gap-1.5 rounded-md border border-border bg-accent/50 px-2 py-1 text-xs text-foreground transition-colors hover:bg-accent"
          title="Choose a project for the assistant to work on"
        >
          <FolderKanban className="size-3 shrink-0" />
          <span className="truncate">Choose a project</span>
          <ChevronDown className="size-3 shrink-0 opacity-60" />
        </button>
        {open && (
          <div className="absolute right-0 bottom-full z-50 mb-1.5 w-72 max-w-[calc(100vw-3rem)] rounded-lg border bg-popover p-2 text-popover-foreground shadow-md">
            <div className="relative mb-2">
              <Search className="pointer-events-none absolute top-2 left-2 size-3.5 text-muted-foreground" />
              <Input
                autoFocus
                aria-label="Search projects"
                placeholder="Search projects..."
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                className="h-7 pl-7 text-xs"
              />
            </div>
            <div className="grid max-h-48 gap-0.5 overflow-y-auto">
              {choices.items.length === 0 ? (
                <p className="px-2 py-2 text-xs text-muted-foreground">
                  {query.trim() ? "No matching projects." : "No projects yet."}
                </p>
              ) : (
                choices.items.map((p) => (
                  <button
                    key={p.id}
                    type="button"
                    onClick={() => {
                      syncRouteProject({ id: p.id, name: p.name, kind: p.kind });
                      setOpen(false);
                    }}
                    className="flex items-center justify-between gap-2 rounded px-2 py-1.5 text-left text-xs hover:bg-accent"
                  >
                    <span className="grid min-w-0 gap-0.5">
                      <span className="truncate font-medium">{p.name}</span>
                      <span className="flex items-center gap-1 text-[10px] text-muted-foreground">
                        <span className="rounded bg-muted px-1 py-0.5 font-medium">{kindLabel(p.kind)}</span>
                        <span>· {techLabel(p)}</span>
                      </span>
                    </span>
                  </button>
                ))
              )}
              {choices.truncated && (
                <p className="px-2 pt-1 text-[10px] text-muted-foreground">
                  Showing {choices.items.length} of {choices.total} — type to filter.
                </p>
              )}
            </div>
          </div>
        )}
      </div>
    );
  }

  return (
    <div ref={rootRef} className="relative">
      <button
        type="button"
        onClick={() => {
          setQuery("");
          setOpen((v) => !v);
        }}
        className="inline-flex max-w-[235px] items-center gap-1.5 rounded-md border border-border bg-accent/50 px-2 py-1 text-xs text-foreground transition-colors hover:bg-accent"
        title={`Bound to ${resolvedProject.name}. Click to attach read-only reference projects.`}
      >
        <Lock className="size-3 shrink-0 text-amber-600" />
        <span className="truncate">{resolvedProject.name}</span>
        {resolvedProject.kind && (
          <span className="shrink-0 rounded bg-muted px-1 py-0.5 text-[10px] font-medium text-muted-foreground">
            {kindLabel(resolvedProject.kind as ProjectKind)}
          </span>
        )}
        {referenceProjects.length > 0 && (
          <span className="shrink-0 rounded bg-muted px-1 py-0.5 text-[10px] font-medium text-muted-foreground">
            +{referenceProjects.length} ref
          </span>
        )}
        <ChevronDown className="size-3 shrink-0 opacity-60" />
      </button>

      {open && (
        <div className="absolute right-0 bottom-full z-50 mb-1.5 w-72 max-w-[calc(100vw-3rem)] rounded-lg border bg-popover p-2 text-popover-foreground shadow-md">
          <div className="mb-2 rounded-md border bg-muted/40 px-2 py-1.5 text-[11px]">
            <div className="flex items-center gap-1 font-medium text-foreground">
              <Lock className="size-3 text-amber-600" />
              <span>Active project: {resolvedProject.name}</span>
            </div>
            <p className="mt-0.5 text-[10px] text-muted-foreground">Open another project in Workspace to switch.</p>
          </div>

          <div className="relative mb-2">
            <Search className="pointer-events-none absolute top-2 left-2 size-3.5 text-muted-foreground" />
            <Input
              autoFocus
              aria-label="Search read-only references"
              placeholder="Search read-only references..."
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              className="h-7 pl-7 text-xs"
            />
          </div>

          <div className="grid max-h-48 gap-0.5 overflow-y-auto">
            {items.length === 0 ? (
              <p className="px-2 py-2 text-xs text-muted-foreground">
                {query.trim() ? "No matching projects." : "No other projects."}
              </p>
            ) : (
              <>
                <p className="px-2 py-0.5 text-[10px] font-medium uppercase tracking-wide text-muted-foreground">
                  Read-only references
                </p>
                {items.map((p) => {
                  const selected = referenceProjects.some((r) => r.id === p.id);
                  return (
                    <button
                      key={p.id}
                      type="button"
                      onClick={() => toggleReferenceProject({ id: p.id, name: p.name, kind: p.kind })}
                      className="flex items-center justify-between gap-2 rounded px-2 py-1.5 text-left text-xs hover:bg-accent"
                    >
                      <span className="grid min-w-0 gap-0.5">
                        <span className="truncate font-medium">{p.name}</span>
                        <span className="flex items-center gap-1 text-[10px] text-muted-foreground">
                          <span className="rounded bg-muted px-1 py-0.5 font-medium">{kindLabel(p.kind)}</span>
                          <span>· {techLabel(p)}</span>
                        </span>
                      </span>
                      {selected ? (
                        <Check className="size-3 shrink-0 text-emerald-600" />
                      ) : (
                        <Eye className="size-3 shrink-0 opacity-40" />
                      )}
                    </button>
                  );
                })}
                {truncated && (
                  <p className="px-2 pt-1 text-[10px] text-muted-foreground">
                    Showing {items.length} of {total} — type to filter.
                  </p>
                )}
              </>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

/** Project context chip above the composer input (bound to the open Studio project). */
export function ComposerBar() {
  return (
    <div className="flex flex-wrap items-center justify-end gap-2 border-t bg-muted/20 px-2.5 py-1.5">
      <ProjectContextChip />
    </div>
  );
}

/** Interactive question card rendered below an assistant discovery message (with manual "Other" input). */
