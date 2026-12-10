import type { AssistantCausalFailure } from "@/domain/assistant";
import { friendlyFailureCopy } from "@/domain/assistant-failure-copy";

export type CausalFailure = AssistantCausalFailure;

export interface OperationTrace {
  traceId: string;
  nextHeaders(): Record<string, string>;
}

function randomHex(byteCount: number): string {
  const bytes = new Uint8Array(byteCount);
  if (typeof globalThis.crypto?.getRandomValues === "function") {
    globalThis.crypto.getRandomValues(bytes);
  } else {
    for (let i = 0; i < bytes.length; i += 1) {
      bytes[i] = Math.floor(Math.random() * 256);
    }
  }
  return Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
}

/** Creates an operation-scoped W3C trace context shared across initial build and auto-fix rounds. */
export function createOperationTrace(): OperationTrace {
  const traceId = randomHex(16);
  return {
    traceId,
    nextHeaders() {
      const spanId = randomHex(8);
      const requestId =
        typeof globalThis.crypto?.randomUUID === "function"
          ? globalThis.crypto.randomUUID()
          : `${traceId.slice(0, 8)}-${spanId}`;
      return {
        traceparent: `00-${traceId}-${spanId}-01`,
        "X-Request-Id": requestId,
      };
    },
  };
}

/** Formats an actionable user-facing failure message while preserving upstream cause and trace ID. */
export function formatCausalError(
  failure: CausalFailure | null | undefined,
  fallbackMessage: string,
  traceId?: string | null,
): string {
  const effectiveTrace = failure?.traceId || traceId || "";
  const technical = (failure?.message || fallbackMessage || "Assistant operation failed.").trim();
  const base = friendlyFailureCopy(failure?.code, technical) ?? technical;
  const extraDiag = base === technical ? failure?.diagnostics?.find((d) => d && d !== base) : undefined;
  const withDiag = extraDiag ? `${base} (${extraDiag})` : base;
  return effectiveTrace && !withDiag.includes(effectiveTrace) ? `${withDiag} [Trace: ${effectiveTrace}]` : withDiag;
}

/** Fetches a redacted correlated trace summary from Workspace for an authorized user. */
export async function fetchAssistantTrace(traceId: string): Promise<Record<string, unknown> | null> {
  if (!traceId) return null;
  const response = await fetch(`/api/v1/ai/traces/${encodeURIComponent(traceId)}`, {
    headers: { Accept: "application/json" },
    cache: "no-store",
  });
  if (!response.ok) return null;
  return (await response.json()) as Record<string, unknown>;
}

/** Computes bounded cross-project reference IDs for an assistant turn. */
export function collectReferenceProjectIds(
  boundProject: {
    id: string;
    name?: string;
    uiuxImports?: { projectId: string }[];
    serviceImports?: { projectId: string }[];
    imports?: { projectId: string }[];
  } | undefined,
  allProjects: readonly {
    id: string;
    name: string;
    uiuxImports?: { projectId: string }[];
    serviceImports?: { projectId: string }[];
    imports?: { projectId: string }[];
  }[],
  explicitRefIds: readonly string[],
  selectedProjectId?: string,
): string[] {
  const linkedIds = boundProject
    ? [
        ...(boundProject.uiuxImports ?? []).map((i) => i.projectId),
        ...(boundProject.serviceImports ?? []).map((i) => i.projectId),
        ...(boundProject.imports ?? []).map((i) => i.projectId),
      ]
    : [];
  const reverseLinkedIds = boundProject
    ? allProjects
        .filter(
          (p) =>
            p.id !== boundProject.id &&
            [...(p.uiuxImports ?? []), ...(p.serviceImports ?? []), ...(p.imports ?? [])].some(
              (i) => i.projectId === boundProject.id,
            ),
        )
        .map((p) => p.id)
    : [];
  const boundTokens = new Set(
    (boundProject?.name ?? "")
      .toLowerCase()
      .split(/[^a-z0-9]+/)
      .filter((t) => t.length >= 3),
  );
  const siblingIds = boundProject
    ? [...allProjects]
        .filter((p) => p.id !== boundProject.id)
        .sort((a, b) => {
          const score = (name: string) =>
            name
              .toLowerCase()
              .split(/[^a-z0-9]+/)
              .filter((t) => boundTokens.has(t)).length;
          return score(b.name) - score(a.name);
        })
        .map((p) => p.id)
    : [];
  return [...new Set([...explicitRefIds, ...linkedIds, ...reverseLinkedIds, ...siblingIds])]
    .filter((id) => id && id !== selectedProjectId)
    .slice(0, 5);
}
