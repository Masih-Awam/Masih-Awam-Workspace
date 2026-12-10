import type { AssistantContinuation } from "@/domain/assistant-continuation";
import { ledgerActions } from "./assistant-ledger-actions";
import { diagnosticsFollowUp } from "./assistant-diagnostic-gate";
import { flushPendingStages, flushStages, noteStage } from "./assistant-trace-events";
import { authorizeNextGroup, beginOperation, takeCheckpoint, terminalAllowsApply } from "./assistant-terminal";
import { create } from "zustand";
import * as api from "@/adapters/assistant-api";
import {
  IMAGE_GENERATOR_UNAVAILABLE,
  parseModelErrors,
  parsePersistedError,
  parseQuestions,
  parseScreens,
  parseShell,
  type AssistantAction,
  type AssistantEvent,
  type AssistantMessage,
  type ComposerMode,
  type Spec,
} from "@/domain/assistant";
import { useProjectsStore } from "@/store/projects-store";
import { restoreLedgerState } from "./assistant-candidate";
import { approvedActionsOf, approvedRoutesOf, candidateScopeOf, captureGenerationBase } from "./assistant-scope";
import { collectReferenceProjectIds, createOperationTrace, formatCausalError } from "./assistant-trace";
import {
  applyGeneratedScreens,
  collectCodegenIssues,
  collectProjectIssues,
  collectTestStructureIssues,
  buildVerificationOf, commitApprovedCandidate,
  controller,
  createDeltaBatcher,
  message,
  pushActivityStep,
  readActiveConversationId,
  readActiveProject,
  saveActiveConversationId,
  saveActiveProject,
  setController,
  setUserStopped,
  streamingActivityLabel,
  toPendingApproval,
  userStopped,
  type AssistantState,
  type SelectedProject,
} from "./assistant-store-helpers";

export type { SelectedProject };

export const useAssistantStore = create<AssistantState>()((set, get) => {
  /** A link Masih Awam no longer accepts sends the person back to "Connect". */
  const handle = (err: unknown) => {
    if (err instanceof api.AssistantError && err.code === "assistant_not_connected") {
      set((s) => ({ status: s.status ? { ...s.status, connected: false } : s.status, error: null }));
    } else {
      const traceId = err instanceof api.AssistantError ? err.traceId : undefined;
      set({ error: traceId ? `${message(err)} [Trace: ${traceId}]` : message(err) });
    }
  };

  return {
    status: null,
    conversations: [],
    activeId: null,
    mode: "chat",
    project: readActiveProject(),
    referenceProjects: [],
    messages: [],
    draft: null,
    activity: null,
    activitySteps: [],
    thinking: "",
    sending: false,
    approvalStatus: "idle",
    error: null,
    imageIssue: null,
    spec: null,
    panelOpen: false,
    composerDraft: null,
    composerInput: "",
    lastFailedInput: null,
    blockedIssues: [],
    candidateStale: false,
    pendingApproval: null,

    approvePendingModel: async () => {
      const pending = get().pendingApproval;
      if (!pending) return;
      const res = await commitApprovedCandidate(pending);
      if (res.error) {
        set({ error: `Failed to save approved model: ${res.error}`, pendingApproval: null });
        return;
      }
      set({ pendingApproval: null, error: null });
    },

    rejectPendingModel: () => {
      set({ pendingApproval: null, error: null });
    },

    setPanelOpen: (panelOpen) => set({ panelOpen }),

    setComposerDraft: (composerDraft) => set({ composerDraft }),

    setComposerInput: (composerInput) => set({ composerInput }),

    sendExternalPrompt: async (text, opts) => {
      const trimmed = text.trim();
      if (!trimmed) return;
      set({ panelOpen: true });
      const { status, sending, composerDraft } = get();
      if (opts?.autoSend && status?.connected && !sending) {
        await get().send(trimmed);
        return;
      }
      const nextDraft = composerDraft?.trim() ? `${composerDraft.trim()}\n\n${trimmed}` : trimmed;
      set({ composerDraft: nextDraft });
    },

    loadStatus: async () => {
      try {
        set({ status: await api.fetchStatus() });
      } catch {
        set({ status: { configured: false, connected: false } });
      }
    },

    loadConversations: async () => {
      try {
        const list = await api.fetchConversations();
        set({ conversations: list, error: null });
        if (get().activeId === null && list.length > 0) {
          const savedId = readActiveConversationId();
          const target = list.find((c) => c.running) ?? (savedId ? list.find((c) => c.id === savedId) : undefined);
          if (target) await get().open(target);
        }
      } catch (err) {
        handle(err);
      }
    },

    open: async (conversation) => {
      const id = conversation.id;
      setUserStopped(false);
      controller?.abort();
      setController(null);
      saveActiveConversationId(id);
      const ctx = conversation.context;
      const mode: ComposerMode = ctx?.mode === "planner" ? "planner" : "chat";
      const project = ctx?.project ? { id: ctx.project.id, name: ctx.project.name } : null;
      if (project) saveActiveProject(project);
      set({
        activeId: id,
        mode,
        project,
        referenceProjects: [],
        messages: [],
        draft: null,
        activity: null,
        activitySteps: [],
        thinking: "",
        sending: false,
        approvalStatus: "idle",
        error: null,
        imageIssue: null,
        spec: null,
      });
      try {
        const [{ messages, running }, spec] = await Promise.all([
          api.fetchConversation(id),
          api.fetchSpec(id).catch((err) => {
            if (err instanceof api.AssistantError && err.status === 404) return null;
            throw err;
          }),
        ]);
        if (get().activeId !== id) return;
        const hasPendingDraft = !!spec && spec.phase !== "done" && spec[spec.phase].trim() !== "";
        const nextMode: ComposerMode = !spec
          ? mode
          : spec.phase === "done"
            ? "chat"
            : spec.phase === "requirements" || hasPendingDraft
              ? "planner"
              : "chat";
        const last = messages[messages.length - 1];
        const persistedErr = !running && last?.role === "assistant" ? parsePersistedError(last.content).error : null;
        set({
          messages,
          spec,
          mode: nextMode,
          ...(persistedErr?.code === IMAGE_GENERATOR_UNAVAILABLE ? { imageIssue: persistedErr.detail } : {}),
        });
        if (!running && project) {
          const ledger = await restoreLedgerState(project.id);
          if (get().activeId === id && (ledger.blockedIssues.length > 0 || ledger.candidateStale)) {
            set({ ...ledger, error: ledger.candidateStale ? "A retained candidate is stale; discard it explicitly to continue." : `A retained candidate is not saved: ${ledger.blockedIssues[0]}` });
          }
        }
        if (running) {
          const resumeCtrl = new AbortController();
          setController(resumeCtrl);
          set({ sending: true, draft: "", activity: "Resuming response...", activitySteps: ["Resuming response..."], error: null });
          let pendingResumeApply: ReturnType<typeof applyGeneratedScreens> = Promise.resolve({ projectId: null });
          let resumedValidationIssues: string[] = [];
          let resumedDoneMessage: AssistantMessage | null = null;
          let resumedDoneSpec: Spec | undefined;
          let resumedShouldHold = false;
          const resumeBatcher = createDeltaBatcher((chunk) => {
            set((s) => {
              const nextDraft = (s.draft ?? "") + chunk;
              const nextAct = streamingActivityLabel(nextDraft, s.activity);
              return {
                draft: nextDraft,
                activity: nextAct,
                activitySteps: nextAct !== (s.activity ?? "Writing response...") ? pushActivityStep(s.activitySteps, nextAct) : s.activitySteps,
              };
            });
          });
          try {
            let resumedScreens: ReturnType<typeof parseScreens> = [];
            let resumedShell: string | null = null;
            await api.attachConversationStream(
              id,
              (event: AssistantEvent) => {
                if (event.type === "start") {
                  saveActiveConversationId(event.conversation.id);
                  set((s) => ({
                    messages: s.messages.some((m) => m.id === event.message.id)
                      ? s.messages
                      : [...s.messages, event.message],
                  }));
                } else if (event.type === "status") {
                  set((s) => ({
                    activity: event.label,
                    activitySteps: pushActivityStep(s.activitySteps, event.label),
                  }));
                } else if (event.type === "delta") {
                  resumeBatcher.push(event.text);
                } else if (event.type === "done") {
                  resumeBatcher.flushNow();
                  const mayApply = terminalAllowsApply(event);
                  const generated = event.message && mayApply ? parseScreens(event.message.content) : [];
                  const shell = event.message && mayApply ? parseShell(event.message.content) : null;
                  if (!mayApply) set({ error: event.failure ? formatCausalError(event.failure, event.failure.message, event.traceId) : `The operation ended as "${event.outcome ?? "unknown"}", so nothing was applied.` });
                  resumedScreens = generated;
                  resumedShell = shell;
                  const holdForVerify = Boolean((generated.length > 0 || shell) && get().project);
                  if (holdForVerify) {
                    resumedShouldHold = true;
                    resumedDoneMessage = event.message;
                    resumedDoneSpec = event.spec;
                    pendingResumeApply = applyGeneratedScreens(generated, get().project, shell, { scope: candidateScopeOf(get().spec, get().activeId, get().project?.id) });
                  }
                  set((s) => ({
                    messages:
                      !holdForVerify && event.message && !s.messages.some((m) => m.id === event.message!.id)
                        ? [...s.messages, event.message]
                        : s.messages,
                    draft: null,
                    activity: holdForVerify ? "Verifying 0 errors & 0 warnings..." : null,
                    activitySteps: holdForVerify ? pushActivityStep(s.activitySteps, "Verifying 0 errors & 0 warnings...") : [],
                    ...(!holdForVerify && event.spec ? { spec: event.spec } : {}),
                  }));
                } else if (event.type === "error") {
                  resumeBatcher.flushNow();
                  set(event.code === IMAGE_GENERATOR_UNAVAILABLE ? { imageIssue: event.detail, error: null, activity: null } : { error: event.detail, activity: null });
                }
              },
              resumeCtrl.signal,
            );
            const applied = await pendingResumeApply;
            const commitResumedDone = () => {
              if (!resumedDoneMessage && !resumedDoneSpec) return;
              set((s) => ({
                messages:
                  resumedDoneMessage && !s.messages.some((m) => m.id === resumedDoneMessage!.id)
                    ? [...s.messages, resumedDoneMessage]
                    : s.messages,
                ...(resumedDoneSpec ? { spec: resumedDoneSpec } : {}),
              }));
            };
            if (applied.requiresApproval && applied.candidateHash && get().project) {
              commitResumedDone();
              set({ pendingApproval: toPendingApproval(resumedScreens, get().project!, resumedShell, applied), error: null });
            } else if (applied.repairable && applied.problems?.length) {
              commitResumedDone();
              resumedValidationIssues = applied.problems;
            } else if (applied.error) {
              commitResumedDone();
              set({ error: `Failed to save screens to project: ${applied.error}` });
            } else if (applied.projectId) {
              resumedValidationIssues = collectProjectIssues(applied.projectId, applied.problems ?? []);
              if (resumedValidationIssues.length === 0 && !userStopped) {
                set((s) => ({
                  activity: "Running unit tests & 100% coverage check...",
                  activitySteps: pushActivityStep(s.activitySteps, "Running unit tests & 100% coverage check..."),
                }));
                resumedValidationIssues = collectTestStructureIssues(applied.projectId, approvedRoutesOf(get().spec), approvedActionsOf(get().spec));
              }
              if (resumedValidationIssues.length === 0 && !userStopped) {
                set((s) => ({
                  activity: "Running linter & build verification...",
                  activitySteps: pushActivityStep(s.activitySteps, "Running linter & build verification..."),
                }));
                resumedValidationIssues = await collectCodegenIssues(applied.projectId, buildVerificationOf(get, set));
              }
              if (resumedValidationIssues.length === 0) {
                commitResumedDone();
              }
            } else if (resumedShouldHold) {
              commitResumedDone();
            }
          } catch (err) {
            resumeBatcher.flushNow();
            if (!(err instanceof DOMException && err.name === "AbortError")) handle(err);
          } finally {
            resumeBatcher.flushNow();
            if (controller === resumeCtrl) setController(null);
            set({ sending: false, draft: null, activity: null });
          }
          if (!userStopped && resumedValidationIssues.length > 0) {
            // Fail closed: surface the first causal diagnostic and wait for an explicit, user-authorized fix.
            set({
              blockedIssues: resumedValidationIssues,
              error: `Verification blocked: ${resumedValidationIssues.length} issue(s). First issue: ${resumedValidationIssues[0]}`,
            });
          }
        } else if (project) {
          // If the background run completed while away, ensure any unapplied screens and shell are synced to the project.
          const latestAssistant = [...messages].reverse().find((m) => m.role === "assistant");
          const generated = latestAssistant ? parseScreens(latestAssistant.content) : [];
          const shell = latestAssistant ? parseShell(latestAssistant.content) : null;
          if (generated.length > 0 || shell) {
            const pStore = useProjectsStore.getState();
            if (pStore.projects.length === 0) await pStore.load();
            const bound = useProjectsStore.getState().projects.find((p) => p.id === project.id);
            if (bound?.kind === "uiux") {
              const existingRoutes = new Set(
                bound.elements
                  .filter((e) => e.kind === "screen")
                  .map((e) => (e.route ?? "").toLowerCase()),
              );
              const missing =
                generated.some((g) => !existingRoutes.has(g.route.toLowerCase())) ||
                Boolean(shell && !bound.uiuxShell?.trim());
              if (missing) {
                const applied = await applyGeneratedScreens(generated, project, shell, { scope: candidateScopeOf(get().spec, get().activeId, get().project?.id) });
                if (applied.requiresApproval && applied.candidateHash) {
                  set({ pendingApproval: toPendingApproval(generated, project, shell, applied), error: null });
                } else if (applied.error) {
                  set({ error: `Failed to save screens to project: ${applied.error}` });
                }
              }
            }
          }
        }
      } catch (err) {
        handle(err);
      }
    },

    startNew: () => {
      setUserStopped(false);
      controller?.abort();
      setController(null);
      saveActiveConversationId(null);
      set({
        activeId: null,
        mode: "chat",
        referenceProjects: [],
        messages: [],
        draft: null,
        activity: null,
        activitySteps: [],
        thinking: "",
        sending: false,
        approvalStatus: "idle",
        error: null,
        imageIssue: null,
        spec: null,
        composerInput: "",
        lastFailedInput: null,
        blockedIssues: [],
        candidateStale: false,
      });
    },

    setMode: (mode) => set({ mode }),

    setProject: (project) => {
      if (get().activeId !== null && get().project !== null) return;
      saveActiveProject(project);
      set((s) => ({
        project,
        referenceProjects: project ? s.referenceProjects.filter((r) => r.id !== project.id) : s.referenceProjects,
      }));
    },

    toggleReferenceProject: (ref) => {
      const boundId = get().project?.id;
      if (boundId && ref.id === boundId) return;
      set((s) => {
        const exists = s.referenceProjects.some((r) => r.id === ref.id);
        return {
          referenceProjects: exists
            ? s.referenceProjects.filter((r) => r.id !== ref.id)
            : [...s.referenceProjects, ref].slice(0, 5),
        };
      });
    },

    send: async (content, action, validationIssues, attachments) => {
      const initialText = content.trim();
      const wireAttachments = attachments?.map(({ name, mimeType, data }) => ({ name, mimeType, data })) ?? [];
      if ((!initialText && !action && wireAttachments.length === 0) || get().sending) return;
      if (!get().project) {
        set({ error: "Select a project before sending a message." });
        return;
      }
      setUserStopped(false);
      beginOperation(); let nextGroup = false; let needsDiagnostics = false;
      set({ sending: true, error: null, imageIssue: null, lastFailedInput: null, blockedIssues: [] });
      const opTrace = createOperationTrace(); await captureGenerationBase(get().project?.id ?? ""); void flushPendingStages();

      const runTurn = async (
        payload: {
          content?: string;
          action?: AssistantAction;
          validationIssues?: string[];
          diagnosticsChecked?: boolean;
          attachments?: { name: string; mimeType: string; data: string }[];
        },
      ): Promise<void> => {
        const activeCtrl = new AbortController();
        setController(activeCtrl);
        const initialActivity =
          payload.action === "fix_validation"
            ? "Applying explicit fix to the failed group..."
            : get().mode === "planner"
              ? "Researching & thinking..."
              : "Thinking...";
        set({ draft: "", activity: initialActivity, activitySteps: [initialActivity], thinking: "" });
        let pendingApply: ReturnType<typeof applyGeneratedScreens> = Promise.resolve({ projectId: null });
        let finalContent = "";
        let doneMessage: AssistantMessage | null = null;
        let doneSpec: Spec | undefined;
        let doneTraceId = opTrace.traceId; let doneContinuation: AssistantContinuation | undefined;
        let doneOutcome: string | undefined;
        let doneFailure: ReturnType<typeof formatCausalError> | null = null;
        let doneFailureRaw = null as NonNullable<Extract<AssistantEvent, { type: "done" }>["failure"]> | null;
        let appliedAny = false;
        let streamErrored = false;
        let receivedStart = false;
        const deltaBatcher = createDeltaBatcher((chunk) => {
          set((s) => {
            const nextDraft = (s.draft ?? "") + chunk;
            const nextAct = streamingActivityLabel(nextDraft, s.activity);
            return {
              draft: nextDraft,
              activity: nextAct,
              activitySteps: nextAct !== (s.activity ?? "Writing response...") ? pushActivityStep(s.activitySteps, nextAct) : s.activitySteps,
            };
          });
        });

        try {
          const { activeId, mode, project, referenceProjects } = get();
          const allProjects = useProjectsStore.getState().projects;
          const boundProject = project ? allProjects.find((p) => p.id === project.id) : undefined;
          const refIds = collectReferenceProjectIds(
            boundProject,
            allProjects,
            referenceProjects.map((r) => r.id),
            project?.id,
          );
          const liveIssues = (payload.validationIssues ?? (boundProject ? collectProjectIssues(boundProject.id) : []))
            .map((s) => s.trim().slice(0, 1800))
            .filter(Boolean)
            .slice(0, 30);
          let lastGeneratedScreens: ReturnType<typeof parseScreens> = [];
          let lastGeneratedShell: string | null = null;
          await api.sendMessage(
            {
              ...(payload.content ? { content: payload.content } : {}),
              ...(payload.action ? { action: payload.action } : {}),
              ...(liveIssues.length > 0 ? { validation_issues: liveIssues } : {}),
              ...(payload.diagnosticsChecked ? { diagnostics_checked: true } : {}),
              ...(payload.action === "approve_handoff" ? (() => { const c = takeCheckpoint(); return c ? { continuation_checkpoint: c } : {}; })() : {}),
              ...(payload.attachments?.length ? { attachments: payload.attachments } : {}),
              ...(activeId ? { conversation_id: activeId } : {}),
              ...(payload.action !== "fix_validation" && payload.action !== "approve_handoff" ? { mode } : {}),
              ...(project ? { project_id: project.id } : {}),
              ...(refIds.length > 0 ? { reference_project_ids: refIds } : {}),
            },
            (event) => {
              if (event.type === "start") {
                receivedStart = true;
                saveActiveConversationId(event.conversation.id);
                set((s) => ({
                  activeId: event.conversation.id,
                  lastFailedInput: null,
                  ...(payload.action === "approve_handoff" ? { approvalStatus: "building" as const } : {}),
                  messages: [...s.messages, event.message],
                  conversations: [event.conversation, ...s.conversations.filter((c) => c.id !== event.conversation.id)],
                }));
              } else if (event.type === "status") {
                set((s) => ({
                  activity: event.label,
                  activitySteps: pushActivityStep(s.activitySteps, event.label),
                }));
              } else if (event.type === "thinking") {
                set((s) => ({ thinking: s.thinking + event.text, activity: s.activity ?? "Thinking..." }));
              } else if (event.type === "delta") {
                deltaBatcher.push(event.text);
              } else if (event.type === "done") {
                deltaBatcher.flushNow();
                finalContent = event.message?.content ?? "";
                doneMessage = event.message;
                doneSpec = event.spec;
                doneTraceId = event.traceId ?? opTrace.traceId;
                doneOutcome = event.outcome;
                if (event.outcome === "diagnostics_needed") needsDiagnostics = true;
                doneFailureRaw = event.failure ?? null;
                doneContinuation = event.continuation;
                doneFailure = doneFailureRaw ? formatCausalError(doneFailureRaw, doneFailureRaw.message, doneTraceId) : null;
                const mayApply = terminalAllowsApply(event);
                const generated = event.message && mayApply ? parseScreens(finalContent) : [];
                const shell = event.message && mayApply ? parseShell(finalContent) : null;
                lastGeneratedScreens = generated;
                lastGeneratedShell = shell;
                const modelErrors = event.message ? parseModelErrors(finalContent) : [];
                const hasGenerated = generated.length > 0 || shell !== null;
                const hasQuestionsOnly =
                  !hasGenerated && modelErrors.length === 0 && Boolean(event.message && parseQuestions(finalContent).length > 0);
                if (hasGenerated) {
                  if (!get().project) {
                    set({ error: "Select or create a project first so the assistant can save changes." });
                  } else {
                    appliedAny = true;
                    pendingApply = applyGeneratedScreens(generated, get().project, shell, { scope: candidateScopeOf(get().spec, get().activeId, get().project?.id) });
                  }
                }
                const shouldHoldForVerify =
                  !hasQuestionsOnly && (appliedAny || modelErrors.length > 0 || payload.action === "fix_validation");
                set((s) => ({
                  messages: !shouldHoldForVerify && event.message ? [...s.messages, event.message] : s.messages,
                  draft: null,
                  activity: shouldHoldForVerify ? "Verifying 0 errors & 0 warnings..." : null,
                  activitySteps: shouldHoldForVerify ? pushActivityStep(s.activitySteps, "Verifying 0 errors & 0 warnings...") : [],
                  thinking: "",
                  ...(!shouldHoldForVerify && event.spec ? { spec: event.spec } : {}),
                }));
              } else {
                streamErrored = true;
                deltaBatcher.flushNow();
                const errMsg = formatCausalError(event.failure, event.detail, event.traceId ?? opTrace.traceId);
                set(
                  event.code === IMAGE_GENERATOR_UNAVAILABLE
                    ? { imageIssue: event.detail, error: null, activity: null }
                    : {
                        error: errMsg,
                        activity: null,
                        ...(payload.action === "approve_handoff" ? { approvalStatus: "handoff_failed" as const } : {}),
                      },
                );
              }
            },
            activeCtrl.signal,
            opTrace.nextHeaders(),
          );
          const applied = await pendingApply;
          noteStage(doneTraceId, { stage: "terminal", status: doneFailureRaw ? "error" : "ok", ...(doneFailureRaw ? { code: doneFailureRaw.code } : {}), detail: doneOutcome ?? "unknown" });
          if (appliedAny) noteStage(doneTraceId, { stage: "apply", status: applied.error ? "error" : "ok", ...(applied.error ? { detail: applied.error } : {}) });
          const commitDoneMessage = () => {
            if (!doneMessage && !doneSpec) return;
            set((s) => ({
              messages:
                doneMessage && !s.messages.some((m) => m.id === doneMessage!.id)
                  ? [...s.messages, doneMessage]
                  : s.messages,
              ...(doneSpec ? { spec: doneSpec } : {}),
            }));
          };
          if (applied.requiresApproval && applied.candidateHash && get().project) {
            commitDoneMessage();
            set({ pendingApproval: toPendingApproval(lastGeneratedScreens, get().project!, lastGeneratedShell, applied), error: null });
            return;
          }
          if (applied.error && !applied.repairable) {
            commitDoneMessage();
            set({ error: `Failed to save screens to project: ${applied.error}`, candidateStale: applied.staleCandidate === true });
            return;
          }

          if (doneFailure && (doneOutcome === "blocked" || doneFailureRaw?.retryable === false || !appliedAny)) {
            commitDoneMessage();
            set({ error: doneFailure });
            return;
          }
          const modelErrors = doneMessage ? parseModelErrors(finalContent) : [];
          const hasQuestionsOnly =
            !appliedAny && !applied.repairable && modelErrors.length === 0 && Boolean(doneMessage && parseQuestions(finalContent).length > 0);
          const shouldVerify =
            !hasQuestionsOnly &&
            !streamErrored &&
            !userStopped &&
            (Boolean(applied.projectId) || Boolean(applied.repairable && applied.problems?.length) || modelErrors.length > 0 || payload.action === "fix_validation");
          if (shouldVerify) {
            const verifyProjectId = applied.projectId ?? get().project?.id ?? null;
            const projectIssues = applied.projectId && verifyProjectId
              ? collectProjectIssues(verifyProjectId, applied.problems ?? [])
              : (applied.problems?.length ? applied.problems : (payload.validationIssues ?? []));
            const noOpFix = payload.action === "fix_validation" && !appliedAny && !applied.repairable && !applied.error && modelErrors.length === 0 && !doneFailure;
            const issues = [...modelErrors, ...projectIssues, ...(noOpFix ? [`[error] Explicit fix produced no model changes to apply. [Trace: ${doneTraceId}]`] : [])];
            const verifiable = modelErrors.length === 0 && Boolean(applied.projectId ?? (payload.action === "fix_validation" && !applied.problems?.length));
            if (verifiable && verifyProjectId) {
              set((s) => ({ activity: "Running unit tests & 100% coverage check...", activitySteps: pushActivityStep(s.activitySteps, "Running unit tests & 100% coverage check...") }));
              // Between dependency groups the saved scope is checked against what exists; the full approved scope is checked once no group remains.
              const group = doneContinuation && !doneFailureRaw ? doneContinuation.completedRoutes : null;
              const scopeRoutes = group ? approvedRoutesOf(get().spec).filter((r) => group.some((g) => g.toLowerCase() === r)) : approvedRoutesOf(get().spec);
              const testIssues = collectTestStructureIssues(verifyProjectId, scopeRoutes, approvedActionsOf(get().spec, group ?? undefined));
              if (testIssues.length > 0) issues.push(...testIssues);
            }
            if (verifiable && verifyProjectId) {
              set((s) => ({ activity: "Running linter & build verification...", activitySteps: pushActivityStep(s.activitySteps, "Running linter & build verification...") }));
              // The build receipt only goes to Nexus when nothing else failed: a build that passes next to failing tests is not a verified one.
              const codegenIssues = await collectCodegenIssues(verifyProjectId, issues.length === 0 ? buildVerificationOf(get, set) : undefined);
              if (codegenIssues.length > 0) issues.push(...codegenIssues);
            }
            noteStage(doneTraceId, { stage: "verify", status: issues.length === 0 ? "ok" : "error", ...(issues.length > 0 ? { code: "verification_blocked", detail: issues[0] } : {}) });
            if (issues.length === 0) {
              commitDoneMessage();
              nextGroup = authorizeNextGroup({ ...(doneContinuation ? { continuation: doneContinuation } : {}), failure: doneFailureRaw }, (useProjectsStore.getState().projects.find((p) => p.id === verifyProjectId)?.elements ?? []).flatMap((e) => (e.kind === "screen" ? [e.route] : [])));
              return;
            }
            // Fail closed: stop at the first failed gate, keep the original causal diagnostics, and wait for an explicit fix.
            commitDoneMessage();
            set({
              blockedIssues: issues,
              error: `Verification blocked: ${issues.length} issue(s). First issue: ${issues[0]} [Trace: ${doneTraceId}]`,
            });
          } else if (appliedAny || payload.action === "fix_validation") {
            commitDoneMessage();
          }
        } catch (err) {
          deltaBatcher.flushNow();
          if (!(err instanceof DOMException && err.name === "AbortError")) {
            handle(err);
            if (payload.action === "approve_handoff") {
              set({ approvalStatus: "handoff_failed" });
            }
            if (!receivedStart && payload.content) {
              set((s) => ({
                lastFailedInput: payload.content ?? null,
                composerInput: s.composerInput.trim() ? s.composerInput : (payload.content ?? ""),
              }));
            }
          }
        } finally {
          deltaBatcher.flushNow();
          noteStage(doneTraceId, { stage: "ui_outcome", status: get().error ? "error" : "ok", ...(get().error ? { detail: get().error ?? "" } : {}) });
          void flushStages(doneTraceId);
          setController(null);
          const { draft, activeId, conversations } = get();
          set({ draft: null, activity: null });
          const current = conversations.find((c) => c.id === activeId);
          if (!userStopped && draft && current) void get().open(current);
        }
      };

      try {
        await runTurn(
          action
            ? { action, ...(validationIssues ? { validationIssues } : {}) }
            : {
                ...(initialText ? { content: initialText } : {}),
                ...(wireAttachments.length > 0 ? { attachments: wireAttachments } : {}),
              },
        );
        if (needsDiagnostics && !userStopped) await runTurn(await diagnosticsFollowUp(initialText, get, set));
      } finally {
        set((s) => ({
          sending: false,
          draft: null,
          activity: null,
          approvalStatus: s.approvalStatus === "handoff_failed" ? "handoff_failed" : "idle",
        }));
      }
      if (nextGroup && !userStopped && !get().error) await get().send("", "approve_handoff");
      if (needsDiagnostics && !userStopped) await get().fixAllDiagnostics();
    },

    ...ledgerActions(set, get),

    retryLastFailed: async () => {
      const text = get().lastFailedInput?.trim();
      if (!text || get().sending) return;
      set({ composerInput: "", lastFailedInput: null });
      await get().send(text);
    },

    applyScreens: async (screens, uiuxShell) => {
      const target = get().project;
      if (!target || (screens.length === 0 && !uiuxShell?.trim())) {
        set({ error: "Select a UI/UX project before applying screens." });
        return;
      }
      const res = await applyGeneratedScreens(screens, target, uiuxShell, { scope: candidateScopeOf(get().spec, get().activeId, get().project?.id) });
      if (res.requiresApproval && res.candidateHash) {
        set({ pendingApproval: toPendingApproval(screens, target, uiuxShell, res), error: null });
        return;
      }
      if (res.repairable && res.problems?.length) {
        set({
          blockedIssues: res.problems,
          error: `Failed to save screens to project: ${res.error ?? res.problems[0]}`,
        });
        return;
      }
      if (res.error) set({ error: `Failed to save screens to project: ${res.error}` });
    },

    stop: () => {
      setUserStopped(true);
      const { activeId, sending } = get();
      controller?.abort();
      setController(null);
      set({ sending: false, activity: null, activitySteps: [] });
      if (activeId && sending) {
        void (async () => {
          try {
            await api.stopConversationRun(activeId);
            const { messages } = await api.fetchConversation(activeId);
            if (get().activeId === activeId) set({ messages });
          } catch (err) {
            handle(err);
          }
        })();
      }
    },

    remove: async (id) => {
      try {
        await api.deleteConversation(id);
        set((s) => ({ conversations: s.conversations.filter((c) => c.id !== id) }));
        if (get().activeId === id) get().startNew();
      } catch (err) {
        handle(err);
      }
    },

    continueWithoutImages: () => get().send("", "continue_without_molab"),

    retryWithImages: () => get().send("", "retry_with_molab"),

    dismissImageIssue: () => set({ imageIssue: null }),

    approve: async () => {
      const { activeId, sending, approvalStatus, spec } = get();
      if (!activeId || sending || (approvalStatus !== "idle" && approvalStatus !== "handoff_failed")) return;
      if (spec?.phase === "done") return get().resumeBuild();
      set({ approvalStatus: "approving", error: null });
      try {
        const nextSpec = await api.approveSpec(activeId);
        const proj = get().project;
        set({ spec: nextSpec, mode: "chat", error: null, approvalStatus: proj ? "starting_build" : "idle" });
        if (!proj) return set({ error: "Plan approved. Select or create a project below, then send a message to start building." });
        await get().send("", "approve_handoff");
      } catch (err) {
        const refreshed = await api.fetchSpec(activeId).catch(() => null);
        set({ ...(refreshed ? { spec: refreshed } : {}), approvalStatus: refreshed?.phase === "done" ? "handoff_failed" : "idle" });
        handle(err);
      }
    },

    saveSpec: async (phase, content) => {
      const { activeId, sending } = get();
      if (!activeId || sending) return false;
      try {
        const spec = await api.updateSpec(activeId, phase, content);
        set({ spec, error: null });
        return true;
      } catch (err) {
        handle(err);
        return false;
      }
    },

    disconnect: async () => {
      try {
        await api.disconnect();
        saveActiveProject(null);
        get().startNew();
        set({ project: null, conversations: [], status: { configured: true, connected: false } });
      } catch (err) {
        handle(err);
      }
    },
  };
});
