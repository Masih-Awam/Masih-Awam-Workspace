import { describe, expect, it } from "vitest";
import { buildProgressLine, buildRequestFor, isBuildable, MAX_ISSUES_SENT, parsePlanFile, type PlanBuildState } from "@/domain/plan-build";

const file = (over: Record<string, unknown> = {}) =>
  JSON.stringify({ version: 1, kind: "frontend", language: "en", request: "A cafe", plan: { shared: [], screens: [{ id: "s1", name: "Home" }, { id: "s2", name: "Menu" }] }, ...over });

describe("reading a plan", () => {
  it("accepts the plan the assistant delivered and keeps all of it", () => {
    const plan = parsePlanFile(file({ design: { presetId: "editorial-warm" } }));
    expect(plan?.plan.screens.map((s) => s.name)).toEqual(["Home", "Menu"]);
    expect(plan?.design).toEqual({ presetId: "editorial-warm" });
  });

  it("refuses what is not a plan it can build from", () => {
    for (const bad of [undefined, "", "not json", "[]", file({ version: 2 }), file({ language: "fr" }), file({ plan: { shared: [], screens: [] } }), file({ plan: { shared: [] } }), file({ plan: { shared: [], screens: [{ id: "s1" }] } }), file({ plan: { shared: [], screens: [{ id: "s1", name: " " }] } })]) {
      expect(parsePlanFile(bad)).toBeNull();
    }
    const many = Array.from({ length: 15 }, (_, i) => ({ id: `s${i}`, name: `S${i}` }));
    expect(parsePlanFile(file({ plan: { shared: [], screens: many } }))).toBeNull();
  });

  it("builds only a plan for a Frontend project", () => {
    expect(isBuildable(parsePlanFile(file())!)).toBe(true);
    expect(isBuildable(parsePlanFile(file({ kind: "fullstack" }))!)).toBe(false);
  });
});

describe("the request for one screen", () => {
  const plan = parsePlanFile(file())!;
  it("leaves out what is empty", () => {
    expect(buildRequestFor(plan, 0, [], [])).toEqual({ plan, screen: 0 });
  });
  it("carries what is built and the problems, bounded", () => {
    const issues = Array.from({ length: MAX_ISSUES_SENT + 5 }, (_, i) => ` problem ${i} ${"x".repeat(2_000)}`);
    const req = buildRequestFor(plan, 1, ["Home"], issues);
    expect(req.built).toEqual(["Home"]);
    expect(req.issues).toHaveLength(MAX_ISSUES_SENT);
    expect(req.issues![0]!.length).toBe(1_800);
  });
});

describe("the progress line", () => {
  const base: PlanBuildState = { status: "building", documentId: "d", total: 3, built: ["Home"], current: "Menu", repair: 0, reason: null };
  it("says what is being built, and which try", () => {
    expect(buildProgressLine(base)).toBe("Building screen 2 of 3: Menu");
    expect(buildProgressLine({ ...base, repair: 1 })).toBe("Repairing screen 2 of 3: Menu (try 2)");
  });
  it("says how it ended", () => {
    expect(buildProgressLine({ ...base, status: "done", built: ["a", "b", "c"] })).toBe("Built all 3 screens.");
    expect(buildProgressLine({ ...base, status: "stopped" })).toBe("Stopped after 1 of 3 screens.");
    expect(buildProgressLine({ ...base, status: "failed", reason: "no route" })).toBe("Stopped at screen 2 of 3 (Menu): no route");
    expect(buildProgressLine({ ...base, status: "failed", current: null, reason: null })).toBe("Stopped at screen 2 of 3: it did not pass the checks");
  });
});
