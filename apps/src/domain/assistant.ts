/**
 * The Masih Awam assistant: chat with Masih Awam Nexus through this Workspace. Each person links their own
 * Masih Awam account once; the Workspace keeps the tokens on the server, so the browser never sees them.
 */
import type { AssistantContinuation } from "./assistant-continuation";
import type { ModelSpec } from "./frontend-model";
import type { Project } from "./project";
import { validateProject } from "./validate";

export interface AssistantStatus {
  /** The Workspace is set up to talk to Nexus. */
  configured: boolean;
  /** This person linked their Masih Awam account. */
  connected: boolean;
  /** OIDC connection flow for this origin: loopback PKCE redirect or RFC 8628 device code. */
  connectMode?: "redirect" | "device";
  nexusUrl?: string;
  clientId?: string;
  email?: string;
}

/** What a chat can be about; a new mode is one entry here (and one at Nexus). `projectKind` null: any project. */
export const ASSISTANT_MODES = [
  {
    id: "planner",
    label: "Plan a project",
    description: "Write a complete implementation plan before building, then approve once to start building.",
    projectKind: null,
    requiresProject: false,
    hint: "Describe what you want to build or change. The planner writes a unified plan for you to approve.",
  },
] as const satisfies readonly {
  id: string;
  label: string;
  description: string;
  projectKind: string | null;
  requiresProject: boolean;
  hint: string;
}[];

export type AssistantMode = (typeof ASSISTANT_MODES)[number]["id"];
export type ComposerMode = "chat" | "planner";

/** The mode and project a chat is bound to (`project: null` for greenfield planner). */
export interface ChatFocus {
  mode: AssistantMode;
  project: { id: string; name: string } | null;
}

export interface Conversation {
  id: string;
  title: string;
  updated_at?: string;
  running?: boolean;
  context?: { mode: string; project: { id: string; name: string } | null } | null;
}

/** The focus a saved conversation was started with, if it is one the assistant still offers. */
export function focusOf(conversation: Conversation): ChatFocus | null {
  const ctx = conversation.context;
  const mode = ASSISTANT_MODES.find((m) => m.id === ctx?.mode);
  if (!mode) return null;
  if (ctx?.project) return { mode: mode.id, project: { id: ctx.project.id, name: ctx.project.name } };
  return mode.requiresProject ? null : { mode: mode.id, project: null };
}

/** Extracts the active project ID from a Studio URL path (e.g. `/projects/erp-hr`), or null. */
export function activeProjectIdFromPath(pathname: string): string | null {
  const match = pathname.match(/^\/projects\/([^/]+)/);
  if (!match) return null;
  try {
    return decodeURIComponent(match[1]);
  } catch {
    return match[1];
  }
}

/** Whether the current URL binds the assistant to an open Studio project (cannot be switched from the picker). */
export function isProjectRouteLocked(pathname: string): boolean {
  return activeProjectIdFromPath(pathname) !== null;
}

export type RouteBinding =
  | { action: "bind"; project: { id: string; name: string; kind: string } }
  | { action: "clear" }
  | { action: "keep" };

/**
 * What the assistant's project should become. In Studio it is the open project. Outside Studio it is whatever the person
 * chose from the list, kept while the project list reloads; it is cleared when they leave Studio, or when the chosen
 * project is gone.
 */
export function routeBinding(input: {
  routeProjectId: string | null;
  /** A Studio project was open the last time this was decided. */
  wasInStudio: boolean;
  projects: readonly { id: string; name: string; kind: string }[];
  projectsReady: boolean;
  current: { id: string } | null;
}): RouteBinding {
  const { routeProjectId, wasInStudio, projects, projectsReady, current } = input;
  if (routeProjectId) {
    const found = projects.find((p) => p.id === routeProjectId);
    if (found) return { action: "bind", project: { id: found.id, name: found.name, kind: found.kind } };
    return projectsReady ? { action: "clear" } : { action: "keep" };
  }
  if (wasInStudio) return { action: "clear" };
  if (current && projectsReady && !projects.some((p) => p.id === current.id)) return { action: "clear" };
  return { action: "keep" };
}

/** Projects a mode can work on, newest first as the store keeps them. */
export function projectsForMode<P extends { kind: string }>(mode: AssistantMode | ComposerMode, projects: P[]): P[] {
  if (mode === "chat") return projects;
  const kind = ASSISTANT_MODES.find((m) => m.id === mode)?.projectKind;
  return kind === null ? projects : projects.filter((p) => p.kind === kind);
}

/**
 * Scales the assistant project picker to thousands of projects: shows only the most recent few when
 * idle, and narrows by name or ID when searching, capping the rendered list.
 */
export function filterProjectsForPicker<P extends { id: string; name: string; kind: string }>(
  mode: AssistantMode | ComposerMode,
  projects: P[],
  query: string,
  recentLimit = 5,
  searchLimit = 20,
): { items: P[]; total: number; truncated: boolean } {
  const eligible = projectsForMode(mode, projects);
  const q = query.trim().toLowerCase();
  if (!q) {
    return {
      items: eligible.slice(0, recentLimit),
      total: eligible.length,
      truncated: eligible.length > recentLimit,
    };
  }
  const matches = eligible.filter(
    (p) => p.name.toLowerCase().includes(q) || p.id.toLowerCase().includes(q) || p.kind.toLowerCase().includes(q),
  );
  return {
    items: matches.slice(0, searchLimit),
    total: matches.length,
    truncated: matches.length > searchLimit,
  };
}

/** A planner's spec phases, in order; `done` once the tasks are approved. */
export const SPEC_PHASES = [
  { id: "requirements", label: "Requirements" },
  { id: "design", label: "Design" },
  { id: "tasks", label: "Tasks" },
] as const;

export type SpecPhase = (typeof SPEC_PHASES)[number]["id"];

/** Lifecycle state of a spec approval and build handoff. */
export type ApprovalStatus =
  | "idle"
  | "approving"
  | "starting_build"
  | "building"
  | "handoff_failed";

/** A planner conversation's spec, as Nexus keeps it. */
export interface Spec {
  phase: SpecPhase | "done";
  requirements: string;
  design: string;
  tasks: string;
  updated_at?: string | null;
  approvable?: boolean;
  approval_blocker?: string | null;
  harness?: {
    terminalState?: string;
    contractDigest?: string | null; catalogVersion?: string | null;
    contractStale?: boolean;
    blockers?: string[];
    contract?: {
      approvalRevision?: number;
      routes?: { route: string; required?: boolean; requiredActions?: string[] }[];
    } | null;
  } | null;
}

/** Whether the phase being worked on has been written and passes approval checks. */
export function canApprove(spec: Spec | null): boolean {
  if (!spec || spec.phase === "done" || spec[spec.phase].trim() === "") return false;
  if (typeof spec.approvable === "boolean") return spec.approvable;
  if (!spec.harness) return true;
  return (
    !spec.harness.contractStale &&
    Boolean(spec.harness.contract) &&
    spec.harness.terminalState !== "blocked"
  );
}

/** Returns a user-facing reason when a written plan cannot yet be approved. */
export function specApprovalBlocker(spec: Spec | null): string | null {
  if (!spec || spec.phase === "done" || spec[spec.phase].trim() === "") return null;
  if (canApprove(spec)) return null;
  if (spec.approval_blocker && spec.approval_blocker.trim()) {
    return spec.approval_blocker.trim();
  }
  const blocker = spec.harness?.blockers?.find((item) => item.trim().length > 0);
  if (blocker) return blocker.trim();
  if (spec.harness?.contractStale) {
    return "The plan changed after its build contract was generated and needs repair before approval.";
  }
  if (!spec.harness?.contract) {
    return "The plan is missing a valid application build contract and needs repair before approval.";
  }
  return "The plan did not pass contract validation and needs repair before approval.";
}

/** Label for the shared Approve & Build button across approval states. */
export function approvalButtonLabel(status: ApprovalStatus, canResume = false): string {
  switch (status) {
    case "approving":
      return "Approving...";
    case "starting_build":
      return "Starting build...";
    case "building":
      return "Building...";
    case "handoff_failed":
      return "Resume Build";
    default:
      return canResume ? "Resume Build" : "Approve & Build";
  }
}

/** What is sent after approving, so the planner writes the next phase. */
export function continueMessage(next: Spec["phase"]): string | null {
  if (next === "done") return null;
  const label = SPEC_PHASES.find((p) => p.id === next)!.label.toLowerCase();
  return `Approved. Please write the ${label} now.`;
}

/** The whole spec as one Markdown document, for copying or saving. */
export function specMarkdown(title: string, spec: Spec): string {
  const populated = SPEC_PHASES.filter((p) => spec[p.id].trim());
  if (populated.length === 1 && populated[0]!.id === "requirements") {
    return `# ${title}\n\n${spec.requirements.trim()}\n`;
  }
  const parts = [`# ${title}`];
  for (const p of populated) parts.push(`## ${p.label}\n\n${spec[p.id].trim()}`);
  return `${parts.join("\n\n")}\n`;
}

export interface ParsedSpecBlock {
  phase: SpecPhase;
  content: string;
  heading: string;
  lineCount: number;
}

/** Extracts `<spec phase="...">...</spec>` blocks from an assistant reply for compact Spec Card rendering. */
export function parseSpecBlocks(content: string): ParsedSpecBlock[] {
  const out: ParsedSpecBlock[] = [];
  for (const m of content.matchAll(/<spec\s+phase="(plan|requirements|design|tasks)"\s*>([\s\S]*?)<\/spec>/gi)) {
    const rawPhase = m[1]!.toLowerCase();
    const phase: SpecPhase = rawPhase === "plan" ? "requirements" : (rawPhase as SpecPhase);
    const body = (m[2] ?? "").trim();
    if (!body) continue;
    const lines = body.split(/\r?\n/);
    const firstHeading =
      lines.find((l) => /^#{1,3}\s+/.test(l.trim()))?.replace(/^#+\s*/, "").trim() ??
      (rawPhase === "plan" ? "Implementation Plan" : SPEC_PHASES.find((p) => p.id === phase)!.label);
    out.push({ phase, content: body, heading: firstHeading, lineCount: lines.length });
  }
  return out;
}

/** Whether a persisted user message is a concise approval handoff marker rather than typed text. */
export function isApprovalMarker(content: string): boolean {
  return /^\[Approved [^\]]+\]$/.test(content.trim());
}

/** A reply as plain text with spec markers unwrapped, screen HTML blocks, and structured question blocks dropped. */
export function displayText(content: string): string {
  return content
    .replace(/<spec\s+phase="[a-z]+"\s*>[\s\S]*?<\/spec>/g, (block) =>
      block.replace(/<spec\s+phase="[a-z]+"\s*>\n?/, "").replace(/\n?<\/spec>/, ""),
    )
    .replace(/<spec\s+phase="[a-z]+"\s*>\n?/g, "")
    .replace(/\n?<\/spec>/g, "")
    .replace(/<screen\b[^>]*>[\s\S]*?<\/screen>/gi, "")
    .replace(/<screen\b[\s\S]*$/i, "")
    .replace(/<shell\b[^>]*>[\s\S]*?<\/shell>/gi, "")
    .replace(/<shell\b[\s\S]*$/i, "")
    .replace(/<model>[\s\S]*?<\/model>/gi, "")
    .replace(/<model>[\s\S]*$/i, "")
    .replace(/<questions>[\s\S]*?<\/questions>/gi, "")
    .replace(/<questions\b[\s\S]*$/i, "")
    .trim();
}

export interface PersistedError {
  code: string;
  detail: string;
}

const PERSISTED_ERROR_RE = /(?:^|\n\n)\[Error:\s*([a-z0-9_]+)\]\s*([^\n]+)$/i;

/** Extracts a persisted Nexus turn error notice (`[Error: <code>] <detail>`) from an assistant message. */
export function parsePersistedError(content: string): { text: string; error: PersistedError | null } {
  const match = PERSISTED_ERROR_RE.exec(content);
  if (!match) return { text: content, error: null };
  return {
    text: content.slice(0, match.index).trim(),
    error: { code: match[1]!.toLowerCase(), detail: match[2]!.trim() },
  };
}

/** Normalizes a turn error into a concise Linear-style title and single-line technical reason. */
export function compactErrorSummary(code: string, detail: string): { title: string; reason: string } {
  const clean = detail
    .trim()
    .replace(/^Molab image generator is unavailable:\s*/i, "")
    .replace(/\.+$/, "");
  const title = code === IMAGE_GENERATOR_UNAVAILABLE ? "Image generator offline" : "Request failed";
  return { title, reason: clean || detail.trim() };
}

/** A reply as the chat bubble shows it: `<spec>` blocks, screen HTML, `<questions>`, and persisted error notices dropped (rendered as cards). */
export function displayTextForChat(content: string): string {
  return parsePersistedError(content).text
    .replace(/<spec\s+phase="[a-z]+"\s*>[\s\S]*?<\/spec>/gi, "")
    .replace(/<spec\b[\s\S]*$/i, "")
    .replace(/<screen\b[^>]*>[\s\S]*?<\/screen>/gi, "")
    .replace(/<screen\b[\s\S]*$/i, "")
    .replace(/<shell\b[^>]*>[\s\S]*?<\/shell>/gi, "")
    .replace(/<shell\b[\s\S]*$/i, "")
    .replace(/<model>[\s\S]*?<\/model>/gi, "")
    .replace(/<model>[\s\S]*$/i, "")
    .replace(/<questions>[\s\S]*?<\/questions>/gi, "")
    .replace(/<questions\b[\s\S]*$/i, "")
    .trim();
}

export interface ParsedScreen {
  name: string;
  route: string;
  html: string;
  shell?: "app";
  /** For the one entry that stands for a `<model>` block: the blocks, actions, variables and screens it describes. */
  model?: ModelSpec;
}

/** The route the entry of a `<model>` block carries, so it is told apart from a real screen. */
export const MODEL_ROUTE = "model:";

function readAttr(attrs: string, key: string): string | null {
  const m = attrs.match(new RegExp(`\\b${key}\\s*=\\s*(?:"([^"]*)"|'([^']*)')`, "i"));
  return (m?.[1] ?? m?.[2] ?? "").trim() || null;
}

export function sanitizeScreenName(raw: string, fallback = "Screen"): string {
  const cleaned = raw
    .trim()
    .replace(/[^A-Za-z0-9_]+/g, "_")
    .replace(/^_+|_+$/g, "");
  if (!cleaned) return fallback;
  return /^[A-Za-z]/.test(cleaned) ? cleaned : `${fallback}_${cleaned}`;
}

/** Extracts `<model>...</model>` blocks emitted by the assistant. */
export function parseScreens(content: string): ParsedScreen[] {
  const out: ParsedScreen[] = [];
  const spec = parseModel(content);
  if (spec) out.push({ name: "Reusable model", route: MODEL_ROUTE, html: "", model: spec });
  return out;
}

function tryParseModelJson(raw: string): { ok: true; value: ModelSpec } | { ok: false; error: string } {
  const body = raw.trim().replace(/^```(?:json)?\s*/i, "").replace(/\s*```$/i, "").trim();
  const isPlainObject = (v: unknown): v is ModelSpec => Boolean(v && typeof v === "object" && !Array.isArray(v));

  try {
    const parsed: unknown = JSON.parse(body);
    if (!isPlainObject(parsed)) {
      return { ok: false, error: "[error] Invalid <model> JSON: root must be a JSON object." };
    }
    return { ok: true, value: parsed };
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err);
    const posMatch = /\bposition\s+(\d+)\b/i.exec(msg);
    const pos = posMatch ? Number(posMatch[1]) : -1;

    // LLM outputs occasionally append 1-2 stray closing brackets (`}` / `]}`) after a complete root JSON object.
    if (pos > 0 && /after JSON/i.test(msg)) {
      const tail = body.slice(pos);
      if (/^[\s}\]]+$/.test(tail)) {
        try {
          const recovered: unknown = JSON.parse(body.slice(0, pos));
          if (isPlainObject(recovered)) {
            return { ok: true, value: recovered };
          }
        } catch {
          // Fall through to normal error reporting.
        }
      }
    }

    const near =
      pos >= 0
        ? ` (near: ${JSON.stringify(body.slice(Math.max(0, pos - 40), pos + 40))})`
        : "";
    return { ok: false, error: `[error] Invalid <model> JSON: ${msg}${near}` };
  }
}

/** The `<model>{...}</model>` of a Frontend build, or null when there is none or it is not JSON. */
export function parseModel(content: string): ModelSpec | null {
  let found: ModelSpec | null = null;
  for (const m of content.matchAll(/<model>([\s\S]*?)<\/model>/gi)) {
    const parsed = tryParseModelJson(m[1] ?? "");
    if (parsed.ok) found = mergeModels(found, parsed.value);
  }
  return found;
}

/** Returns diagnostic strings for any `<model>` blocks in `content` that fail JSON parsing. */
export function parseModelErrors(content: string): string[] {
  const errors: string[] = [];
  for (const m of content.matchAll(/<model>([\s\S]*?)<\/model>/gi)) {
    const raw = m[1] ?? "";
    if (!raw.trim()) continue;
    const parsed = tryParseModelJson(raw);
    if (!parsed.ok) errors.push(parsed.error);
  }
  return errors;
}

/** Later batches add to earlier ones: what they name again replaces it. */
export function mergeModels(a: ModelSpec | null, b: ModelSpec): ModelSpec {
  if (!a) return b;
  const merged: Record<string, unknown> = { ...a, ...b };
  if (a.tokens || b.tokens) {
    merged.tokens = {
      ...(a.tokens ?? {}),
      ...(b.tokens ?? {}),
      ...(a.tokens?.colors || b.tokens?.colors
        ? { colors: { ...(a.tokens?.colors ?? {}), ...(b.tokens?.colors ?? {}) } }
        : {}),
      ...(a.tokens?.fonts || b.tokens?.fonts
        ? { fonts: { ...(a.tokens?.fonts ?? {}), ...(b.tokens?.fonts ?? {}) } }
        : {}),
    };
  }
  const arrayKeys = [
    "fontStylesheets",
    "structures",
    "variables",
    "blocks",
    "actions",
    "screens",
    "testSuites",
    "environments",
    "roles",
    "entities",
    "repositoryActions",
    "serverActions",
    "exposedServices",
    "timers",
  ];
  const recA = a as Record<string, unknown>;
  const recB = b as Record<string, unknown>;
  for (const key of arrayKeys) {
    if (Array.isArray(recA[key]) || Array.isArray(recB[key])) {
      merged[key] = [
        ...(Array.isArray(recA[key]) ? recA[key] : []),
        ...(Array.isArray(recB[key]) ? recB[key] : []),
      ];
    }
  }
  if (a.css || b.css) {
    merged.css = [a.css?.trim(), b.css?.trim()].filter(Boolean).join("\n");
  }
  if (a.script || b.script) {
    merged.script = [a.script?.trim(), b.script?.trim()].filter(Boolean).join("\n");
  }
  if (a.remove || b.remove) {
    const mergeRemove = (k: "structures" | "variables" | "blocks" | "actions" | "screens") => [
      ...(a.remove?.[k] ?? []),
      ...(b.remove?.[k] ?? []),
    ];
    merged.remove = {
      structures: mergeRemove("structures"),
      variables: mergeRemove("variables"),
      blocks: mergeRemove("blocks"),
      actions: mergeRemove("actions"),
      screens: mergeRemove("screens"),
    };
  }
  return merged as ModelSpec;
}

/** Name of a `<screen ...>` or `<shell>` currently being streamed (before its closing tag), or null. */
export function streamingScreenName(content: string): string | null {
  const modelOpen = content.toLowerCase().lastIndexOf("<model>");
  if (modelOpen !== -1 && content.toLowerCase().lastIndexOf("</model>") < modelOpen) return "reusable blocks and actions";
  const lower = content.toLowerCase();
  const shellOpen = lower.lastIndexOf("<shell");
  if (shellOpen !== -1 && lower.lastIndexOf("</shell>") < shellOpen) return "App Shell";
  const openIdx = lower.lastIndexOf("<screen");
  if (openIdx === -1) return null;
  const closeIdx = content.toLowerCase().lastIndexOf("</screen>");
  if (closeIdx > openIdx) return null;
  const tail = content.slice(openIdx);
  const tagEnd = tail.indexOf(">");
  const header = tagEnd === -1 ? tail : tail.slice(0, tagEnd);
  return readAttr(header, "name") ?? "screen";
}

/** Validates a project's model for errors/warnings. */
export function projectModelIssues(project: Project, allProjects: readonly Project[]): string[] {
  return validateProject(project, allProjects).map((i) => `[${i.severity}] ${i.message}`);
}

export interface AssistantQuestion {
  question: string;
  options: string[];
  multiSelect?: boolean;
  /** A sample image of an option by the option's text (without the `(Recommended)` mark), as this Workspace serves it. */
  images?: Record<string, string>;
}

const STYLE_IMAGE_PATH = /^\/assets\/design-systems\/([a-z0-9]+(?:-[a-z0-9]+)*)\.png$/;

/**
 * Where this Workspace serves the sample image of a style, from the path the assistant names it by; null for anything
 * else. The assistant's text is not trusted: only a style image path becomes an address, and it is always one on this
 * server, so the browser never calls the assistant service.
 */
export function styleImageUrl(path: unknown): string | null {
  if (typeof path !== "string" || path.length > 120) return null;
  const match = STYLE_IMAGE_PATH.exec(path);
  return match ? `/api/v1/ai/design-systems/${match[1]}/image` : null;
}

const withoutMark = (option: string): string => option.replace(/^\(Recommended\)\s*/, "").trim();

/** The sample image of an option, if the question has one for it. */
export function optionImage(question: AssistantQuestion, option: string): string | undefined {
  return question.images?.[withoutMark(option)];
}

/** The `images` of a question, kept only for options it really has and only when the path is a style image. */
function readImages(raw: unknown, options: readonly string[]): Record<string, string> | undefined {
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return undefined;
  const known = new Set(options.map(withoutMark));
  const out: Record<string, string> = {};
  for (const [key, value] of Object.entries(raw)) {
    const label = withoutMark(key);
    const url = styleImageUrl(value);
    if (url && known.has(label)) out[label] = url;
  }
  return Object.keys(out).length > 0 ? out : undefined;
}

/** Extracts the structured `<questions>[...]</questions>` block from an assistant reply, or `[]`. */
export function parseQuestions(content: string): AssistantQuestion[] {
  let raw: string | null = null;
  for (const m of content.matchAll(/<questions>([\s\S]*?)<\/questions>/g)) raw = m[1] ?? null;
  if (!raw) return [];
  const cleaned = raw
    .trim()
    .replace(/^```(?:json)?\s*/i, "")
    .replace(/\s*```$/i, "")
    .trim();
  try {
    const parsed: unknown = JSON.parse(cleaned);
    if (!Array.isArray(parsed)) return [];
    const out: AssistantQuestion[] = [];
    for (const item of parsed) {
      if (!item || typeof item !== "object") continue;
      const rec = item as Record<string, unknown>;
      const question = typeof rec.question === "string" ? rec.question.trim() : "";
      const options = Array.isArray(rec.options)
        ? rec.options
            .filter((o): o is string => typeof o === "string")
            .map((o) => o.trim())
            .filter((o) => o.length > 0 && !/^other$/i.test(o))
        : [];
      if (!question || options.length === 0) continue;
      const images = readImages(rec.images, options);
      out.push({ question, options, ...(rec.multiSelect === true ? { multiSelect: true } : {}), ...(images ? { images } : {}) });
    }
    return out;
  } catch {
    return [];
  }
}

/**
 * The questions the person still has to answer: those in the last message when it is the assistant's and its reply is
 * finished. While they wait, the chat box is locked, so an answer is given on the card and not typed by hand.
 */
export function pendingQuestionsOf(messages: readonly AssistantMessage[], sending: boolean, draft: string | null): AssistantQuestion[] {
  if (sending || draft !== null || messages.length === 0) return [];
  const last = messages[messages.length - 1]!;
  return last.role === "assistant" ? parseQuestions(last.content) : [];
}

export interface QuestionAnswer {
  selected: string[];
  other: string;
}

/** Formats interactive question answers into a concise user reply. */
export function formatQuestionAnswers(
  questions: readonly AssistantQuestion[],
  answers: readonly QuestionAnswer[],
): string {
  const lines: string[] = [];
  questions.forEach((q, i) => {
    const a = answers[i];
    if (!a) return;
    const parts = [...a.selected, ...(a.other.trim() ? [a.other.trim()] : [])];
    if (parts.length > 0) lines.push(`${i + 1}. ${q.question}\n   Answer: ${parts.join(", ")}`);
  });
  return lines.join("\n\n");
}

/** Extracts unique `#RGB` / `#RRGGBB` hex colors from an option label (max 5) for swatch previews. */
export function extractHexColors(text: string): string[] {
  const seen = new Set<string>();
  for (const m of text.matchAll(/#(?:[0-9a-fA-F]{6}|[0-9a-fA-F]{3})\b/g)) {
    seen.add(m[0].toUpperCase());
    if (seen.size >= 5) break;
  }
  return [...seen];
}

/** Picks the `(Recommended)` option for each question (or first option) for one-click default acceptance. */
export function recommendedAnswers(questions: readonly AssistantQuestion[]): QuestionAnswer[] {
  return questions.map((q) => {
    const rec = q.options.find((o) => o.startsWith("(Recommended)")) ?? q.options[0];
    return { selected: rec ? [rec] : [], other: "" };
  });
}

export interface AssistantMessage {
  id: string;
  role: "user" | "assistant";
  content: string;
}

/** Streamed events of a reply, in order: start, status/thinking/deltas, then done or error. */
/** Opaque signals Workspace sends to Nexus, which turns them into its own prompts. */
export type AssistantAction = "approve_handoff" | "fix_validation" | "continue_without_molab" | "retry_with_molab";

/** Error code of a turn that stopped because Nexus could not reach its image generator. */
export const IMAGE_GENERATOR_UNAVAILABLE = "molab_unavailable";

export interface AssistantCausalFailure {
  origin: "nexus" | "workspace" | "provider";
  stage: string;
  code: string;
  message: string;
  diagnostics: string[];
  retryable: boolean;
  traceId: string;
  requestId: string;
  turnId: string;
  batchIndex?: number;
  candidateHash?: string | null;
  priorRevision?: string | null;
}

export type AssistantEvent =
  | { type: "start"; conversation: Conversation; message: AssistantMessage; traceId?: string }
  | { type: "status"; label: string }
  | { type: "thinking"; text: string }
  | { type: "delta"; text: string }
  /** A file the assistant produced (the research before a plan): it is kept in the person's own library, not by the assistant. */
  | { type: "document"; name: string; mimeType: string; content: string }
  | { type: "done"; message: AssistantMessage | null; spec?: Spec; traceId?: string; outcome?: string; continuation?: AssistantContinuation; failure?: AssistantCausalFailure | null }
  | { type: "error"; code: string; detail: string; traceId?: string; failure?: AssistantCausalFailure | null };

export function parseStatus(raw: unknown): AssistantStatus {
  const o = raw && typeof raw === "object" ? (raw as Record<string, unknown>) : {};
  const connectMode = o.connect_mode === "redirect" || o.connect_mode === "device" ? o.connect_mode : undefined;
  return {
    configured: o.configured === true,
    connected: o.connected === true,
    ...(connectMode ? { connectMode } : {}),
    ...(typeof o.nexus_url === "string" && o.nexus_url !== "" ? { nexusUrl: o.nexus_url } : {}),
    ...(typeof o.client_id === "string" && o.client_id !== "" ? { clientId: o.client_id } : {}),
    ...(typeof o.email === "string" ? { email: o.email } : {}),
  };
}

/** Validates a Masih Awam Nexus server URL entered in the UI before saving to the backend. */
export function validateNexusUrl(raw: string): string | null {
  const trimmed = raw.trim();
  if (trimmed === "") {
    return "Enter your Masih Awam Nexus server URL.";
  }
  let parsed: URL;
  try {
    parsed = new URL(trimmed);
  } catch {
    return "Enter a valid http:// or https:// URL.";
  }
  if ((parsed.protocol !== "http:" && parsed.protocol !== "https:") || parsed.host === "" || parsed.search !== "" || parsed.hash !== "") {
    return "Nexus URL must be an absolute http:// or https:// URL without query or fragment.";
  }
  const host = parsed.hostname.toLowerCase();
  if (host === "github.com" || host.endsWith(".github.com") || host === "gitlab.com" || host.endsWith(".gitlab.com")) {
    return "Enter the running Masih Awam Nexus server URL (e.g. https://nexus.example.com), not a repository link.";
  }
  return null;
}

/** Where the browser goes to link the account; it comes back to `returnTo` (a path on this Workspace). */
export function connectUrl(returnTo: string): string {
  const path = returnTo.startsWith("/") && !returnTo.startsWith("//") ? returnTo : "/projects";
  return `/api/v1/ai/connect?return_to=${encodeURIComponent(path)}`;
}

/**
 * Feeds server-sent-event text in and returns the complete events plus the unfinished rest, which the caller
 * passes back in with the next chunk.
 */
export function parseEvents(buffer: string): { events: AssistantEvent[]; rest: string } {
  const events: AssistantEvent[] = [];
  const blocks = buffer.split(/\r?\n\r?\n/);
  const rest = blocks.pop() ?? "";
  for (const block of blocks) {
    const data = block
      .split(/\r?\n/)
      .filter((line) => line.startsWith("data:"))
      .map((line) => line.slice(5).trimStart())
      .join("\n");
    if (!data) continue;
    try {
      events.push(JSON.parse(data) as AssistantEvent);
    } catch {
      // a malformed event is skipped; the stream goes on
    }
  }
  return { events, rest };
}

/** The human sentence of an RFC 9457 problem body, or a generic one. */
export function problemDetail(body: unknown): string {
  const detail = body && typeof body === "object" ? (body as Record<string, unknown>).detail : undefined;
  return typeof detail === "string" && detail.trim() ? detail : "The assistant is not available right now.";
}

export interface ChatAttachment {
  name: string;
  mimeType: string;
  /** Base64 payload without `data:` prefix. */
  data: string;
  /** Optional object/data URL for image thumbnail preview in the composer. */
  previewUrl?: string;
}

export const ACCEPTED_ATTACHMENT_EXTENSIONS = "image/png,image/jpeg,image/webp,image/gif,.txt,.md,.markdown,.pdf";

const IMAGE_MIMES = new Set(["image/png", "image/jpeg", "image/webp", "image/gif"]);
const EXT_MIME: [string, string][] = [
  [".md", "text/markdown"], [".markdown", "text/markdown"], [".txt", "text/plain"], [".pdf", "application/pdf"],
  [".png", "image/png"], [".jpg", "image/jpeg"], [".jpeg", "image/jpeg"], [".webp", "image/webp"], [".gif", "image/gif"],
];

/** Resolves a supported MIME type for image, `.txt`, `.md`, or `.pdf` files, or `null` if unsupported. */
export function inferAttachmentMime(file: Pick<File, "name" | "type">): string | null {
  if (IMAGE_MIMES.has(file.type) || file.type === "application/pdf" || file.type === "text/markdown" || file.type === "text/plain") {
    return file.type;
  }
  const lower = file.name.toLowerCase();
  return EXT_MIME.find(([ext]) => lower.endsWith(ext))?.[1] ?? null;
}
