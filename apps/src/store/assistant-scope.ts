import type { ScreenElement, TestSuiteElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import type { Spec } from "@/domain/assistant";
import { serverRevisionOf, type CandidateScope } from "./assistant-candidate";

/**
 * Reconciles the saved project against the approved contract's required scope. A project that merely passes its own
 * coverage (e.g. a Home-only baseline) never satisfies a larger approved plan.
 */

const normRoute = (raw: string): string => {
  const n = raw.trim().toLowerCase();
  return n === "/" ? "/" : (n.startsWith("/") ? n : `/${n}`).replace(/\/+$/, "");
};

/** Extracts required normalized routes from an approved spec contract. */
export function approvedRoutesOf(spec: Spec | null): string[] {
  return (spec?.harness?.contract?.routes ?? [])
    .filter((r) => r.required !== false && typeof r.route === "string" && r.route.trim().length > 0)
    .map((r) => normRoute(r.route));
}

/** Names of the actions the approved contract requires on its required routes (deduplicated, in contract order), optionally only for some routes. */
export function approvedActionsOf(spec: Spec | null, onlyRoutes?: readonly string[]): string[] {
  const only = onlyRoutes ? new Set(onlyRoutes.map(normRoute)) : null;
  const names = (spec?.harness?.contract?.routes ?? [])
    .filter((r) => r.required !== false && (!only || only.has(normRoute(r.route))))
    .flatMap((r) => r.requiredActions ?? [])
    .map((n) => n.trim())
    .filter(Boolean);
  return [...new Set(names)];
}

/**
 * True when the plan is approved, its contract is current, and the build has not been verified complete: the owner may
 * explicitly resume it (no re-approval, no new plan). A stale contract or an unapproved plan never qualifies.
 */
export function canResumeBuild(spec: Spec | null): boolean {
  const h = spec?.harness;
  if (!spec || spec.phase !== "done" || !h || !h.contract || h.contractStale) return false;
  return (h.contract.approvalRevision ?? 0) >= 1 && h.terminalState !== "verified_complete";
}

export function approvedRouteScopeIssues(project: Project, approvedRoutes: string[]): string[] {
  if (project.kind !== "frontend" || approvedRoutes.length === 0) return [];
  const saved = new Set(project.elements.filter((e): e is ScreenElement => e.kind === "screen").map((e) => normRoute(e.route ?? "")));
  const missing = approvedRoutes.filter((r) => !saved.has(r));
  return missing.length > 0
    ? [`[Coverage error] Approved plan requires ${approvedRoutes.length} route(s), but saved project is missing ${missing.length} route(s): ${missing.join(", ")}.`]
    : [];
}

/** Every required action must exist in the saved project and be exercised by a logic test suite. */
export function approvedActionScopeIssues(project: Project, approvedActions: string[], suites: TestSuiteElement[]): string[] {
  if (project.kind !== "frontend" || approvedActions.length === 0) return [];
  const issues: string[] = [];
  const actions = project.elements.filter((e) => e.kind === "clientAction" || e.kind === "serverAction");
  const absent = approvedActions.filter((n) => !actions.some((a) => a.name === n));
  if (absent.length > 0) {
    issues.push(`[Coverage error] Approved plan requires ${approvedActions.length} action(s), but saved project is missing ${absent.length}: ${absent.join(", ")}.`);
  }
  const untested = approvedActions.filter((n) => {
    const a = actions.find((x) => x.name === n);
    return a !== undefined && !suites.some((s) => s.layer === "logic" && s.targetId === a.id);
  });
  if (untested.length > 0) issues.push(`[Coverage error] Required action(s) have no logic test suite: ${untested.join(", ")}.`);
  return issues;
}

/** The server revision of the project when the operation began: what every candidate of that operation was generated against. */
const generationBase = new Map<string, string>();

/** Captures the base revision BEFORE generation starts. When it cannot be read nothing is assumed: staging will refuse. */
export async function captureGenerationBase(projectId: string): Promise<void> {
  const r = await serverRevisionOf(projectId);
  if ("revision" in r) generationBase.set(projectId, r.revision);
  else generationBase.delete(projectId);
}

/** The identity of the approved work a candidate belongs to: a candidate is only merged into the same conversation, approval and contract. */
export function candidateScopeOf(spec: Spec | null, conversationId: string | null, projectId?: string): CandidateScope {
  const h = spec?.harness;
  const base = projectId ? generationBase.get(projectId) : undefined;
  return {
    conversationId,
    ...(base ? { baseRevision: base } : {}),
    ...(h?.contract?.approvalRevision ? { approvalRevision: h.contract.approvalRevision } : {}),
    ...(h?.contractDigest ? { contractDigest: h.contractDigest } : {}),
    ...(h?.catalogVersion ? { catalogVersion: h.catalogVersion } : {}),
  };
}
