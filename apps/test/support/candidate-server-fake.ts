import { vi } from "vitest";

interface StoredCandidate {
  id: string;
  status: "rejected" | "staged";
  payload: string;
  diagnostics: string[];
  base_revision: string;
  digest: string;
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
      if (!input.includes("/assistant-candidate")) return Promise.resolve(problem(404, "not_found", "not found"));
      if (method === "PUT") {
        const body = JSON.parse(String(init?.body)) as { status: "rejected" | "staged"; payload: string; diagnostics: string[] };
        const digest = `digest-${body.payload.length}-${body.payload.slice(0, 24)}`;
        if (stored && stored.digest === digest) {
          stored = { ...stored, status: body.status, diagnostics: body.diagnostics, base_revision: revision };
        } else {
          seq += 1;
          stored = { id: `cand-${seq}`, status: body.status, payload: body.payload, diagnostics: body.diagnostics, base_revision: revision, digest };
        }
        return Promise.resolve(new Response(JSON.stringify({ digest, base_revision: revision, status: body.status }), { status: 200 }));
      }
      if (method === "GET") {
        if (!stored) return Promise.resolve(problem(404, "candidate_not_found", "No retained candidate exists for this project."));
        return Promise.resolve(
          new Response(JSON.stringify({ ...stored, stale: stored.base_revision !== revision, current_revision: revision }), { status: 200 }),
        );
      }
      if (method === "DELETE") {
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
