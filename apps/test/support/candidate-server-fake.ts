import { vi } from "vitest";

interface StoredCandidate {
  id: string;
  status: "rejected" | "staged";
  payload: string;
  diagnostics: string[];
  base_revision: string;
  digest: string;
  conversation_id?: string;
  approval_revision?: number;
  contract_digest?: string;
  operation_id?: string;
}

export interface CandidateServerFake {
  /** The single candidate the fake ledger currently retains (what the real server keeps durably). */
  candidate: () => StoredCandidate | null;
  /** The server revision of the saved project; moving it makes a retained candidate stale. */
  moveRevision: (revision: string) => void;
  /** Makes every ledger call fail like an unreachable server. */
  breakNetwork: () => void;
  calls: { method: string; url: string }[];
}

/** A faithful in-memory fake of the server's /assistant-candidate contract (revision-bound, idempotent, stale-aware). */
export function installCandidateServerFake(): CandidateServerFake {
  let stored: StoredCandidate | null = null;
  let revision = "rev-1";
  let broken = false;
  let seq = 0;
  const calls: { method: string; url: string }[] = [];

  const problem = (status: number, code: string, detail: string) =>
    new Response(JSON.stringify({ code, detail }), { status, headers: { "Content-Type": "application/problem+json" } });

  vi.stubGlobal(
    "fetch",
    vi.fn((input: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      calls.push({ method, url: input });
      if (broken) return Promise.reject(new TypeError("network down"));
      if (input.endsWith("/revision")) return Promise.resolve(new Response(JSON.stringify({ revision }), { status: 200 }));
      if (!input.includes("/assistant-candidate")) return Promise.resolve(problem(404, "not_found", "not found"));
      if (method === "PUT") {
        const body = JSON.parse(String(init?.body)) as { status: "rejected" | "staged"; payload: string; diagnostics: string[]; expected_base_revision?: string; conversation_id?: string; approval_revision?: number; contract_digest?: string; operation_id?: string };
        if (!body.expected_base_revision) return Promise.resolve(problem(422, "invalid_revision", "expected_base_revision is required"));
        if (body.expected_base_revision !== revision) return Promise.resolve(problem(409, "stale_revision", "The saved project changed after this candidate was staged."));
        const identity = { conversation_id: body.conversation_id, approval_revision: body.approval_revision, contract_digest: body.contract_digest, operation_id: body.operation_id };
        const digest = `digest-${body.payload.length}-${body.payload.slice(0, 24)}`;
        if (stored && stored.digest === digest) {
          stored = { ...stored, ...identity, status: body.status, diagnostics: body.diagnostics, base_revision: revision };
        } else {
          seq += 1;
          stored = { ...identity, id: `cand-${seq}`, status: body.status, payload: body.payload, diagnostics: body.diagnostics, base_revision: revision, digest };
        }
        return Promise.resolve(new Response(JSON.stringify({ id: stored.id, digest, base_revision: revision, status: body.status }), { status: 200 }));
      }
      if (method === "GET") {
        if (!stored) return Promise.resolve(problem(404, "candidate_not_found", "No retained candidate exists for this project."));
        return Promise.resolve(
          new Response(JSON.stringify({ ...stored, stale: stored.base_revision !== revision, current_revision: revision }), { status: 200 }),
        );
      }
      if (method === "DELETE") {
        const id = input.split("/").pop();
        const want = (init?.headers as Record<string, string> | undefined)?.["If-Match"];
        if (!stored || stored.id !== id) return Promise.resolve(problem(404, "candidate_not_found", "No such retained candidate."));
        if (want && stored.digest !== want) return Promise.resolve(problem(409, "candidate_changed", "The retained candidate is not the one that was committed."));
        stored = null;
        return Promise.resolve(new Response(null, { status: 204 }));
      }
      return Promise.resolve(problem(405, "method_not_allowed", "method not allowed"));
    }),
  );

  return {
    candidate: () => stored,
    moveRevision: (r) => {
      revision = r;
    },
    breakNetwork: () => {
      broken = true;
    },
    calls,
  };
}
