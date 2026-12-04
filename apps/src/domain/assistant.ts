/**
 * The Masih Awam assistant: chat with Masih Awam Nexus through this Workspace. Each person links their own
 * Masih Awam account once; the Workspace keeps the tokens on the server, so the browser never sees them.
 */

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
    description: "Write a spec before building: requirements, then design, then tasks. Plans only; changes nothing.",
    projectKind: null,
    requiresProject: false,
    hint: "Describe what you want to build or change. The planner writes the requirements first, for you to approve.",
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

/** The mode and project a chat is bound to (`project: null` for greenfield planner). */
export interface ChatFocus {
  mode: AssistantMode;
  project: { id: string; name: string } | null;
}

export interface Conversation {
  id: string;
  title: string;
  updated_at?: string;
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
export function projectsForMode<P extends { kind: string }>(mode: AssistantMode, projects: P[]): P[] {
  const kind = ASSISTANT_MODES.find((m) => m.id === mode)?.projectKind;
  return kind === null ? projects : projects.filter((p) => p.kind === kind);
}

/**
 * Scales the assistant project picker to thousands of projects: shows only the most recent few when
 * idle, and narrows by name or ID when searching, capping the rendered list.
 */
export function filterProjectsForPicker<P extends { id: string; name: string; kind: string }>(
  mode: AssistantMode,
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
  const matches = eligible.filter((p) => p.name.toLowerCase().includes(q) || p.id.toLowerCase().includes(q));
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

/** A planner conversation's spec, as Nexus keeps it. */
export interface Spec {
  phase: SpecPhase | "done";
  requirements: string;
  design: string;
  tasks: string;
  updated_at?: string | null;
}

/** Whether the phase being worked on has been written, so it can be approved. */
export function canApprove(spec: Spec | null): boolean {
  return !!spec && spec.phase !== "done" && spec[spec.phase].trim() !== "";
}

/** What is sent after approving, so the planner writes the next phase. */
export function continueMessage(next: Spec["phase"]): string | null {
  if (next === "done") return null;
  const label = SPEC_PHASES.find((p) => p.id === next)!.label.toLowerCase();
  return `Approved. Please write the ${label} now.`;
}

/** The whole spec as one Markdown document, for copying or saving. */
export function specMarkdown(title: string, spec: Spec): string {
  const parts = [`# ${title}`];
  for (const p of SPEC_PHASES) if (spec[p.id].trim()) parts.push(`## ${p.label}\n\n${spec[p.id].trim()}`);
  return `${parts.join("\n\n")}\n`;
}

/** A reply as the chat shows it: the planner's spec markers dropped, their content kept. */
export function displayText(content: string): string {
  return content.replace(/<spec\s+phase="[a-z]+"\s*>\n?/g, "").replace(/\n?<\/spec>/g, "");
}

export interface AssistantMessage {
  id: string;
  role: "user" | "assistant";
  content: string;
}

/** Streamed events of a reply, in order: start, deltas, then done or error. */
export type AssistantEvent =
  | { type: "start"; conversation: Conversation; message: AssistantMessage }
  | { type: "delta"; text: string }
  | { type: "done"; message: AssistantMessage | null; spec?: Spec }
  | { type: "error"; code: string; detail: string };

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
  return `/api/ai/connect?return_to=${encodeURIComponent(path)}`;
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
