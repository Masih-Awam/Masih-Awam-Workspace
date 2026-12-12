import { beforeEach, describe, expect, it, vi } from "vitest";
import type { BuildRequest } from "@/domain/plan-build";

const getDocument = vi.fn();
vi.mock("@/adapters/documents-api", () => ({ getDocument: (id: string) => getDocument(id) }));
const flags = vi.hoisted(() => ({ userStopped: false }));
vi.mock("./assistant-store-helpers", () => ({
  get userStopped() {
    return flags.userStopped;
  },
}));

const projects = vi.hoisted(() => ({
  list: [] as { id: string; marker: string }[],
  replaced: [] as { id: string; marker: string }[],
  saveOk: true,
}));
vi.mock("./projects-store", () => ({
  useProjectsStore: {
    getState: () => ({
      projects: projects.list,
      replaceProject: (p: { id: string; marker: string }) => {
        projects.replaced.push(p);
        projects.list = [p];
      },
      saveProject: () => Promise.resolve(projects.saveOk ? { ok: true } : { ok: false, message: "could not save" }),
    }),
  },
}));

const gate = vi.hoisted(() => ({ recheck: [] as string[][] }));
vi.mock("./assistant-codegen-gate", () => ({ collectCodegenIssues: () => Promise.resolve(gate.recheck.shift() ?? []) }));

import { runPlanBuild } from "./assistant-plan-build";

const planData = (kind = "frontend", names = ["Home", "Menu", "Order"]) =>
  JSON.stringify({ version: 1, kind, language: "en", request: "A cafe", plan: { shared: [], screens: names.map((n, i) => ({ id: `s${i}`, name: n })) } });

interface Harness {
  state: Record<string, unknown>;
  sent: BuildRequest[];
  get: () => never;
  set: (patch: Record<string, unknown>) => void;
}

/** A store that answers each build request from a script: ok, or the problems the checks found. */
function harness(script: (request: BuildRequest, call: number) => { issues?: string[]; error?: string; stop?: boolean }): Harness {
  const h: Harness = {
    state: { sending: false, project: { id: "p1", name: "Cafe" }, planBuild: null, error: null, blockedIssues: [] },
    sent: [],
    get: () => h.state as never,
    set: (patch) => {
      h.state = { ...h.state, ...patch };
    },
  };
  h.state.send = (_c: string, _a: unknown, _v: unknown, _at: unknown, build: BuildRequest) => {
    h.sent.push(build);
    const r = script(build, h.sent.length);
    if (r.stop) flags.userStopped = true;
    h.state = { ...h.state, error: r.error ?? null, blockedIssues: r.issues ?? [] };
    return Promise.resolve();
  };
  return h;
}

beforeEach(() => {
  flags.userStopped = false;
  getDocument.mockReset();
  projects.list = [{ id: "p1", marker: "base" }];
  projects.replaced = [];
  projects.saveOk = true;
  gate.recheck = [];
  getDocument.mockResolvedValue({ data: planData() });
});

describe("building an approved plan", () => {
  it("builds every screen in order, handing each the names built before it", async () => {
    const h = harness(() => ({}));
    await runPlanBuild(h.get, h.set, "doc1");
    expect(h.sent.map((r) => r.screen)).toEqual([0, 1, 2]);
    expect(h.sent.map((r) => r.built ?? [])).toEqual([[], ["Home"], ["Home", "Menu"]]);
    expect(h.state.planBuild).toMatchObject({ status: "done", total: 3, built: ["Home", "Menu", "Order"] });
  });

  it("sends a rejected screen back with the problems it had, then goes on when it passes", async () => {
    const h = harness((_r, call) => (call === 2 ? { issues: ["[error] Route /menu is taken"] } : {}));
    await runPlanBuild(h.get, h.set, "doc1");
    expect(h.sent.map((r) => [r.screen, r.issues])).toEqual([[0, undefined], [1, undefined], [1, ["[error] Route /menu is taken"]], [2, undefined]]);
    expect((h.state.planBuild as { status: string }).status).toBe("done");
  });

  it("stops at the third failure of a screen with the reason, and never asks for the next one", async () => {
    const h = harness((r) => (r.screen === 1 ? { issues: ["[error] still broken"] } : {}));
    await runPlanBuild(h.get, h.set, "doc1");
    expect(h.sent.map((r) => r.screen)).toEqual([0, 1, 1, 1]);
    expect(h.state.planBuild).toMatchObject({ status: "failed", current: "Menu", built: ["Home"], reason: "[error] still broken" });
    expect(h.state.blockedIssues).toEqual(["[error] still broken"]);
  });

  it("repairs a screen the assistant could not write (an error with no problems) the same way", async () => {
    const h = harness((_r, call) => (call === 1 ? { error: "Screen 1 could not be built" } : {}));
    await runPlanBuild(h.get, h.set, "doc1");
    expect(h.sent[1]!.issues).toEqual(["Screen 1 could not be built"]);
    expect((h.state.planBuild as { status: string }).status).toBe("done");
  });

  it("stops when the person stops, and goes on from where it was without building a screen twice", async () => {
    const h = harness((r) => (r.screen === 1 ? { stop: true, issues: ["[error] cut off"] } : {}));
    await runPlanBuild(h.get, h.set, "doc1");
    expect(h.state.planBuild).toMatchObject({ status: "stopped", built: ["Home"], current: "Menu" });
    expect(h.sent.map((r) => r.screen)).toEqual([0, 1]);

    flags.userStopped = false;
    h.sent.length = 0;
    h.state.send = (_c: string, _a: unknown, _v: unknown, _at: unknown, build: BuildRequest) => {
      h.sent.push(build);
      h.state = { ...h.state, error: null, blockedIssues: [] };
      return Promise.resolve();
    };
    await runPlanBuild(h.get, h.set, "doc1");
    expect(h.sent.map((r) => [r.screen, r.built, r.issues])).toEqual([[1, ["Home"], ["[error] cut off"]], [2, ["Home", "Menu"], undefined]]);
    expect((h.state.planBuild as { status: string }).status).toBe("done");
  });

  it("does nothing while a message is being sent or a build is running, and without a project", async () => {
    const busy = harness(() => ({}));
    busy.state.sending = true;
    await runPlanBuild(busy.get, busy.set, "doc1");
    const running = harness(() => ({}));
    running.state.planBuild = { status: "building" };
    await runPlanBuild(running.get, running.set, "doc1");
    const none = harness(() => ({}));
    none.state.project = null;
    await runPlanBuild(none.get, none.set, "doc1");
    expect([busy.sent.length, running.sent.length, none.sent.length]).toEqual([0, 0, 0]);
    expect(none.state.error).toContain("Select the project");
  });

  it("tells when the plan cannot be read, is not a plan, or is not for a Frontend project", async () => {
    for (const [data, message] of [[undefined, "cannot be built"], ["{}", "cannot be built"], [planData("fullstack"), "Only a plan for a Frontend project"]] as const) {
      getDocument.mockResolvedValueOnce({ data });
      const h = harness(() => ({}));
      await runPlanBuild(h.get, h.set, "doc1");
      expect(h.sent).toHaveLength(0);
      expect(String(h.state.error)).toContain(message);
    }
    getDocument.mockRejectedValueOnce(new Error("gone"));
    const h = harness(() => ({}));
    await runPlanBuild(h.get, h.set, "doc1");
    expect(String(h.state.error)).toContain("could not be read from your library");
  });
});

describe("what a failed try leaves behind", () => {
  it("is taken back before each repair: the project returns to what it was before the screen's first try", async () => {
    const seen: string[] = [];
    const h = harness((_r, call) => (call === 2 ? { issues: ["[error] x"] } : {}));
    const original = h.state.send as (...a: unknown[]) => Promise<void>;
    h.state.send = (...a: unknown[]) => {
      seen.push(projects.list[0]!.marker);
      // Every try changes the project, as an applied model does.
      projects.list = [{ id: "p1", marker: `after-call-${seen.length}` }];
      return original(...a);
    };
    await runPlanBuild(h.get, h.set, "doc1");
    // Screens: 1 (call 1), 2 (call 2 fails; call 3 is its repair), 3 (call 4).
    expect(seen).toEqual(["base", "after-call-1", "after-call-1", "after-call-3"]);
    expect(projects.replaced.map((p) => p.marker)).toEqual(["after-call-1"]);
    expect(h.state.screenBase).toBeNull();
  });

  it("stops with the reason when the project cannot be put back", async () => {
    projects.saveOk = false;
    const h = harness((r) => (r.screen === 0 ? { issues: ["[error] x"] } : {}));
    await runPlanBuild(h.get, h.set, "doc1");
    expect(h.sent).toHaveLength(1);
    expect(h.state.planBuild).toMatchObject({ status: "failed", reason: "could not save" });
  });
});

const FLAKE = "[Codegen error] Playwright Browser Check: node:internal/modules/run_main:111\n    triggerUncaughtException(\n\nbrowser.newContext: Target page, context or browser has been closed\n  log: []";

describe("a checker whose own browser died", () => {
  it("is checked again without the model, and the screen counts as built when it then passes", async () => {
    gate.recheck = [[]];
    const h = harness((_r, call) => (call === 2 ? { issues: [FLAKE] } : {}));
    await runPlanBuild(h.get, h.set, "doc1");
    expect(h.sent.map((r) => r.screen)).toEqual([0, 1, 2]);
    expect(h.sent.every((r) => !r.issues)).toBe(true);
    expect((h.state.planBuild as { status: string }).status).toBe("done");
  });

  it("goes on to repair with what the second check finds, when that is a real problem", async () => {
    gate.recheck = [["[error] Route /menu is taken"]];
    const h = harness((_r, call) => (call === 2 ? { issues: [FLAKE] } : {}));
    await runPlanBuild(h.get, h.set, "doc1");
    expect(h.sent.map((r) => [r.screen, r.issues])).toEqual([[0, undefined], [1, undefined], [1, ["[error] Route /menu is taken"]], [2, undefined]]);
  });

  it("is repaired as any other failure when the browser keeps dying (the recheck is bounded)", async () => {
    gate.recheck = [[FLAKE], [FLAKE]];
    const h = harness((_r, call) => (call === 2 ? { issues: [FLAKE] } : {}));
    await runPlanBuild(h.get, h.set, "doc1");
    expect(h.sent.map((r) => r.screen)).toEqual([0, 1, 1, 2]);
    expect(h.sent[2]!.issues).toEqual([FLAKE]);
  });

  it("is not asked about a problem that mixes in a real one", async () => {
    gate.recheck = [[]];
    const h = harness((_r, call) => (call === 1 ? { issues: [FLAKE, "[error] real"] } : {}));
    await runPlanBuild(h.get, h.set, "doc1");
    expect(h.sent[1]!.issues).toEqual([FLAKE, "[error] real"]);
    expect(gate.recheck).toEqual([[]]);
  });
});
