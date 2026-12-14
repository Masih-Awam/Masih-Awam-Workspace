import { afterEach, describe, expect, it, vi } from "vitest";
import { IDLE_ROUNDS, runFixLoop, RUNAWAY_ROUNDS } from "@/store/assistant-fix-loop";
import { setUserStopped, type AssistantState } from "@/store/assistant-store-helpers";
import { useProjectsStore } from "@/store/projects-store";

const issue = (n: number) => `[Codegen error] Vitest Unit Tests: tests/frontend.test.ts > S${n} > C: AssertionError: expected 1, got 0`;
const issues = (count: number) => Array.from({ length: count }, (_, i) => issue(i));

/** A store whose assistant answers each fix with the list the script says is left after it. */
function fakeStore(initial: string[], after: (round: number, sent: string[]) => string[], extra: Partial<AssistantState> = {}) {
  const state = { blockedIssues: initial, sending: false, error: null as string | null, project: { id: "p-none" }, ...extra } as unknown as AssistantState;
  const sent: string[][] = [];
  const send = vi.fn((_content: string, _action?: string, batch?: string[]) => {
    sent.push(batch ?? []);
    state.blockedIssues = after(sent.length, batch ?? []);
    return Promise.resolve();
  });
  (state as unknown as { send: typeof send }).send = send;
  const errors: string[] = [];
  const set = (partial: Partial<AssistantState>) => {
    if (typeof partial.error === "string") errors.push(partial.error);
    Object.assign(state, partial);
  };
  return { state, sent, errors, run: () => runFixLoop(() => state, set) };
}

afterEach(() => setUserStopped(false));

describe("runFixLoop keeps what already works", () => {
  const original = { id: "p1", name: "Opname", kind: "frontend", elements: [{ id: "good", name: "Good", kind: "clientAction" }] } as never;

  it("undoes a round that leaves more issues than it found, and saves the project as it was", async () => {
    const saveProject = vi.fn().mockResolvedValue({ ok: true });
    useProjectsStore.setState({ projects: [original], saveProject });
    const store = fakeStore(issues(3), () => {
      // The round "fixes" by replacing the work with something that breaks more.
      useProjectsStore.getState().replaceProject({ ...(original as object), elements: [] } as never);
      return issues(6);
    }, { project: { id: "p1" } as never });
    await store.run();
    expect(useProjectsStore.getState().projects[0]).toBe(original);
    expect(saveProject).toHaveBeenCalledWith("p1");
    expect(store.state.blockedIssues).toEqual(issues(3));
    expect(store.errors.some((e) => e.includes("It was undone; what worked earlier is kept."))).toBe(true);
  });

  it("leaves a round that helped alone", async () => {
    const saveProject = vi.fn().mockResolvedValue({ ok: true });
    useProjectsStore.setState({ projects: [original], saveProject });
    const store = fakeStore(issues(3), () => [], { project: { id: "p1" } as never });
    await store.run();
    expect(saveProject).not.toHaveBeenCalled();
  });
});

/** A round that really changes the project, the way an applied fix does (the same content again is not a change). */
let changes = 0;
const touchProject = () => {
  const project = useProjectsStore.getState().projects[0] as unknown as { elements: unknown[] };
  changes += 1;
  useProjectsStore.getState().replaceProject({ ...project, elements: [...project.elements, { id: `e${changes}` }] } as never);
};

describe("runFixLoop", () => {
  it("keeps going, one piece per round, until nothing is left", async () => {
    const store = fakeStore(issues(3), (round) => issues(3 - round));
    await store.run();
    expect(store.sent).toHaveLength(3);
    expect(store.sent.every((batch) => batch.length > 0)).toBe(true);
    expect(store.state.blockedIssues).toEqual([]);
    expect(store.state.error).toBeNull();
  });

  it("sends the assistant a piece, not everything", async () => {
    const store = fakeStore(issues(30), (round) => issues(30 - round));
    await store.run();
    expect(store.sent[0]!.length).toBeLessThan(30);
  });

  it("does not stop while the project is the assistant's to fix: an issue that will not go gets rounds of its own and waits behind the rest", async () => {
    const original = { id: "p1", name: "Opname", kind: "frontend", elements: [] } as never;
    useProjectsStore.setState({ projects: [original], saveProject: vi.fn().mockResolvedValue({ ok: true }) });
    const stubborn = issue(99);
    const fixable = issue(1);
    let left = [stubborn, fixable];
    const store = fakeStore(
      left,
      (round, batch) => {
        touchProject();
        // The fixable one only goes when it is not sent along with the stubborn one; the run ends after a while.
        if (round >= 9) return (left = []);
        return (left = left.filter((i) => i === stubborn || batch.includes(stubborn) || !batch.includes(i)));
      },
      { project: { id: "p1" } as never },
    );
    await store.run();
    expect(store.state.blockedIssues).toEqual([]);
    expect(store.state.error).toBeNull();
    // The stubborn issue had single-issue rounds, and the fixable one still got its own round while it was waiting behind.
    expect(store.sent.filter((batch) => batch.length === 1 && batch[0] === stubborn).length).toBeGreaterThanOrEqual(2);
    expect(store.sent).toContainEqual([fixable]);
  });

  it("stops only when the assistant itself does nothing, round after round", async () => {
    const store = fakeStore(issues(5), () => issues(5));
    await store.run();
    expect(store.sent).toHaveLength(IDLE_ROUNDS);
    expect(store.state.error).toContain(`changed nothing for ${IDLE_ROUNDS} rounds in a row`);
  });

  it("has a runaway guard far beyond a real run, and says it paused", async () => {
    const original = { id: "p1", name: "Opname", kind: "frontend", elements: [] } as never;
    useProjectsStore.setState({ projects: [original], saveProject: vi.fn().mockResolvedValue({ ok: true }) });
    const store = fakeStore(
      issues(2),
      (round) => {
        touchProject();
        return issues(2).map((_, i) => issue(1000 * round + i));
      },
      { project: { id: "p1" } as never },
    );
    await store.run();
    expect(store.sent).toHaveLength(RUNAWAY_ROUNDS);
    expect(store.state.error).toContain(`Paused after ${RUNAWAY_ROUNDS} rounds`);
  });

  it("does nothing with no issues, while a turn is running, or after the person stopped it", async () => {
    const none = fakeStore([], () => []);
    await none.run();
    const busy = fakeStore(issues(2), () => [], { sending: true });
    await busy.run();
    setUserStopped(true);
    const stopped = fakeStore(issues(2), () => []);
    await stopped.run();
    expect([none.sent.length, busy.sent.length, stopped.sent.length]).toEqual([0, 0, 0]);
  });
});

describe("runFixLoop keeps what already works", () => {
  const original = { id: "p1", name: "Opname", kind: "frontend", elements: [{ id: "good", name: "Good", kind: "clientAction" }] } as never;

  it("undoes a round that leaves more issues than it found, and saves the project as it was", async () => {
    const saveProject = vi.fn().mockResolvedValue({ ok: true });
    useProjectsStore.setState({ projects: [original], saveProject });
    let rounds = 0;
    const store = fakeStore(
      issues(3),
      () => {
        rounds += 1;
        // The first round "fixes" by replacing the work with something that breaks more; the next ends the run.
        if (rounds > 1) return [];
        useProjectsStore.getState().replaceProject({ ...(original as object), elements: [] } as never);
        return issues(6);
      },
      { project: { id: "p1" } as never },
    );
    await store.run();
    expect(store.errors.some((e) => e.includes("It was undone; what worked earlier is kept."))).toBe(true);
    expect(useProjectsStore.getState().projects[0]).toBe(original);
    expect(saveProject).toHaveBeenCalledWith("p1");
  });

  it("saves what a round fixed before the next round begins", async () => {
    const saveProject = vi.fn().mockResolvedValue({ ok: true });
    useProjectsStore.setState({ projects: [original], saveProject });
    const store = fakeStore(issues(4), (round) => issues(4 - round), { project: { id: "p1" } as never });
    await store.run();
    expect(saveProject).toHaveBeenCalledTimes(3);
  });

  it("stops, and says so, when what a round fixed cannot be saved", async () => {
    useProjectsStore.setState({ projects: [original], saveProject: vi.fn().mockResolvedValue({ ok: false, message: "disk full" }) });
    const store = fakeStore(issues(4), (round) => issues(4 - round), { project: { id: "p1" } as never });
    await store.run();
    expect(store.sent).toHaveLength(1);
    expect(store.state.error).toContain("could not be saved (disk full)");
  });
});
