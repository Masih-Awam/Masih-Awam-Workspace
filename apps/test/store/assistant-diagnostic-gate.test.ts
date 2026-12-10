import { beforeEach, describe, expect, it, vi } from "vitest";
import { runCodegenApi } from "@/adapters/codegen-api";
import { createProject } from "@/domain/factories";
import { compileFrontendModel } from "@/domain/frontend-model";
import { collectAllDiagnostics, diagnosticsFollowUp } from "@/store/assistant-diagnostic-gate";
import type { AssistantState } from "@/store/assistant-store-helpers";
import { useProjectsStore } from "@/store/projects-store";
import { installCandidateServerFake } from "../support/candidate-server-fake";

vi.mock("@/adapters/codegen-api", () => ({ runCodegenApi: vi.fn() }));

const failedBuild = {
  ok: true,
  artifact: {
    ok: false,
    steps: [{ name: "Vitest Unit Tests", ok: false, durationMs: 1, output: " FAIL  tests/a.test.ts > Case\nError: boom\n ❯ tests/a.test.ts:3:1" }],
  },
} as never;
const cleanBuild = { ok: true, artifact: { ok: true, steps: [] } } as never;

function storeWith(projectId: string | null) {
  const set = vi.fn();
  const get = () => ({ project: projectId ? { id: projectId, name: "P" } : null }) as unknown as AssistantState;
  return { get, set };
}

describe("diagnostics asked for by Nexus", () => {
  let projectId: string;

  beforeEach(() => {
    installCandidateServerFake();
    vi.clearAllMocks();
    const project = createProject({ name: "Opname", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    // A screen with no test suite: the coverage check has something to report next to the build.
    const compiled = compileFrontendModel({ screens: [{ name: "Home", route: "/", widgets: [] }] } as never, project);
    projectId = project.id;
    useProjectsStore.setState({ projects: [{ ...project, elements: compiled.elements }] });
  });

  it("runs every check in one pass, so the tests and the build are listed together", async () => {
    vi.mocked(runCodegenApi).mockResolvedValue(failedBuild);
    const issues = await collectAllDiagnostics(projectId);
    expect(issues.some((i) => i.startsWith("[Coverage error]"))).toBe(true);
    expect(issues).toContain("[Codegen error] Vitest Unit Tests: tests/a.test.ts > Case: Error: boom (at tests/a.test.ts:3:1)");
    expect(new Set(issues).size).toBe(issues.length);
  });

  it("sends an explicit fix with only the first small piece of what was found", async () => {
    vi.mocked(runCodegenApi).mockResolvedValue(failedBuild);
    const { get, set } = storeWith(projectId);
    const all = await collectAllDiagnostics(projectId);
    expect(all.some((i) => i.startsWith("[Codegen error]"))).toBe(true);
    const next = await diagnosticsFollowUp("fix all error", get, set);
    expect(next).toMatchObject({ action: "fix_validation" });
    const sent = "validationIssues" in next ? next.validationIssues : [];
    // Missing tests come before the build: the build failures wait for a later pass.
    expect(sent.length).toBeGreaterThan(0);
    expect(sent.every((i) => i.startsWith("[Coverage error]"))).toBe(true);
    expect(set).toHaveBeenCalledWith({ activity: "Running diagnostics (checks, tests, build)..." });
  });

  it("sends the message as typed, marked checked, when nothing is wrong", async () => {
    useProjectsStore.setState({ projects: [{ ...useProjectsStore.getState().projects[0]!, elements: [] }] });
    vi.mocked(runCodegenApi).mockResolvedValue(cleanBuild);
    const { get, set } = storeWith(projectId);
    expect(await diagnosticsFollowUp("fix all error", get, set)).toEqual({ content: "fix all error", diagnosticsChecked: true });
  });

  it("falls back to the message as typed when no project is bound or a check cannot run", async () => {
    const { get, set } = storeWith(null);
    expect(await diagnosticsFollowUp("fix all error", get, set)).toEqual({ content: "fix all error", diagnosticsChecked: true });
    expect(runCodegenApi).not.toHaveBeenCalled();

    vi.mocked(runCodegenApi).mockRejectedValue(new Error("network"));
    expect(await diagnosticsFollowUp("fix all error", storeWith(projectId).get, set)).toEqual({ content: "fix all error", diagnosticsChecked: true });
  });
});
