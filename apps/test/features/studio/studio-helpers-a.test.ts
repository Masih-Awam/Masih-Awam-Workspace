// @vitest-environment jsdom
import { beforeEach, describe, expect, it, vi } from "vitest";

const { mockStudioStore, mockProjectsStore, mockCodegenApi, mockRunFlow, mockRunLifecycle, mockRunTestSuite, mockRunTestCase } =
  vi.hoisted(() => ({
    mockStudioStore: { getState: vi.fn() },
    mockProjectsStore: { getState: vi.fn() },
    mockCodegenApi: { runGeneratedTestsApi: vi.fn() },
    mockRunFlow: vi.fn(),
    mockRunLifecycle: vi.fn(),
    mockRunTestSuite: vi.fn(),
    mockRunTestCase: vi.fn(),
  }));

vi.mock("@/features/studio/state/studio-store", () => ({ useStudioStore: mockStudioStore }));
vi.mock("@/shared/state/projects-store", () => ({ useProjectsStore: mockProjectsStore }));
vi.mock("@/adapters/codegen-api", () => mockCodegenApi);
vi.mock("@/domain/run", () => ({ runFlow: mockRunFlow, runLifecycle: mockRunLifecycle }));
vi.mock("@/domain/test-runner", () => ({ runTestSuite: mockRunTestSuite, runTestCase: mockRunTestCase }));

import { startRun, stopRun } from "@/features/studio/debug";
import { orderedProjectTestSuites, runCaseInStudio, runSuitesInStudio } from "@/features/studio/test-runner-client";
import { PANEL_TAB, PANEL_TABS_LIST } from "@/features/studio/shell/panel-tabs";
import { parameterKindsFor } from "@/features/studio/shell/parameter-kinds";
import { isSupportedImageFile } from "@/features/studio/shell/photo-upload";
import { ELEMENT_DRAG_TYPE, scopeDragType } from "@/features/studio/shell/tree-dnd";
import { readProtoVar, writeProtoVar } from "@/features/studio/editors/ui/proto-storage";
import { WIDGET_ICONS } from "@/features/studio/editors/ui/widget-style";
import { nodeStroke, nodeTint } from "@/features/studio/editors/flow/node-style";
import type { Project } from "@/domain/project";

describe("studio pure helpers", () => {
  it("covers panel-tabs, parameter-kinds, photo-upload, tree-dnd, widget-style, node-style, and proto-storage", () => {
    expect(PANEL_TABS_LIST).toBeTruthy();
    expect(PANEL_TAB).toBeTruthy();
    expect(parameterKindsFor({ kind: "screen" })).toHaveLength(2);
    expect(parameterKindsFor({ kind: "serverAction" })).toHaveLength(3);

    expect(isSupportedImageFile({ type: "image/png", name: "a.bin" })).toBe(true);
    expect(isSupportedImageFile({ type: "", name: "photo.webp" })).toBe(true);
    expect(isSupportedImageFile({ type: "text/plain", name: "doc.txt" })).toBe(false);

    expect(ELEMENT_DRAG_TYPE).toBe("application/x-mawam-element");
    expect(scopeDragType("logic")).toBe("application/x-mawam-scope-logic");
    expect(WIDGET_ICONS.button).toBeDefined();

    expect(nodeTint("raiseException", "Control")).toContain("red");
    expect(nodeTint("assign", "Logic")).toContain("violet");
    expect(nodeStroke("start", "Control")).toBe("stroke-success");
    expect(nodeStroke("end", "Control")).toBe("stroke-foreground");
    expect(nodeStroke("raiseException", "Control")).toContain("red");
    expect(nodeStroke("assign", "Data")).toContain("emerald");

    localStorage.clear();
    sessionStorage.clear();
    writeProtoVar("p1", "clientVariable", "v1", 42, "0");
    expect(readProtoVar("p1", "clientVariable", "v1", "0")).toBe(42);
    expect(readProtoVar("p1", "clientVariable", "v1", "1")).toBeUndefined();
    writeProtoVar("p1", "sessionVariable", "v2", "ok", "");
    expect(readProtoVar("p1", "sessionVariable", "v2", "")).toBe("ok");
    writeProtoVar("p1", "sessionVariable", "v2", undefined, "");
    expect(readProtoVar("p1", "sessionVariable", "v2", "")).toBeUndefined();
    localStorage.setItem("mawam:proto:p1:bad", "{invalid");
    expect(readProtoVar("p1", "clientVariable", "bad", "")).toBeUndefined();
  });
});

describe("debug startRun & stopRun", () => {
  const studioState = {
    projectId: "p1",
    debugRoleId: "r1",
    openRunDialog: vi.fn(),
    setLastRunRequest: vi.fn(),
    startDebug: vi.fn(),
    pushDebugLine: vi.fn(),
    setDebugTrace: vi.fn(),
    finishDebug: vi.fn(),
  };

  beforeEach(() => {
    vi.clearAllMocks();
    mockStudioStore.getState.mockReturnValue(studioState);
    mockProjectsStore.getState.mockReturnValue({ projects: [] });
    mockRunFlow.mockResolvedValue(true);
    mockRunLifecycle.mockResolvedValue(true);
  });

  it("runs a screen lifecycle and server action with handlerContext auth modes", async () => {
    const project = {
      id: "p1",
      name: "App",
      kind: "backend",
      elements: [
        { id: "r1", kind: "role", name: "Admin" },
        { id: "authAct", kind: "serverAction", name: "CheckAuth", inputs: [], outputs: [], locals: [], nodes: [], edges: [] },
        { id: "vJwt", kind: "siteProperty", name: "JWT_SECRET", value: "sec" },
      ],
    } as unknown as Project;

    const screen = { id: "sc1", kind: "screen", name: "Home", inputs: [], locals: [], widgets: [] } as never;
    await startRun(project, screen, undefined, undefined, {});
    expect(mockRunLifecycle).toHaveBeenCalledTimes(1);

    const action = { id: "a1", kind: "serverAction", name: "Create", inputs: [], outputs: [], locals: [], nodes: [], edges: [] } as never;
    // auth: none
    await startRun(
      project,
      action,
      "op1",
      {
        service: { id: "s1", name: "API", protocol: "rest", address: "/api", auth: { type: "none", secrets: {} } } as never,
        operation: { id: "op1", httpMethod: "GET", route: "/items", allowAnonymous: false } as never,
      },
      {},
    );
    // auth: action rejected
    mockRunFlow.mockResolvedValueOnce(false);
    await startRun(
      project,
      action,
      "op1",
      {
        service: { id: "s1", name: "API", protocol: "rest", address: "/api", auth: { type: "action", authActionId: "authAct", secrets: {} } } as never,
        operation: { id: "op1", httpMethod: "POST", route: "/items", allowAnonymous: false } as never,
      },
      {},
    );
    // auth: jwt
    await startRun(
      project,
      action,
      "op1",
      {
        service: { id: "s1", name: "API", protocol: "rest", address: "/api", auth: { type: "jwt", secrets: { signingSecret: "vJwt" } } } as never,
        operation: { id: "op1", httpMethod: "POST", route: "/items", allowAnonymous: false } as never,
      },
      {},
    );
    stopRun();
    expect(studioState.finishDebug).toHaveBeenCalledTimes(4);
  });
});

describe("test-runner-client", () => {
  const studioState = {
    setTestRunError: vi.fn(),
    setTestRunning: vi.fn(),
    setTestSuiteResult: vi.fn(),
  };

  beforeEach(() => {
    vi.clearAllMocks();
    mockStudioStore.getState.mockReturnValue(studioState);
  });

  it("orders suites and runs both generated and in-memory suites/cases", async () => {
    const suiteLogic = { id: "s1", kind: "testSuite", name: "B", layer: "logic", targetId: "a1", cases: [{ id: "c1", name: "T1" }] };
    const suiteUi = { id: "s2", kind: "testSuite", name: "A", layer: "interface", targetId: "sc1", cases: [] };
    const nodeProj = { id: "p1", kind: "backend", stackId: "nodejs", elements: [suiteLogic, suiteUi] } as unknown as Project;

    expect(orderedProjectTestSuites(nodeProj).map((s) => s.id)).toEqual(["s2", "s1"]);

    mockCodegenApi.runGeneratedTestsApi.mockResolvedValueOnce({
      ok: true,
      result: { cases: [{ caseId: "c1", status: "passed", durationMs: 12 }] },
    });
    await runSuitesInStudio(nodeProj, [nodeProj], [suiteLogic as never]);
    expect(studioState.setTestSuiteResult).toHaveBeenCalled();

    mockCodegenApi.runGeneratedTestsApi.mockResolvedValueOnce({ ok: false, code: "err", message: "boom" });
    expect(await runCaseInStudio(nodeProj, [nodeProj], suiteLogic as never, { id: "c1", name: "T1" } as never)).toBeNull();

    const otherProj = { id: "p2", kind: "backend", stackId: "go", elements: [suiteLogic] } as unknown as Project;
    mockRunTestSuite.mockResolvedValueOnce({ suiteId: "s1", passedCount: 1, failedCount: 0, totalMs: 5, ranAt: 1, cases: [] });
    await runSuitesInStudio(otherProj, [otherProj], [suiteLogic as never]);
    mockRunTestCase.mockResolvedValueOnce({ caseId: "c1", passed: true });
    expect(await runCaseInStudio(otherProj, [otherProj], suiteLogic as never, { id: "c1", name: "T1" } as never)).toMatchObject({ passed: true });
  });
});
