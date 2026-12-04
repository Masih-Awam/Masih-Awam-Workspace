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

/** What a chat can be about. Only UI/UX design for now; a new mode is one entry here. */
export const ASSISTANT_MODES = [
  {
    id: "uiux",
    label: "UI/UX design",
    description: "Design and review the screens of a UI/UX project.",
    projectKind: "uiux",
  },
] as const;

export type AssistantMode = (typeof ASSISTANT_MODES)[number]["id"];

/** The mode and project a chat is bound to. */
export interface ChatFocus {
  mode: AssistantMode;
  project: { id: string; name: string };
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
  return mode && ctx?.project ? { mode: mode.id, project: { id: ctx.project.id, name: ctx.project.name } } : null;
}

/** Projects a mode can work on, newest first as the store keeps them. */
export function projectsForMode<P extends { kind: string }>(mode: AssistantMode, projects: P[]): P[] {
  const kind = ASSISTANT_MODES.find((m) => m.id === mode)?.projectKind;
  return projects.filter((p) => p.kind === kind);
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
  | { type: "done"; message: AssistantMessage | null }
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
