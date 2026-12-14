import * as documentsApi from "@/adapters/documents-api";
import { buildRequestFor, isBuildable, MAX_REPAIRS, parsePlanFile, type PlanBuildState } from "@/domain/plan-build";
import type { AssistantState } from "./assistant-store-helpers";
import { collectCodegenIssues } from "./assistant-codegen-gate";
import { userStopped } from "./assistant-store-helpers";
import { useProjectsStore } from "./projects-store";

/** The checker's own browser died before it opened a page: nothing is wrong with the screen, so the model is not asked. */
export const CHECKER_BROWSER_DIED = /Playwright Browser Check[\s\S]*Target page, context or browser has been closed/;
/** How many times the project is checked again when only the checker's browser died. */
const RECHECKS = 2;

type Set = (partial: Partial<AssistantState>) => void;
type Get = () => AssistantState;

/**
 * Builds the screens of an approved plan one after another. Each screen is one request to the assistant, applied to the
 * project and checked by the same gates as any build before the next is asked for. A screen the checks reject is sent back
 * with the problems for at most {@link MAX_REPAIRS} repairs; then the build stops, and the problems stay in the chat for
 * the person (the Fix buttons work on them as always). Nothing is built twice: a screen that passed is never asked for again.
 */
export async function runPlanBuild(get: Get, set: Set, documentId: string): Promise<void> {
  if (get().sending || get().planBuild?.status === "building") return;
  if (!get().project) {
    set({ error: "Select the project to build in first." });
    return;
  }
  let plan;
  try {
    plan = parsePlanFile((await documentsApi.getDocument(documentId)).data);
  } catch {
    set({ error: "The plan could not be read from your library." });
    return;
  }
  if (!plan) {
    set({ error: "That plan cannot be built: its file is not one this version understands. Ask for the plan again." });
    return;
  }
  if (!isBuildable(plan)) {
    set({ error: "Only a plan for a Frontend project can be built here for now." });
    return;
  }

  const names = plan.plan.screens.map((s) => s.name);
  // A build that stopped goes on after the screens it built, with the problems it stopped on; it never builds one twice.
  const earlier = get().planBuild;
  const resuming = earlier && earlier.documentId === documentId && (earlier.status === "failed" || earlier.status === "stopped") ? earlier : null;
  const built: string[] = resuming ? resuming.built.slice(0, names.length) : [];
  let carried: string[] = resuming ? get().blockedIssues : [];
  // A build that goes on with the screen it stopped on keeps the base of that screen's first try.
  let keepBase = Boolean(resuming && get().screenBase);
  const show = (patch: Partial<PlanBuildState>) =>
    set({ planBuild: { status: "building", documentId, total: names.length, built: [...built], current: null, repair: 0, reason: null, ...patch } });

  for (let index = built.length; index < names.length; index += 1) {
    let issues: string[] = carried;
    carried = [];
    for (let repair = 0; ; repair += 1) {
      if (userStopped) {
        show({ status: "stopped", current: names[index]! });
        return;
      }
      show({ current: names[index]!, repair });
      // Each try of a screen starts from the project as it was before the screen's first try: what a failed try left behind
      // (a variable that was refused, a screen under another name) is taken back, so a repair is never held up by it.
      const projects = useProjectsStore.getState();
      if (repair === 0 && !keepBase) {
        const current = projects.projects.find((p) => p.id === get().project?.id);
        set({ screenBase: current ? structuredClone(current) : null });
      } else {
        const base = get().screenBase;
        if (base) {
          projects.replaceProject(structuredClone(base));
          const saved = await projects.saveProject(base.id);
          if (!saved.ok) {
            show({ status: "failed", current: names[index]!, repair, reason: saved.message.slice(0, 300) });
            return;
          }
        }
      }
      keepBase = false;
      set({ error: null, blockedIssues: [] });
      await get().send("", undefined, undefined, undefined, buildRequestFor(plan, index, built, issues));
      if (userStopped) {
        show({ status: "stopped", current: names[index]! });
        return;
      }
      let { error, blockedIssues } = get();
      // Only the checker's browser died: check the project again, with no model and no repair spent.
      for (let again = 0; again < RECHECKS && blockedIssues.length > 0 && blockedIssues.every((i) => CHECKER_BROWSER_DIED.test(i)); again += 1) {
        const rechecked = await collectCodegenIssues(get().project?.id ?? "");
        set({ blockedIssues: rechecked, error: rechecked.length > 0 ? get().error : null });
        ({ error, blockedIssues } = get());
      }
      if (!error && blockedIssues.length === 0) break;
      if (repair >= MAX_REPAIRS) {
        show({ status: "failed", current: names[index]!, repair, reason: (blockedIssues[0] ?? error ?? "").slice(0, 300) || null });
        return;
      }
      issues = blockedIssues.length > 0 ? blockedIssues : [error ?? "The screen was not built."];
    }
    built.push(names[index]!);
  }
  set({ screenBase: null });
  show({ status: "done" });
}
