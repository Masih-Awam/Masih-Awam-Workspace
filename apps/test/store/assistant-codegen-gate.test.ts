import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Spec } from "@/domain/assistant";

const mocks = vi.hoisted(() => ({
  runCodegenApi: vi.fn(),
  submitBuildVerification: vi.fn(),
  codegenStepIssues: vi.fn(() => ["[Build error] tsc failed"]),
}));

vi.mock("@/adapters/codegen-api", () => ({
  runCodegenApi: mocks.runCodegenApi,
}));

vi.mock("@/adapters/assistant-api", () => ({
  submitBuildVerification: mocks.submitBuildVerification,
}));

vi.mock("@/store/assistant-codegen-output", () => ({
  codegenStepIssues: mocks.codegenStepIssues,
}));

import { collectCodegenIssues, isFinalBuild, verificationBindOf } from "@/store/assistant-codegen-gate";
import { useProjectsStore } from "@/store/projects-store";

describe("assistant-codegen-gate", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useProjectsStore.setState({
      projects: [
        { id: "fe-1", name: "FE", kind: "frontend" } as never,
        { id: "db-1", name: "DB", kind: "database" } as never,
      ],
    });
  });

  it("verificationBindOf and isFinalBuild extract harness bindings and route completeness", () => {
    expect(verificationBindOf(null)).toBeUndefined();
    expect(verificationBindOf({ harness: {} } as unknown as Spec)).toBeUndefined();

    const spec = {
      harness: {
        savedRevision: "rev-1",
        contractDigest: "dig-1",
        pendingCandidateDigest: "cand-1",
        pendingGenerationRunId: "run-1",
        contract: { approvalRevision: 3 },
        requirements: { R1: {}, R2: {} },
        routes: {
          "/": { required: true, status: "done" },
          "/opt": { required: false, status: "pending" },
        },
      },
    } as unknown as Spec;

    expect(verificationBindOf(spec)).toEqual({
      contract_revision: 3,
      contract_digest: "dig-1",
      base_revision: "rev-1",
      candidate_digest: "cand-1",
      generation_run_id: "run-1",
      requirement_ids: ["R1", "R2"],
    });
    expect(isFinalBuild(spec)).toBe(true);

    // Optional fields omitted when falsy
    const minSpec = {
      harness: {
        contract: { approvalRevision: 0 },
        routes: { "/": { required: true, status: "pending" } },
      },
    } as unknown as Spec;
    expect(verificationBindOf(minSpec)).toEqual({ requirement_ids: [] });
    expect(isFinalBuild(minSpec)).toBe(false);
    expect(isFinalBuild(null)).toBe(false);
  });

  it("collectCodegenIssues handles non-app projects, codegen failures, step issues, and final verification", async () => {
    expect(await collectCodegenIssues("missing")).toEqual([]);
    expect(await collectCodegenIssues("db-1")).toEqual([]);

    // unsupported_stack -> []
    mocks.runCodegenApi.mockResolvedValueOnce({ ok: false, code: "unsupported_stack", message: "no" });
    expect(await collectCodegenIssues("fe-1")).toEqual([]);

    // toolchain_not_installed & network_error
    mocks.runCodegenApi.mockResolvedValueOnce({ ok: false, code: "toolchain_not_installed", message: "install node" });
    expect(await collectCodegenIssues("fe-1")).toEqual([
      "[Codegen unavailable] Build verification could not run (toolchain_not_installed): install node",
    ]);

    mocks.runCodegenApi.mockResolvedValueOnce({ ok: false, code: "other_err", message: "broken" });
    expect(await collectCodegenIssues("fe-1")).toEqual(["[Codegen error] broken"]);

    // Artifact failed with step issues
    mocks.runCodegenApi.mockResolvedValueOnce({
      ok: true,
      artifact: { ok: false, steps: [{ name: "tsc", ok: false, output: "err" }] },
    });
    expect(await collectCodegenIssues("fe-1")).toEqual(["[Build error] tsc failed"]);

    // Artifact failed with empty step issues -> falls back to artifact.message
    mocks.codegenStepIssues.mockReturnValueOnce([]);
    mocks.runCodegenApi.mockResolvedValueOnce({
      ok: true,
      artifact: { ok: false, message: " Build failed ", steps: [{ name: "tsc", ok: false }] },
    });
    expect(await collectCodegenIssues("fe-1")).toEqual(["[Codegen error] Build failed"]);

    // Final build verification: verified_complete, blocked with/without blockers, and thrown error
    const finalSpec = {
      harness: { routes: { "/": { required: true, status: "done" } } },
    } as unknown as Spec;
    const onHarness = vi.fn();

    mocks.runCodegenApi.mockResolvedValue({ ok: true, artifact: { ok: true, steps: [] } });
    mocks.submitBuildVerification.mockResolvedValueOnce({
      terminalState: "verified_complete",
      blockers: [],
      harness: { ok: true },
    });
    expect(await collectCodegenIssues("fe-1", { spec: finalSpec, conversationId: "c1", onHarness })).toEqual([]);
    expect(onHarness).toHaveBeenCalledWith({ ok: true });

    mocks.submitBuildVerification.mockResolvedValueOnce({
      terminalState: "blocked",
      blockers: ["Missing test"],
      harness: null,
    });
    expect(await collectCodegenIssues("fe-1", { spec: finalSpec, conversationId: "c1", onHarness })).toEqual([
      "[Verification error] Missing test",
    ]);

    mocks.submitBuildVerification.mockResolvedValueOnce({
      terminalState: null,
      blockers: [],
      harness: null,
    });
    expect(await collectCodegenIssues("fe-1", { spec: finalSpec, conversationId: "c1", onHarness })).toEqual([
      "[Verification error] the build is not verified",
    ]);

    mocks.submitBuildVerification.mockRejectedValueOnce(new Error("nexus down"));
    expect(await collectCodegenIssues("fe-1", { spec: finalSpec, conversationId: "c1", onHarness })).toEqual([
      "[Verification unavailable] The verification receipt could not be delivered: nexus down",
    ]);

    mocks.submitBuildVerification.mockRejectedValueOnce("raw-err");
    expect(await collectCodegenIssues("fe-1", { spec: finalSpec, conversationId: "c1", onHarness })).toEqual([
      "[Verification unavailable] The verification receipt could not be delivered: raw-err",
    ]);
  });
});
