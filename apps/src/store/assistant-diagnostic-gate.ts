import type { AssistantAction } from "@/domain/assistant";
import { nextFixBatch } from "@/domain/diagnostic-batches";
import type { BuildVerification } from "./assistant-codegen-gate";
import { buildVerificationOf, collectCodegenIssues, collectProjectIssues, collectTestStructureIssues, type AssistantState } from "./assistant-store-helpers";
import { useProjectsStore } from "./projects-store";

type Set = (partial: Partial<AssistantState>) => void;
type Get = () => AssistantState;

/** What to send next: an explicit fix carrying the diagnostics, or the person's own message once the checks found nothing. */
export type DiagnosticsFollowUp =
  | { action: AssistantAction; validationIssues: string[] }
  | { content: string; diagnosticsChecked: true };

/**
 * Everything wrong with a project in one pass: the model's own checks and what its tests need, then the project's own Node run
 * (lint, typecheck, its unit tests and their coverage). Its build receipt only goes to Nexus when nothing else is wrong.
 */
export async function collectAllDiagnostics(projectId: string, verification?: BuildVerification): Promise<string[]> {
  const modelIssues = [...collectProjectIssues(projectId), ...collectTestStructureIssues(projectId)];
  const buildIssues = await collectCodegenIssues(projectId, modelIssues.length === 0 ? verification : undefined);
  return [...new Set([...modelIssues, ...buildIssues])];
}

/**
 * Nexus will not fix errors it was not shown, and only this side can run the project's checks. So when it asks for them, they run
 * here and the request goes again: as an explicit fix with what was found, or as typed (and marked checked) when nothing was.
 * A check that cannot run falls back to the message as typed, which is what happened before Nexus asked.
 */
export async function diagnosticsFollowUp(text: string, get: Get, set: Set): Promise<DiagnosticsFollowUp> {
  const projectId = get().project?.id;
  const asTyped: DiagnosticsFollowUp = { content: text, diagnosticsChecked: true };
  if (!projectId) return asTyped;
  set({ activity: "Running diagnostics (checks, tests, build)..." });
  try {
    const issues = await collectAllDiagnostics(projectId, buildVerificationOf(get, set));
    // Everything wrong was found; the assistant gets the first small piece of it, and the rest after the project is checked again.
    const project = useProjectsStore.getState().projects.find((p) => p.id === projectId);
    return issues.length > 0 ? { action: "fix_validation", validationIssues: nextFixBatch(issues, project) } : asTyped;
  } catch {
    return asTyped;
  }
}
