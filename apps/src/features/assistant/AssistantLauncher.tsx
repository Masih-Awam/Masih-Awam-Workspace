import {
  lazy,
  Suspense,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ClipboardEvent,
  type DragEvent,
  type FormEvent,
  type KeyboardEvent,
  type PointerEvent as ReactPointerEvent,
  type ReactNode,
} from "react";
import { useLocation } from "react-router-dom";
import {
  AlertTriangle,
  ArrowDown,
  Check,
  ChevronDown,
  ClipboardList,
  Copy,
  Crosshair,
  Download,
  Eye,
  FileText,
  FolderKanban,
  GripVertical,
  History,
  Loader2,
  Lock,
  Maximize2,
  MessageSquare,
  MessageSquarePlus,
  Minimize2,
  Paperclip,
  Pencil,
  Plus,
  Search,
  SendHorizontal,
  Sparkles,
  Square,
  Trash2,
  Unlink,
  X,
} from "lucide-react";
import { saveConnection } from "@/adapters/data-api";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import {
  ACCEPTED_ATTACHMENT_EXTENSIONS,
  activeProjectIdFromPath,
  canApprove,
  compactErrorSummary,
  connectUrl,
  displayTextForChat,
  extractHexColors,
  filterProjectsForPicker,
  focusOf,
  formatQuestionAnswers,
  IMAGE_GENERATOR_UNAVAILABLE,
  inferAttachmentMime,
  isApprovalMarker,
  parsePersistedError,
  parseQuestions,
  parseScreens,
  parseShell,
  parseSpecBlocks,
  recommendedAnswers,
  SPEC_PHASES,
  specMarkdown,
  uiuxScreenIssues,
  type AssistantMessage,
  type AssistantQuestion,
  type ChatAttachment,
  type QuestionAnswer,
  type Spec,
  type SpecPhase,
} from "@/domain/assistant";
import { cn } from "@/lib/utils";
import { clampFloatingPosition, formatAnnotationsMarkdown } from "@/domain/ui-annotations";
import { kindLabel, techLabel, type ProjectKind } from "@/domain/project";
import { copyTextSafe, useAnnotationStore } from "@/store/annotation-store";
import { useAssistantStore } from "@/store/assistant-store";
import { useProjectsStore } from "@/store/projects-store";
import { MarkdownText } from "./MarkdownText";

const NewProjectWizard = lazy(() =>
  import("@/features/projects/NewProjectWizard").then((module) => ({ default: module.NewProjectWizard })),
);

function AssistantLogoMark({ className = "size-6" }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" fill="none" className={className} aria-hidden="true">
      <rect x="3.6" y="9.6" width="6" height="12.4" rx="3" stroke="currentColor" strokeWidth="2.1" />
      <rect x="5.9" y="13.6" width="1.4" height="4.4" rx="0.7" fill="currentColor" />
      <circle cx="13.4" cy="21" r="1.2" fill="currentColor" />
      <circle cx="16.4" cy="21" r="1.2" fill="currentColor" />
      <circle cx="19.4" cy="21" r="1.2" fill="currentColor" />
      <path
        d="M23.2 12.6V22M23.2 15.2C23.4 13.4 24.7 12.6 26.2 12.6C28 12.6 28.9 13.7 28.9 15.6V22"
        stroke="currentColor"
        strokeWidth="2.1"
        strokeLinecap="butt"
        strokeLinejoin="round"
      />
    </svg>
  );
}

/** Compact Linear-style inline system signal strip (no heavy fills or nested chrome). */
function InlineNotice({
  tone,
  title,
  reason,
  actions,
  className,
}: {
  tone: "warning" | "error";
  title: string;
  reason?: string;
  actions?: ReactNode;
  className?: string;
}) {
  return (
    <div role="alert" className={cn("rounded-md border border-border/80 bg-muted/25 px-3 py-2 text-xs", className)}>
      <div className="flex items-start gap-2">
        <AlertTriangle
          className={cn(
            "mt-0.5 size-3.5 shrink-0",
            tone === "warning" ? "text-amber-600 dark:text-amber-400" : "text-destructive",
          )}
        />
        <div className="min-w-0 flex-1">
          <p className="font-medium leading-snug text-foreground">{title}</p>
          {reason && <p className="mt-0.5 break-words font-mono text-[11px] leading-snug text-muted-foreground">{reason}</p>}
        </div>
      </div>
      {actions && <div className="mt-2 flex flex-wrap items-center gap-1.5 pl-5">{actions}</div>}
    </div>
  );
}

/** Assistant replies render XSS-safe Markdown; user messages stay plain text. */
function Bubble({
  role,
  content,
  pending,
  isLatestApplied,
  suppressError,
  onReviewSpec,
  onApproveSpec,
}: {
  role: AssistantMessage["role"];
  content: string;
  pending?: boolean;
  isLatestApplied?: boolean;
  suppressError?: boolean;
  onReviewSpec?: (phase: SpecPhase) => void;
  onApproveSpec?: () => void;
}) {
  const mine = role === "user";
  const text = mine ? content : displayTextForChat(content);
  const persistedError = useMemo(() => (mine ? null : parsePersistedError(content).error), [mine, content]);
  const activeError = suppressError ? null : persistedError;
  const errorSummary = useMemo(
    () => (activeError ? compactErrorSummary(activeError.code, activeError.detail) : null),
    [activeError],
  );
  const screens = useMemo(() => (mine ? [] : parseScreens(content)), [mine, content]);
  const shell = useMemo(() => (mine ? null : parseShell(content)), [mine, content]);
  const specBlocks = useMemo(() => (mine ? [] : parseSpecBlocks(content)), [mine, content]);
  const activeProject = useAssistantStore((s) => s.project);
  const spec = useAssistantStore((s) => s.spec);
  const sending = useAssistantStore((s) => s.sending);
  const applyScreens = useAssistantStore((s) => s.applyScreens);
  const projects = useProjectsStore((s) => s.projects);
  const boundProject = useMemo(
    () => (activeProject ? projects.find((p) => p.id === activeProject.id) : undefined),
    [activeProject, projects],
  );
  const allSavedInProject = useMemo(() => {
    if (!boundProject || (boundProject.kind !== "uiux" && boundProject.kind !== "frontend") || screens.length === 0) return false;
    const savedRoutes = new Set(
      boundProject.elements.filter((e) => e.kind === "screen").map((e) => (e.route ?? "").toLowerCase()),
    );
    const names = (kind: string) => new Set(boundProject.elements.filter((e) => e.kind === kind).map((e) => e.name.toLowerCase()));
    const blocks = names("block");
    const screenNames = names("screen");
    // A model is in the project when every screen and block it describes is.
    return screens.every((s) =>
      s.model
        ? (s.model.screens ?? []).every((sc) =>
            sc.route
              ? savedRoutes.has((sc.route.startsWith("/") ? sc.route : `/${sc.route}`).toLowerCase())
              : screenNames.has(sc.name.replace(/[^A-Za-z0-9_]+/g, "").toLowerCase()),
          ) &&
          (s.model.blocks ?? []).every((b) => blocks.has(b.name.replace(/[^A-Za-z0-9_]+/g, "").toLowerCase()))
        : savedRoutes.has(s.route.toLowerCase()),
    );
  }, [boundProject, screens]);
  const validationIssues = useMemo(() => {
    if (!isLatestApplied || !boundProject || boundProject.kind !== "uiux" || screens.length === 0) return null;
    return uiuxScreenIssues(boundProject, projects);
  }, [isLatestApplied, boundProject, projects, screens.length]);
  if (mine && isApprovalMarker(content)) {
    return (
      <div className="flex justify-center py-0.5">
        <span className="inline-flex items-center gap-1.5 rounded-full border bg-muted/40 px-2.5 py-0.5 text-[11px] font-medium text-muted-foreground">
          <Check className="size-3 text-emerald-600" />
          <span>{content.trim().slice(1, -1)}</span>
        </span>
      </div>
    );
  }
  if (!mine && !pending && !text && screens.length === 0 && specBlocks.length === 0 && !activeError) return null;
  if (!mine && pending && !text && specBlocks.length === 0) return null;
  if (!mine && !text && screens.length === 0 && specBlocks.length === 0 && errorSummary && activeError) {
    return (
      <InlineNotice
        tone={activeError.code === IMAGE_GENERATOR_UNAVAILABLE ? "warning" : "error"}
        title={errorSummary.title}
        reason={errorSummary.reason}
      />
    );
  }
  return (
    <div className={cn("flex", mine ? "justify-end" : "justify-start")}>
      <div
        className={cn(
          "max-w-[85%] rounded-lg px-3 py-2 text-sm leading-relaxed break-words",
          mine ? "whitespace-pre-wrap bg-primary text-primary-foreground" : "border bg-card",
        )}
      >
        {mine ? text : text ? <MarkdownText text={text} /> : null}
        {errorSummary && activeError && (
          <InlineNotice
            tone={activeError.code === IMAGE_GENERATOR_UNAVAILABLE ? "warning" : "error"}
            title={errorSummary.title}
            reason={errorSummary.reason}
            className={text ? "mt-2" : undefined}
          />
        )}
        {specBlocks.length > 0 && (
          <div className={cn("flex flex-col gap-2", text && "mt-2 border-t pt-2")}>
            {specBlocks.map((blk) => {
              const phaseLabel = SPEC_PHASES.find((p) => p.id === blk.phase)?.label ?? blk.phase;
              const approvable = !pending && !sending && canApprove(spec) && spec?.phase === blk.phase;
              const liveBody = (isLatestApplied || spec?.phase === blk.phase) ? spec?.[blk.phase]?.trim() : undefined;
              const liveLines = liveBody ? liveBody.split(/\r?\n/) : null;
              const liveHeading =
                liveLines?.find((l) => /^#{1,3}\s+/.test(l.trim()))?.replace(/^#+\s*/, "").trim() ?? blk.heading;
              const liveLineCount = liveLines ? liveLines.length : blk.lineCount;
              return (
                <div key={`${blk.phase}-${blk.heading}`} className="rounded-md border bg-muted/30 p-2.5 text-xs">
                  <div className="flex items-center justify-between gap-2">
                    <span className="inline-flex items-center gap-1.5 font-semibold text-foreground">
                      <FileText className="size-3.5 text-primary" />
                      <span>{phaseLabel} Spec</span>
                    </span>
                    <span className="text-[11px] text-muted-foreground">{liveLineCount} lines</span>
                  </div>
                  <p className="mt-1 truncate font-medium text-foreground/90">{liveHeading}</p>
                  <div className="mt-2 flex flex-wrap gap-1.5">
                    {onReviewSpec && (
                      <Button type="button" size="sm" variant="outline" className="h-7 px-2 text-xs" onClick={() => onReviewSpec(blk.phase)}>
                        <Pencil className="size-3" /> Review & Edit
                      </Button>
                    )}
                    {approvable && onApproveSpec && (
                      <Button type="button" size="sm" className="h-7 px-2.5 text-xs" onClick={onApproveSpec}>
                        <Check className="size-3" /> Approve & Build
                      </Button>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        )}
        {screens.length > 0 && (
          <div className={cn("flex flex-col gap-1", text && "mt-2 border-t pt-2")}>
            <div className="flex items-center justify-between gap-2">
              <p className="text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">
                {allSavedInProject
                  ? `Saved to project (${screens.length} ${screens.length === 1 ? "screen" : "screens"})`
                  : `Generated (${screens.length} ${screens.length === 1 ? "screen" : "screens"}) — not yet saved`}
              </p>
              {!allSavedInProject && !pending && (
                <button
                  type="button"
                  disabled={sending}
                  onClick={() => void applyScreens(screens, shell)}
                  className="rounded border border-primary/40 bg-primary/10 px-1.5 py-0.5 text-[10px] font-medium text-primary hover:bg-primary/20 disabled:opacity-50"
                >
                  Apply to Project
                </button>
              )}
            </div>
            {screens.map((s) => (
              <div key={`${s.route}:${s.name}`} className="flex items-center gap-1.5 text-xs">
                <Check className={cn("size-3.5 shrink-0", allSavedInProject ? "text-emerald-600" : "text-muted-foreground")} />
                <span className="font-medium">{s.name}</span>
                <span className="text-muted-foreground">{s.route}</span>
              </div>
            ))}
            {validationIssues !== null && (
              <p
                className={cn(
                  "mt-1 border-t pt-1.5 text-xs font-medium",
                  validationIssues.length === 0 ? "text-emerald-600" : "text-amber-600",
                )}
              >
                {validationIssues.length === 0
                  ? "Done · 0 errors, 0 warnings — ready to review in Studio."
                  : `Done with ${validationIssues.length} validation issue(s).`}
              </p>
            )}
          </div>
        )}
      </div>
    </div>
  );
}

function ConnectPrompt() {
  const location = useLocation();
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center">
      <p className="text-sm font-medium">Connect your Masih Awam account</p>
      <p className="text-xs text-muted-foreground">
        The assistant runs on Masih Awam. Sign in there once; your Workspace keeps the connection on its server.
      </p>
      <Button asChild size="sm">
        <a href={connectUrl(location.pathname + location.search)}>Connect</a>
      </Button>
    </div>
  );
}

/** Optional searchable project context chip (recent 5 by default, search across thousands, or create inline). */
function ProjectContextChip({ onUserSelect }: { onUserSelect: () => void }) {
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
function ComposerBar({ onUserSelectProject }: { onUserSelectProject: () => void }) {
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
function QuestionCard({
  questions,
  disabled,
  onSubmit,
}: {
  questions: readonly AssistantQuestion[];
  disabled: boolean;
  onSubmit: (reply: string) => void;
}) {
  const [answers, setAnswers] = useState<QuestionAnswer[]>(() => questions.map(() => ({ selected: [], other: "" })));
  const [otherOpen, setOtherOpen] = useState<boolean[]>(() => questions.map(() => false));

  const toggleOption = (qi: number, opt: string, multi?: boolean) => {
    setAnswers((prev) =>
      prev.map((a, idx) => {
        if (idx !== qi) return a;
        if (multi) {
          const exists = a.selected.includes(opt);
          return { ...a, selected: exists ? a.selected.filter((x) => x !== opt) : [...a.selected, opt] };
        }
        return { selected: [opt], other: "" };
      }),
    );
    if (!multi) {
      setOtherOpen((prev) => prev.map((v, idx) => (idx === qi ? false : v)));
    }
  };

  const toggleOther = (qi: number, multi?: boolean) => {
    setOtherOpen((prev) => prev.map((v, idx) => (idx === qi ? !v : v)));
    if (!multi) {
      setAnswers((prev) => prev.map((a, idx) => (idx === qi ? { ...a, selected: [] } : a)));
    }
  };

  const setOtherText = (qi: number, text: string) => {
    setAnswers((prev) => prev.map((a, idx) => (idx === qi ? { ...a, other: text } : a)));
  };

  const answeredCount = answers.filter((a) => a.selected.length > 0 || a.other.trim() !== "").length;
  const hasAny = answeredCount > 0;
  const hasRecommended = questions.some((q) => q.options.some((o) => o.startsWith("(Recommended)")));

  return (
    <div className="max-h-[45%] overflow-y-auto border-t bg-muted/20 p-3">
      <div className="mb-2 flex items-center justify-between gap-2">
        <span className="text-xs font-semibold">Questions to confirm</span>
        <span className="text-[11px] tabular-nums text-muted-foreground">
          {answeredCount}/{questions.length} answered
        </span>
      </div>
      <div className="grid gap-3 rounded-lg border bg-card p-3">
      {questions.map((q, qi) => {
        const a = answers[qi] ?? { selected: [], other: "" };
        const isOther = otherOpen[qi] ?? false;
        return (
          <div key={q.question} className="grid gap-1.5">
            <p className="text-xs font-medium">
              {qi + 1}. {q.question}
              {q.multiSelect && <span className="ml-1.5 font-normal text-muted-foreground">(select all that apply)</span>}
            </p>
            <div role={q.multiSelect ? "group" : "radiogroup"} aria-label={q.question} className="grid gap-1">
              {q.options.map((opt) => {
                const active = a.selected.includes(opt);
                const recommended = opt.startsWith("(Recommended)");
                const label = recommended ? opt.replace(/^\(Recommended\)\s*/, "") : opt;
                const hexColors = extractHexColors(label);
                return (
                  <button
                    key={opt}
                    type="button"
                    role={q.multiSelect ? "checkbox" : "radio"}
                    aria-checked={active}
                    disabled={disabled}
                    onClick={() => toggleOption(qi, opt, q.multiSelect)}
                    className={cn(
                      "flex items-center justify-between gap-2 rounded border px-2.5 py-1.5 text-left text-xs transition-colors",
                      active ? "border-primary bg-accent font-medium" : "hover:bg-accent/50",
                    )}
                  >
                    <span className="flex min-w-0 items-center gap-2">
                      <span
                        className={cn(
                          "flex size-3.5 shrink-0 items-center justify-center border",
                          q.multiSelect ? "rounded-[3px]" : "rounded-full",
                          active ? "border-primary bg-primary text-primary-foreground" : "border-muted-foreground/50",
                        )}
                      >
                        {active && <Check className="size-2.5" />}
                      </span>
                      <span className="break-words">{label}</span>
                      {hexColors.length > 0 && (
                        <span className="inline-flex shrink-0 items-center gap-0.5" aria-hidden="true">
                          {hexColors.map((hex) => (
                            <span
                              key={hex}
                              title={hex}
                              className="size-3 rounded-[3px] border border-black/15 dark:border-white/20"
                              style={{ backgroundColor: hex }}
                            />
                          ))}
                        </span>
                      )}
                    </span>
                    {recommended && (
                      <span className="shrink-0 rounded bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground">
                        Recommended
                      </span>
                    )}
                  </button>
                );
              })}
              <button
                type="button"
                role={q.multiSelect ? "checkbox" : "radio"}
                aria-checked={isOther || a.other.trim() !== ""}
                disabled={disabled}
                onClick={() => toggleOther(qi, q.multiSelect)}
                className={cn(
                  "flex items-center gap-2 rounded border px-2.5 py-1.5 text-left text-xs transition-colors",
                  isOther || a.other.trim() ? "border-primary bg-accent font-medium" : "hover:bg-accent/50",
                )}
              >
                <span
                  className={cn(
                    "flex size-3.5 shrink-0 items-center justify-center border",
                    q.multiSelect ? "rounded-[3px]" : "rounded-full",
                    isOther || a.other.trim() ? "border-primary bg-primary text-primary-foreground" : "border-muted-foreground/50",
                  )}
                >
                  {(isOther || a.other.trim()) && <Check className="size-2.5" />}
                </span>
                <span>Other (type your own)</span>
              </button>
              {(isOther || a.other.trim() !== "") && (
                <Input
                  autoFocus
                  disabled={disabled}
                  aria-label={`Custom answer for: ${q.question}`}
                  placeholder="Type your answer..."
                  value={a.other}
                  onChange={(e) => setOtherText(qi, e.target.value)}
                  className="mt-1 h-7 text-xs"
                />
              )}
            </div>
          </div>
        );
      })}
      <div className="flex flex-wrap items-center gap-2">
        <Button
          type="button"
          size="sm"
          className="flex-1"
          disabled={disabled || !hasAny}
          onClick={() => onSubmit(formatQuestionAnswers(questions, answers))}
        >
          Submit answers
        </Button>
        {hasRecommended && (
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={disabled}
            onClick={() => onSubmit(formatQuestionAnswers(questions, recommendedAnswers(questions)))}
          >
            <Sparkles className="size-3" /> Use recommended
          </Button>
        )}
      </div>
      </div>
    </div>
  );
}

function Chat({
  onUserSelectProject,
  onOpenSpec,
  focusSignal,
}: {
  onUserSelectProject: () => void;
  onOpenSpec: (phase: SpecPhase) => void;
  focusSignal: number;
}) {
  const mode = useAssistantStore((s) => s.mode);
  const setMode = useAssistantStore((s) => s.setMode);
  const project = useAssistantStore((s) => s.project);
  const messages = useAssistantStore((s) => s.messages);
  const draft = useAssistantStore((s) => s.draft);
  const activity = useAssistantStore((s) => s.activity);
  const activitySteps = useAssistantStore((s) => s.activitySteps);
  const sending = useAssistantStore((s) => s.sending);
  const error = useAssistantStore((s) => s.error);
  const imageIssue = useAssistantStore((s) => s.imageIssue);
  const continueWithoutImages = useAssistantStore((s) => s.continueWithoutImages);
  const dismissImageIssue = useAssistantStore((s) => s.dismissImageIssue);
  const send = useAssistantStore((s) => s.send);
  const approve = useAssistantStore((s) => s.approve);
  const stop = useAssistantStore((s) => s.stop);
  const composerDraft = useAssistantStore((s) => s.composerDraft);
  const setComposerDraft = useAssistantStore((s) => s.setComposerDraft);
  const input = useAssistantStore((s) => s.composerInput);
  const setInput = useAssistantStore((s) => s.setComposerInput);
  const lastFailedInput = useAssistantStore((s) => s.lastFailedInput);
  const retryLastFailed = useAssistantStore((s) => s.retryLastFailed);
  const [attachments, setAttachments] = useState<ChatAttachment[]>([]);
  const [attachError, setAttachError] = useState<string | null>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const [showJump, setShowJump] = useState(false);
  const scroller = useRef<HTMLDivElement>(null);
  // The chat follows new text only while the person is at the bottom: scrolling up to read stays where it is.
  const following = useRef(true);
  const textareaRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    if (focusSignal > 0) textareaRef.current?.focus();
  }, [focusSignal]);

  useEffect(() => {
    if (!composerDraft) return;
    const raf = requestAnimationFrame(() => {
      const prev = useAssistantStore.getState().composerInput;
      setInput(prev.trim() ? `${prev.trim()}\n\n${composerDraft}` : composerDraft);
      setComposerDraft(null);
      textareaRef.current?.focus();
    });
    return () => cancelAnimationFrame(raf);
  }, [composerDraft, setComposerDraft, setInput]);

  useEffect(() => {
    const box = scroller.current;
    if (!box) return;
    if (messages[messages.length - 1]?.role === "user") {
      following.current = true;
    }
    if (following.current) box.scrollTop = box.scrollHeight;
  }, [messages, draft, activity]);

  const addFiles = useCallback((files: FileList | File[]) => {
    setAttachError(null);
    const list = Array.from(files);
    for (const file of list) {
      const mimeType = inferAttachmentMime(file);
      if (!mimeType) {
        setAttachError(`Unsupported file: ${file.name}. Use PNG, JPG, WebP, GIF, TXT, MD, or PDF.`);
        continue;
      }
      if (file.size > 10 * 1024 * 1024) {
        setAttachError(`${file.name} exceeds the 10 MB limit.`);
        continue;
      }
      const reader = new FileReader();
      reader.onload = () => {
        const result = typeof reader.result === "string" ? reader.result : "";
        const comma = result.indexOf(",");
        const data = comma >= 0 ? result.slice(comma + 1) : result;
        if (!data) return;
        const previewUrl = mimeType.startsWith("image/") ? result : undefined;
        setAttachments((prev) => {
          if (prev.length >= 5) {
            setAttachError("At most 5 attachments per message.");
            return prev;
          }
          return [...prev, { name: file.name, mimeType, data, ...(previewUrl ? { previewUrl } : {}) }];
        });
      };
      reader.readAsDataURL(file);
    }
  }, []);

  const onPaste = (event: ClipboardEvent<HTMLTextAreaElement>) => {
    const items = event.clipboardData?.items;
    if (!items) return;
    const files: File[] = [];
    for (const item of Array.from(items)) {
      if (item.kind === "file") {
        const f = item.getAsFile();
        if (f) files.push(f);
      }
    }
    if (files.length > 0) {
      event.preventDefault();
      addFiles(files);
    }
  };

  const onDrop = (event: DragEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (event.dataTransfer?.files?.length) {
      addFiles(event.dataTransfer.files);
    }
  };

  const submit = (event?: FormEvent) => {
    event?.preventDefault();
    if (!project || (!input.trim() && attachments.length === 0) || sending) return;
    const text = input;
    const toSend = attachments;
    setInput("");
    setAttachments([]);
    setAttachError(null);
    following.current = true;
    setShowJump(false);
    void send(text, undefined, undefined, toSend);
  };

  const jumpToLatest = () => {
    const box = scroller.current;
    if (!box) return;
    following.current = true;
    setShowJump(false);
    box.scrollTo({ top: box.scrollHeight, behavior: "smooth" });
  };

  const onKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (event.key === "Tab" && event.shiftKey && !sending) {
      event.preventDefault();
      setMode(mode === "chat" ? "planner" : "chat");
      return;
    }
    if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing) submit(event);
  };

  const lastMessage = !sending && draft === null && messages.length > 0 ? messages[messages.length - 1]! : null;
  const pendingQuestions = lastMessage?.role === "assistant" ? parseQuestions(lastMessage.content) : [];

  return (
    <>
      <div className="relative flex min-h-0 flex-1 flex-col">
      <div
        ref={scroller}
        className="flex-1 overflow-y-auto"
        onScroll={(event) => {
          const box = event.currentTarget;
          const atBottom = box.scrollHeight - box.scrollTop - box.clientHeight < 80;
          following.current = atBottom;
          setShowJump(!atBottom && (sending || messages.length > 0));
        }}
      >
        <div className="flex flex-col gap-2.5 p-3">
          {messages.length === 0 && draft === null && (
            <div className="py-10 text-center">
              <p className="text-sm text-muted-foreground">
                {!project
                  ? "Select or create a project below to start a Chat or Plan."
                  : mode === "planner"
                    ? "Describe what to build. Plan starts with UI/UX first, then full FE & BE after your confirmation."
                    : `Ask about ${project.name}, or switch to Plan (Shift+Tab) for a spec.`}
              </p>
            </div>
          )}
          {messages.map((m, idx) => (
            <Bubble
              key={m.id}
              role={m.role}
              content={m.content}
              isLatestApplied={!sending && lastMessage?.id === m.id}
              suppressError={idx === messages.length - 1 && Boolean(imageIssue)}
              onReviewSpec={onOpenSpec}
              onApproveSpec={() => void approve()}
            />
          ))}
          {draft !== null && <Bubble role="assistant" content={draft} pending />}
          {sending && (
            <div className="grid gap-1 rounded-lg border bg-muted/30 px-3 py-2 text-xs text-muted-foreground">
              {activitySteps.slice(0, -1).map((step, idx) => (
                <div key={`${idx}-${step}`} className="flex items-center gap-2 text-[11px] text-muted-foreground/80">
                  <Check className="size-3 shrink-0 text-emerald-600" />
                  <span className="truncate">{step}</span>
                </div>
              ))}
              <div className="flex items-center gap-2 text-foreground/90">
                <Loader2 className="size-3.5 shrink-0 animate-spin text-primary" />
                <span className="truncate">{activity ?? "Working..."}</span>
              </div>
            </div>
          )}
          {error && (
            <InlineNotice
              tone="error"
              title="Request failed"
              reason={error.replace(/\.+$/, "")}
              actions={
                lastFailedInput && !sending ? (
                  <Button type="button" size="sm" variant="outline" className="h-6 px-2 text-[11px]" onClick={() => void retryLastFailed()}>
                    Retry
                  </Button>
                ) : undefined
              }
            />
          )}
          {imageIssue && (() => {
            const summary = compactErrorSummary(IMAGE_GENERATOR_UNAVAILABLE, imageIssue);
            return (
              <InlineNotice
                tone="warning"
                title={summary.title}
                reason={summary.reason}
                actions={
                  <>
                    <Button type="button" size="sm" variant="secondary" className="h-6 px-2 text-[11px]" disabled={sending} onClick={() => void continueWithoutImages()}>
                      Continue without images
                    </Button>
                    <Button type="button" size="sm" variant="ghost" className="h-6 px-2 text-[11px] text-muted-foreground" disabled={sending} onClick={dismissImageIssue}>
                      Dismiss
                    </Button>
                  </>
                }
              />
            );
          })()}
        </div>
      </div>
      {showJump && (
        <button
          type="button"
          onClick={jumpToLatest}
          className="absolute right-3 bottom-3 inline-flex items-center gap-1 rounded-full border bg-background/95 px-2.5 py-1 text-[11px] font-medium text-foreground shadow-md backdrop-blur hover:bg-accent"
        >
          <ArrowDown className="size-3" />
          <span>Jump to latest</span>
        </button>
      )}
      </div>
      {pendingQuestions.length > 0 && lastMessage && (
        <QuestionCard key={lastMessage.id} questions={pendingQuestions} disabled={sending} onSubmit={(reply) => void send(reply)} />
      )}
      <ComposerBar onUserSelectProject={onUserSelectProject} />
      {(attachments.length > 0 || attachError) && (
        <div className="border-t bg-muted/20 px-2.5 py-1.5">
          {attachError && <p className="mb-1 text-[11px] text-destructive">{attachError}</p>}
          {attachments.length > 0 && (
            <div className="flex flex-wrap gap-1.5">
              {attachments.map((att, idx) => (
                <div
                  key={`${att.name}-${idx}`}
                  className="flex items-center gap-1.5 rounded-md border bg-background px-2 py-1 text-xs"
                >
                  {att.previewUrl ? (
                    <img src={att.previewUrl} alt={att.name} className="size-5 rounded object-cover" />
                  ) : (
                    <FileText className="size-3.5 text-muted-foreground" />
                  )}
                  <span className="max-w-[140px] truncate">{att.name}</span>
                  <button
                    type="button"
                    aria-label={`Remove ${att.name}`}
                    onClick={() => setAttachments((prev) => prev.filter((_, i) => i !== idx))}
                    className="text-muted-foreground hover:text-foreground"
                  >
                    <X className="size-3" />
                  </button>
                </div>
              ))}
            </div>
          )}
        </div>
      )}
      <form
        onSubmit={submit}
        onDragOver={(e) => e.preventDefault()}
        onDrop={onDrop}
        className="flex items-end gap-1.5 border-t p-2.5"
      >
        <input
          ref={fileInputRef}
          type="file"
          accept={ACCEPTED_ATTACHMENT_EXTENSIONS}
          multiple
          className="hidden"
          onChange={(e) => {
            if (e.target.files?.length) addFiles(e.target.files);
            e.target.value = "";
          }}
        />
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label="Attach reference file"
          title="Attach image, TXT, MD, or PDF (or paste image)"
          disabled={!project || sending}
          onClick={() => fileInputRef.current?.click()}
        >
          <Paperclip className="size-3.5" />
        </Button>
        <label htmlFor="assistant-input" className="sr-only">
          Message
        </label>
        <Textarea
          ref={textareaRef}
          id="assistant-input"
          rows={1}
          maxLength={8000}
          disabled={!project}
          value={input}
          onChange={(e) => setInput(e.target.value)}
          onKeyDown={onKeyDown}
          onPaste={onPaste}
          placeholder={
            !project
              ? "Select a project above before chatting..."
              : mode === "planner"
                ? "Describe what to plan or paste/attach ref (Shift+Tab for Chat)"
                : "Message or paste/attach ref (Shift+Tab for Plan)"
          }
          className="max-h-32 min-h-9 resize-none"
        />
        {sending ? (
          <Button type="button" variant="outline" size="icon-sm" aria-label="Stop" onClick={stop}>
            <Square className="size-3.5" />
          </Button>
        ) : (
          <Button type="submit" size="icon-sm" aria-label="Send" disabled={!project || (!input.trim() && attachments.length === 0)}>
            <SendHorizontal className="size-3.5" />
          </Button>
        )}
      </form>
    </>
  );
}

/** Where a planner chat is: the three phases, the approve button, and a way to read the spec. */
function SpecBar({
  showSpec,
  onToggle,
  onApproveTriggered,
}: {
  showSpec: boolean;
  onToggle: () => void;
  onApproveTriggered: () => void;
}) {
  const mode = useAssistantStore((s) => s.mode);
  const project = useAssistantStore((s) => s.project);
  const spec = useAssistantStore((s) => s.spec);
  const sending = useAssistantStore((s) => s.sending);
  const approve = useAssistantStore((s) => s.approve);
  const projects = useProjectsStore((s) => s.projects);
  const resolvedKind = project?.kind ?? (project ? projects.find((p) => p.id === project.id)?.kind : undefined);
  const isUiuxBuildStage = (!resolvedKind || resolvedKind === "uiux") && spec?.phase === "design" && !spec.design.trim();
  const phase = spec?.phase ?? "requirements";
  const at = phase === "done" ? SPEC_PHASES.length : SPEC_PHASES.findIndex((p) => p.id === phase);

  return (
    <div className="flex flex-wrap items-center gap-1.5 border-b px-3 py-2">
      <ol className="flex min-w-0 flex-1 items-center gap-1 text-xs" aria-label="Spec phases">
        {SPEC_PHASES.map((p, i) => (
          <li
            key={p.id}
            aria-current={i === at ? "step" : undefined}
            className={cn(
              "flex items-center gap-1 rounded px-1.5 py-0.5",
              i < at ? "text-foreground" : i === at ? "bg-accent font-medium text-foreground" : "text-muted-foreground",
            )}
          >
            {i < at && <Check className="size-3" />}
            {p.label}
          </li>
        ))}
      </ol>
      {mode === "planner" && (
        <span className="rounded bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground" title="Plan mode is read-only until approved">
          Read-only
        </span>
      )}
      <Button type="button" variant="ghost" size="sm" onClick={onToggle} aria-pressed={showSpec}>
        <FileText className="size-3.5" /> {showSpec ? "Chat" : "Spec"}
      </Button>
      {isUiuxBuildStage ? (
        <span className="rounded border bg-emerald-500/10 px-2 py-0.5 text-[11px] font-medium text-emerald-700 dark:text-emerald-400">
          UI/UX build stage
        </span>
      ) : (
        phase !== "done" && (
          <Button
            type="button"
            size="sm"
            disabled={sending || !canApprove(spec)}
            onClick={() => {
              onApproveTriggered();
              void approve();
            }}
          >
            <Check className="size-3.5" /> Approve
          </Button>
        )
      )}
    </div>
  );
}

/** The spec so far, one tab per phase, with inline Markdown editing, copy, download, and change request. */
function SpecView({
  spec,
  title,
  initialPhase,
  onRequestChanges,
}: {
  spec: Spec | null;
  title: string;
  initialPhase?: SpecPhase | null;
  onRequestChanges: () => void;
}) {
  const saveSpec = useAssistantStore((s) => s.saveSpec);
  const sending = useAssistantStore((s) => s.sending);
  const [copied, setCopied] = useState(false);
  const written = SPEC_PHASES.filter((p) => spec?.[p.id].trim());
  const current = spec ? (spec.phase === "done" ? "tasks" : spec.phase) : "requirements";
  const defaultTab =
    initialPhase && spec?.[initialPhase].trim()
      ? initialPhase
      : spec?.[current].trim()
        ? current
        : (written[written.length - 1]?.id ?? "requirements");
  const [activeTab, setActiveTab] = useState<SpecPhase>(defaultTab);
  const [editing, setEditing] = useState(false);
  const [draftText, setDraftText] = useState("");
  const [savingEdit, setSavingEdit] = useState(false);

  if (!spec || written.length === 0) {
    return (
      <p className="flex-1 p-6 text-center text-sm text-muted-foreground">
        Nothing written yet. Describe what you want in the chat; the requirements show up here.
      </p>
    );
  }

  const markdown = specMarkdown(title, spec);
  const copy = async () => {
    if (await copyTextSafe(markdown)) {
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    }
  };
  const download = () => {
    const url = URL.createObjectURL(new Blob([markdown], { type: "text/markdown" }));
    const a = document.createElement("a");
    a.href = url;
    a.download = `${title.replace(/[^\w-]+/g, "-").replace(/^-|-$/g, "") || "spec"}-spec.md`;
    a.click();
    URL.revokeObjectURL(url);
  };
  const startEdit = () => {
    setDraftText(spec[activeTab] ?? "");
    setEditing(true);
  };
  const commitEdit = async () => {
    if (!draftText.trim() || savingEdit) return;
    setSavingEdit(true);
    const ok = await saveSpec(activeTab, draftText);
    setSavingEdit(false);
    if (ok) setEditing(false);
  };

  return (
    <Tabs
      value={activeTab}
      onValueChange={(v) => {
        setEditing(false);
        setActiveTab(v as SpecPhase);
      }}
      className="flex min-h-0 flex-1 flex-col gap-0"
    >
      <div className="flex items-center gap-1.5 border-b px-3 py-2">
        <TabsList className="flex-1">
          {SPEC_PHASES.map((p) => (
            <TabsTrigger key={p.id} value={p.id} disabled={!spec[p.id].trim()}>
              {p.label}
            </TabsTrigger>
          ))}
        </TabsList>
        {!editing && (
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label="Edit spec"
            title="Edit this spec section"
            disabled={sending || !spec[activeTab].trim()}
            onClick={startEdit}
          >
            <Pencil className="size-3.5" />
          </Button>
        )}
        <Button type="button" variant="ghost" size="icon-sm" aria-label="Copy the spec" onClick={() => void copy()}>
          {copied ? <Check className="size-4 text-emerald-600" /> : <Copy className="size-4" />}
        </Button>
        <Button type="button" variant="ghost" size="icon-sm" aria-label="Download the spec" onClick={download}>
          <Download className="size-4" />
        </Button>
      </div>
      {SPEC_PHASES.map((p) => (
        <TabsContent key={p.id} value={p.id} className="flex min-h-0 flex-1 flex-col overflow-hidden">
          {editing && activeTab === p.id ? (
            <div className="flex min-h-0 flex-1 flex-col gap-2 p-3">
              <Textarea
                aria-label={`Edit ${p.label} specification`}
                value={draftText}
                onChange={(e) => setDraftText(e.target.value)}
                disabled={savingEdit}
                className="min-h-0 flex-1 resize-none font-mono text-xs leading-relaxed"
              />
              <div className="flex items-center justify-end gap-2">
                <Button type="button" size="sm" variant="outline" disabled={savingEdit} onClick={() => setEditing(false)}>
                  Cancel
                </Button>
                <Button type="button" size="sm" disabled={savingEdit || !draftText.trim()} onClick={() => void commitEdit()}>
                  {savingEdit ? "Saving..." : "Save"}
                </Button>
              </div>
            </div>
          ) : (
            <div className="min-h-0 flex-1 overflow-y-auto p-3">
              <MarkdownText text={spec[p.id]} />
            </div>
          )}
        </TabsContent>
      ))}
      {!editing && (
        <div className="flex items-center justify-between gap-2 border-t bg-muted/20 px-3 py-2">
          <span className="text-[11px] text-muted-foreground">Need adjustments before approving?</span>
          <Button type="button" size="sm" variant="outline" className="h-7 text-xs" onClick={onRequestChanges}>
            Request changes
          </Button>
        </div>
      )}
    </Tabs>
  );
}

function PanelMenu({ onOpenConversation }: { onOpenConversation: () => void }) {
  const status = useAssistantStore((s) => s.status);
  const conversations = useAssistantStore((s) => s.conversations);
  const loadConversations = useAssistantStore((s) => s.loadConversations);
  const open = useAssistantStore((s) => s.open);
  const remove = useAssistantStore((s) => s.remove);
  const disconnect = useAssistantStore((s) => s.disconnect);

  return (
    <DropdownMenu onOpenChange={(isOpen) => isOpen && void loadConversations()}>
      <DropdownMenuTrigger asChild>
        <Button type="button" variant="ghost" size="icon-sm" aria-label="History">
          <History className="size-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-64">
        <DropdownMenuLabel className="font-normal text-muted-foreground">Recent conversations</DropdownMenuLabel>
        {conversations.length === 0 && (
          <DropdownMenuItem disabled className="text-xs">
            No conversations yet
          </DropdownMenuItem>
        )}
        {conversations.slice(0, 15).map((c) => {
          const itemFocus = focusOf(c);
          const sublabel = itemFocus?.project?.name ?? (itemFocus?.mode === "planner" ? "Plan" : null);
          return (
            <DropdownMenuItem
              key={c.id}
              onSelect={() => {
                onOpenConversation();
                void open(c);
              }}
              className="justify-between gap-2"
            >
              <span className="grid min-w-0">
                <span className="truncate">{c.title}</span>
                {sublabel && <span className="truncate text-xs text-muted-foreground">{sublabel}</span>}
              </span>
              <button
                type="button"
                aria-label={`Delete ${c.title}`}
                className="rounded p-0.5 text-muted-foreground hover:text-destructive"
                onClick={(e) => {
                  e.preventDefault();
                  e.stopPropagation();
                  void remove(c.id);
                }}
              >
                <Trash2 className="size-3.5" />
              </button>
            </DropdownMenuItem>
          );
        })}
        <DropdownMenuSeparator />
        <DropdownMenuLabel className="text-xs font-normal text-muted-foreground">
          Connected as {status?.email}
        </DropdownMenuLabel>
        <DropdownMenuItem onSelect={() => void disconnect()}>
          <Unlink className="size-4" /> Disconnect
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function AnnotateStrip({ onCollapsePanel }: { onCollapsePanel: () => void }) {
  const previewContext = useAnnotationStore((s) => s.previewContext);
  const annotateMode = useAnnotationStore((s) => s.annotateMode);
  const setAnnotateMode = useAnnotationStore((s) => s.setAnnotateMode);
  const annotations = useAnnotationStore((s) => s.annotations);
  const deleteAnnotation = useAnnotationStore((s) => s.deleteAnnotation);
  const clearAnnotations = useAnnotationStore((s) => s.clearAnnotations);

  const [listOpen, setListOpen] = useState(false);
  const [copiedAll, setCopiedAll] = useState(false);

  if (!previewContext) return null;

  const handleCopyAll = async () => {
    if (annotations.length === 0) return;
    const md = formatAnnotationsMarkdown({
      projectName: previewContext.projectName,
      projectKind: previewContext.projectKind,
      annotations,
    });
    if (await copyTextSafe(md)) {
      setCopiedAll(true);
      window.setTimeout(() => setCopiedAll(false), 1500);
    }
  };

  const handleSendAll = () => {
    if (annotations.length === 0) return;
    const store = useAssistantStore.getState();
    if (!store.activeId) {
      store.setProject({
        id: previewContext.projectId,
        name: previewContext.projectName,
        kind: previewContext.projectKind,
      });
    }
    const md = formatAnnotationsMarkdown({
      projectName: previewContext.projectName,
      projectKind: previewContext.projectKind,
      annotations,
    });
    setAnnotateMode(false);
    setListOpen(false);
    void store.sendExternalPrompt(md, { autoSend: true });
    clearAnnotations();
  };

  return (
    <div className="border-b bg-muted/20">
      <div className="flex items-center justify-between gap-1.5 px-3 py-1.5">
        <div className="flex items-center gap-1.5">
          <Button
            type="button"
            size="sm"
            variant={annotateMode ? "default" : "outline"}
            onClick={() => {
              const next = !annotateMode;
              setAnnotateMode(next);
              if (next) onCollapsePanel();
            }}
            className={cn(
              "h-7 gap-1 px-2.5 text-xs",
              annotateMode && "bg-blue-600 text-white hover:bg-blue-700",
            )}
          >
            <Crosshair className="size-3" />
            <span>{annotateMode ? "Annotating" : "Annotate"}</span>
          </Button>
          <Button
            type="button"
            size="sm"
            variant={listOpen ? "secondary" : "ghost"}
            onClick={() => setListOpen((v) => !v)}
            className="h-7 gap-1 px-2 text-xs"
            title="View UI annotations"
          >
            <MessageSquare className="size-3" />
            <span className="tabular-nums">{annotations.length}</span>
          </Button>
        </div>
        {annotations.length > 0 && (
          <div className="flex items-center gap-1">
            <Button
              type="button"
              size="sm"
              variant="ghost"
              onClick={() => void handleCopyAll()}
              className="h-7 gap-1 px-2 text-xs"
              title="Copy all annotations as Markdown"
            >
              {copiedAll ? <Check className="size-3 text-emerald-600" /> : <Copy className="size-3" />}
              <span>{copiedAll ? "Copied" : "Copy"}</span>
            </Button>
            <Button
              type="button"
              size="sm"
              onClick={handleSendAll}
              className="h-7 gap-1 px-2.5 text-xs"
              title="Send all annotations to chat"
            >
              <SendHorizontal className="size-3" />
              <span>Send</span>
            </Button>
          </div>
        )}
      </div>
      {listOpen && (
        <div className="max-h-44 divide-y overflow-y-auto border-t bg-background">
          {annotations.length === 0 ? (
            <p className="px-3 py-2.5 text-center text-[11px] text-muted-foreground">
              No annotations yet. Click <strong>Annotate</strong> and pick an element on the UI.
            </p>
          ) : (
            <>
              <div className="flex items-center justify-between bg-muted/30 px-3 py-1 text-[11px]">
                <span className="font-medium text-muted-foreground">
                  {annotations.length} UI {annotations.length === 1 ? "annotation" : "annotations"}
                </span>
                <button
                  type="button"
                  onClick={clearAnnotations}
                  className="text-destructive hover:underline"
                >
                  Clear all
                </button>
              </div>
              {annotations.map((ann) => (
                <div key={ann.id} className="flex items-start gap-2 px-3 py-2 text-xs">
                  <span className="mt-0.5 flex size-4 shrink-0 items-center justify-center rounded-full bg-blue-600 text-[10px] font-bold text-white">
                    {ann.index}
                  </span>
                  <div className="min-w-0 flex-1">
                    <p className="truncate font-medium">
                      {ann.screenName} <span className="font-normal text-muted-foreground">{ann.screenRoute}</span>
                    </p>
                    <p className="truncate font-mono text-[10px] text-muted-foreground">{ann.target.selector}</p>
                    <p className="mt-0.5 break-words text-foreground">{ann.comment}</p>
                  </div>
                  <button
                    type="button"
                    aria-label={`Delete #${ann.index}`}
                    onClick={() => deleteAnnotation(ann.id)}
                    className="rounded p-1 text-muted-foreground hover:bg-accent hover:text-destructive"
                  >
                    <Trash2 className="size-3" />
                  </button>
                </div>
              ))}
            </>
          )}
        </div>
      )}
    </div>
  );
}

/** The Masih Awam assistant: 1 unified chat with Chat/Plan mode toggle and optional project context. */
export function AssistantLauncher() {
  const location = useLocation();
  const status = useAssistantStore((s) => s.status);
  const loadStatus = useAssistantStore((s) => s.loadStatus);
  const loadConversations = useAssistantStore((s) => s.loadConversations);
  const startNew = useAssistantStore((s) => s.startNew);
  const mode = useAssistantStore((s) => s.mode);
  const project = useAssistantStore((s) => s.project);
  const setProject = useAssistantStore((s) => s.setProject);
  const spec = useAssistantStore((s) => s.spec);
  const activeId = useAssistantStore((s) => s.activeId);
  const open = useAssistantStore((s) => s.panelOpen);
  const setOpen = useAssistantStore((s) => s.setPanelOpen);
  const projects = useProjectsStore((s) => s.projects);
  const loadProjects = useProjectsStore((s) => s.load);
  const annotateMode = useAnnotationStore((s) => s.annotateMode);
  const annotationCount = useAnnotationStore((s) => s.annotations.length);

  const [showSpec, setShowSpec] = useState(false);
  const [specTab, setSpecTab] = useState<SpecPhase | null>(null);
  const [expanded, setExpanded] = useState(false);
  const [focusSignal, setFocusSignal] = useState(0);
  const [manualProject, setManualProject] = useState(false);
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

  useEffect(() => {
    if (open && status?.connected) void loadProjects();
  }, [open, status?.connected, loadProjects]);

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

  // Implicitly scope to the currently open Studio project on new chats unless a project/session is already kept.
  const routeProjectId = activeProjectIdFromPath(location.pathname);
  useEffect(() => {
    if (activeId || manualProject || project) return;
    if (!routeProjectId) return;
    const found = projects.find((p) => p.id === routeProjectId);
    if (found) setProject({ id: found.id, name: found.name, kind: found.kind });
  }, [routeProjectId, projects, activeId, manualProject, project, setProject]);

  if (!status?.configured) return null;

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
          "fixed z-40 flex size-11 cursor-grab items-center justify-center rounded-full border border-white/15 bg-zinc-950 text-white shadow-lg ring-1 ring-black/10 transition-transform select-none hover:scale-105 active:cursor-grabbing dark:border-zinc-700 dark:bg-zinc-900",
          annotateMode && "ring-2 ring-blue-500 ring-offset-2",
          pillAnchor,
        )}
        aria-label="Open Masih Awam Assistant"
        title="Masih Awam Assistant (drag to move)"
      >
        <AssistantLogoMark className="size-6" />
        {annotationCount > 0 && (
          <span className="absolute -top-1 -right-1 flex min-w-4 items-center justify-center rounded-full bg-blue-600 px-1 text-[10px] leading-4 font-bold text-white shadow">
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
        "fixed z-40 flex flex-col overflow-hidden rounded-lg border bg-background shadow-lg transition-[width,height] duration-150",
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
        className="flex cursor-grab items-center gap-1.5 border-b px-3 py-2 select-none active:cursor-grabbing"
      >
        <GripVertical className="size-4 shrink-0 text-muted-foreground/70" aria-hidden="true" />
        <span className="grid min-w-0 flex-1">
          <span className="text-sm font-semibold">Assistant</span>
          {status.connected && (
            <span className="truncate text-xs text-muted-foreground">
              {mode === "planner" ? "Plan" : "Chat"}
              {project ? ` · ${project.name}` : ""}
              {project?.kind ? ` (${kindLabel(project.kind as ProjectKind)})` : ""}
            </span>
          )}
        </span>
        {status.connected && (
          <>
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              aria-label="New chat"
              onClick={() => {
                setShowSpec(false);
                setManualProject(false);
                startNew();
              }}
            >
              <MessageSquarePlus className="size-4" />
            </Button>
            <PanelMenu
              onOpenConversation={() => {
                setShowSpec(false);
                setManualProject(true);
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
      {!status.connected ? (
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
              onUserSelectProject={() => setManualProject(true)}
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
