import { beforeEach, describe, expect, it } from "vitest";
import { dataTabId, elementIdForTab, isDataTab, useStudioStore } from "@/features/studio/state/studio-store";

describe("useStudioStore", () => {
  beforeEach(() => {
    useStudioStore.getState().enter("p1", "logic");
  });

  it("handles tab/data helpers, element open/close/activate, and history navigation", () => {
    expect(dataTabId("t1")).toBe("data:t1");
    expect(elementIdForTab("data:t1")).toBe("t1");
    expect(elementIdForTab("t1")).toBe("t1");
    expect(isDataTab("data:t1")).toBe(true);
    expect(isDataTab("t1")).toBe(false);

    const s = useStudioStore.getState();
    s.setTab("interface");
    s.setDiagramScope("scope-1");
    s.setDiagramNodeSize("n1", { width: 100, height: 50 });
    s.setDiagramNodeSize("n1", { width: 100, height: 50 }); // same size no-op
    expect(useStudioStore.getState().diagramNodeSizes.n1).toEqual({ width: 100, height: 50 });

    s.openSchemaDiagram("diag1", "all");
    s.openSchemaDiagram("diag1", "all"); // already open branch
    s.openElement("el1");
    s.openElement("el1"); // already open branch
    s.openData("tbl1");
    s.openData("tbl1"); // already open branch

    // Back / forward navigation
    s.back();
    expect(useStudioStore.getState().activeId).toBe("data:tbl1");
    s.back();
    expect(useStudioStore.getState().activeId).toBe("el1");
    s.forward();
    s.forward();
    expect(useStudioStore.getState().activeId).toBe("data:tbl1");
    // Boundary no-ops
    s.forward();
    useStudioStore.setState({ cursor: 0 });
    s.back();

    // Activate & select
    s.activate("el1");
    s.select("el2");
    s.selectNode("node1");
    s.selectParameter("el1", "inputs", "param1");
    s.focusVariable("var1");
    s.setConfiguringService(true);

    // Close active and non-active elements
    s.closeElement("diag1"); // non-active
    s.activate("data:tbl1");
    s.closeElement("data:tbl1"); // active -> falls back to remaining
    s.closeElement("el1"); // last element -> activeId & selectedId null
    expect(useStudioStore.getState().activeId).toBeNull();
    expect(useStudioStore.getState().selectedId).toBeNull();
  });

  it("handles UI controls, debug state, test runner state, and bottom panel", () => {
    const s = useStudioStore.getState();
    s.setMobilePane("editor");
    s.setTreePanel("widgets");
    s.setViewport("mobile");
    s.setCanvasGridSize(16);
    s.setCanvasMode("select");
    s.toggleCanvasMode();
    expect(useStudioStore.getState().canvasMode).toBe("pan");
    s.toggleCanvasMode();
    expect(useStudioStore.getState().canvasMode).toBe("select");

    // Debug
    s.setDebugRole("role1");
    s.startDebug("RunFlow");
    s.pushDebugLine({ kind: "info", text: "step" } as never);
    s.setDebugTrace({ steps: [] } as never);
    s.finishDebug();
    expect(useStudioStore.getState().debugRunning).toBe(false);
    s.clearDebug();
    expect(useStudioStore.getState().debugLines).toEqual([]);

    // Run dialog & memory
    const req = { projectId: "p1", actionId: "a1" };
    s.openRunDialog(req);
    s.setLastRunRequest(req);
    s.rememberDebugInputs("p1:a1", { x: 1 });
    s.closeRunDialog();
    expect(useStudioStore.getState().pendingRun).toBeNull();

    // Sub-tabs & test results
    s.setSideSubTab("logic", "tests");
    s.setTestSuiteResult("suite1", { ok: true } as never);
    s.setTestRunning("suite1", true);
    s.setTestRunning("suite1", true); // duplicate no-op
    expect(useStudioStore.getState().runningTestIds).toEqual(["suite1"]);
    s.setTestRunning("suite1", false);
    expect(useStudioStore.getState().runningTestIds).toEqual([]);
    s.setTestRunError({ code: "ERR", message: "boom" });
    s.clearTestResults();

    // Bottom panel
    s.showBottom("migrations");
    s.toggleBottom();
    expect(useStudioStore.getState().bottomOpen).toBe(false);
    s.setBottomOpen(true);
    expect(useStudioStore.getState().bottomOpen).toBe(true);
  });
});
