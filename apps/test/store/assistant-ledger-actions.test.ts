import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AssistantState } from "@/store/assistant-store-helpers";

const mocks = vi.hoisted(() => ({
  runFixLoop: vi.fn(),
  discardRetainedCandidate: vi.fn(),
  loadRetainedModel: vi.fn(),
  isFinalBuild: vi.fn(),
  candidateScopeOf: vi.fn(() => ({})),
  captureGenerationBase: vi.fn(),
  approvedRoutesOf: vi.fn(() => []),
  approvedActionsOf: vi.fn(() => []),
  applyGeneratedScreens: vi.fn(),
  buildVerificationOf: vi.fn(() => undefined),
  collectCodegenIssues: vi.fn(),
  collectProjectIssues: vi.fn(),
  collectTestStructureIssues: vi.fn(),
  toPendingApproval: vi.fn(() => ({ hash: "h1" })),
  noteStage: vi.fn(),
  flushStages: vi.fn(),
}));

vi.mock("@/store/assistant-fix-loop", () => ({ runFixLoop: mocks.runFixLoop }));
vi.mock("@/store/assistant-candidate", () => ({
  discardRetainedCandidate: mocks.discardRetainedCandidate,
  loadRetainedModel: mocks.loadRetainedModel,
}));
vi.mock("@/store/assistant-codegen-gate", () => ({ isFinalBuild: mocks.isFinalBuild }));
vi.mock("@/store/assistant-scope", () => ({
  approvedActionsOf: mocks.approvedActionsOf,
  approvedRoutesOf: mocks.approvedRoutesOf,
  candidateScopeOf: mocks.candidateScopeOf,
  captureGenerationBase: mocks.captureGenerationBase,
}));
vi.mock("@/store/assistant-store-helpers", () => ({
  applyGeneratedScreens: mocks.applyGeneratedScreens,
  buildVerificationOf: mocks.buildVerificationOf,
  collectCodegenIssues: mocks.collectCodegenIssues,
  collectProjectIssues: mocks.collectProjectIssues,
  collectTestStructureIssues: mocks.collectTestStructureIssues,
  toPendingApproval: mocks.toPendingApproval,
}));
vi.mock("@/store/assistant-trace-events", () => ({
  flushStages: mocks.flushStages,
  noteStage: mocks.noteStage,
}));

import { ledgerActions } from "@/store/assistant-ledger-actions";
import { useProjectsStore } from "@/store/projects-store";

describe("assistant-ledger-actions", () => {
  let state: Record<string, unknown>;
  const set = (partial: Partial<AssistantState>) => {
    Object.assign(state, partial);
  };
  const get = () => state as unknown as AssistantState;

  beforeEach(() => {
    vi.clearAllMocks();
    useProjectsStore.setState({ projects: [{ id: "p1", name: "App", kind: "frontend" } as never] });
    state = {
      project: { id: "p1", name: "App" },
      activeId: "c1",
      sending: false,
      blockedIssues: [],
      candidateStale: false,
      approvalStatus: "idle",
      spec: null,
      send: vi.fn(),
    };
  });

  it("handles fixBlockedIssues, fixAllDiagnostics, and discardStaleCandidate", async () => {
    const actions = ledgerActions(set, get);
    await actions.fixBlockedIssues(); // empty issues guard
    state.blockedIssues = ["err1"];
    state.sending = true;
    await actions.fixBlockedIssues(); // sending guard
    state.sending = false;
    await actions.fixBlockedIssues();
    expect(state.send).toHaveBeenCalled();

    await actions.fixAllDiagnostics();
    expect(mocks.runFixLoop).toHaveBeenCalled();

    await actions.discardStaleCandidate(); // candidateStale false guard
    state.candidateStale = true;
    mocks.discardRetainedCandidate.mockResolvedValueOnce("cannot delete");
    await actions.discardStaleCandidate();
    expect(state.error).toContain("cannot delete");

    mocks.discardRetainedCandidate.mockResolvedValueOnce(null);
    await actions.discardStaleCandidate();
    expect(state.candidateStale).toBe(false);
    expect(state.error).toBeNull();
  });

  it("handles revalidateRetained across guards, candidate states, approval, rejection, and gates", async () => {
    const actions = ledgerActions(set, get);
    state.project = null;
    await actions.revalidateRetained(); // no project guard

    state.project = { id: "p1", name: "App" };
    for (const retained of [
      { kind: "none" },
      { kind: "stale", reason: "Project moved" },
      { kind: "invalid" },
    ]) {
      mocks.loadRetainedModel.mockResolvedValueOnce(retained);
      await actions.revalidateRetained();
      expect(state.error).toBeTruthy();
    }

    // requiresApproval branch
    mocks.loadRetainedModel.mockResolvedValueOnce({ kind: "model", ref: { id: "cand-1" } });
    mocks.applyGeneratedScreens.mockResolvedValueOnce({ requiresApproval: true, candidateHash: "h1" });
    await actions.revalidateRetained();
    expect(state.pendingApproval).toEqual({ hash: "h1" });

    // !res.projectId rejection branch
    mocks.loadRetainedModel.mockResolvedValueOnce({ kind: "model", ref: { id: "cand-1" } });
    mocks.applyGeneratedScreens.mockResolvedValueOnce({ projectId: null, problems: ["p1"], staleCandidate: true });
    await actions.revalidateRetained();
    expect(state.candidateStale).toBe(true);

    // Gates pass & gates fail
    mocks.loadRetainedModel.mockResolvedValue({ kind: "model", ref: { id: "cand-1" } });
    mocks.applyGeneratedScreens.mockResolvedValue({ projectId: "p1", problems: [] });
    mocks.collectProjectIssues.mockReturnValueOnce([]);
    mocks.collectTestStructureIssues.mockReturnValueOnce([]);
    mocks.collectCodegenIssues.mockResolvedValueOnce([]);
    await actions.revalidateRetained();
    expect(state.error).toBeNull();

    mocks.collectProjectIssues.mockReturnValueOnce(["broken entity"]);
    await actions.revalidateRetained();
    expect(state.blockedIssues).toEqual(["broken entity"]);
  });

  it("handles resumeBuild across guards, non-final handoff, and final verification gates", async () => {
    const actions = ledgerActions(set, get);
    state.activeId = null;
    await actions.resumeBuild(); // guard

    state.activeId = "c1";
    state.project = null;
    await actions.resumeBuild();
    expect(state.error).toContain("Select or create a project");

    state.project = { id: "p1", name: "App" };
    mocks.isFinalBuild.mockReturnValueOnce(false);
    await actions.resumeBuild();
    expect(state.send).toHaveBeenCalledWith("", "approve_handoff");

    state.approvalStatus = "idle";
    mocks.isFinalBuild.mockReturnValue(true);
    mocks.collectProjectIssues.mockReturnValueOnce([]);
    mocks.collectTestStructureIssues.mockReturnValueOnce([]);
    mocks.collectCodegenIssues.mockResolvedValueOnce(["tsc fail"]);
    await actions.resumeBuild();
    expect(state.blockedIssues).toEqual(["tsc fail"]);

    mocks.collectProjectIssues.mockReturnValueOnce([]);
    mocks.collectTestStructureIssues.mockReturnValueOnce([]);
    mocks.collectCodegenIssues.mockResolvedValueOnce([]);
    await actions.resumeBuild();
    expect(state.error).toBeNull();
  });
});
