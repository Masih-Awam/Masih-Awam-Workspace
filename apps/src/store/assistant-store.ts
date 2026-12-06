import { create } from "zustand";
import * as api from "@/adapters/assistant-api";
import {
  parseScreens,
  parseShell,
  streamingScreenName,
  uiuxScreenIssues,
  IMAGE_GENERATOR_UNAVAILABLE,
  parsePersistedError,
  type AssistantAction,
  type AssistantEvent,
  type AssistantMessage,
  type AssistantStatus,
  type ChatAttachment,
  type ComposerMode,
  type Conversation,
  type ParsedScreen,
  type Spec,
  type SpecPhase,
} from "@/domain/assistant";
import { uploadProjectAsset } from "@/adapters/assets-api";
import { renderPrototypeBody } from "@/adapters/prototype-render";
import { fontStylesheetsOf, prototypeStylesOf } from "@/domain/frontend-screens";
import { composeUiuxHtml } from "@/domain/uiux-shell";
import { widgetsFromHtml } from "@/domain/html-to-widgets";
import { createId, uniqueName } from "@/domain/ids";
import type { AssetElement, ScreenElement, Widget } from "@/domain/model";
import type { Project } from "@/domain/project";
import { validateProject } from "@/domain/validate";
import { useProjectsStore } from "@/store/projects-store";

function trueChangeIssues(project: Project, allProjects: readonly Project[]): string[] {
  if (project.kind === "uiux") return [];
  return validateProject(project, allProjects).map((i) => `[TrueChange ${i.severity}] ${i.message}`);
}

export interface SelectedProject {
  id: string;
  name: string;
  kind?: string;
}

interface AssistantState {
  status: AssistantStatus | null;
  conversations: Conversation[];
  activeId: string | null;
  /** Active composer mode: ordinary chat or spec-driven planner (like Claude Code's mode toggle). */
  mode: ComposerMode;
  /** Optional Workspace project attached to the chat (write-locked once session starts); null means general/greenfield. */
  project: SelectedProject | null;
  /** Additional read-only reference projects whose snapshots & plan ledgers are shared with the assistant. */
  referenceProjects: SelectedProject[];
  messages: AssistantMessage[];
  /** The reply being streamed, shown until it is saved. */
  draft: string | null;
  /** Live progress label while waiting or using tools (e.g. "Searching the web..."). */
  activity: string | null;
  /** Recent distinct progress steps for the current turn. */
  activitySteps: string[];
  /** Live model reasoning summary while streaming. */
  thinking: string;
  sending: boolean;
  error: string | null;
  /** Why the last turn stopped because the image generator is unreachable; the person decides what to do next. */
  imageIssue: string | null;
  /** A planner chat's spec so far; null for other chats and before the first reply. */
  spec: Spec | null;
  /** Whether the floating assistant panel is expanded. */
  panelOpen: boolean;
  /** External prompt queued into the composer (e.g. copied UI annotations). */
  composerDraft: string | null;
  /** Draft text in the chat composer, preserved across tab/panel toggles. */
  composerInput: string;
  /** Last user message that failed before the server accepted the turn, for one-click retry. */
  lastFailedInput: string | null;
  loadStatus: () => Promise<void>;
  loadConversations: () => Promise<void>;
  open: (conversation: Conversation) => Promise<void>;
  startNew: () => void;
  setMode: (mode: ComposerMode) => void;
  setProject: (project: SelectedProject | null) => void;
  toggleReferenceProject: (project: SelectedProject) => void;
  setPanelOpen: (open: boolean) => void;
  setComposerDraft: (draft: string | null) => void;
  setComposerInput: (input: string) => void;
  sendExternalPrompt: (text: string, opts?: { autoSend?: boolean }) => Promise<void>;
  send: (content: string, action?: AssistantAction, validationIssues?: string[], attachments?: ChatAttachment[]) => Promise<void>;
  retryLastFailed: () => Promise<void>;
  /** Re-runs the stopped turn without the image generator. */
  continueWithoutImages: () => Promise<void>;
  dismissImageIssue: () => void;
  applyScreens: (screens: readonly ParsedScreen[], uiuxShell?: string | null) => Promise<void>;
  stop: () => void;
  remove: (id: string) => Promise<void>;
  /** Approves the spec's current phase and asks the planner for the next one. */
  approve: () => Promise<void>;
  /** Saves inline user edits to one phase of the active spec. */
  saveSpec: (phase: SpecPhase, content: string) => Promise<boolean>;
  disconnect: () => Promise<void>;
}

const message = (err: unknown) =>
  err instanceof Error && err.message ? err.message : "The assistant is not available right now.";

const ACTIVE_CONV_KEY = "mawam_active_conversation_id";
const ACTIVE_PROJ_KEY = "mawam_active_project";

function saveActiveConversationId(id: string | null) {
  try {
    if (typeof window === "undefined" || !window.localStorage) return;
    if (id) window.localStorage.setItem(ACTIVE_CONV_KEY, id);
    else window.localStorage.removeItem(ACTIVE_CONV_KEY);
  } catch {
    /* ignore storage errors */
  }
}

function readActiveConversationId(): string | null {
  try {
    if (typeof window === "undefined" || !window.localStorage) return null;
    return window.localStorage.getItem(ACTIVE_CONV_KEY);
  } catch {
    return null;
  }
}

function saveActiveProject(project: SelectedProject | null) {
  try {
    if (typeof window === "undefined" || !window.localStorage) return;
    if (project) window.localStorage.setItem(ACTIVE_PROJ_KEY, JSON.stringify(project));
    else window.localStorage.removeItem(ACTIVE_PROJ_KEY);
  } catch {
    /* ignore storage errors */
  }
}

function readActiveProject(): SelectedProject | null {
  try {
    if (typeof window === "undefined" || !window.localStorage) return null;
    const raw = window.localStorage.getItem(ACTIVE_PROJ_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<SelectedProject>;
    return parsed?.id && parsed?.name ? { id: parsed.id, name: parsed.name, kind: parsed.kind } : null;
  } catch {
    return null;
  }
}

function pushActivityStep(prev: string[], label: string | null): string[] {
  if (!label) return prev;
  const base = label.replace(/\s+\(\d+s\)$/, "").trim();
  if (!base) return prev;
  const last = prev[prev.length - 1];
  if (last === base) return prev;
  return [...prev, base].slice(-4);
}

function streamingActivityLabel(nextDraft: string, current: string | null): string {
  const writing = streamingScreenName(nextDraft);
  if (writing) return `Building screen: ${writing}...`;
  if (/<spec\b/i.test(nextDraft) && !/<\/spec>/i.test(nextDraft)) return "Drafting specification...";
  return current ?? "Writing response...";
}

let controller: AbortController | null = null;
let userStopped = false;

/** Coalesces rapid SSE delta chunks into at most one state update per animation frame. */
function createDeltaBatcher(onFlush: (chunk: string) => void) {
  let buffer = "";
  let rafId: number | null = null;
  const flushNow = () => {
    if (rafId !== null && typeof cancelAnimationFrame === "function") {
      cancelAnimationFrame(rafId);
      rafId = null;
    }
    if (!buffer) return;
    const chunk = buffer;
    buffer = "";
    onFlush(chunk);
  };
  const push = (text: string) => {
    buffer += text;
    if (typeof requestAnimationFrame !== "function") {
      flushNow();
      return;
    }
    if (rafId === null) {
      rafId = requestAnimationFrame(() => {
        rafId = null;
        flushNow();
      });
    }
  };
  return { push, flushNow };
}

async function applyGeneratedScreens(
  screens: readonly ParsedScreen[],
  currentProject: SelectedProject | null,
  uiuxShell?: string | null,
): Promise<{ projectId: string | null; error?: string; problems?: string[] }> {
  if ((screens.length === 0 && !uiuxShell?.trim()) || !currentProject) return { projectId: null };
  let problems: string[] = [];
  const store = useProjectsStore.getState();
  if (store.projects.length === 0) await store.load();
  const bound = useProjectsStore.getState().projects.find((p) => p.id === currentProject.id);
  // Fail-closed: AI can never create projects, and writes screens only into UI/UX and Frontend projects.
  if (!bound || (bound.kind !== "uiux" && bound.kind !== "frontend")) return { projectId: null };
  if (bound.kind === "uiux") {
    useProjectsStore.getState().upsertUiuxScreens(bound.id, screens, uiuxShell);
  } else {
    const entry = screens.find((s) => s.model);
    if (!entry?.model) return { projectId: null, error: "The assistant's reply had no <model>, so nothing was saved." };
    // A screen that says which prototype screen it is gets that screen translated as it is, by code, not rewritten by the model.
    const allProjects = useProjectsStore.getState().projects;
    const prototypes = (bound.uiuxImports ?? [])
      .map((link) => allProjects.find((p) => p.id === link.projectId))
      .flatMap((p) =>
        p
          ? p.elements
              .filter((e): e is ScreenElement => e.kind === "screen")
              .map((screen) => ({ screen, uiuxShell: p.uiuxShell }))
          : [],
      );
    const routes = new Set([
      ...prototypes.map((p) => p.screen.route.toLowerCase()),
      ...(entry.model.screens ?? [])
        .filter((sc): sc is typeof sc & { route: string } => Boolean(sc.route))
        .map((sc) => (sc.route.startsWith("/") ? sc.route : `/${sc.route}`).toLowerCase()),
    ]);
    const prototypeWidgets = new Map<string, Widget[]>();
    const existingAssets = bound.elements.filter((e): e is AssetElement => e.kind === "asset");
    const assetNames = existingAssets.map((a) => a.name);
    const pendingAssets = new Map<string, { asset: AssetElement; rawSrc: string }>();
    const registerAsset = ({ src, alt }: { src: string; alt?: string }): string | null => {
      const trimmed = src.trim();
      if (!trimmed || trimmed.startsWith("data:image/svg+xml;utf8,")) return null;
      const isData = /^data:image\/[a-z0-9.+-]+;base64,/i.test(trimmed);
      const isHttp = /^https?:\/\//i.test(trimmed);
      if (!isData && !isHttp) return null;
      const existing = existingAssets.find((a) => (isHttp ? a.url === trimmed : a.dataUrl === trimmed));
      if (existing) return existing.id;
      const queued = pendingAssets.get(trimmed);
      if (queued) return queued.asset.id;
      const baseName = (alt ?? "").replace(/[^A-Za-z0-9_]+/g, "") || "Image";
      const safeBase = /^[A-Za-z]/.test(baseName) ? baseName : `Img${baseName}`;
      const name = uniqueName(safeBase, assetNames);
      assetNames.push(name);
      const id = createId();
      const mimeExtMatch = /^data:image\/([a-z0-9.+-]+);base64,/i.exec(trimmed);
      const subtype = (mimeExtMatch?.[1] ?? "").toLowerCase();
      const ext = subtype === "jpeg" ? "jpg" : subtype === "svg+xml" ? "svg" : ["png", "webp", "gif", "avif"].includes(subtype) ? subtype : "png";
      const asset: AssetElement = {
        id,
        name,
        kind: "asset",
        assetKind: "image",
        mimeType: mimeExtMatch ? `image/${subtype}` : "",
        fileName: `${name.toLowerCase()}.${ext}`,
        ...(isHttp ? { url: trimmed } : { dataUrl: trimmed }),
      };
      pendingAssets.set(trimmed, { asset, rawSrc: trimmed });
      return id;
    };
    for (const sc of entry.model.screens ?? []) {
      const from = sc.from?.toLowerCase();
      if (!from || prototypeWidgets.has(from)) continue;
      const original = prototypes.find((p) => p.screen.route.toLowerCase() === from);
      if (original?.screen.html?.trim()) {
        const composed = composeUiuxHtml(original.screen, original.uiuxShell);
        prototypeWidgets.set(from, widgetsFromHtml(composed, { routes, registerAsset }, await renderPrototypeBody(composed)));
      }
    }
    const prototypeAssets = await Promise.all(
      [...pendingAssets.values()].map(async ({ asset, rawSrc }) => {
        const match = /^data:(image\/[a-z0-9.+-]+);base64,(.+)$/i.exec(rawSrc);
        if (!match) return asset;
        const binary = atob(match[2]!);
        const bytes = new Uint8Array(binary.length);
        for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
        const blob = new Blob([bytes], { type: match[1] });
        const uploaded = await uploadProjectAsset(bound.id, blob, asset.fileName);
        if (!uploaded.ok) {
          throw new Error(uploaded.message || `Failed to upload prototype asset ${asset.fileName}.`);
        }
        return {
          ...asset,
          mimeType: uploaded.asset.mimeType,
          fileName: uploaded.asset.fileName,
          storageKey: uploaded.asset.storageKey,
          size: uploaded.asset.size,
          dataUrl: undefined,
        };
      }),
    );
    problems = useProjectsStore.getState().applyFrontendModel(bound.id, entry.model, { prototypeWidgets, prototypeAssets });
    // The prototype's fonts and full CSS come along, so the classes, variables, and @media rules draw 1:1.
    const fonts = new Set<string>();
    const cssSet = new Set<string>();
    for (const el of prototypes) {
      const composed = composeUiuxHtml(el.screen, el.uiuxShell);
      fontStylesheetsOf(composed).forEach((f) => fonts.add(f));
      const css = prototypeStylesOf(composed);
      if (css) cssSet.add(css);
    }
    useProjectsStore.getState().addFontStylesheets(bound.id, [...fonts]);
    const combinedCss = [...cssSet].join("\n").trim();
    if (combinedCss) useProjectsStore.getState().setPrototypeCss(bound.id, combinedCss);
  }

  // Wait briefly if another save is already in-flight so screens aren't dropped by the guard.
  for (let i = 0; i < 15 && useProjectsStore.getState().saving.includes(bound.id); i += 1) {
    await new Promise((r) => setTimeout(r, 200));
  }
  const result = await useProjectsStore.getState().saveProject(bound.id);
  if (!result.ok) {
    return { projectId: null, error: result.message };
  }
  return { projectId: bound.id, problems };
}

// Nothing is persisted in the browser: history lives at Masih Awam, tokens on the Workspace server.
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
      userStopped = false;
      controller?.abort();
      controller = null;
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
          controller = resumeCtrl;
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
            if (controller === resumeCtrl) controller = null;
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
      userStopped = false;
      controller?.abort();
      controller = null;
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
      userStopped = false;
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
        controller = new AbortController();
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
          const refIds = [...new Set([...referenceProjects.map((r) => r.id), ...linkedIds])]
            .filter((id) => id && id !== project?.id)
            .slice(0, 5);
          await api.sendMessage(
            {
              ...(payload.content ? { content: payload.content } : {}),
              ...(payload.action ? { action: payload.action } : {}),
              ...(payload.validationIssues ? { validation_issues: payload.validationIssues } : {}),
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
            controller.signal,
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
          controller = null;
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
      userStopped = true;
      const { activeId, sending } = get();
      controller?.abort();
      controller = null;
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
        const resolvedKind =
          proj?.kind ?? (proj ? useProjectsStore.getState().projects.find((p) => p.id === proj.id)?.kind : undefined);
        const uiuxScope = !resolvedKind || resolvedKind === "uiux";
        const nextMode: ComposerMode =
          spec.phase === "done" || (spec.phase === "design" && uiuxScope) ? "chat" : "planner";
        set({ spec, mode: nextMode, error: null });
        if (spec.phase === "design" && !proj) {
          set({ error: "Plan approved. Select or create a UI/UX project below, then send a message to start building screens." });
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
