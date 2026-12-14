import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type ClipboardEvent,
  type DragEvent,
  type FormEvent,
  type KeyboardEvent,
} from "react";
import {
  ArrowDown,
  Check,
  FileText,
  Loader2,
  Paperclip,
  SendHorizontal,
  Square,
  X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import {
  ACCEPTED_ATTACHMENT_EXTENSIONS,
  compactErrorSummary,
  IMAGE_GENERATOR_UNAVAILABLE,
  inferAttachmentMime,
  pendingQuestionsOf,
  specApprovalBlocker,
  type ChatAttachment,
  SpecPhase } from "@/domain/assistant";
import { friendlyFailureCopy } from "@/domain/assistant-failure-copy";
import { canResumeBuild } from "@/store/assistant-scope";
import { useAssistantStore } from "@/store/assistant-store";

import { Bubble,  InlineNotice, QuestionCard } from "./AssistantMessageParts";
import { ComposerBar } from "./AssistantContextControls";

export function Chat({
  onOpenSpec,
  focusSignal,
}: {
  onOpenSpec: (phase: SpecPhase) => void;
  focusSignal: number;
}) {
  const mode = useAssistantStore((s) => s.mode);
  const activeId = useAssistantStore((s) => s.activeId);
  const project = useAssistantStore((s) => s.project);
  const spec = useAssistantStore((s) => s.spec);
  const approvalStatus = useAssistantStore((s) => s.approvalStatus);
  const messages = useAssistantStore((s) => s.messages);
  const draft = useAssistantStore((s) => s.draft);
  const activity = useAssistantStore((s) => s.activity);
  const activitySteps = useAssistantStore((s) => s.activitySteps);
  const sending = useAssistantStore((s) => s.sending);
  const error = useAssistantStore((s) => s.error);
  const imageIssue = useAssistantStore((s) => s.imageIssue);
  const continueWithoutImages = useAssistantStore((s) => s.continueWithoutImages);
  const retryWithImages = useAssistantStore((s) => s.retryWithImages);
  const dismissImageIssue = useAssistantStore((s) => s.dismissImageIssue);
  const send = useAssistantStore((s) => s.send);
  const approve = useAssistantStore((s) => s.approve);
  const resumeBuild = useAssistantStore((s) => s.resumeBuild);
  const stop = useAssistantStore((s) => s.stop);
  const composerDraft = useAssistantStore((s) => s.composerDraft);
  const setComposerDraft = useAssistantStore((s) => s.setComposerDraft);
  const input = useAssistantStore((s) => s.composerInput);
  const setInput = useAssistantStore((s) => s.setComposerInput);
  const lastFailedInput = useAssistantStore((s) => s.lastFailedInput);
  const retryLastFailed = useAssistantStore((s) => s.retryLastFailed);
  const blockedIssues = useAssistantStore((s) => s.blockedIssues);
  const fixBlockedIssues = useAssistantStore((s) => s.fixBlockedIssues);
  const fixAllDiagnostics = useAssistantStore((s) => s.fixAllDiagnostics);
  const candidateStale = useAssistantStore((s) => s.candidateStale);
  const discardStaleCandidate = useAssistantStore((s) => s.discardStaleCandidate);
  const revalidateRetained = useAssistantStore((s) => s.revalidateRetained);
  const pendingApproval = useAssistantStore((s) => s.pendingApproval);
  const approvePendingModel = useAssistantStore((s) => s.approvePendingModel);
  const rejectPendingModel = useAssistantStore((s) => s.rejectPendingModel);
  const [attachments, setAttachments] = useState<ChatAttachment[]>([]);
  const [attachError, setAttachError] = useState<string | null>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const [showJump, setShowJump] = useState(false);
  const scroller = useRef<HTMLDivElement>(null);
  // The chat follows new text only while the person is near the bottom: scrolling up to read stays where it is.
  const following = useRef(true);
  const programmaticScrollRef = useRef(false);
  const lastScrollTopRef = useRef(0);
  const textareaRef = useRef<HTMLTextAreaElement>(null);

  const scrollToBottom = useCallback(() => {
    const box = scroller.current;
    if (!box) return;
    programmaticScrollRef.current = true;
    box.scrollTop = box.scrollHeight;
    lastScrollTopRef.current = box.scrollTop;
    requestAnimationFrame(() => {
      programmaticScrollRef.current = false;
    });
  }, []);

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
    following.current = true;
    lastScrollTopRef.current = 0;
    const raf = requestAnimationFrame(() => setShowJump(false));
    return () => cancelAnimationFrame(raf);
  }, [activeId]);

  useEffect(() => {
    if (following.current) scrollToBottom();
  }, [messages, draft, activity, activitySteps, scrollToBottom]);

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

  const pendingQuestions = pendingQuestionsOf(messages, sending, draft);
  // A card waiting for its answers locks the chat box: the answer is given on the card.
  const awaitingAnswers = pendingQuestions.length > 0;

  const onPaste = (event: ClipboardEvent<HTMLTextAreaElement>) => {
    if (!project || awaitingAnswers) return;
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
    if (!project || awaitingAnswers) return;
    if (event.dataTransfer?.files?.length) {
      addFiles(event.dataTransfer.files);
    }
  };

  const submit = (event?: FormEvent) => {
    event?.preventDefault();
    if (!project || awaitingAnswers || (!input.trim() && attachments.length === 0) || sending) return;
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
    following.current = true;
    setShowJump(false);
    scrollToBottom();
  };

  const onKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing) submit(event);
  };

  const lastMessage = !sending && draft === null && messages.length > 0 ? messages[messages.length - 1]! : null;

  return (
    <>
      <div className="relative flex min-h-0 min-w-0 flex-1 flex-col">
      <div
        ref={scroller}
        className="min-w-0 flex-1 overflow-y-auto overflow-x-hidden"
        onScroll={(event) => {
          const box = event.currentTarget;
          const distFromBottom = box.scrollHeight - box.scrollTop - box.clientHeight;
          const scrolledUp = box.scrollTop < lastScrollTopRef.current - 2;
          lastScrollTopRef.current = box.scrollTop;
          if (programmaticScrollRef.current && distFromBottom < 80) return;
          const atBottom = distFromBottom <= 48;
          if (scrolledUp && !atBottom) {
            following.current = false;
            setShowJump(true);
            return;
          }
          following.current = atBottom;
          setShowJump(!atBottom && (sending || messages.length > 0));
        }}
      >
        <div className="flex min-w-0 flex-col gap-2.5 p-3">
          {messages.length === 0 && draft === null && (
            <div className="py-10 text-center">
              <p className="text-sm text-muted-foreground">
                {!project
                  ? "Choose a project below to start chatting with the assistant."
                  : mode === "planner"
                    ? "Describe what to build. The planner writes a spec for your confirmation before implementation."
                    : `Ask about ${project.name}, or switch to Plan (Shift+Tab) for a spec.`}
              </p>
            </div>
          )}
          {messages.map((m, idx) => (
            <Bubble
              key={m.id}
              messageId={m.id}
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
                !sending && (lastFailedInput || blockedIssues.length > 0 || candidateStale) ? (
                  <>
                    {lastFailedInput ? (
                      <Button type="button" size="sm" variant="outline" className="h-6 px-2 text-[11px]" onClick={() => void retryLastFailed()}>
                        Retry
                      </Button>
                    ) : null}
                    {candidateStale ? (
                      <Button type="button" size="sm" variant="outline" className="h-6 px-2 text-[11px]" onClick={() => void discardStaleCandidate()}>
                        Discard stale candidate
                      </Button>
                    ) : null}
                    {blockedIssues.length > 0 ? (
                      <Button type="button" size="sm" variant="outline" className="h-6 px-2 text-[11px]" onClick={() => void revalidateRetained()}>
                        Revalidate (no AI)
                      </Button>
                    ) : null}
                    {blockedIssues.length > 0 ? (
                      <Button type="button" size="sm" variant="outline" className="h-6 px-2 text-[11px]" onClick={() => void fixBlockedIssues()}>
                        Fix diagnostics once
                      </Button>
                    ) : null}
                    {blockedIssues.length > 0 ? (
                      <Button type="button" size="sm" variant="outline" className="h-6 px-2 text-[11px]" onClick={() => void fixAllDiagnostics()}>
                        Fix all
                      </Button>
                    ) : null}
                  </>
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
                    <Button type="button" size="sm" variant="default" className="h-6 px-2 text-[11px]" disabled={sending} onClick={() => void retryWithImages()}>
                      Retry with images
                    </Button>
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
          {!sending && specApprovalBlocker(spec) && (
            <InlineNotice
              tone="warning"
              title="Plan needs contract repair before approval"
              reason={specApprovalBlocker(spec) ?? ""}
              actions={
                <Button
                  type="button"
                  size="sm"
                  variant="default"
                  className="h-6 px-2 text-[11px]"
                  onClick={() =>
                    void send(
                      "Repair the plan's application contract so it satisfies schema validation while preserving all approved business scope and design references.",
                    )
                  }
                >
                  Repair Plan
                </Button>
              }
            />
          )}
          {!sending && approvalStatus === "idle" && canResumeBuild(spec) && (
            <InlineNotice
              tone="warning"
              title="Approved build is not finished"
              reason={`State: ${spec?.harness?.terminalState ?? "unknown"}. ${friendlyFailureCopy(null, (spec?.harness?.blockers ?? [])[0]) ?? (spec?.harness?.blockers ?? [])[0] ?? "Resume continues from the last valid checkpoint without re-approving or re-planning."}`}
              actions={
                <Button type="button" size="sm" variant="default" className="h-6 px-2 text-[11px]" onClick={() => void resumeBuild()}>
                  Resume Build
                </Button>
              }
            />
          )}
          {!sending && approvalStatus === "handoff_failed" && (
            <InlineNotice
              tone="warning"
              title="Plan approved, but build handoff failed"
              reason={error ?? "Could not start the build turn. Resume without re-approving the specification."}
              actions={
                <Button
                  type="button"
                  size="sm"
                  variant="default"
                  className="h-6 px-2 text-[11px]"
                  onClick={() => void resumeBuild()}
                >
                  Resume Build
                </Button>
              }
            />
          )}
          {pendingApproval && (
            <InlineNotice
              tone="warning"
              title="Security-sensitive model changes require approval"
              reason={pendingApproval.securityDiff.join("; ")}
              actions={
                <>
                  <Button
                    type="button"
                    size="sm"
                    variant="default"
                    className="h-6 px-2 text-[11px]"
                    disabled={sending}
                    onClick={() => void approvePendingModel()}
                  >
                    Approve &amp; Apply
                  </Button>
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    className="h-6 px-2 text-[11px] text-muted-foreground"
                    disabled={sending}
                    onClick={rejectPendingModel}
                  >
                    Reject
                  </Button>
                </>
              }
            />
          )}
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
        <QuestionCard
          key={lastMessage.id}
          questions={pendingQuestions}
          disabled={sending}
          onSubmit={(reply) => {
            following.current = true;
            setShowJump(false);
            void send(reply);
          }}
        />
      )}
      <ComposerBar />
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
          disabled={!project || sending || awaitingAnswers}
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
          disabled={!project || awaitingAnswers}
          value={input}
          onChange={(e) => setInput(e.target.value)}
          onKeyDown={onKeyDown}
          onPaste={onPaste}
          placeholder={
            !project
              ? "Choose a project below to chat..."
              : awaitingAnswers
                ? "Answer the questions above to continue."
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
          <Button type="submit" size="icon-sm" aria-label="Send" disabled={!project || awaitingAnswers || (!input.trim() && attachments.length === 0)}>
            <SendHorizontal className="size-3.5" />
          </Button>
        )}
      </form>
    </>
  );
}

/** Where a planner chat is: single-plan status, spec toggle, and one-click Approve & Build. */
