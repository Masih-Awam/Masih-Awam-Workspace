import { beforeEach, describe, expect, it } from "vitest";
import { discardRetainedCandidate, restoreLedgerState, retainRejectedCandidate } from "@/store/assistant-candidate";
import { installCandidateServerFake, type CandidateServerFake } from "../support/candidate-server-fake";

describe("restoring the Studio's explicit-action state from the durable candidate ledger", () => {
  let ledger: CandidateServerFake;
  beforeEach(() => {
    ledger = installCandidateServerFake();
  });

  it("offers nothing when no candidate is retained", async () => {
    expect(await restoreLedgerState("p1")).toEqual({ blockedIssues: [], candidateStale: false });
  });

  it("restores the blocking diagnostics of a rejected candidate after a reload (state lives on the server)", async () => {
    expect(await retainRejectedCandidate("p1", { screens: [] } as never, ['action OpenSession step 2: navigate to "CountDetail" has no input "Id".'])).toBeNull();
    expect(await restoreLedgerState("p1")).toEqual({
      blockedIssues: ['action OpenSession step 2: navigate to "CountDetail" has no input "Id".'],
      candidateStale: false,
    });
  });

  it("reports a stale candidate for explicit discard instead of offering a fix against another revision", async () => {
    await retainRejectedCandidate("p1", { screens: [] } as never, ["x"]);
    ledger.moveRevision("rev-2");
    expect(await restoreLedgerState("p1")).toEqual({ blockedIssues: [], candidateStale: true });
    expect(await discardRetainedCandidate("p1")).toBeNull();
    expect(await restoreLedgerState("p1")).toEqual({ blockedIssues: [], candidateStale: false });
  });

  it("does not offer actions (and does not throw) when the ledger is unreachable", async () => {
    ledger.breakNetwork();
    expect(await restoreLedgerState("p1")).toEqual({ blockedIssues: [], candidateStale: false });
  });
});
