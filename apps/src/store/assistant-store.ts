import { create } from "zustand";
import * as api from "@/adapters/assistant-api";
import {
  IMAGE_GENERATOR_UNAVAILABLE,
  parsePersistedError,
  parseScreens,
  parseShell,
  uiuxScreenIssues,
  type AssistantAction,
  type AssistantEvent,
  type ComposerMode } from "@/domain/assistant";
import { useProjectsStore } from "@/store/projects-store";
import {
  applyGeneratedScreens,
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
  trueChangeIssues,
  userStopped,
  type AssistantState,
  type SelectedProject } from "./assistant-store-helpers";

export type { SelectedProject };

export const useAssistantStore = create<AssistantState>()((set, get) => {
  /** A link Masih Awam no longer accepts sends the person back to "Connect". */
  const handle = (err: unknown) => {
    if (err instanceof api.AssistantError && err.code === "assistant_not_connected") {
      set((s) => ({ status: s.status ? { ...s.status, connected: false } : s.status, error: null }));
    } else {
      set({ error: message(err) });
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
    error: null,
    imageIssue: null,
    spec: null,
    panelOpen: false,
    composerDraft: null,
    composerInput: "",
    lastFailedInput: null,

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
        if (running) {
          const resumeCtrl = new AbortController();
          setController(resumeCtrl);
          set({ sending: true, draft: "", activity: "Resuming response...", activitySteps: ["Resuming response..."], error: null });
          let pendingResumeApply: Promise<{ projectId: string | null; error?: string; problems?: string[] }> = Promise.resolve({ projectId: null });
          let resumedValidationIssues: string[] = [];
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
                  const generated = event.message ? parseScreens(event.message.content) : [];
                  const shell = event.message ? parseShell(event.message.content) : null;
                  if ((generated.length > 0 || shell) && get().project) {
                    pendingResumeApply = applyGeneratedScreens(generated, get().project, shell);
                  }
                  set((s) => ({
                    messages:
                      event.message && !s.messages.some((m) => m.id === event.message!.id)
                        ? [...s.messages, event.message]
                        : s.messages,
                    draft: null,
                    activity: null,
                    activitySteps: [],
                    ...(event.spec ? { spec: event.spec } : {}),
                  }));
                } else if (event.type === "error") {
                  resumeBatcher.flushNow();
                  set(
                  event.code === IMAGE_GENERATOR_UNAVAILABLE
                    ? { imageIssue: event.detail, error: null, activity: null }
                    : { error: event.detail, activity: null },
                );
                }
              },
              resumeCtrl.signal,
            );
            const applied = await pendingResumeApply;
            if (applied.error) {
              set({ error: `Failed to save screens to project: ${applied.error}` });
            } else if (applied.projectId && get().mode === "chat") {
              const latestProjects = useProjectsStore.getState().projects;
              const targetProject = latestProjects.find((p) => p.id === applied.projectId);
              resumedValidationIssues = [
                ...(applied.problems ?? []),
                ...(targetProject ? uiuxScreenIssues(targetProject, latestProjects) : []),
                ...(targetProject ? trueChangeIssues(targetProject, latestProjects) : []),
              ];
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
            void get().send("", "fix_validation", resumedValidationIssues.slice(0, 30).map((m) => m.slice(0, 400)));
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
                const applied = await applyGeneratedScreens(generated, project, shell);
                if (applied.error) set({ error: `Failed to save screens to project: ${applied.error}` });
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
        error: null,
        imageIssue: null,
        spec: null,
        composerInput: "",
        lastFailedInput: null,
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
      set({ sending: true, error: null, imageIssue: null, lastFailedInput: null });

      const runTurn = async (
        payload: {
          content?: string;
          action?: AssistantAction;
          validationIssues?: string[];
          attachments?: { name: string; mimeType: string; data: string }[];
        },
        fixCount: number,
      ): Promise<void> => {
        const activeCtrl = new AbortController();
        setController(activeCtrl);
        const initialActivity = get().mode === "planner" ? "Researching & thinking..." : "Thinking...";
        set({ draft: "", activity: initialActivity, activitySteps: [initialActivity], thinking: "" });
        let pendingApply: Promise<{ projectId: string | null; error?: string; problems?: string[] }> = Promise.resolve({ projectId: null });
        let finalContent = "";
        let generatedCount = 0;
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
          const linkedIds = boundProject
            ? [
                ...(boundProject.uiuxImports ?? []).map((i) => i.projectId),
                ...(boundProject.serviceImports ?? []).map((i) => i.projectId),
                ...(boundProject.imports ?? []).map((i) => i.projectId),
              ]
            : [];
          const reverseLinkedIds = boundProject
            ? allProjects
                .filter(
                  (p) =>
                    p.id !== boundProject.id &&
                    [...(p.uiuxImports ?? []), ...(p.serviceImports ?? []), ...(p.imports ?? [])].some(
                      (i) => i.projectId === boundProject.id,
                    ),
                )
                .map((p) => p.id)
            : [];
          const boundTokens = new Set(
            (boundProject?.name ?? "")
              .toLowerCase()
              .split(/[^a-z0-9]+/)
              .filter((t) => t.length >= 3),
          );
          const siblingIds = boundProject
            ? [...allProjects]
                .filter((p) => p.id !== boundProject.id)
                .sort((a, b) => {
                  const score = (name: string) =>
                    name
                      .toLowerCase()
                      .split(/[^a-z0-9]+/)
                      .filter((t) => boundTokens.has(t)).length;
                  return score(b.name) - score(a.name);
                })
                .map((p) => p.id)
            : [];
          const refIds = [
            ...new Set([...referenceProjects.map((r) => r.id), ...linkedIds, ...reverseLinkedIds, ...siblingIds]),
          ]
            .filter((id) => id && id !== project?.id)
            .slice(0, 5);
          const liveIssues = payload.validationIssues ?? (boundProject ? trueChangeIssues(boundProject, allProjects) : []);
          await api.sendMessage(
            {
              ...(payload.content ? { content: payload.content } : {}),
              ...(payload.action ? { action: payload.action } : {}),
              ...(liveIssues.length > 0 ? { validation_issues: liveIssues } : {}),
              ...(payload.attachments?.length ? { attachments: payload.attachments } : {}),
              ...(activeId ? { conversation_id: activeId } : {}),
              mode,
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
                const generated = event.message ? parseScreens(finalContent) : [];
                const shell = event.message ? parseShell(finalContent) : null;
                generatedCount = generated.length;
                if (generated.length > 0 || shell) {
                  if (!get().project) {
                    set({ error: "Select or create a UI/UX project first so the assistant can save screens." });
                  } else {
                    pendingApply = applyGeneratedScreens(generated, get().project, shell);
                  }
                }
                set((s) => ({
                  messages: event.message ? [...s.messages, event.message] : s.messages,
                  draft: null,
                  activity: null,
                  activitySteps: [],
                  thinking: "",
                  ...(event.spec ? { spec: event.spec } : {}),
                }));
              } else {
                deltaBatcher.flushNow();
                set(
                  event.code === IMAGE_GENERATOR_UNAVAILABLE
                    ? { imageIssue: event.detail, error: null, activity: null }
                    : { error: event.detail, activity: null },
                );
              }
            },
            activeCtrl.signal,
          );
          const applied = await pendingApply;
          if (applied.error) {
            set({ error: `Failed to save screens to project: ${applied.error}` });
          }
          const appliedProjectId = applied.projectId;

          if (get().mode === "chat" && generatedCount > 0 && appliedProjectId && fixCount < 2) {
            const latestProjects = useProjectsStore.getState().projects;
            const targetProject = latestProjects.find((p) => p.id === appliedProjectId);
            const issues = [
              ...(applied.problems ?? []),
              ...(targetProject ? uiuxScreenIssues(targetProject, latestProjects) : []),
              ...(targetProject ? trueChangeIssues(targetProject, latestProjects) : []),
            ];
            if (issues.length > 0) {
              await runTurn({ action: "fix_validation", validationIssues: issues.slice(0, 30).map((m) => m.slice(0, 400)) }, fixCount + 1);
              return;
            }
          }
        } catch (err) {
          deltaBatcher.flushNow();
          if (!(err instanceof DOMException && err.name === "AbortError")) {
            handle(err);
            if (!receivedStart && payload.content) {
              set((s) => ({
                lastFailedInput: payload.content ?? null,
                composerInput: s.composerInput.trim() ? s.composerInput : (payload.content ?? ""),
              }));
            }
          }
        } finally {
          deltaBatcher.flushNow();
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
          0,
        );
      } finally {
        set({ sending: false, draft: null, activity: null });
      }
    },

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
      const res = await applyGeneratedScreens(screens, target, uiuxShell);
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

    dismissImageIssue: () => set({ imageIssue: null }),

    approve: async () => {
      const { activeId, sending } = get();
      if (!activeId || sending) return;
      try {
        const spec = await api.approveSpec(activeId);
        const proj = get().project;
        set({ spec, mode: "chat", error: null });
        if (!proj) {
          set({ error: "Plan approved. Select or create a project below, then send a message to start building." });
          return;
        }
        await get().send("", "approve_handoff");
      } catch (err) {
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
