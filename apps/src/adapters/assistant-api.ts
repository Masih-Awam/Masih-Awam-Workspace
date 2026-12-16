import type { BuildRequest } from "@/domain/plan-build";
import {
  parseEvents,
  parseStatus,
  problemDetail,
  type AssistantAction,
  type AssistantEvent,
  type AssistantMessage,
  type AssistantStatus,
  type Conversation,
  type Spec,
  type SpecPhase,
} from "@/domain/assistant";

const JSON_HEADERS = { "Content-Type": "application/json" };

/** A failed assistant call, with the server's own sentence and code. */
export class AssistantError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    /** W3C trace id of the failed request (RFC 9457 `traceId` extension), for correlation and support. */
    readonly traceId?: string,
  ) {
    super(message);
    this.name = "AssistantError";
  }
}

async function failure(response: Response): Promise<AssistantError> {
  const body: unknown = await response.json().catch(() => null);
  const obj = body && typeof body === "object" ? (body as Record<string, unknown>) : null;
  const code = obj ? String(obj.code ?? "") : "";
  const traceId = obj && typeof obj.traceId === "string" && /^[0-9a-f]{32}$/.test(obj.traceId) ? obj.traceId : undefined;
  return new AssistantError(response.status, code, problemDetail(body), traceId);
}

async function json<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, { cache: "no-store", ...init });
  if (!response.ok) throw await failure(response);
  return (await response.json()) as T;
}

export interface DeviceConnectStart {
  user_code: string;
  verification_uri: string;
  verification_uri_complete?: string;
  expires_in: number;
  interval: number;
}

export interface DeviceConnectPoll {
  status: "pending" | "connected" | "denied" | "expired";
  interval?: number;
  email?: string;
}

export const startDeviceConnect = () =>
  json<DeviceConnectStart>("/api/v1/ai/connect/device", {
    method: "POST",
    headers: JSON_HEADERS,
    body: "{}",
  });

export const pollDeviceConnect = () =>
  json<DeviceConnectPoll>("/api/v1/ai/connect/device/poll", {
    method: "POST",
    headers: JSON_HEADERS,
    body: "{}",
  });

export const fetchStatus = async (): Promise<AssistantStatus> => parseStatus(await json("/api/v1/ai/status"));

export const configureNexus = async (nexusUrl: string, clientId?: string): Promise<AssistantStatus> =>
  parseStatus(
    await json("/api/v1/ai/config", {
      method: "PUT",
      headers: JSON_HEADERS,
      body: JSON.stringify({
        nexusUrl,
        ...(clientId && clientId.trim() !== "" ? { clientId: clientId.trim() } : {}),
      }),
    }),
  );

export const fetchConversations = () => json<Conversation[]>("/api/v1/ai/conversations");

export const fetchConversation = (id: string) =>
  json<{ messages: AssistantMessage[]; running?: boolean }>(`/api/v1/ai/conversations/${encodeURIComponent(id)}`);

export async function deleteConversation(id: string): Promise<void> {
  const response = await fetch(`/api/v1/ai/conversations/${encodeURIComponent(id)}`, {
    method: "DELETE",
    headers: JSON_HEADERS,
    body: "{}",
  });
  if (!response.ok) throw await failure(response);
}

export const fetchSpec = (id: string) => json<Spec>(`/api/v1/ai/conversations/${encodeURIComponent(id)}/spec`);

export const updateSpec = (id: string, phase: SpecPhase, content: string) =>
  json<Spec>(`/api/v1/ai/conversations/${encodeURIComponent(id)}/spec`, {
    method: "PUT",
    headers: JSON_HEADERS,
    body: JSON.stringify({ phase, content }),
  });

export const approveSpec = (id: string) =>
  json<Spec>(`/api/v1/ai/conversations/${encodeURIComponent(id)}/spec/approve`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: "{}",
  });

export async function disconnect(): Promise<void> {
  const response = await fetch("/api/v1/ai/disconnect", { method: "POST", headers: JSON_HEADERS, body: "{}" });
  if (!response.ok) throw await failure(response);
}

async function consumeSse(response: Response, onEvent: (event: AssistantEvent) => void): Promise<void> {
  if (!response.body) return;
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

/** Sends a message (or opaque server-side action) and calls `onEvent` for every streamed event. */
export async function sendMessage(
  body: {
    conversation_id?: string;
    content?: string;
    action?: AssistantAction;
    validation_issues?: string[];
    /** The project's checks already ran for this message, so Nexus does not ask for them again. */
    diagnostics_checked?: boolean;
    /** The group acknowledged so far, from the previous turn's continuation evidence. */
    continuation_checkpoint?: { plan_id: string; completed_route_ids: string[] };
    mode?: string;
    project_id?: string;
    reference_project_ids?: string[];
    attachments?: { name: string; mimeType: string; data: string }[];
    /** One screen of an approved plan to build; the plan itself comes from the person's library. */
    build?: BuildRequest;
  },
  onEvent: (event: AssistantEvent) => void,
  signal: AbortSignal,
  extraHeaders?: Record<string, string>,
): Promise<void> {
  const response = await fetch("/api/v1/ai/messages", {
    method: "POST",
    headers: { ...JSON_HEADERS, Accept: "text/event-stream", ...(extraHeaders ?? {}) },
    body: JSON.stringify(body),
    signal,
  });
  if (!response.ok || !response.body) throw await failure(response);
  await consumeSse(response, onEvent);
}

/** Re-attaches to an active background run for a conversation, or returns false if none is running. */
export async function attachConversationStream(
  id: string,
  onEvent: (event: AssistantEvent) => void,
  signal: AbortSignal,
  extraHeaders?: Record<string, string>,
): Promise<boolean> {
  const response = await fetch(`/api/v1/ai/conversations/${encodeURIComponent(id)}/stream`, {
    headers: { Accept: "text/event-stream", ...(extraHeaders ?? {}) },
    cache: "no-store",
    signal,
  });
  if (response.status === 204) return false;
  if (!response.ok) throw await failure(response);
  await consumeSse(response, onEvent);
  return true;
}

/** Explicitly stops an active background run at Nexus. */
export async function stopConversationRun(id: string): Promise<void> {
  const response = await fetch(`/api/v1/ai/conversations/${encodeURIComponent(id)}/stop`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: "{}",
  });
  if (!response.ok && response.status !== 204) throw await failure(response);
}

/** What Nexus made of a build verification receipt: the build's terminal state and, when not verified, why. */
export interface VerificationOutcome {
  terminalState: string | null;
  blockers: string[];
  harness: Record<string, unknown> | null;
}

/** Asks the server to send its own receipt of the project's latest build verification to Nexus for this conversation. */
export async function submitBuildVerification(conversationId: string, projectId: string): Promise<VerificationOutcome> {
  const response = await fetch(`/api/v1/ai/conversations/${encodeURIComponent(conversationId)}/verification`, {
    method: "POST",
    headers: JSON_HEADERS,
    body: JSON.stringify({ project_id: projectId }),
  });
  if (!response.ok) throw await failure(response);
  return (await response.json()) as VerificationOutcome;
}
