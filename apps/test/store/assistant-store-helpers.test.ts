import { beforeEach, describe, expect, it, vi } from "vitest";
import { uploadProjectAsset } from "@/adapters/assets-api";
import { runCodegenApi } from "@/adapters/codegen-api";
import { compileFrontendModel } from "@/domain/frontend-model";
import { createProject } from "@/domain/factories";
import { applyGeneratedScreens, collectCodegenIssues, collectTestAndCoverageIssues, commitApprovedCandidate, toPendingApproval } from "@/store/assistant-store-helpers";
import { useProjectsStore } from "@/store/projects-store";
import { installCandidateServerFake } from "../support/candidate-server-fake";

vi.mock("@/adapters/codegen-api", () => ({
  runCodegenApi: vi.fn(),
}));
vi.mock("@/adapters/assets-api", () => ({
  uploadProjectAsset: vi.fn(),
}));

describe("collectCodegenIssues", () => {
  beforeEach(() => {
    installCandidateServerFake();
    vi.clearAllMocks();
    useProjectsStore.setState({
      projects: [
        { id: "fe-1", name: "Frontend App", kind: "frontend", elements: [] } as never,
        { id: "ui-1", name: "UIUX App", kind: "uiux", elements: [] } as never,
      ],
    });
  });

  it("skips non-frontend/backend projects", async () => {
    expect(await collectCodegenIssues("ui-1")).toEqual([]);
    expect(runCodegenApi).not.toHaveBeenCalled();
  });

  it("returns empty when codegen and linter pass", async () => {
    vi.mocked(runCodegenApi).mockResolvedValue({
      ok: true,
      artifact: {
        ok: true,
        stack: "react",
        framework: "react",
        steps: [{ name: "Lint", ok: true, durationMs: 120 }],
        files: [],
        hasZip: true,
        generatedAt: "2026-01-01T00:00:00Z",
      },
    });
    expect(await collectCodegenIssues("fe-1")).toEqual([]);
  });

  it("reports failed codegen/linter/typecheck steps as diagnostics", async () => {
    vi.mocked(runCodegenApi).mockResolvedValue({
      ok: true,
      artifact: {
        ok: false,
        stack: "react",
        framework: "react",
        steps: [
          { name: "Generate IR & Code", ok: true, durationMs: 10 },
          { name: "Biome Lint", ok: false, durationMs: 50, output: "src/App.tsx: unused import" },
          { name: "Typecheck", ok: false, durationMs: 80, output: "TS2304: Cannot find name 'Foo'" },
        ],
        files: [],
        hasZip: false,
        generatedAt: "2026-01-01T00:00:00Z",
      },
    });
    expect(await collectCodegenIssues("fe-1")).toEqual([
      "[Codegen error] Biome Lint: src/App.tsx: unused import",
      "[Codegen error] Typecheck: TS2304: Cannot find name 'Foo'",
    ]);
  });

  it("reports an unavailable toolchain or verifier as a blocker, never as a pass", async () => {
    for (const code of ["toolchain_not_installed", "network_error"] as const) {
      vi.mocked(runCodegenApi).mockResolvedValue({ ok: false, code, message: "Toolchain missing" });
      const issues = await collectCodegenIssues("fe-1");
      expect(issues).toHaveLength(1);
      expect(issues[0]).toContain("[Codegen unavailable]");
      expect(issues[0]).toContain(code);
    }
  });

  it("treats an unsupported stack as not applicable", async () => {
    vi.mocked(runCodegenApi).mockResolvedValue({ ok: false, code: "unsupported_stack", message: "No codegen for this stack" });
    expect(await collectCodegenIssues("fe-1")).toEqual([]);
  });
});

describe("collectTestAndCoverageIssues", () => {
  it("blocks when a screen or shared clientAction lacks a testSuite (<100% target coverage)", async () => {
    const base = createProject({ name: "App", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const compiled = compileFrontendModel(
      {
        actions: [{ name: "Ping", steps: [{ feedback: '"ok"' }] }],
        screens: [{ name: "Home", route: "/", widgets: [{ type: "text", name: "T", props: { text: '"Hi"' } }] }],
      },
      base,
    );
    useProjectsStore.setState({ projects: [{ ...base, elements: compiled.elements }] });
    const issues = await collectTestAndCoverageIssues(base.id);
    expect(issues.some((m) => m.includes("[Coverage error] Target test coverage is 0%"))).toBe(true);
  });

  it("blocks when a branch is uncovered or a test case fails, and passes at 100% coverage", async () => {
    const base = createProject({ name: "App2", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const partial = compileFrontendModel(
      {
        variables: [{ name: "Status", type: "text", value: "" }],
        actions: [
          {
            name: "CheckMode",
            inputs: [{ name: "Flag", type: "boolean" }],
            steps: [
              { if: "Flag", then: [{ assign: [{ to: "Status", value: '"yes"' }] }], else: [{ assign: [{ to: "Status", value: '"no"' }] }] },
            ],
          },
        ],
        screens: [{ name: "Home", route: "/", widgets: [{ type: "text", name: "T", props: { text: '"Hi"' } }] }],
        testSuites: [
          {
            name: "HomeE2E",
            layer: "interface",
            target: "Home",
            cases: [{ name: "Loads", steps: [{ action: "expectText", target: "T", value: "Hi" }] }],
          },
          {
            name: "CheckModeTest",
            layer: "logic",
            target: "CheckMode",
            cases: [{ name: "TrueBranch", inputs: { Flag: true }, assertions: [{ kind: "nodeExecuted", target: "Start" }] }],
          },
        ],
      },
      base,
    );
    expect(partial.problems).toEqual([]);
    useProjectsStore.setState({ projects: [{ ...base, elements: partial.elements }] });
    const partialIssues = await collectTestAndCoverageIssues(base.id);
    expect(partialIssues.some((m) => m.includes("Flow coverage") && m.includes("100% required"))).toBe(true);

    const full = compileFrontendModel(
      {
        testSuites: [
          {
            name: "CheckModeTest",
            layer: "logic",
            target: "CheckMode",
            cases: [
              { name: "TrueBranch", inputs: { Flag: true }, assertions: [{ kind: "nodeExecuted", target: "Start" }] },
              { name: "FalseBranch", inputs: { Flag: false }, assertions: [{ kind: "nodeExecuted", target: "Start" }] },
            ],
          },
        ],
      },
      { ...base, elements: partial.elements },
    );
    expect(full.problems).toEqual([]);
    useProjectsStore.setState({ projects: [{ ...base, elements: full.elements }] });
    expect(await collectTestAndCoverageIssues(base.id)).toEqual([]);
  });
});

describe("applyGeneratedScreens staging & base-revision hash binding", () => {
  it("rejects invalid frontend model before any asset uploads or store mutations", async () => {
    vi.clearAllMocks();
    const fe = createProject({ name: "FE", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    useProjectsStore.setState({
      projects: [fe],
      saveProject: vi.fn().mockResolvedValue({ ok: true }) as never,
    });
    const invalidFrontendModel = {
      screens: [
        {
          name: "Home",
          route: "/home",
          widgets: [{ kind: "button", name: "Go", onClick: "MissingAction" }],
        },
      ],
      css: "body { background-image: url('data:image/png;base64,iVBORw0KGgo='); }",
    };
    const res = await applyGeneratedScreens(
      [{ name: "Home", route: "/home", html: "", model: invalidFrontendModel as never }],
      { id: fe.id, name: fe.name },
      null,
    );
    expect(res.projectId).toBeNull();
    expect(res.error).toBeTruthy();
    expect(uploadProjectAsset).not.toHaveBeenCalled();
    expect(useProjectsStore.getState().projects[0]?.elements).toEqual(fe.elements);
  });

  it("invalidates approval candidateHash when base project revision changes", async () => {
    const ui = createProject({ name: "UI", description: "", kind: "uiux", stackId: "html", colorId: "blue" });
    useProjectsStore.setState({
      projects: [ui],
      saveProject: vi.fn().mockResolvedValue({ ok: true }) as never,
    });
    const screens = [{ name: "Home", route: "/", html: "<main>Hello</main>" }];
    const wrongHashRes = await applyGeneratedScreens(screens, { id: ui.id, name: ui.name }, null, {
      approveSecurityDiff: true,
      expectedCandidateHash: "stale-hash-from-earlier-revision",
    });
    expect(wrongHashRes.projectId).toBeNull();
    expect(wrongHashRes.error).toContain("invalidated");
  });

  it("commits exact staged backend candidate with random IDs upon approval, and rejects if base revision changed", async () => {
    const be = createProject({ name: "BE", description: "", kind: "backend", stackId: "nodejs", colorId: "blue" });
    const saveMock = vi.fn().mockResolvedValue({ ok: true });
    useProjectsStore.setState({
      projects: [be],
      saveProject: saveMock as never,
    });
    const screens = [
      {
        name: "PublicApi",
        route: "/",
        html: "",
        model: {
          exposedServices: [
            {
              name: "PublicSvc",
              address: "/api/public",
              auth: { type: "none" },
              operations: [{ name: "Ping", method: "GET", route: "/ping", allowAnonymous: true, action: "Ping" }],
            },
          ],
          serverActions: [{ name: "Ping", nodes: [{ id: "n1", type: "start" }, { id: "n2", type: "end" }], edges: [{ from: "n1", port: "out", to: "n2" }] }],
        } as never,
      },
    ];

    const staged = await applyGeneratedScreens(screens, { id: be.id, name: be.name }, null);
    expect(staged.requiresApproval).toBe(true);
    expect(staged.stagedCompiled).toBeDefined();
    expect(saveMock).not.toHaveBeenCalled();

    const pending = toPendingApproval(screens, { id: be.id, name: be.name }, null, staged);
    const approved = await commitApprovedCandidate(pending);
    expect(approved.projectId).toBe(be.id);
    expect(approved.error).toBeUndefined();
    expect(saveMock).toHaveBeenCalledTimes(1);

    // Mutating base project invalidates subsequent approval of an earlier base revision.
    useProjectsStore.setState({
      projects: [{ ...be, updatedAt: be.updatedAt + 1 }],
    });
    const stale = await commitApprovedCandidate(pending);
    expect(stale.projectId).toBeNull();
    expect(stale.error).toContain("Base project changed");
  });

  it("stages frontend approval without uploading assets, then uploads, validates, and commits on approval", async () => {
    vi.clearAllMocks();
    const ui = createProject({ name: "UI", description: "", kind: "uiux", stackId: "html", colorId: "blue" });
    const uiWithImg = {
      ...ui,
      elements: [
        {
          id: "ui-scr-1",
          kind: "screen" as const,
          name: "Home",
          route: "/home",
          access: "anyone" as const,
          html: '<main><img src="data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=" alt="Hero" /></main>',
          inputs: [],
          locals: [],
          outputs: [],
          widgets: [],
          handlers: {},
        },
      ],
    };
    const feBase = createProject({ name: "FE", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const feWithPrototype = {
      ...feBase,
      uiuxImports: [{ projectId: uiWithImg.id, projectName: uiWithImg.name }],
    };
    const saveMock = vi.fn().mockResolvedValue({ ok: true });
    vi.mocked(uploadProjectAsset).mockResolvedValue({
      ok: true,
      asset: { id: "asset-uploaded-1", kind: "asset", assetKind: "image", name: "Hero", fileName: "hero.png", mimeType: "image/png", storageKey: "hero.png" },
    } as never);
    useProjectsStore.setState({
      projects: [feWithPrototype, uiWithImg],
      saveProject: saveMock as never,
    });
    const screens = [
      {
        name: "Home",
        route: "/home",
        html: "",
        model: {
          screens: [{ name: "Home", route: "/home", from: "/home" }],
          css: "body { color: #111; }",
          envVars: [{ name: "VITE_PUBLIC_FLAG", visibility: "public" }],
        } as never,
      },
    ];

    // Before approval: 0 asset uploads and 0 saves, even though prototype widget registered a pending asset ID.
    const staged = await applyGeneratedScreens(screens, { id: feWithPrototype.id, name: feWithPrototype.name }, null);
    expect(staged.error).toContain("explicit approval");
    expect(staged.requiresApproval).toBe(true);
    expect(staged.frontendAssetPlan).toBeDefined();
    expect(uploadProjectAsset).not.toHaveBeenCalled();
    expect(saveMock).not.toHaveBeenCalled();

    // After approval: uploads data-URI asset, validates, commits once, and saves.
    const pending = toPendingApproval(screens, { id: feWithPrototype.id, name: feWithPrototype.name }, null, staged);
    const approved = await commitApprovedCandidate(pending);
    expect(approved.error).toBeUndefined();
    expect(approved.projectId).toBe(feWithPrototype.id);
    expect(uploadProjectAsset).toHaveBeenCalledTimes(1);
    expect(saveMock).toHaveBeenCalledTimes(1);
    const updated = useProjectsStore.getState().projects[0]!;
    expect(updated.elements.some((e) => e.kind === "asset" && e.storageKey === "hero.png")).toBe(true);
  });
});
