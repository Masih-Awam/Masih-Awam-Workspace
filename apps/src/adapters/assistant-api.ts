import {
  parseEvents,
  parseStatus,
  problemDetail,
  type AssistantEvent,
  type AssistantMessage,
  type AssistantStatus,
  type Conversation,
  type Spec,
} from "@/domain/assistant";

const JSON_HEADERS = { "Content-Type": "application/json" };

/** A failed assistant call, with the server's own sentence and code. */
export class AssistantError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
    this.name = "AssistantError";
  }
}

async function failure(response: Response): Promise<AssistantError> {
  const body: unknown = await response.json().catch(() => null);
  const code = body && typeof body === "object" ? String((body as Record<string, unknown>).code ?? "") : "";
  return new AssistantError(response.status, code, problemDetail(body));
}

async function json<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, { cache: "no-store", ...init });
  if (!response.ok) throw await failure(response);
  return (await response.json()) as T;
}

export const fetchStatus = async (): Promise<AssistantStatus> => parseStatus(await json("/api/ai/status"));

export const fetchConversations = () => json<Conversation[]>("/api/ai/conversations");

export const fetchConversation = (id: string) =>
  json<{ messages: AssistantMessage[] }>(`/api/ai/conversations/${encodeURIComponent(id)}`);

export async function deleteConversation(id: string): Promise<void> {
  const response = await fetch(`/api/ai/conversations/${encodeURIComponent(id)}`, {
    method: "DELETE",
    headers: JSON_HEADERS,
    body: "{}",
  });
  if (!response.ok) throw await failure(response);
}

export const fetchSpec = (id: string) => json<Spec>(`/api/ai/conversations/${encodeURIComponent(id)}/spec`);

export const approveSpec = (id: string) =>
  json<Spec>(`/api/ai/conversations/${encodeURIComponent(id)}/spec/approve`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: "{}",
  });

export async function disconnect(): Promise<void> {
  const response = await fetch("/api/ai/disconnect", { method: "POST", headers: JSON_HEADERS, body: "{}" });
  if (!response.ok) throw await failure(response);
}

/** Sends a message and calls `onEvent` for every streamed event; rejects with an AssistantError up front. */
export async function sendMessage(
  body: { conversation_id?: string; content: string; mode?: string; project_id?: string },
  onEvent: (event: AssistantEvent) => void,
  signal: AbortSignal,
): Promise<void> {
  const response = await fetch("/api/ai/messages", {
    method: "POST",
    headers: { ...JSON_HEADERS, Accept: "text/event-stream" },
    body: JSON.stringify(body),
    signal,
  });
  if (!response.ok || !response.body) throw await failure(response);
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
  let buffer = "";
  for (;;) {
    const { value, done } = await reader.read();
    if (done) break;
    const parsed = parseEvents(buffer + value);
    buffer = parsed.rest;
    parsed.events.forEach(onEvent);
  }
}
