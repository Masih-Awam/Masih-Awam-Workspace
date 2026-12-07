import {
  lazy,
  Suspense,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import {
  Check,
  ChevronDown,
  ClipboardList,
  Eye,
  FolderKanban,
  Lock,
  MessageSquare,
  Plus,
  Search,
  X } from "lucide-react";
import { saveConnection } from "@/adapters/data-api";
import { Input } from "@/components/ui/input";
import {
  filterProjectsForPicker } from "@/domain/assistant";
import { cn } from "@/lib/utils";
import { kindLabel, techLabel, type ProjectKind } from "@/domain/project";
import { useAssistantStore } from "@/store/assistant-store";
import { useProjectsStore } from "@/store/projects-store";

const NewProjectWizard = lazy(() =>
  import("@/features/projects/NewProjectWizard").then((module) => ({ default: module.NewProjectWizard })),
);

export function ProjectContextChip({ onUserSelect }: { onUserSelect: () => void }) {
  const mode = useAssistantStore((s) => s.mode);
  const activeId = useAssistantStore((s) => s.activeId);
  const project = useAssistantStore((s) => s.project);
  const setProject = useAssistantStore((s) => s.setProject);
  const referenceProjects = useAssistantStore((s) => s.referenceProjects);
  const toggleReferenceProject = useAssistantStore((s) => s.toggleReferenceProject);
  const projects = useProjectsStore((s) => s.projects);
  const loadProjects = useProjectsStore((s) => s.load);
  const createProject = useProjectsStore((s) => s.createProject);

  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [wizardOpen, setWizardOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);

  const isLocked = Boolean(activeId && project);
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

  const { items, total, truncated } = useMemo(
    () =>
      isLocked
        ? filterProjectsForPicker(
            "chat",
            projects.filter((p) => p.id !== project?.id),
            query,
          )
        : filterProjectsForPicker(mode, projects, query),
    [isLocked, mode, project?.id, projects, query],
  );

  return (
    <div ref={rootRef} className="relative">
      <button
        type="button"
        onClick={() => {
          setQuery("");
          setOpen((v) => !v);
        }}
        className={cn(
          "inline-flex max-w-[235px] items-center gap-1.5 rounded-md border px-2 py-1 text-xs transition-colors hover:bg-accent",
          resolvedProject
            ? "border-border bg-accent/50 text-foreground"
            : "border-amber-500/60 bg-amber-500/5 text-amber-700 dark:text-amber-400",
        )}
        title={
          isLocked && resolvedProject
            ? `Write-locked to ${resolvedProject.name}. Click to attach read-only reference projects.`
            : resolvedProject
              ? `Project context: ${resolvedProject.name}`
              : "Select a project before starting a chat"
        }
      >
        {isLocked ? <Lock className="size-3 shrink-0 text-amber-600" /> : <FolderKanban className="size-3 shrink-0" />}
        <span className="truncate">{resolvedProject ? resolvedProject.name : "Select project"}</span>
        {resolvedProject?.kind && (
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
          {isLocked && resolvedProject && (
            <div className="mb-2 rounded-md border bg-muted/40 px-2 py-1.5 text-[11px]">
              <div className="flex items-center gap-1 font-medium text-foreground">
                <Lock className="size-3 text-amber-600" />
                <span>Writable (locked): {resolvedProject.name}</span>
              </div>
              <p className="mt-0.5 text-[10px] text-muted-foreground">Start a new chat to edit another project.</p>
            </div>
          )}

          <div className="relative mb-2">
            <Search className="pointer-events-none absolute top-2 left-2 size-3.5 text-muted-foreground" />
            <Input
              autoFocus
              aria-label={isLocked ? "Search read-only references" : "Search projects"}
              placeholder={isLocked ? "Search read-only references..." : "Search projects..."}
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              className="h-7 pl-7 text-xs"
            />
          </div>

          <div className="grid max-h-48 gap-0.5 overflow-y-auto">
            {!isLocked && project && !query.trim() && (
              <button
                type="button"
                onClick={() => {
                  onUserSelect();
                  setProject(null);
                  setOpen(false);
                }}
                className="flex items-center justify-between rounded px-2 py-1.5 text-left text-xs text-muted-foreground hover:bg-accent hover:text-foreground"
              >
                <span>No project (general)</span>
                <X className="size-3" />
              </button>
            )}

            {items.length === 0 ? (
              <p className="px-2 py-2 text-xs text-muted-foreground">
                {query.trim() ? "No matching projects." : "No other projects."}
              </p>
            ) : (
              <>
                <p className="px-2 py-0.5 text-[10px] font-medium uppercase tracking-wide text-muted-foreground">
                  {isLocked ? "Read-only references" : query.trim() ? "Matches" : "Recent"}
                </p>
                {items.map((p) => {
                  const selected = isLocked
                    ? referenceProjects.some((r) => r.id === p.id)
                    : project?.id === p.id;
                  return (
                    <button
                      key={p.id}
                      type="button"
                      onClick={() => {
                        if (isLocked) {
                          toggleReferenceProject({ id: p.id, name: p.name, kind: p.kind });
                        } else {
                          onUserSelect();
                          setProject({ id: p.id, name: p.name, kind: p.kind });
                          setOpen(false);
                        }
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
                      {selected ? (
                        <Check className="size-3 shrink-0 text-emerald-600" />
                      ) : isLocked ? (
                        <Eye className="size-3 shrink-0 opacity-40" />
                      ) : null}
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

          {!isLocked && (
            <div className="mt-1.5 border-t pt-1.5">
              <button
                type="button"
                onClick={() => {
                  setOpen(false);
                  setWizardOpen(true);
                }}
                className="flex w-full items-center gap-1.5 rounded px-2 py-1.5 text-left text-xs font-medium hover:bg-accent"
              >
                <Plus className="size-3.5" /> Create new project
              </button>
            </div>
          )}
        </div>
      )}

      {wizardOpen && (
        <Suspense fallback={null}>
          <NewProjectWizard
            databaseProjects={projects.filter((p) => p.kind === "database")}
            onClose={() => setWizardOpen(false)}
            onCreate={async (input, password) => {
              const result = await createProject(input);
              if (!result.ok) return result.message;
              if (input.database) await saveConnection(result.project.id, input.database, password);
              onUserSelect();
              setProject({ id: result.project.id, name: result.project.name, kind: result.project.kind });
              setWizardOpen(false);
              return null;
            }}
          />
        </Suspense>
      )}
    </div>
  );
}

/** Claude Code-style mode toggle (`Chat` | `Plan`) + optional project chip above the input. */
export function ComposerBar({ onUserSelectProject }: { onUserSelectProject: () => void }) {
  const mode = useAssistantStore((s) => s.mode);
  const setMode = useAssistantStore((s) => s.setMode);
  const sending = useAssistantStore((s) => s.sending);

  return (
    <div className="flex flex-wrap items-center justify-between gap-2 border-t bg-muted/20 px-2.5 py-1.5">
      <div role="tablist" aria-label="Assistant mode" className="inline-flex rounded-md border bg-background p-0.5">
        <button
          type="button"
          role="tab"
          aria-selected={mode === "chat"}
          disabled={sending}
          onClick={() => setMode("chat")}
          className={cn(
            "inline-flex items-center gap-1 rounded px-2 py-0.5 text-xs font-medium transition-colors",
            mode === "chat" ? "bg-accent text-foreground" : "text-muted-foreground hover:text-foreground",
          )}
        >
          <MessageSquare className="size-3" /> Chat
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={mode === "planner"}
          disabled={sending}
          onClick={() => setMode("planner")}
          className={cn(
            "inline-flex items-center gap-1 rounded px-2 py-0.5 text-xs font-medium transition-colors",
            mode === "planner" ? "bg-accent text-foreground" : "text-muted-foreground hover:text-foreground",
          )}
        >
          <ClipboardList className="size-3" /> Plan
        </button>
      </div>
      <ProjectContextChip onUserSelect={onUserSelectProject} />
    </div>
  );
}

/** Interactive question card rendered below an assistant discovery message (with manual "Other" input). */
