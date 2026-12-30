// @vitest-environment jsdom
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { BlockElement, ScreenElement } from "@/domain/model";
import type { Project } from "@/domain/project";
import { parseProject } from "@/domain/projects-api";
import { addWidget } from "@/domain/widgets";
import { NavigatorDrawer } from "@/features/studio/editors/ui/designer/NavigatorDrawer";
import { useProjectsStore } from "@/shared/state/projects-store";

describe("parseProject and remote SSE widget normalization (LC-B11)", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    useProjectsStore.setState({
      projects: [],
      status: "ready",
      pending: {},
      saving: [],
      saveError: {},
      conflicts: {},
      remoteVersion: {},
    });
  });

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it("normalizes omitted children on both screen and block trees in parseProject", () => {
    const raw = {
      id: "proj-norm",
      name: "Norm",
      description: "",
      kind: "fullstack",
      stackId: "nextjs",
      colorId: "blue",
      updatedAt: 1,
      version: 2,
      elements: [
        {
          id: "scr-1",
          kind: "screen",
          name: "Items",
          route: "/items",
          access: "anyone",
          inputs: [],
          outputs: [],
          locals: [],
          handlers: {},
          widgets: [{ id: "empty-scr", name: "EmptyReview", props: {}, type: "container" }],
        },
        {
          id: "blk-1",
          kind: "block",
          name: "Header",
          inputs: [],
          outputs: [],
          locals: [],
          handlers: {},
          events: [],
          widgets: [{ id: "empty-blk", name: "EmptyBlockBox", props: {}, type: "container" }],
        },
      ],
    };

    const parsed = parseProject(raw);
    expect(parsed).not.toBeNull();
    const scr = parsed!.elements.find((e): e is ScreenElement => e.id === "scr-1")!;
    const blk = parsed!.elements.find((e): e is BlockElement => e.id === "blk-1")!;
    expect(scr.widgets[0].children).toEqual([]);
    expect(blk.widgets[0].children).toEqual([]);
  });

  it("syncs a remote v2 empty container without children and renders/inserts in NavigatorDrawer", async () => {
    const v1Screen: ScreenElement = {
      id: "scr-items",
      kind: "screen",
      name: "Items",
      route: "/items",
      access: "anyone",
      inputs: [],
      outputs: [],
      locals: [],
      handlers: {},
      widgets: [],
    };
    const v1Project: Project = {
      id: "proj-inv",
      name: "Inventory",
      description: "",
      kind: "fullstack",
      stackId: "nextjs",
      colorId: "blue",
      updatedAt: 100,
      version: 1,
      elements: [v1Screen],
    };
    useProjectsStore.setState({ projects: [v1Project], status: "ready" });

    const remoteV2 = {
      id: "proj-inv",
      name: "Inventory",
      description: "",
      kind: "fullstack",
      stackId: "nextjs",
      colorId: "blue",
      updatedAt: 200,
      version: 2,
      elements: [
        {
          id: "scr-items",
          kind: "screen",
          name: "Items",
          route: "/items",
          access: "anyone",
          inputs: [],
          outputs: [],
          locals: [],
          handlers: {},
          widgets: [{ id: "empty-review", name: "EmptyReview", props: {}, type: "container" }],
        },
        {
          id: "blk-card",
          kind: "block",
          name: "Card",
          inputs: [],
          outputs: [],
          locals: [],
          handlers: {},
          events: [],
          widgets: [{ id: "empty-blk", name: "EmptyBlockContainer", props: {}, type: "container" }],
        },
      ],
    };

    vi.stubGlobal(
      "fetch",
      vi.fn(async () => ({
        ok: true,
        status: 200,
        headers: new Headers({ etag: '"v2"', "content-type": "application/json" }),
        json: async () => remoteV2,
      })),
    );

    await act(async () => {
      await useProjectsStore.getState().handleRemoteProjectEvent("proj-inv", { type: "updated", version: 2 });
    });

    const synced = useProjectsStore.getState().projects.find((p) => p.id === "proj-inv")!;
    expect(synced.version).toBe(2);
    const syncedScreen = synced.elements.find((e): e is ScreenElement => e.id === "scr-items")!;
    const syncedBlock = synced.elements.find((e): e is BlockElement => e.id === "blk-card")!;
    expect(syncedScreen.widgets[0].children).toEqual([]);
    expect(syncedBlock.widgets[0].children).toEqual([]);

    render(<NavigatorDrawer project={synced} owner={syncedScreen} onClose={vi.fn()} />);
    expect(screen.getByTitle(/^EmptyReview\b/)).toBeTruthy();

    const inserted = addWidget(syncedScreen, "text", "empty-review");
    expect(inserted.owner.widgets[0].children).toHaveLength(1);
    expect(inserted.owner.widgets[0].children[0].type).toBe("text");
  });
});
