import { beforeEach, describe, expect, it, vi } from "vitest";
import { parseModel } from "../../src/domain/assistant";
import { createProject } from "../../src/domain/factories";
import {
  applyGeneratedScreens,
  collectTestAndCoverageIssues,
} from "../../src/store/assistant-store-helpers";
import { approvedRoutesOf } from "../../src/store/assistant-scope";
import { useProjectsStore } from "../../src/store/projects-store";
import { installCandidateServerFake, type CandidateServerFake } from "../support/candidate-server-fake";

describe("Repair context retention, multi-batch testSuites merge, and approved-scope coverage", () => {
  let ledger: CandidateServerFake;
  beforeEach(() => {
    vi.clearAllMocks();
    ledger = installCandidateServerFake();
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

  it("durably retains a rejected multi-route candidate, merges the targeted repair, and discards it only after the confirmed save", async () => {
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
    // The exact rejected candidate and its first-cause diagnostic are retained durably, bound to the server revision.
    expect(ledger.candidate()?.status).toBe("rejected");
    expect(ledger.candidate()?.diagnostics[0]).toContain('assign target "Skus"');
    expect(JSON.parse(ledger.candidate()!.payload).screens).toHaveLength(3);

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
    // Only the confirmed durable save resolves the retained candidate.
    expect(saveProject).toHaveBeenCalled();
    expect(ledger.candidate()).toBeNull();
  });

  it("keeps the retained candidate when the durable save fails, and never discards it at staging", async () => {
    const project = createProject({ name: "Stock Opname ERP", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    project.id = "p-rec-2";
    const saveProject = vi.fn().mockResolvedValue({ ok: false, message: "disk full" });
    useProjectsStore.setState({ projects: [project], saveProject });

    const invalid = {
      actions: [{ name: "SaveSku", steps: [{ assign: [{ to: "Skus", value: "[]" }] }] }],
      screens: [{ name: "Home", route: "/", widgets: [{ type: "text" as const, name: "T", props: { text: "Home" } }] }],
    };
    const rejected = await applyGeneratedScreens([{ name: "Home", route: "/", html: "", model: invalid }], { id: "p-rec-2", name: "X", kind: "frontend" });
    expect(rejected.repairable).toBe(true);
    const retainedDigest = ledger.candidate()?.digest;
    expect(retainedDigest).toBeTruthy();

    const fix = { variables: [{ name: "Skus", type: "list:Sku", value: [] }], structures: [{ name: "Sku", fields: [{ name: "kode", type: "text" }] }] };
    const failedSave = await applyGeneratedScreens([{ name: "Home", route: "/", html: "", model: fix }], { id: "p-rec-2", name: "X", kind: "frontend" });
    expect(failedSave.projectId).toBeNull();
    expect(failedSave.error).toContain("disk full");
    expect(ledger.candidate()).not.toBeNull();
  });

  it("stops on a stale retained candidate instead of replaying it against a different revision", async () => {
    const project = createProject({ name: "Stock Opname ERP", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    project.id = "p-rec-3";
    const saveProject = vi.fn().mockResolvedValue({ ok: true });
    useProjectsStore.setState({ projects: [project], saveProject });

    const invalid = {
      actions: [{ name: "SaveSku", steps: [{ assign: [{ to: "Skus", value: "[]" }] }] }],
      screens: [{ name: "Home", route: "/", widgets: [{ type: "text" as const, name: "T", props: { text: "Home" } }] }],
    };
    await applyGeneratedScreens([{ name: "Home", route: "/", html: "", model: invalid }], { id: "p-rec-3", name: "X", kind: "frontend" });
    expect(ledger.candidate()).not.toBeNull();

    ledger.moveRevision("rev-2"); // the saved project changed after the candidate was staged
    const res = await applyGeneratedScreens(
      [{ name: "Home", route: "/", html: "", model: { variables: [{ name: "Skus", type: "list:Sku", value: [] }] } }],
      { id: "p-rec-3", name: "X", kind: "frontend" },
    );
    expect(res.projectId).toBeNull();
    expect(res.staleCandidate).toBe(true);
    expect(res.error).toContain("stale");
    expect(saveProject).not.toHaveBeenCalled();
    expect(ledger.candidate()).not.toBeNull();
  });

  it("fails closed when the candidate ledger cannot be read", async () => {
    const project = createProject({ name: "Stock Opname ERP", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    project.id = "p-rec-4";
    const saveProject = vi.fn().mockResolvedValue({ ok: true });
    useProjectsStore.setState({ projects: [project], saveProject });
    ledger.breakNetwork();

    const res = await applyGeneratedScreens(
      [{ name: "Home", route: "/", html: "", model: { screens: [{ name: "Home", route: "/", widgets: [{ type: "text" as const, name: "T", props: { text: "Home" } }] }] } }],
      { id: "p-rec-4", name: "X", kind: "frontend" },
    );
    expect(res.projectId).toBeNull();
    expect(res.error).toContain("could not be read");
    expect(saveProject).not.toHaveBeenCalled();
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
