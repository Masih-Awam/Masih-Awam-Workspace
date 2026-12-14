import {
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useLocation } from "react-router-dom";
import {
  Check,
  ChevronDown,
  Eye,
  FolderKanban,
  Lock,
  Search,
  X } from "lucide-react";
import { Input } from "@/components/ui/input";
import {
  filterProjectsForPicker,
  isProjectRouteLocked } from "@/domain/assistant";
import { kindLabel, techLabel, type ProjectKind } from "@/domain/project";
import { useAssistantStore } from "@/store/assistant-store";
import { useProjectsStore } from "@/store/projects-store";

export function ProjectContextChip() {
  const { pathname } = useLocation();
  const routeLocked = isProjectRouteLocked(pathname);
  const project = useAssistantStore((s) => s.project);
  const sending = useAssistantStore((s) => s.sending);
  const referenceProjects = useAssistantStore((s) => s.referenceProjects);
  const toggleReferenceProject = useAssistantStore((s) => s.toggleReferenceProject);
  const projects = useProjectsStore((s) => s.projects);
  const loadProjects = useProjectsStore((s) => s.load);

  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [popoverTab, setPopoverTab] = useState<"project" | "references">("project");
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);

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
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        setOpen(false);
        triggerRef.current?.focus();
      }
    };
    document.addEventListener("mousedown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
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

  const toggleOpen = () => {
    setQuery("");
    setPopoverTab("project");
    setOpen((v) => !v);
  };

  if (!resolvedProject) {
    return (
      <div ref={rootRef} className="relative">
        <button
          ref={triggerRef}
          type="button"
          aria-haspopup="dialog"
          aria-expanded={open}
          onClick={toggleOpen}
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

  const referencesSection = (
    <>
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
                  aria-pressed={selected}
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
    </>
  );

  return (
    <div ref={rootRef} className="relative">
      <button
        ref={triggerRef}
        type="button"
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={toggleOpen}
        className="inline-flex max-w-[235px] items-center gap-1.5 rounded-md border border-border bg-accent/50 px-2 py-1 text-xs text-foreground transition-colors hover:bg-accent"
        title={
          routeLocked
            ? `Bound to ${resolvedProject.name} (open in Studio). Click to attach read-only reference projects.`
            : `Working on ${resolvedProject.name}. Click to switch project or attach read-only references.`
        }
      >
        {routeLocked ? (
          <Lock className="size-3 shrink-0 text-amber-600" />
        ) : (
          <FolderKanban className="size-3 shrink-0 text-primary" />
        )}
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
          {routeLocked ? (
            <>
              <div className="mb-2 rounded-md border bg-muted/40 px-2 py-1.5 text-[11px]">
                <div className="flex items-center gap-1 font-medium text-foreground">
                  <Lock className="size-3 text-amber-600" />
                  <span>Active project: {resolvedProject.name}</span>
                </div>
                <p className="mt-0.5 text-[10px] text-muted-foreground">
                  Locked to the open Studio project. Open another project to switch.
                </p>
              </div>
              {referencesSection}
            </>
          ) : (
            <>
              <div role="tablist" aria-label="Project context options" className="mb-2 grid grid-cols-2 gap-1 rounded-md bg-muted p-0.5 text-[11px]">
                <button
                  type="button"
                  role="tab"
                  aria-selected={popoverTab === "project"}
                  onClick={() => {
                    setQuery("");
                    setPopoverTab("project");
                  }}
                  className={
                    popoverTab === "project"
                      ? "rounded-sm bg-background px-2 py-1 font-medium text-foreground shadow-xs"
                      : "rounded-sm px-2 py-1 text-muted-foreground hover:text-foreground"
                  }
                >
                  Switch project
                </button>
                <button
                  type="button"
                  role="tab"
                  aria-selected={popoverTab === "references"}
                  onClick={() => {
                    setQuery("");
                    setPopoverTab("references");
                  }}
                  className={
                    popoverTab === "references"
                      ? "rounded-sm bg-background px-2 py-1 font-medium text-foreground shadow-xs"
                      : "rounded-sm px-2 py-1 text-muted-foreground hover:text-foreground"
                  }
                >
                  {referenceProjects.length > 0 ? `References (${referenceProjects.length})` : "References"}
                </button>
              </div>

              {popoverTab === "project" ? (
                <>
                  <div className="mb-2 flex items-center justify-between gap-2 rounded-md border bg-muted/40 px-2 py-1.5 text-[11px]">
                    <span className="truncate font-medium text-foreground">Active: {resolvedProject.name}</span>
                    <button
                      type="button"
                      aria-label="Clear selected project"
                      onClick={() => {
                        syncRouteProject(null);
                        setOpen(false);
                      }}
                      className="inline-flex shrink-0 items-center gap-0.5 rounded px-1 py-0.5 text-[10px] text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
                    >
                      <X className="size-3" />
                      <span>Clear</span>
                    </button>
                  </div>
                  {sending && (
                    <p className="mb-2 px-1 text-[10px] text-amber-600 dark:text-amber-400">
                      Switching project will stop the current reply.
                    </p>
                  )}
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
                      choices.items.map((p) => {
                        const isActive = p.id === resolvedProject.id;
                        return (
                          <button
                            key={p.id}
                            type="button"
                            aria-current={isActive ? "true" : undefined}
                            onClick={() => {
                              if (!isActive) {
                                syncRouteProject({ id: p.id, name: p.name, kind: p.kind });
                              }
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
                            {isActive && <Check className="size-3 shrink-0 text-emerald-600" />}
                          </button>
                        );
                      })
                    )}
                    {choices.truncated && (
                      <p className="px-2 pt-1 text-[10px] text-muted-foreground">
                        Showing {choices.items.length} of {choices.total} — type to filter.
                      </p>
                    )}
                  </div>
                </>
              ) : (
                referencesSection
              )}
            </>
          )}
        </div>
      )}
    </div>
  );
}

/** Project context chip above the composer input (bound to the open Studio project or chosen project outside Studio). */
export function ComposerBar() {
  return (
    <div className="flex flex-wrap items-center justify-end gap-2 border-t bg-muted/20 px-2.5 py-1.5">
      <ProjectContextChip />
    </div>
  );
}

/** Interactive question card rendered below an assistant discovery message (with manual "Other" input). */
