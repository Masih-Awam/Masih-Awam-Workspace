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
const QUEUE_KEY = "assistant:pending-stages";
let pending = new Map<string, StageEvent[]>();

function persist(): void {
  try {
    localStorage.setItem(QUEUE_KEY, JSON.stringify([...pending]));
  } catch {
    // No storage: the in-memory queue still holds the events until they are delivered.
  }
}

/** Events that were not delivered survive a reload: they are read back before anything new is sent. */
function restore(): void {
  try {
    const raw = localStorage.getItem(QUEUE_KEY);
    if (!raw) return;
    for (const [id, events] of JSON.parse(raw) as [string, StageEvent[]][]) if (TRACE_ID.test(id) && !pending.has(id)) pending.set(id, events);
  } catch {
    pending = new Map(pending);
  }
}

/** Notes a stage of the operation; it is sent by flushStages. A malformed trace id is ignored, never invented. */
export function noteStage(traceId: string | undefined, event: StageEvent): void {
  if (!traceId || !TRACE_ID.test(traceId)) return;
  pending.set(traceId, [...(pending.get(traceId) ?? []), event].slice(-50));
  persist();
}

async function deliver(traceId: string): Promise<string | null> {
  const events = pending.get(traceId);
  if (!events || events.length === 0) {
    pending.delete(traceId);
    return null;
  }
  try {
    const response = await fetch("/api/assistant/trace-events", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ trace_id: traceId, events }),
    });
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    // Removed only now: a lost response or a failure leaves the events queued for the next attempt.
    pending.delete(traceId);
    persist();
    return null;
  } catch (err) {
    const message = `Workspace trace stages could not be retained for ${traceId}: ${err instanceof Error ? err.message : String(err)}`;
    console.error(`[assistant] ${message}`);
    return message;
  }
}

/** Sends the stages of one trace. Failure is reported and the events stay queued; nothing is dropped silently. */
export async function flushStages(traceId: string | undefined): Promise<string | null> {
  if (!traceId || !TRACE_ID.test(traceId)) return null;
  restore();
  return deliver(traceId);
}

/** Retries every queued trace (those of earlier operations, or of a previous page load). */
export async function flushPendingStages(): Promise<string[]> {
  restore();
  const failures: string[] = [];
  for (const id of [...pending.keys()]) {
    const failure = await deliver(id);
    if (failure) failures.push(failure);
  }
  return failures;
}
