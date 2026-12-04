import { lazy, Suspense, useEffect, useMemo, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { useLocation } from "react-router-dom";
import {
  Check,
  ChevronLeft,
  ChevronRight,
  ClipboardList,
  Copy,
  Download,
  FileText,
  History,
  LayoutTemplate,
  Loader2,
  MessageCircle,
  MessageSquarePlus,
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
  activeProjectIdFromPath,
  ASSISTANT_MODES,
  canApprove,
  connectUrl,
  displayText,
  filterProjectsForPicker,
  focusOf,
  SPEC_PHASES,
  specMarkdown,
  type AssistantMessage,
  type AssistantMode,
  type Spec,
} from "@/domain/assistant";
import { cn } from "@/lib/utils";
import { useAssistantStore } from "@/store/assistant-store";
import { useProjectsStore } from "@/store/projects-store";

const NewProjectWizard = lazy(() =>
  import("@/features/projects/NewProjectWizard").then((module) => ({ default: module.NewProjectWizard })),
);

/** Message text is plain text, never HTML, so a reply cannot inject markup. */
function Bubble({ role, content, pending }: { role: AssistantMessage["role"]; content: string; pending?: boolean }) {
  const mine = role === "user";
  return (
    <div className={cn("flex", mine ? "justify-end" : "justify-start")}>
      <div
        className={cn(
          "max-w-[85%] rounded-lg px-3 py-2 text-sm leading-relaxed break-words whitespace-pre-wrap",
          mine ? "bg-primary text-primary-foreground" : "border bg-card",
        )}
      >
        {(mine ? content : displayText(content)) ||
          (pending ? <Loader2 className="size-4 animate-spin text-muted-foreground" /> : null)}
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

const MODE_ICONS: Record<AssistantMode, typeof LayoutTemplate> = { uiux: LayoutTemplate, planner: ClipboardList };

function ModeIcon({ mode }: { mode: AssistantMode }) {
  const Icon = MODE_ICONS[mode];
  return <Icon className="size-5 shrink-0 text-muted-foreground" />;
}

/** The start of every new chat: implicit active project when compatible, or searchable picker / greenfield. */
function StartScreen() {
  const location = useLocation();
  const choose = useAssistantStore((s) => s.choose);
  const projects = useProjectsStore((s) => s.projects);
  const loadProjects = useProjectsStore((s) => s.load);
  const createProject = useProjectsStore((s) => s.createProject);
  const [mode, setMode] = useState<AssistantMode | null>(null);
  const [query, setQuery] = useState("");
  const [wizardOpen, setWizardOpen] = useState(false);

  useEffect(() => {
    void loadProjects();
  }, [loadProjects]);

  const activeId = activeProjectIdFromPath(location.pathname);
  const activeProject = useMemo(
    () => (activeId ? projects.find((p) => p.id === activeId) ?? null : null),
    [activeId, projects],
  );

  if (!mode) {
    return (
      <div className="flex flex-1 flex-col gap-3 overflow-y-auto p-4">
        <div className="flex items-center justify-between gap-2">
          <p className="text-sm font-medium">What do you want to do?</p>
          {activeProject && (
            <span className="max-w-[55%] truncate rounded-full border bg-muted/50 px-2 py-0.5 text-[11px] text-muted-foreground">
              Active: {activeProject.name}
            </span>
          )}
        </div>
        {ASSISTANT_MODES.map((m) => {
          const compatible = activeProject && (m.projectKind === null || activeProject.kind === m.projectKind);
          return (
            <button
              key={m.id}
              type="button"
              onClick={() => {
                if (compatible) {
                  choose({ mode: m.id, project: { id: activeProject.id, name: activeProject.name } });
                } else {
                  setQuery("");
                  setMode(m.id);
                }
              }}
              className="flex items-center gap-3 rounded-lg border p-3 text-left hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none"
            >
              <ModeIcon mode={m.id} />
              <span className="grid flex-1 gap-0.5">
                <span className="text-sm font-medium">{m.label}</span>
                <span className="text-xs text-muted-foreground">
                  {compatible ? `Uses ${activeProject.name}` : m.description}
                </span>
              </span>
              <ChevronRight className="size-4 text-muted-foreground" />
            </button>
          );
        })}
        {activeProject ? (
          <button
            type="button"
            onClick={() => {
              setQuery("");
              setMode("planner");
            }}
            className="w-fit text-xs text-muted-foreground underline-offset-4 hover:text-foreground hover:underline"
          >
            Pick another project or start from scratch
          </button>
        ) : (
          <p className="text-xs text-muted-foreground">More kinds of help are coming.</p>
        )}
      </div>
    );
  }

  const modeDef = ASSISTANT_MODES.find((m) => m.id === mode)!;
  const { items, total, truncated } = filterProjectsForPicker(mode, projects, query);

  return (
    <div className="flex flex-1 flex-col gap-3 overflow-y-auto p-4">
      <button type="button" onClick={() => setMode(null)} className="flex w-fit items-center gap-1 text-xs text-muted-foreground hover:text-foreground">
        <ChevronLeft className="size-3.5" /> Back
      </button>

      {!modeDef.requiresProject && (
        <button
          type="button"
          onClick={() => choose({ mode, project: null })}
          className="flex items-center gap-3 rounded-lg border border-dashed p-3 text-left hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none"
        >
          <Sparkles className="size-4 shrink-0 text-muted-foreground" />
          <span className="grid flex-1 gap-0.5">
            <span className="text-sm font-medium">Start from scratch (new project)</span>
            <span className="text-xs text-muted-foreground">Plan a brand-new project before creating it.</span>
          </span>
          <ChevronRight className="size-4 shrink-0 text-muted-foreground" />
        </button>
      )}

      <div className="grid gap-1.5">
        <p className="text-sm font-medium">Pick a project</p>
        <div className="relative">
          <Search className="pointer-events-none absolute top-2.5 left-2.5 size-3.5 text-muted-foreground" />
          <Input
            aria-label="Search projects"
            placeholder="Search projects..."
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className="h-8 pl-8 text-sm"
          />
        </div>
      </div>

      {items.length === 0 ? (
        <p className="py-2 text-xs text-muted-foreground">
          {query.trim()
            ? "No matching projects."
            : mode === "uiux"
              ? "No UI/UX projects yet."
              : "No projects yet."}
        </p>
      ) : (
        <div className="grid gap-1.5">
          <p className="text-[11px] font-medium text-muted-foreground">
            {query.trim() ? "Matching projects" : "Recent projects"}
          </p>
          {items.map((p) => (
            <button
              key={p.id}
              type="button"
              onClick={() => choose({ mode, project: { id: p.id, name: p.name } })}
              className="flex items-center justify-between gap-2 rounded-lg border p-2.5 text-left text-sm hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none"
            >
              <span className="truncate">{p.name}</span>
              <span className="flex shrink-0 items-center gap-1.5">
                {activeProject?.id === p.id && (
                  <span className="rounded bg-accent px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground">
                    Current
                  </span>
                )}
                <ChevronRight className="size-4 text-muted-foreground" />
              </span>
            </button>
          ))}
          {truncated && (
            <p className="text-[11px] text-muted-foreground">
              Showing {items.length} of {total} — type to narrow down.
            </p>
          )}
        </div>
      )}

      <Button type="button" variant="outline" size="sm" className="mt-auto w-full justify-center" onClick={() => setWizardOpen(true)}>
        <Plus className="size-3.5" /> Create new project
      </Button>

      {wizardOpen && (
        <Suspense fallback={null}>
          <NewProjectWizard
            databaseProjects={projects.filter((p) => p.kind === "database")}
            onClose={() => setWizardOpen(false)}
            onCreate={async (input, password) => {
              const result = await createProject(input);
              if (!result.ok) return result.message;
              if (input.database) await saveConnection(result.project.id, input.database, password);
              setWizardOpen(false);
              choose({ mode, project: { id: result.project.id, name: result.project.name } });
              return null;
            }}
          />
        </Suspense>
      )}
    </div>
  );
}

function Chat() {
  const focus = useAssistantStore((s) => s.focus);
  const messages = useAssistantStore((s) => s.messages);
  const draft = useAssistantStore((s) => s.draft);
  const sending = useAssistantStore((s) => s.sending);
  const error = useAssistantStore((s) => s.error);
  const send = useAssistantStore((s) => s.send);
  const stop = useAssistantStore((s) => s.stop);
  const [input, setInput] = useState("");
  const bottom = useRef<HTMLDivElement>(null);

  useEffect(() => {
    bottom.current?.scrollIntoView({ block: "end" });
  }, [messages, draft]);

  const submit = (event?: FormEvent) => {
    event?.preventDefault();
    if (!input.trim() || sending) return;
    const text = input;
    setInput("");
    void send(text);
  };

  const onKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing) submit(event);
  };

  return (
    <>
      <div className="flex-1 overflow-y-auto">
        <div className="flex flex-col gap-2.5 p-3">
          {messages.length === 0 && draft === null && (
            <p className="py-10 text-center text-sm text-muted-foreground">
              {ASSISTANT_MODES.find((m) => m.id === focus?.mode)?.hint ?? "Ask the assistant anything."}
            </p>
          )}
          {messages.map((m) => (
            <Bubble key={m.id} role={m.role} content={m.content} />
          ))}
          {draft !== null && <Bubble role="assistant" content={draft} pending />}
          {error && (
            <p role="alert" className="text-center text-xs text-destructive">
              {error}
            </p>
          )}
          <div ref={bottom} />
        </div>
      </div>
      <form onSubmit={submit} className="flex items-end gap-2 border-t p-2.5">
        <label htmlFor="assistant-input" className="sr-only">
          Message
        </label>
        <Textarea
          id="assistant-input"
          rows={1}
          maxLength={8000}
          value={input}
          onChange={(e) => setInput(e.target.value)}
          onKeyDown={onKeyDown}
          placeholder="Message the assistant"
          className="max-h-32 min-h-9 resize-none"
        />
        {sending ? (
          <Button type="button" variant="outline" size="icon-sm" aria-label="Stop" onClick={stop}>
            <Square className="size-3.5" />
          </Button>
        ) : (
          <Button type="submit" size="icon-sm" aria-label="Send" disabled={!input.trim()}>
            <SendHorizontal className="size-3.5" />
          </Button>
        )}
      </form>
    </>
  );
}

/** Where a planner chat is: the three phases, the approve button, and a way to read the spec. */
function SpecBar({ showSpec, onToggle }: { showSpec: boolean; onToggle: () => void }) {
  const spec = useAssistantStore((s) => s.spec);
  const sending = useAssistantStore((s) => s.sending);
  const approve = useAssistantStore((s) => s.approve);
  const phase = spec?.phase ?? "requirements";
  const at = phase === "done" ? SPEC_PHASES.length : SPEC_PHASES.findIndex((p) => p.id === phase);

  return (
    <div className="flex items-center gap-2 border-b px-3 py-2">
      <ol className="flex flex-1 items-center gap-1 text-xs" aria-label="Spec phases">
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
      <Button type="button" variant="ghost" size="sm" onClick={onToggle} aria-pressed={showSpec}>
        <FileText className="size-3.5" /> {showSpec ? "Chat" : "Spec"}
      </Button>
      {phase !== "done" && (
        <Button type="button" size="sm" disabled={sending || !canApprove(spec)} onClick={() => void approve()}>
          <Check className="size-3.5" /> Approve
        </Button>
      )}
    </div>
  );
}

/** The spec so far, one tab per phase, with copy and download as Markdown. */
function SpecView({ spec, title }: { spec: Spec | null; title: string }) {
  const [copied, setCopied] = useState(false);
  const written = SPEC_PHASES.filter((p) => spec?.[p.id].trim());
  if (!spec || written.length === 0) {
    return (
      <p className="flex-1 p-6 text-center text-sm text-muted-foreground">
        Nothing written yet. Describe what you want in the chat; the requirements show up here.
      </p>
    );
  }
  const markdown = specMarkdown(title, spec);
  const copy = async () => {
    await navigator.clipboard.writeText(markdown);
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };
  const download = () => {
    const url = URL.createObjectURL(new Blob([markdown], { type: "text/markdown" }));
    const a = document.createElement("a");
    a.href = url;
    a.download = `${title.replace(/[^\w-]+/g, "-").replace(/^-|-$/g, "") || "spec"}-spec.md`;
    a.click();
    URL.revokeObjectURL(url);
  };
  const current = spec.phase === "done" ? "tasks" : spec.phase;
  return (
    <Tabs defaultValue={spec[current].trim() ? current : written[written.length - 1]!.id} className="flex min-h-0 flex-1 flex-col gap-0">
      <div className="flex items-center gap-2 border-b px-3 py-2">
        <TabsList className="flex-1">
          {SPEC_PHASES.map((p) => (
            <TabsTrigger key={p.id} value={p.id} disabled={!spec[p.id].trim()}>
              {p.label}
            </TabsTrigger>
          ))}
        </TabsList>
        <Button type="button" variant="ghost" size="icon-sm" aria-label="Copy the spec" onClick={() => void copy()}>
          {copied ? <Check className="size-4" /> : <Copy className="size-4" />}
        </Button>
        <Button type="button" variant="ghost" size="icon-sm" aria-label="Download the spec" onClick={download}>
          <Download className="size-4" />
        </Button>
      </div>
      {SPEC_PHASES.map((p) => (
        <TabsContent key={p.id} value={p.id} className="min-h-0 flex-1 overflow-y-auto p-3">
          <div className="text-sm leading-relaxed break-words whitespace-pre-wrap">{spec[p.id]}</div>
        </TabsContent>
      ))}
    </Tabs>
  );
}

/** A planner chat: the spec bar, then either the chat or the spec. */
function PlannerChat() {
  const spec = useAssistantStore((s) => s.spec);
  const focus = useAssistantStore((s) => s.focus);
  const [showSpec, setShowSpec] = useState(false);
  return (
    <>
      <SpecBar showSpec={showSpec} onToggle={() => setShowSpec((v) => !v)} />
      {showSpec ? <SpecView spec={spec} title={focus?.project?.name ?? "New project"} /> : <Chat />}
    </>
  );
}

function PanelMenu() {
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
          const sublabel = itemFocus?.project?.name ?? (itemFocus?.mode === "planner" ? "New project" : null);
          return (
            <DropdownMenuItem key={c.id} onSelect={() => void open(c)} className="justify-between gap-2">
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

/** The Masih Awam assistant: a button in the corner that opens a chat panel. Hidden when it is not set up. */
export function AssistantLauncher() {
  const status = useAssistantStore((s) => s.status);
  const loadStatus = useAssistantStore((s) => s.loadStatus);
  const startNew = useAssistantStore((s) => s.startNew);
  const focus = useAssistantStore((s) => s.focus);
  const activeId = useAssistantStore((s) => s.activeId);
  const [open, setOpen] = useState(false);

  useEffect(() => {
    void loadStatus();
  }, [loadStatus]);

  if (!status?.configured) return null;

  if (!open) {
    return (
      <Button
        type="button"
        onClick={() => setOpen(true)}
        className="fixed right-4 bottom-4 z-40 rounded-full shadow-md"
        aria-label="Open the assistant"
      >
        <MessageCircle className="size-4" /> Assistant
      </Button>
    );
  }

  return (
    <section
      aria-label="Masih Awam assistant"
      className={cn(
        "fixed right-4 bottom-4 z-40 flex flex-col overflow-hidden rounded-lg border bg-background shadow-lg",
        focus?.mode === "planner"
          ? "h-[min(680px,85vh)] w-[min(520px,calc(100vw-2rem))]"
          : "h-[min(560px,80vh)] w-[min(380px,calc(100vw-2rem))]",
      )}
    >
      <header className="flex items-center gap-1 border-b px-3 py-2">
        <span className="grid min-w-0 flex-1">
          <span className="text-sm font-semibold">Assistant</span>
          {status.connected && focus && (
            <span className="truncate text-xs text-muted-foreground">
              {ASSISTANT_MODES.find((m) => m.id === focus.mode)?.label} · {focus.project?.name ?? "New project"}
            </span>
          )}
        </span>
        {status.connected && (
          <>
            <Button type="button" variant="ghost" size="icon-sm" aria-label="New chat" onClick={startNew}>
              <MessageSquarePlus className="size-4" />
            </Button>
            <PanelMenu />
          </>
        )}
        <Button type="button" variant="ghost" size="icon-sm" aria-label="Close the assistant" onClick={() => setOpen(false)}>
          <X className="size-4" />
        </Button>
      </header>
      {!status.connected ? (
        <ConnectPrompt />
      ) : focus?.mode === "planner" ? (
        <PlannerChat />
      ) : focus || activeId ? (
        <Chat />
      ) : (
        <StartScreen />
      )}
    </section>
  );
}
