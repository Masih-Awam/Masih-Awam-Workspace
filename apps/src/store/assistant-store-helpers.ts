import {
  streamingScreenName,
  type AssistantAction,
  type AssistantMessage,
  type AssistantStatus,
  type ChatAttachment,
  type ComposerMode,
  type Conversation,
  type ParsedScreen,
  type Spec,
  type SpecPhase } from "@/domain/assistant";
import { uploadProjectAsset } from "@/adapters/assets-api";
import { renderPrototypeBody } from "@/adapters/prototype-render";
import { fontStylesheetsOf, prototypeStylesOf } from "@/domain/frontend-screens";
import { composeUiuxHtml } from "@/domain/uiux-shell";
import { widgetsFromHtml } from "@/domain/html-to-widgets";
import { createId, uniqueName } from "@/domain/ids";
import type { AssetElement, ScreenElement, Widget } from "@/domain/model";
import type { Project } from "@/domain/project";
import type { BackendModelSpec } from "@/domain/backend-model";
import { validateProject } from "@/domain/validate";
import { useProjectsStore } from "@/store/projects-store";

export function trueChangeIssues(project: Project, allProjects: readonly Project[]): string[] {
  if (project.kind === "uiux") return [];
  const issues = validateProject(project, allProjects);
  const errors = issues.filter((i) => i.severity === "error");
  const warnings = issues.filter((i) => i.severity !== "error");
  return [...errors, ...warnings].slice(0, 50).map((i) => `[TrueChange ${i.severity}] ${i.message}`);
}

export interface SelectedProject {
  id: string;
  name: string;
  kind?: string;
}

export interface AssistantState {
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

export const message = (err: unknown) =>
  err instanceof Error && err.message ? err.message : "The assistant is not available right now.";

const ACTIVE_CONV_KEY = "mawam_active_conversation_id";
const ACTIVE_PROJ_KEY = "mawam_active_project";

export function saveActiveConversationId(id: string | null) {
  try {
    if (typeof window === "undefined" || !window.localStorage) return;
    if (id) window.localStorage.setItem(ACTIVE_CONV_KEY, id);
    else window.localStorage.removeItem(ACTIVE_CONV_KEY);
  } catch {
    /* ignore storage errors */
  }
}

export function readActiveConversationId(): string | null {
  try {
    if (typeof window === "undefined" || !window.localStorage) return null;
    return window.localStorage.getItem(ACTIVE_CONV_KEY);
  } catch {
    return null;
  }
}

export function saveActiveProject(project: SelectedProject | null) {
  try {
    if (typeof window === "undefined" || !window.localStorage) return;
    if (project) window.localStorage.setItem(ACTIVE_PROJ_KEY, JSON.stringify(project));
    else window.localStorage.removeItem(ACTIVE_PROJ_KEY);
  } catch {
    /* ignore storage errors */
  }
}

export function readActiveProject(): SelectedProject | null {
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

export function pushActivityStep(prev: string[], label: string | null): string[] {
  if (!label) return prev;
  const base = label.replace(/\s+\(\d+s\)$/, "").trim();
  if (!base) return prev;
  const last = prev[prev.length - 1];
  if (last === base) return prev;
  return [...prev, base].slice(-4);
}

export function streamingActivityLabel(nextDraft: string, current: string | null): string {
  const writing = streamingScreenName(nextDraft);
  if (writing) return `Building screen: ${writing}...`;
  if (/<spec\b/i.test(nextDraft) && !/<\/spec>/i.test(nextDraft)) return "Drafting specification...";
  return current ?? "Writing response...";
}

export let controller: AbortController | null = null;
export let userStopped = false;
export function setController(next: AbortController | null) {
  controller = next;
}
export function setUserStopped(next: boolean) {
  userStopped = next;
}

/** Coalesces rapid SSE delta chunks into at most one state update per animation frame. */
export function createDeltaBatcher(onFlush: (chunk: string) => void) {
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

export async function applyGeneratedScreens(
  screens: readonly ParsedScreen[],
  currentProject: SelectedProject | null,
  uiuxShell?: string | null,
): Promise<{ projectId: string | null; error?: string; problems?: string[] }> {
  if ((screens.length === 0 && !uiuxShell?.trim()) || !currentProject) return { projectId: null };
  let problems: string[] = [];
  const store = useProjectsStore.getState();
  if (store.projects.length === 0) await store.load();
  const bound = useProjectsStore.getState().projects.find((p) => p.id === currentProject.id);
  // Fail-closed: AI can never create projects, and writes models/screens only into UI/UX, Frontend, and Backend projects.
  if (!bound || (bound.kind !== "uiux" && bound.kind !== "frontend" && bound.kind !== "backend")) return { projectId: null };
  if (bound.kind === "uiux") {
    useProjectsStore.getState().upsertUiuxScreens(bound.id, screens, uiuxShell);
  } else if (bound.kind === "backend") {
    const entry = screens.find((s) => s.model);
    if (!entry?.model) return { projectId: null, error: "The assistant's reply had no <model>, so nothing was saved." };
    problems = useProjectsStore.getState().applyBackendModel(bound.id, entry.model as unknown as BackendModelSpec);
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
