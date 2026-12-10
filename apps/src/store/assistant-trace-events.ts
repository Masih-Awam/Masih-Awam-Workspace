/**
 * The Workspace-side stages of an assistant operation (apply, tests, codegen, UI outcome), retained by the server under
 * the same W3C trace id the execution service logged, so one lookup shows the whole operation and survives a restart.
 * Details are short causes only: never prompts, model output or credentials.
 */
export interface StageEvent {
  stage: string;
  status: "ok" | "warn" | "error";
  code?: string;
  detail?: string;
  revision?: string;
}

const TRACE_ID = /^[0-9a-f]{32}$/;
const pending = new Map<string, StageEvent[]>();

/** Notes a stage of the operation; it is sent by flushStages. A malformed trace id is ignored, never invented. */
export function noteStage(traceId: string | undefined, event: StageEvent): void {
  if (!traceId || !TRACE_ID.test(traceId)) return;
  pending.set(traceId, [...(pending.get(traceId) ?? []), event].slice(-50));
}

/** Sends the noted stages. A failure is reported (console and return value), never swallowed silently. */
export async function flushStages(traceId: string | undefined): Promise<string | null> {
  if (!traceId || !TRACE_ID.test(traceId)) return null;
  const events = pending.get(traceId);
  pending.delete(traceId);
  if (!events || events.length === 0) return null;
  try {
    const response = await fetch("/api/assistant/trace-events", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ trace_id: traceId, events }),
    });
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    return null;
  } catch (err) {
    const message = `Workspace trace stages could not be retained for ${traceId}: ${err instanceof Error ? err.message : String(err)}`;
    console.error(`[assistant] ${message}`);
    return message;
  }
}
