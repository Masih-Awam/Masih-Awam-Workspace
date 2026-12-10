import { issueWithContext } from "@/domain/diagnostic-context";
import { issueKey as keyOf } from "@/domain/diagnostic-issues";
import { nextFixBatch } from "@/domain/diagnostic-batches";
import type { Project } from "@/domain/project";
import type { AssistantState } from "./assistant-store-helpers";
import { userStopped } from "./assistant-store-helpers";
import { useProjectsStore } from "./projects-store";

type Set = (partial: Partial<AssistantState>) => void;
type Get = () => AssistantState;

/** Times an issue is sent along with others before it gets rounds of its own, with the context that explains it. */
export const FOCUS_AFTER = 2;
/** Times an issue is sent before it waits behind the others, so one that will not go cannot hold up the rest. */
export const PARK_AFTER = 4;
/** Rounds in a row where the assistant changes nothing and fixes nothing: it is not working, so the run stops. */
export const IDLE_ROUNDS = 3;
/** A runaway guard far beyond any real run, so a loop that cannot end does not spend without limit. */
export const RUNAWAY_ROUNDS = 100;

/** Puts the project back as it was before a round that made things worse, saves it, and brings the earlier issues back. */
async function undoRound(before: Project, issues: string[], now: number, set: Set): Promise<void> {
  const projects = useProjectsStore.getState();
  projects.replaceProject(before);
  const saved = await projects.saveProject(before.id);
  const why = `The last round left ${now} issue(s), more than the ${issues.length} before it.`;
  set({ blockedIssues: issues, error: saved.ok ? `${why} It was undone; what worked earlier is kept.` : `${why} Undoing it failed: ${saved.message}` });
}

/**
 * Works through everything that blocked the build, one small piece at a time, until the project is green. Each round the
 * assistant gets the next piece, the whole project is checked again, and the next piece comes from that new list; what a round
 * fixed is saved before the next begins, and a round that left more issues than it found is undone.
 *
 * Whatever is wrong inside the project is the assistant's to fix, so there is no limit on how many tries that takes. An issue that
 * survives rounds with others gets rounds of its own with the context that explains it, and after a few waits behind the rest.
 * The run stops only when the project is clean, when the person stops it, or when the assistant itself cannot work: Nexus or the
 * model fails, or it changes nothing in the project for several rounds in a row.
 * It only runs because the person asked (Fix all, or a typed "fix all error"): a single fix stays a single call.
 */
export async function runFixLoop(get: Get, set: Set): Promise<void> {
  const sent = new Map<string, number>();
  const parked = new Set<string>();
  let idle = 0;
  for (let round = 0; round < RUNAWAY_ROUNDS; round += 1) {
    const { blockedIssues: issues, sending } = get();
    if (sending || issues.length === 0 || userStopped) return;
    let open = issues.filter((issue) => !parked.has(keyOf(issue)));
    if (open.length === 0) {
      // Only the ones that would not go are left: they come back, one at a time, with their context.
      for (const key of parked) sent.set(key, FOCUS_AFTER);
      parked.clear();
      open = issues;
    }
    const project = useProjectsStore.getState().projects.find((p) => p.id === get().project?.id);
    let batch = nextFixBatch(open, project);
    const stubborn = batch.find((issue) => (sent.get(keyOf(issue)) ?? 0) >= FOCUS_AFTER);
    if (stubborn) batch = [issueWithContext(stubborn, project)];
    for (const issue of batch) sent.set(keyOf(issue), (sent.get(keyOf(issue)) ?? 0) + 1);
    if (stubborn && (sent.get(keyOf(stubborn)) ?? 0) >= PARK_AFTER) parked.add(keyOf(stubborn));

    const before = JSON.stringify(project?.elements);
    set({ blockedIssues: [] });
    await get().send("", "fix_validation", batch);

    const after = get().blockedIssues;
    // Nothing left to fix, or the assistant could not be reached (its error is already shown): either way the run is over.
    if (after.length === 0) return;
    const now = useProjectsStore.getState().projects.find((p) => p.id === project?.id);
    if (project && after.length > issues.length) {
      await undoRound(project, issues, after.length, set);
      idle = 0;
    } else if (after.length < issues.length || JSON.stringify(now?.elements) !== before) {
      const saved = project ? await useProjectsStore.getState().saveProject(project.id) : { ok: true as const };
      if (!saved.ok) {
        set({ error: `Stopped: what the last round fixed could not be saved (${saved.message}).` });
        return;
      }
      idle = 0;
    } else {
      idle += 1;
      if (idle >= IDLE_ROUNDS) {
        set({ error: `Stopped: the assistant changed nothing for ${IDLE_ROUNDS} rounds in a row, so ${after.length} issue(s) remain. Check that the assistant is working, then run Fix all again.` });
        return;
      }
    }
  }
  const left = get().blockedIssues.length;
  if (left > 0 && !userStopped) set({ error: `Paused after ${RUNAWAY_ROUNDS} rounds with ${left} issue(s) left. Run Fix all again to continue.` });
}
