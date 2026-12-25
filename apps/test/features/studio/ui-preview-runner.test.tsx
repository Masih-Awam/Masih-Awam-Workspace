// @vitest-environment jsdom
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { buildElement, createProject } from "@/domain/factories";
import type { ClientActionElement, ScreenElement, VariableElement } from "@/domain/model";
import { useLocalPreviewRuntime } from "@/features/studio/editors/ui/use-preview-runner";

describe("useLocalPreviewRuntime", () => {
  afterEach(() => {
    cleanup();
  });
  it("runs a screen lifecycle action when in-app preview starts", async () => {
    const project = createProject({ name: "Inventory", description: "", kind: "frontend", stackId: "react", colorId: "emerald" });
    const loaded = { ...(buildElement("clientVariable", "Loaded") as VariableElement), id: "loaded-var" };
    const screenElement: ScreenElement = {
      ...(buildElement("screen", "StockList") as ScreenElement),
      id: "stock-list",
      handlers: { onInitialize: "load-stock" },
    };
    const action: ClientActionElement = {
      ...(buildElement("clientAction", "LoadStock") as ClientActionElement),
      id: "load-stock",
      nodes: [
        { id: "start", type: "start", name: "Start", x: 0, y: 0, props: {}, assignments: [] },
        {
          id: "assign",
          type: "assign",
          name: "Assign",
          x: 100,
          y: 0,
          props: {},
          assignments: [{ id: "set-loaded", variableId: loaded.id, value: '"loaded"' }],
        },
        { id: "end", type: "end", name: "End", x: 200, y: 0, props: {}, assignments: [] },
      ],
      edges: [
        { id: "start-assign", from: "start", port: "out", to: "assign" },
        { id: "assign-end", from: "assign", port: "out", to: "end" },
      ],
    };
    project.elements.push(screenElement, loaded, action);

    const { result, unmount } = renderHook(() =>
      useLocalPreviewRuntime(project, screenElement, [project], true, vi.fn(), vi.fn()),
    );

    await waitFor(() => expect(result.current.state.get(loaded.id)).toBe("loaded"));
    unmount();
  });

  it("surfaces runFlow errorMessage via onFeedback when an action fails", async () => {
    const project = createProject({ name: "Inventory", description: "", kind: "frontend", stackId: "react", colorId: "emerald" });
    const screenElement: ScreenElement = {
      ...(buildElement("screen", "StockList") as ScreenElement),
      id: "stock-list",
    };
    const failingAction: ClientActionElement = {
      ...(buildElement("clientAction", "SaveItem") as ClientActionElement),
      id: "save-item",
      nodes: [
        { id: "start", type: "start", name: "Start", x: 0, y: 0, props: {}, assignments: [] },
        { id: "raise", type: "raiseException", name: "Fail", x: 100, y: 0, props: { message: '"Save failed"' }, assignments: [] },
      ],
      edges: [{ id: "start-raise", from: "start", port: "out", to: "raise" }],
    };
    project.elements.push(screenElement, failingAction);

    const onFeedback = vi.fn();
    const { result, unmount } = renderHook(() =>
      useLocalPreviewRuntime(project, screenElement, [project], true, onFeedback, vi.fn()),
    );

    await act(async () => {
      await result.current.runAction("save-item");
    });
    await waitFor(() => expect(onFeedback).toHaveBeenCalledWith("Save failed"));
    unmount();
  });
});
