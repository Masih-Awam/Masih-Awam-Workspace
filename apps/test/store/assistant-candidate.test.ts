import { beforeEach, describe, expect, it } from "vitest";
import { discardExactCandidate, discardRetainedCandidate, loadRetainedModel, restoreLedgerState, retainRejectedCandidate } from "@/store/assistant-candidate";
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
    expect(await retainRejectedCandidate("p1", { screens: [] } as never, ['action OpenSession step 2: navigate to "CountDetail" has no input "Id".'], undefined, undefined, "rev-1")).toBeNull();
    expect(await restoreLedgerState("p1")).toEqual({
      blockedIssues: ['action OpenSession step 2: navigate to "CountDetail" has no input "Id".'],
      candidateStale: false,
    });
  });

  it("reports a stale candidate for explicit discard instead of offering a fix against another revision", async () => {
    await retainRejectedCandidate("p1", { screens: [] } as never, ["x"], undefined, undefined, "rev-1");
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

describe("candidate identity, concurrency and exact resolution", () => {
  let ledger: CandidateServerFake;
  beforeEach(() => {
    ledger = installCandidateServerFake();
  });
  const scopeA = { conversationId: "c-1", approvalRevision: 2, contractDigest: "cd-1" };

  it("refuses to retain a candidate staged against a revision the project has moved past", async () => {
    ledger.moveRevision("rev-2");
    const failure = await retainRejectedCandidate("p1", { screens: [] } as never, ["x"], undefined, scopeA, "rev-1");
    expect(failure).toMatch(/could not be retained/);
    expect(ledger.candidate()).toBeNull();
  });

  it("never merges a candidate that belongs to another conversation, approval or contract", async () => {
    await retainRejectedCandidate("p1", { screens: [] } as never, ["x"], undefined, scopeA, "rev-1");
    expect((await loadRetainedModel("p1", scopeA)).kind).toBe("model");
    for (const other of [{ ...scopeA, conversationId: "c-2" }, { ...scopeA, approvalRevision: 3 }, { ...scopeA, contractDigest: "cd-2" }]) {
      const loaded = await loadRetainedModel("p1", other);
      expect(loaded.kind).toBe("unrelated");
    }
  });

  it("resolves exactly the candidate that was merged and never a newer one", async () => {
    await retainRejectedCandidate("p1", { screens: [{ name: "A" }] } as never, ["x"], undefined, scopeA, "rev-1");
    const merged = await loadRetainedModel("p1", scopeA);
    if (merged.kind !== "model") throw new Error("expected a retained model");
    // A newer operation retains another candidate before the older one's commit resolves.
    await retainRejectedCandidate("p1", { screens: [{ name: "B" }] } as never, ["y"], undefined, scopeA, "rev-1");
    const newer = ledger.candidate();
    expect(newer?.id).not.toBe(merged.ref.id);
    expect(await discardExactCandidate("p1", merged.ref)).toBeNull(); // the older id is gone; resolving it is a no-op
    expect(ledger.candidate()?.id).toBe(newer?.id);
  });

  it("does not silently adopt a candidate that predates lineage, except through the explicit revalidation", async () => {
    await retainRejectedCandidate("p1", { screens: [] } as never, ["x"], undefined, undefined, "rev-1");
    expect((await loadRetainedModel("p1", scopeA)).kind).toBe("unrelated");
    expect((await loadRetainedModel("p1", { ...scopeA, adoptLegacy: true })).kind).toBe("model");
  });
});
