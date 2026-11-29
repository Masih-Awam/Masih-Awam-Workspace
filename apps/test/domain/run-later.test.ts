import { describe, expect, it } from "vitest";
import { buildElement, createProject } from "../../src/domain/factories";
import { addNode, connect, patchNode } from "../../src/domain/flow";
import { LATER_DEFAULTS, describeLater, formatSeconds, laterProblems, laterWaitSeconds, nextAttempt, readLater } from "../../src/domain/later";
import type { RepositoryActionElement, ServerActionElement } from "../../src/domain/model";
import { runFlow, type RunLine } from "../../src/domain/run";
import { scopeFor } from "../../src/domain/expression-catalog";
import { validateProject } from "../../src/domain/validate";

const props = (change: Record<string, string> = {}) => ({ ...LATER_DEFAULTS, ...change });

/** A poll: while Attempt is under `until`, it schedules itself again; then it ends. */
function poll(condition: string, later: Record<string, string> = {}) {
  let action = buildElement("serverAction", "Poll") as ServerActionElement;
  const start = action.nodes.find((node) => node.type === "start")!;
  const end = action.nodes.find((node) => node.type === "end")!;
  action = { ...action, edges: [] };
  const added = (type: "if" | "runLater", change: Parameters<typeof patchNode>[2]) => {
    action = addNode(action, type, 200, 100);
    const id = action.nodes[action.nodes.length - 1].id;
    action = patchNode(action, id, change);
    return id;
  };
  const check = added("if", { props: { condition } });
  const again = added("runLater", { props: { actionId: action.id, ...props(later) } });
  for (const [from, port, to] of [[start.id, "out", check], [check, "true", again], [check, "false", end.id], [again, "scheduled", end.id], [again, "exhausted", end.id]] as const) {
    action = connect(action, from, port, to);
  }
  return { action, again };
}

async function run(action: ServerActionElement) {
  const project = createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
  project.elements = [action];
  const lines: RunLine[] = [];
  const ok = await runFlow(project, action, { onLine: (line) => lines.push(line) });
  return { ok, lines, texts: lines.map((line) => line.text), project };
}

describe("the waits of Run Later", () => {
  it("doubles an exponential wait up to the longest, and keeps a fixed one", () => {
    const exponential = readLater(props());
    expect([1, 2, 3, 4, 5, 6, 7].map((attempt) => laterWaitSeconds(exponential, attempt))).toEqual([30, 60, 120, 240, 300, 300, 300]);
    const fixed = readLater(props({ backoff: "fixed", wait: "1", waitUnit: "minutes" }));
    expect([1, 2, 5].map((attempt) => laterWaitSeconds(fixed, attempt))).toEqual([60, 60, 60]);
  });
  it("counts attempts: 0 for a run nobody scheduled, up by one each time the same action schedules itself", () => {
    expect(nextAttempt(0, true)).toBe(1);
    expect(nextAttempt(3, true)).toBe(4);
    expect(nextAttempt(3, false)).toBe(1);
  });
  it("writes a time and a plan in words", () => {
    expect([45, 90, 3600, 3661, 7200].map(formatSeconds)).toEqual(["45s", "1m 30s", "1h", "1h 1m 1s", "2h"]);
    expect(describeLater(props())).toBe("Waits 30s, then 1m, then 2m, then 4m, then 5m, then 5m, and so on. Allows up to 10 attempts. A little random jitter is added to each wait.");
    expect(describeLater(props({ attempts: "1", backoff: "fixed" }))).toContain("Allows up to 1 attempt.");
    expect(describeLater(props({ wait: "1" }))).toBe("");
  });
  it("keeps the wait, the longest wait and the attempts within bounds", () => {
    expect(laterProblems(props())).toEqual([]);
    expect(laterProblems(props({ wait: "5" }))[0]).toMatch(/^The first wait: Wait at least 10 seconds/);
    expect(laterProblems(props({ maxWait: "10", maxWaitUnit: "seconds" }))).toEqual(["The longest wait cannot be shorter than the first wait."]);
    expect(laterProblems(props({ wait: "2", waitUnit: "minutes", maxWait: "1", maxWaitUnit: "minutes" }))).toEqual(["The longest wait cannot be shorter than the first wait."]);
    // A fixed wait never grows, so there is no longest wait to check.
    expect(laterProblems(props({ backoff: "fixed", maxWait: "0" }))).toEqual([]);
    expect(laterProblems(props({ attempts: "0" }))[0]).toMatch(/from 1 to 100/);
    expect(laterProblems(props({ attempts: "101" }))[0]).toMatch(/from 1 to 100/);
    expect(laterProblems(props({ attempts: "2.5" }))[0]).toMatch(/whole number/);
  });
});

describe("the Run Later node", () => {
  it("runs the action again after each wait, with the attempt counting up, until it is done", async () => {
    const { action } = poll("Attempt < 3");
    const result = await run(action);
    expect(result.ok).toBe(true);
    expect(result.texts.filter((text) => /^(Scheduled [A-Z]|After)/.test(text))).toEqual([
      "Scheduled Poll in 30s (attempt 1 of 10)",
      "After 30s: running Poll (attempt 1 of 10)",
      "Scheduled Poll in 1m (attempt 2 of 10)",
      "After 1m 30s: running Poll (attempt 2 of 10)",
      "Scheduled Poll in 2m (attempt 3 of 10)",
      "After 3m 30s: running Poll (attempt 3 of 10)",
    ]);
    expect(result.texts).toContain("Scheduled runs, with the waits skipped:");
  });
  it("takes Out of attempts when the attempts run out", async () => {
    const { action } = poll("True", { attempts: "2", backoff: "fixed" });
    const result = await run(action);
    expect(result.texts.filter((text) => /^(Scheduled [A-Z]|After)/.test(text))).toHaveLength(4);
    expect(result.texts).toContain("RunLater1 is out of attempts: Poll was tried 2 times");
    expect(result.lines.some((line) => line.level === "error")).toBe(false);
  });
  it("stops a poll that never ends instead of running forever", async () => {
    const { action } = poll("True", { attempts: "100", backoff: "fixed" });
    const result = await run(action);
    expect(result.texts.some((text) => text.startsWith("Stopped after 200 scheduled runs"))).toBe(false);
    expect(result.texts.filter((text) => text.startsWith("After "))).toHaveLength(100);
  });
  it("offers Attempt in the expression editor of a Server Action only", () => {
    const { action } = poll("Attempt < 3");
    const project = createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
    project.elements = [action];
    expect(scopeFor(project, action).find((group) => group.title === "Scheduled run")?.items.map((item) => item.insert)).toEqual(["Attempt"]);
    const repository = buildElement("repositoryAction", "Data") as RepositoryActionElement;
    expect(scopeFor(project, repository).some((group) => group.title === "Scheduled run")).toBe(false);
  });
  it("is flagged when it has no action or a setting out of bounds, and does not belong in a Repository Action", () => {
    const { action, again } = poll("Attempt < 3");
    const project = createProject({ name: "P", description: "", kind: "backend", stackId: "go", colorId: "amber" });
    const messages = (changed: ServerActionElement | RepositoryActionElement) => validateProject({ ...project, elements: [changed] }).map((issue) => issue.message).join("\n");
    expect(validateProject({ ...project, elements: [action] }).filter((issue) => issue.severity === "error")).toEqual([]);
    expect(messages(patchNode(action, again, { props: { actionId: "" } }))).toMatch(/needs a Server Action to run later/);
    expect(messages(patchNode(action, again, { props: { wait: "3" } }))).toMatch(/The first wait: Wait at least 10 seconds/);
    const repository = buildElement("repositoryAction", "Data") as RepositoryActionElement;
    const misplaced = { ...repository, nodes: [...repository.nodes, { ...action.nodes.find((node) => node.id === again)!, id: "later" }], edges: [...repository.edges, { id: "to-later", from: repository.nodes[0].id, port: "out", to: "later" }] };
    expect(messages(misplaced)).toContain("Scheduling follow-up work is business logic. Run Later belongs in a Server Action.");
  });
});
