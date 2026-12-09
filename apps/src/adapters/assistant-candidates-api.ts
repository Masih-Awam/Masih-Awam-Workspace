import { problemDetail } from "@/domain/assistant";

const JSON_HEADERS = { "Content-Type": "application/json" };

/** A candidate the server retained for a project: the generated model that is not part of the saved project. */
export interface RetainedCandidate {
  id: string;
  operation_id?: string;
  /** Server-computed revision of the saved project the candidate was staged against. */
  base_revision: string;
  digest: string;
  status: "rejected" | "staged";
  payload: string;
  diagnostics: string[];
  trace_id?: string;
  /** True when the saved project changed after the candidate was staged. */
  stale: boolean;
  current_revision: string;
}

export interface CandidateRequest {
  operation_id?: string;
  status: "rejected" | "staged";
  payload: string;
  diagnostics: string[];
  trace_id?: string;
}

/** A failed ledger call, carrying the server's problem code so callers can tell "none retained" from a real failure. */
export class CandidateApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
    this.name = "CandidateApiError";
  }
}

async function failure(response: Response): Promise<CandidateApiError> {
  const body: unknown = await response.json().catch(() => null);
  const code = body && typeof body === "object" ? String((body as Record<string, unknown>).code ?? "") : "";
  return new CandidateApiError(response.status, code, problemDetail(body));
}

const base = (projectId: string) => `/api/projects/${encodeURIComponent(projectId)}/assistant-candidate`;

export async function putCandidate(projectId: string, body: CandidateRequest): Promise<{ digest: string; base_revision: string }> {
  const response = await fetch(base(projectId), { method: "PUT", headers: JSON_HEADERS, body: JSON.stringify(body) });
  if (!response.ok) throw await failure(response);
  return (await response.json()) as { digest: string; base_revision: string };
}

/** The newest retained candidate, or null when none is retained. Any other failure is thrown. */
export async function getCandidate(projectId: string): Promise<RetainedCandidate | null> {
  const response = await fetch(base(projectId), { cache: "no-store" });
  if (response.ok) return (await response.json()) as RetainedCandidate;
  const err = await failure(response);
  if (err.status === 404 && err.code === "candidate_not_found") return null;
  throw err;
}

export async function deleteCandidate(projectId: string, id: string): Promise<void> {
  const response = await fetch(`${base(projectId)}/${encodeURIComponent(id)}`, { method: "DELETE", headers: JSON_HEADERS });
  if (!response.ok && response.status !== 404) throw await failure(response);
}
