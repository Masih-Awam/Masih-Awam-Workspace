import { submitBuildVerification } from "@/adapters/assistant-api";
import { runCodegenApi, type VerificationBind } from "@/adapters/codegen-api";
import type { Spec } from "@/domain/assistant";
import { codegenStepIssues } from "./assistant-codegen-output";
import { useProjectsStore } from "./projects-store";

/** The parts of Nexus's frontend harness a build verification is bound to. */
interface HarnessBinding {
  baseRevision?: string | null;
  savedRevision?: string | null;
  pendingCandidateDigest?: string | null;
  pendingGenerationRunId?: string | null;
  contractDigest?: string | null;
  contract?: { approvalRevision?: number } | null;
  routes?: Record<string, { required?: boolean; status?: string }>;
  requirements?: Record<string, unknown>;
}

/** The approved build a verification run belongs to, and where Nexus's verdict on it goes. */
export interface BuildVerification {
  spec: Spec | null;
  conversationId: string | null;
  onHarness(harness: Spec["harness"]): void;
}

function bindingOf(spec: Spec | null): HarnessBinding | null {
  return (spec?.harness ?? null) as HarnessBinding | null;
}

/** The binding the server signs into its receipt, taken from the approved build's harness. */
export function verificationBindOf(spec: Spec | null): VerificationBind | undefined {
  const h = bindingOf(spec);
  if (!h?.contract) return undefined;
  const base = h.baseRevision ?? h.savedRevision ?? undefined;
  return {
    ...(h.contract.approvalRevision ? { contract_revision: h.contract.approvalRevision } : {}),
    ...(h.contractDigest ? { contract_digest: h.contractDigest } : {}),
    ...(base ? { base_revision: base } : {}),
    ...(h.pendingCandidateDigest ? { candidate_digest: h.pendingCandidateDigest } : {}),
    ...(h.pendingGenerationRunId ? { generation_run_id: h.pendingGenerationRunId } : {}),
    requirement_ids: Object.keys(h.requirements ?? {}),
  };
}

/** Whether every required route of the approved build has been generated, so this verification is the final one. */
export function isFinalBuild(spec: Spec | null): boolean {
  const routes = Object.values(bindingOf(spec)?.routes ?? {});
  return routes.length > 0 && routes.every((r) => r.required === false || (r.status !== "pending" && r.status !== "failed"));
}

/** Runs server-side codegen/linter/build verification for Frontend and Backend projects before reporting completion. */
export async function collectCodegenIssues(projectId: string, verification?: BuildVerification): Promise<string[]> {
  const targetProject = useProjectsStore.getState().projects.find((p) => p.id === projectId);
  if (!targetProject || (targetProject.kind !== "frontend" && targetProject.kind !== "backend")) return [];
  const res = await runCodegenApi(projectId, verificationBindOf(verification?.spec ?? null));
  if (!res.ok) {
    // An unsupported stack has nothing to verify (not applicable). A missing toolchain or an unreachable verifier means a
    // mandatory check could not run: that is "unverified", reported as a blocker, never as a pass.
    if (res.code === "unsupported_stack") return [];
    if (res.code === "toolchain_not_installed" || res.code === "network_error") {
      return [`[Codegen unavailable] Build verification could not run (${res.code}): ${res.message.slice(0, 300)}`];
    }
    return [`[Codegen error] ${res.message.slice(0, 380)}`];
  }
  if (!res.artifact.ok) {
    const raw = res.artifact.steps.filter((step) => !step.ok).flatMap((step) => codegenStepIssues(step.name, step.output));
    if (raw.length === 0 && res.artifact.message?.trim()) {
      raw.push(`[Codegen error] ${res.artifact.message.trim().slice(0, 350)}`);
    }
    return [...new Set(raw)].slice(0, 10);
  }
  // The final build of an approved plan is only done once Nexus accepts the server's receipt of these checks.
  if (verification?.conversationId && isFinalBuild(verification.spec)) {
    try {
      const outcome = await submitBuildVerification(verification.conversationId, projectId);
      if (outcome.harness) verification.onHarness(outcome.harness as Spec["harness"]);
      if (outcome.terminalState !== "verified_complete") {
        const blockers = outcome.blockers.length > 0 ? outcome.blockers : [`the build is ${outcome.terminalState ?? "not verified"}`];
        return blockers.slice(0, 10).map((b) => `[Verification error] ${b.slice(0, 360)}`);
      }
    } catch (err) {
      return [`[Verification unavailable] The verification receipt could not be delivered: ${(err instanceof Error ? err.message : String(err)).slice(0, 300)}`];
    }
  }
  return [];
}
