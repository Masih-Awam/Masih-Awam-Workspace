import { beforeEach, describe, expect, it, vi } from "vitest";
import { parseModel } from "../../src/domain/assistant";
import { createProject } from "../../src/domain/factories";
import {
  applyGeneratedScreens,
  approvedRoutesOf,
  clearRejectedCandidate,
  collectTestAndCoverageIssues,
  getRejectedCandidate,
} from "../../src/store/assistant-store-helpers";
import { useProjectsStore } from "../../src/store/projects-store";

describe("Repair context retention, multi-batch testSuites merge, and approved-scope coverage", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    clearRejectedCandidate("p-rec-1");
    clearRejectedCandidate("p-cov-1");
  });

  it("preserves testSuites across multi-batch <model> blocks in parseModel", () => {
    const b0 = JSON.stringify({
      screens: [{ name: "LoginScreen", route: "/login", widgets: [] }],
      testSuites: [{ name: "LoginSuite", layer: "interface", target: "LoginScreen", cases: [{ name: "ok" }] }],
    });
    const b1 = JSON.stringify({
      screens: [{ name: "Home", route: "/", widgets: [] }],
      testSuites: [{ name: "HomeSuite", layer: "interface", target: "Home", cases: [{ name: "ok" }] }],
    });
    const merged = parseModel(`<model>${b0}</model>\n<model>${b1}</model>`);
    expect(merged?.screens).toHaveLength(2);
    expect(merged?.testSuites).toHaveLength(2);
  });

  it("retains rejected multi-route candidate across targeted repair and discards stale revisions", async () => {
    const project = createProject({
      name: "Stock Opname ERP",
      description: "",
      kind: "frontend",
      stackId: "react",
      colorId: "blue",
    });
    project.id = "p-rec-1";

    const saveProject = vi.fn().mockResolvedValue({ ok: true });
    useProjectsStore.setState({ projects: [project], saveProject });

    const rejectedThreeRouteCandidate = {
      structures: [{ name: "Sku", fields: [{ name: "kode", type: "text" }] }],
      variables: [],
      actions: [
        {
          name: "SaveSku",
          outputs: [{ name: "Out", type: "Sku" }],
          steps: [{ assign: [{ to: "Skus", value: "ListAppend(Skus, { kode: \"A\" })" }, { to: "Out.kode", value: "\"A\"" }] }],
        },
      ],
      screens: [
        { name: "Home", route: "/", widgets: [{ type: "text" as const, name: "T1", props: { text: "Home" } }] },
        { name: "MasterDataScreen", route: "/master-data", widgets: [{ type: "text" as const, name: "T2", props: { text: "Master Data" } }] },
        { name: "VariancesScreen", route: "/variances", widgets: [{ type: "text" as const, name: "T3", props: { text: "Variances" } }] },
      ],
    };

    const res1 = await applyGeneratedScreens(
      [{ name: "Home", route: "/", html: "", model: rejectedThreeRouteCandidate }],
      { id: "p-rec-1", name: "Stock Opname ERP", kind: "frontend" },
    );
    expect(res1.projectId).toBeNull();
    expect(res1.repairable).toBe(true);
    expect(res1.problems?.[0]).toContain('assign target "Skus"');

    // Targeted variable + test-only patch omits screens, yet merged candidate must preserve all 3 routes!
    const patchOnly = {
      variables: [{ name: "Skus", type: "list:Sku", value: [] }],
      actions: [
        {
          name: "SaveSku",
          outputs: [{ name: "Out", type: "Sku" }],
          steps: [{ assign: [{ to: "Out.kode", value: "\"A\"" }] }],
        },
      ],
      testSuites: [
        {
          name: "SaveSkuSuite",
          layer: "logic" as const,
          target: "SaveSku",
          cases: [{ name: "ok", assertions: [{ kind: "succeeded" as const, operator: "eq" as const, expected: "true" }, { kind: "outputField" as const, target: "Out.kode", operator: "eq" as const, expected: "A" }] }],
        },
        { name: "HomeSuite", layer: "interface" as const, target: "Home", cases: [{ name: "ok" }] },
        { name: "MasterSuite", layer: "interface" as const, target: "MasterDataScreen", cases: [{ name: "ok" }] },
        { name: "VarSuite", layer: "interface" as const, target: "VariancesScreen", cases: [{ name: "ok" }] },
      ],
    };

    const res2 = await applyGeneratedScreens(
      [{ name: "Home", route: "/", html: "", model: patchOnly }],
      { id: "p-rec-1", name: "Stock Opname ERP", kind: "frontend" },
    );
    expect(res2.error).toBeUndefined();
    expect(res2.projectId).toBe("p-rec-1");

    const updated = useProjectsStore.getState().projects.find((p) => p.id === "p-rec-1")!;
    const routes = updated.elements.filter((e) => e.kind === "screen").map((e) => e.route);
    expect(routes).toEqual(expect.arrayContaining(["/", "/master-data", "/variances"]));
    expect(getRejectedCandidate("p-rec-1", "stale-rev")).toBeNull();
  });

  it("blocks Home-only baseline when approved contract requires 7 routes", async () => {
    const project = createProject({
      name: "Stock Opname ERP",
      description: "",
      kind: "frontend",
      stackId: "react",
      colorId: "blue",
    });
    project.id = "p-cov-1";
    useProjectsStore.setState({ projects: [project] });

    const approvedRoutes = approvedRoutesOf({
      phase: "done",
      requirements: "",
      design: "",
      tasks: "",
      harness: {
        contract: {
          approvalRevision: 1,
          routes: [
            { route: "/", required: true },
            { route: "/login", required: true },
            { route: "/master-data", required: true },
            { route: "/sessions", required: true },
            { route: "/sessions/:id", required: true },
            { route: "/variances", required: true },
            { route: "/reports", required: true },
          ],
        },
      },
    });
    expect(approvedRoutes).toHaveLength(7);

    const issues = await collectTestAndCoverageIssues("p-cov-1", approvedRoutes);
    expect(issues.some((i) => i.includes("Approved plan requires 7 route(s), but saved project is missing 6 route(s)"))).toBe(true);
  });
});
