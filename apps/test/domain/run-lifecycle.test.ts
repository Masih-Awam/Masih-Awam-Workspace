import { describe, expect, it, vi } from "vitest";
import type { UiElement } from "@/domain/model";
import type { Project } from "@/domain/project";

const mocks = vi.hoisted(() => ({
  runFlow: vi.fn(),
}));

vi.mock("@/domain/run", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/domain/run")>();
  return { ...actual, runFlow: mocks.runFlow };
});

import { runAfterFetch, runDestroy, runLifecycle, runParametersChanged } from "@/domain/run-lifecycle";

const makeProject = (actions: string[]): Project =>
  ({
    id: "p1",
    name: "App",
    kind: "frontend",
    stackId: "react",
    colorId: "amber",
    description: "",
    updatedAt: 1,
    elements: actions.map((id) => ({ id, kind: "clientAction", name: id, ownerId: "scr-1", nodes: [] })),
  }) as unknown as Project;

const owner: UiElement = {
  id: "scr-1",
  kind: "screen",
  name: "Home",
  route: "/",
  widgets: [],
  inputs: [{ id: "in-1", name: "userId", dataType: "text" }],
  locals: [],
  handlers: {
    onInitialize: "act-init",
    onReady: "act-ready",
    onAfterFetch: "act-fetch",
    onDestroy: "act-destroy",
    onParametersChanged: "act-params",
  },
} as unknown as UiElement;

describe("run-lifecycle", () => {
  it("runLifecycle initializes inputs, runs handlers in order, and stops on failure", async () => {
    mocks.runFlow.mockResolvedValue(true);
    const lines: string[] = [];
    const ok = await runLifecycle(makeProject(["act-init", "act-ready"]), owner, {
      inputs: { userId: "u-1" },
      onLine: (l) => lines.push(l.text),
    });
    expect(ok).toBe(true);
    expect(lines).toContain("Home is done.");

    mocks.runFlow.mockResolvedValueOnce(false);
    expect(
      await runLifecycle(makeProject(["act-init"]), owner, { onLine: () => {} }),
    ).toBe(false);
  });

  it("runAfterFetch, runDestroy, and runParametersChanged handle missing and present handlers", async () => {
    const emptyProj = makeProject([]);
    expect(await runAfterFetch(emptyProj, owner, { onLine: () => {} })).toBe(true);
    expect(await runDestroy(emptyProj, owner, { onLine: () => {} })).toBe(true);
    expect(await runParametersChanged(emptyProj, owner, { onLine: () => {} })).toBe(true);

    mocks.runFlow.mockResolvedValue(true);
    const fullProj = makeProject(["act-fetch", "act-destroy", "act-params"]);
    expect(await runAfterFetch(fullProj, owner, { onLine: () => {} })).toBe(true);
    expect(await runDestroy(fullProj, owner, { onLine: () => {} })).toBe(true);
    expect(
      await runParametersChanged(fullProj, owner, { inputs: { userId: "u-2", other: "x" }, onLine: () => {} }),
    ).toBe(true);
  });
});
