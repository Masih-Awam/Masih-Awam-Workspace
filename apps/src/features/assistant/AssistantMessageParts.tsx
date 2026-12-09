import {
  useMemo,
  useState,
  type ReactNode } from "react";
import { useLocation } from "react-router-dom";
import {
  AlertTriangle,
  Check,
  FileText,
  Pencil,
  Sparkles } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  approvalButtonLabel,
  canApprove,
  compactErrorSummary,
  connectUrl,
  displayTextForChat,
  extractHexColors,
  formatQuestionAnswers,
  IMAGE_GENERATOR_UNAVAILABLE,
  isApprovalMarker,
  parsePersistedError,
  parseScreens,
  parseShell,
  parseSpecBlocks,
  recommendedAnswers,
  SPEC_PHASES,
  uiuxScreenIssues,
  type AssistantMessage,
  type AssistantQuestion,
  type QuestionAnswer,
  type SpecPhase } from "@/domain/assistant";
import { cn } from "@/lib/utils";
import { useAssistantStore } from "@/store/assistant-store";
import { useProjectsStore } from "@/store/projects-store";
import { MarkdownText } from "./MarkdownText";


export function AssistantLogoMark({ className = "size-6" }: { className?: string }) {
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
export function InlineNotice({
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
export function Bubble({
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
    if (!boundProject || (boundProject.kind !== "uiux" && boundProject.kind !== "frontend" && boundProject.kind !== "backend") || screens.length === 0) return false;
    const savedRoutes = new Set(
      boundProject.elements.filter((e) => e.kind === "screen").map((e) => (e.route ?? "").toLowerCase()),
    );
    const names = (kind: string) => new Set(boundProject.elements.filter((e) => e.kind === kind).map((e) => e.name.toLowerCase()));
    const norm = (n: string) => n.replace(/[^A-Za-z0-9_]+/g, "").toLowerCase();
    if (boundProject.kind === "backend") {
      const entities = names("entity");
      const serverActions = names("serverAction");
      const repoActions = names("repositoryAction");
      const services = names("exposedService");
      return screens.every((s) => {
        const m = s.model as unknown as {
          entities?: { name: string }[];
          serverActions?: { name: string }[];
          repositoryActions?: { name: string }[];
          exposedServices?: { name: string }[];
        } | undefined;
        if (!m) return false;
        return (
          (m.entities ?? []).every((e) => entities.has(norm(e.name))) &&
          (m.serverActions ?? []).every((a) => serverActions.has(norm(a.name))) &&
          (m.repositoryActions ?? []).every((a) => repoActions.has(norm(a.name))) &&
          (m.exposedServices ?? []).every((sv) => services.has(norm(sv.name)))
        );
      });
    }
    const blocks = names("block");
    const screenNames = names("screen");
    // A model is in the project when every screen and block it describes is.
    return screens.every((s) =>
      s.model
        ? (s.model.screens ?? []).every((sc) =>
            sc.route
              ? savedRoutes.has((sc.route.startsWith("/") ? sc.route : `/${sc.route}`).toLowerCase())
              : screenNames.has(norm(sc.name)),
          ) &&
          (s.model.blocks ?? []).every((b) => blocks.has(norm(b.name)))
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
    <div className={cn("flex min-w-0", mine ? "justify-end" : "justify-start")}>
      <div
        className={cn(
          "min-w-0 max-w-[85%] overflow-hidden rounded-lg px-3 py-2 text-sm leading-relaxed break-words [overflow-wrap:anywhere]",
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
              const phaseLabel =
                blk.phase === "requirements"
                  ? "Implementation Plan"
                  : `${SPEC_PHASES.find((p) => p.id === blk.phase)?.label ?? blk.phase} Spec`;
              const approvalStatus = useAssistantStore.getState().approvalStatus;
              const resumeBuild = useAssistantStore.getState().resumeBuild;
              const busy =
                sending ||
                approvalStatus === "approving" ||
                approvalStatus === "starting_build" ||
                approvalStatus === "building";
              const canResumeInline =
                spec?.phase === "done" &&
                (approvalStatus === "handoff_failed" ||
                  approvalStatus === "starting_build" ||
                  approvalStatus === "building");
              const showApprove =
                !pending &&
                Boolean(onApproveSpec) &&
                ((canApprove(spec) && spec?.phase === blk.phase) ||
                  canResumeInline ||
                  (busy && spec?.phase === blk.phase));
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
                      <span>{phaseLabel}</span>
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
                    {showApprove && onApproveSpec && (
                      <Button
                        type="button"
                        size="sm"
                        className="h-7 px-2.5 text-xs"
                        disabled={busy}
                        onClick={() => {
                          if (approvalStatus === "handoff_failed" || spec?.phase === "done") {
                            void resumeBuild();
                          } else {
                            onApproveSpec();
                          }
                        }}
                      >
                        <Check className="size-3" /> {approvalButtonLabel(approvalStatus, spec?.phase === "done")}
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
                {screens.length === 1 && screens[0]?.model
                  ? allSavedInProject
                    ? "Saved model to project"
                    : "Generated model — not yet saved"
                  : allSavedInProject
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
              <div key={`${s.route}:${s.name}`} className="flex min-w-0 items-center gap-1.5 text-xs">
                <Check className={cn("size-3.5 shrink-0", allSavedInProject ? "text-emerald-600" : "text-muted-foreground")} />
                <span className="truncate font-medium">{s.name}</span>
                <span className="truncate text-muted-foreground">{s.route}</span>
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

export function ConnectPrompt() {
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

export function QuestionCard({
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

