/**
 * The Masih Awam assistant: chat with Masih Awam Nexus through this Workspace. Each person links their own
 * Masih Awam account once; the Workspace keeps the tokens on the server, so the browser never sees them.
 */
import type { AssistantContinuation } from "./assistant-continuation";
import type { ScreenElement } from "./model";
import type { ModelSpec } from "./frontend-model";
import type { Project } from "./project";
import { composeUiuxHtml, uiuxShellIssues } from "./uiux-shell";
import { validateProject } from "./validate";

export interface AssistantStatus {
  /** The Workspace is set up to talk to Nexus. */
  configured: boolean;
  /** This person linked their Masih Awam account. */
  connected: boolean;
  email?: string;
}

/** What a chat can be about; a new mode is one entry here (and one at Nexus). `projectKind` null: any project. */
export const ASSISTANT_MODES = [
  {
    id: "uiux",
    label: "UI/UX design",
    description: "Design and review the screens of a UI/UX project.",
    projectKind: "uiux",
    requiresProject: true,
    hint: "Ask about this project's screens: layout, type, color, copy, or a new section.",
  },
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

const SCREEN_BLOCK = /<screen\s+([^>]*)>([\s\S]*?)<\/screen>/gi;

function readAttr(attrs: string, key: string): string | null {
  const m = attrs.match(new RegExp(`\\b${key}\\s*=\\s*(?:"([^"]*)"|'([^']*)')`, "i"));
  return (m?.[1] ?? m?.[2] ?? "").trim() || null;
}

function slugRoute(name: string): string {
  const slug = name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
  return `/${slug || "screen"}`;
}

export function sanitizeScreenName(raw: string, fallback = "Screen"): string {
  const cleaned = raw
    .trim()
    .replace(/[^A-Za-z0-9_]+/g, "_")
    .replace(/^_+|_+$/g, "");
  if (!cleaned) return fallback;
  return /^[A-Za-z]/.test(cleaned) ? cleaned : `${fallback}_${cleaned}`;
}

/** Extracts the shared `<shell>...</shell>` block emitted by the UI/UX agent, or null. */
export function parseShell(content: string): string | null {
  let found: string | null = null;
  for (const m of content.matchAll(/<shell\b[^>]*>([\s\S]*?)<\/shell>/gi)) {
    const raw = (m[1] ?? "")
      .trim()
      .replace(/^```(?:html)?\s*/i, "")
      .replace(/\s*```$/i, "")
      .trim();
    if (raw) found = raw;
  }
  return found;
}

/** Extracts `<screen name="..." route="...">...</screen>` blocks emitted by the UI/UX agent. */
export function parseScreens(content: string): ParsedScreen[] {
  const out: ParsedScreen[] = [];
  const spec = parseModel(content);
  if (spec) out.push({ name: "Reusable model", route: MODEL_ROUTE, html: "", model: spec });
  let idx = 0;
  for (const m of content.matchAll(SCREEN_BLOCK)) {
    idx += 1;
    const attrs = m[1] ?? "";
    const rawBody = (m[2] ?? "")
      .trim()
      .replace(/^```(?:html)?\s*/i, "")
      .replace(/\s*```$/i, "")
      .trim();
    if (!rawBody) continue;
    const name = readAttr(attrs, "name") ?? `Screen ${idx}`;
    const rawRoute = readAttr(attrs, "route");
    const route = rawRoute ? (rawRoute.startsWith("/") ? rawRoute : `/${rawRoute}`) : slugRoute(name);
    const shell = readAttr(attrs, "shell")?.toLowerCase() === "app" ? ("app" as const) : undefined;
    out.push({ name, route, html: rawBody, ...(shell ? { shell } : {}) });
  }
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

const LOCAL_ASSET_RE = /<(?:link[^>]+href|script[^>]+src)\s*=\s*["'](?!https?:|data:|#|\/\/)[^"']+["']/i;
const PLACEHOLDER_IMG_RE = /https?:\/\/(?:via\.placeholder\.com|picsum\.photos|placehold\.co|source\.unsplash\.com|loremflickr\.com)\b/i;
const UNRESOLVED_MOLAB_RE = /src\s*=\s*["']molab:\/\//i;
const WIREFRAME_LEAK_RE = /\b(?:lorem ipsum|image to be supplied|address to be supplied|to be supplied by studio|diisi\s+(?:atelier|studio|klien|admin|nanti|sendiri)|belum\s+diisi)\b/i;
const UI_EMOJI_RE = /[⏳⚠📍📶🤳✔✅❌🚀✨🔥💡👋🎉]/u;
const INTERNAL_HREF_RE = /<a\b[^>]*\bhref\s*=\s*["'](\/[^"'#?]*)["']/gi;
const MOTION_CHROME_RE = /<(?:nav|aside|footer)\b/i;
const MOTION_LONG_SVG_TEXT_RE = /<text\b[^>]*>([^<]{90,})<\/text>/i;

function normalizeUiuxRoute(route: string): string {
  const trimmed = (route || "/").trim().toLowerCase();
  const withSlash = trimmed.startsWith("/") ? trimmed : `/${trimmed}`;
  return withSlash.length > 1 ? withSlash.replace(/\/+$/, "") : withSlash;
}

/** Validates all UI/UX screens in a project for errors/warnings (routes, empty HTML, links, emojis, placeholders). */
export function uiuxScreenIssues(project: Project, allProjects: readonly Project[]): string[] {
  const issues = [
    ...validateProject(project, allProjects).map((i) => `[${i.severity}] ${i.message}`),
    ...uiuxShellIssues(project),
  ];
  const definedRoutes = new Set(
    project.elements
      .filter((e): e is ScreenElement => e.kind === "screen")
      .map((s) => normalizeUiuxRoute(s.route ?? "/")),
  );
  for (const el of project.elements) {
    // Only a UI/UX screen is HTML; a Frontend screen is a widget tree, which the model checks above already cover.
    if (el.kind !== "screen" || project.kind !== "uiux") continue;
    const s: ScreenElement = el;
    const rawHtml = (s.html ?? "").trim();
    if (!rawHtml) {
      issues.push(`[error] Screen "${s.name}" (${s.route}) has empty HTML.`);
      continue;
    }
    const html = composeUiuxHtml(s, project.uiuxShell);
    if (LOCAL_ASSET_RE.test(html)) {
      issues.push(`[warning] Screen "${s.name}" (${s.route}) references an external local file; inline all CSS/JS inside <screen>.`);
    }
    if (/<(?:!doctype|html)\b/i.test(html) && !/<\/(?:html|body)>/i.test(html)) {
      issues.push(`[error] Screen "${s.name}" (${s.route}) has truncated/unclosed HTML.`);
    }
    if (PLACEHOLDER_IMG_RE.test(html)) {
      issues.push(
        `[error] Screen "${s.name}" (${s.route}) uses an external placeholder image URL; use a Molab generated image or inline SVG/styled slot.`,
      );
    }
    if (UNRESOLVED_MOLAB_RE.test(html)) {
      issues.push(
        `[error] Screen "${s.name}" (${s.route}) contains an unresolved molab:// image reference.`,
      );
    }
    const visibleHtml = html
      .replace(/<script\b[\s\S]*?<\/script>/gi, " ")
      .replace(/<style\b[\s\S]*?<\/style>/gi, " ");
    if (WIREFRAME_LEAK_RE.test(visibleHtml)) {
      issues.push(
        `[warning] Screen "${s.name}" (${s.route}) contains placeholder/wireframe copy ("Image/Address to be supplied" or "Lorem ipsum"); replace with realistic domain content or a text-only archive layout.`,
      );
    }
    if (UI_EMOJI_RE.test(visibleHtml)) {
      issues.push(
        `[warning] Screen "${s.name}" (${s.route}) uses raw Unicode emoji; replace with Lucide or inline SVG icons.`,
      );
    }
    if (html.includes("__mawamTimeline")) {
      if (MOTION_CHROME_RE.test(visibleHtml)) {
        issues.push(
          `[warning] Motion screen "${s.name}" (${s.route}) contains web chrome (<nav>/<aside>/<footer>); motion canvases must be pure video stage.`,
        );
      }
      if (MOTION_LONG_SVG_TEXT_RE.test(html)) {
        issues.push(
          `[warning] Motion screen "${s.name}" (${s.route}) puts a long sentence (>90 chars) inside SVG <text>; keep on-screen labels short (1–4 words) to avoid overlap.`,
        );
      }
    }
    for (const m of html.matchAll(INTERNAL_HREF_RE)) {
      const href = m[1]!;
      const norm = normalizeUiuxRoute(href);
      if (norm === "/assets" || norm.startsWith("/assets/") || norm === "/api" || norm.startsWith("/api/")) continue;
      if (!definedRoutes.has(norm)) {
        issues.push(`[error] Screen "${s.name}" (${s.route}) links to missing route "${href}".`);
      }
    }
  }
  return issues;
}

export interface AssistantQuestion {
  question: string;
  options: string[];
  multiSelect?: boolean;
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
      out.push({ question, options, ...(rec.multiSelect === true ? { multiSelect: true } : {}) });
    }
    return out;
  } catch {
    return [];
  }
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
  | { type: "done"; message: AssistantMessage | null; spec?: Spec; traceId?: string; outcome?: string; continuation?: AssistantContinuation; failure?: AssistantCausalFailure | null }
  | { type: "error"; code: string; detail: string; traceId?: string; failure?: AssistantCausalFailure | null };

export function parseStatus(raw: unknown): AssistantStatus {
  const o = raw && typeof raw === "object" ? (raw as Record<string, unknown>) : {};
  return {
    configured: o.configured === true,
    connected: o.connected === true,
    ...(typeof o.email === "string" ? { email: o.email } : {}),
  };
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
