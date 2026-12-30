// @vitest-environment jsdom
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ScreenElement } from "@/domain/model";
import type { Project } from "@/domain/project";

const { mockSelectNode, mockUpdateElement } = vi.hoisted(() => ({
  mockSelectNode: vi.fn(),
  mockUpdateElement: vi.fn(),
}));

vi.mock("@/features/studio/state/studio-store", () => ({
  useStudioStore: (selector: (s: unknown) => unknown) =>
    selector({
      selectedNodeId: null,
      selectNode: mockSelectNode,
    }),
}));

vi.mock("@/shared/state/projects-store", () => ({
  useProjectsStore: (selector: (s: unknown) => unknown) =>
    selector({
      updateElement: mockUpdateElement,
    }),
}));

import { NavigatorDrawer } from "@/features/studio/editors/ui/designer/NavigatorDrawer";

describe("NavigatorDrawer", () => {
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("renders nested widgets with tooltips and floating hover-only row actions", () => {
    const owner: ScreenElement = {
      id: "scr-1",
      kind: "screen",
      name: "Home",
      route: "/",
      access: "anyone",
      inputs: [],
      outputs: [],
      locals: [],
      handlers: {},
      widgets: [
        {
          id: "w-1",
          type: "container",
          name: "HeroSection",
          props: {},
          children: [
            {
              id: "w-2",
              type: "container",
              name: "ProductShowcaseCard",
              props: {},
              children: [
                {
                  id: "w-3",
                  type: "container",
                  name: "ShowcaseHeader",
                  props: {},
                  children: [
                    {
                      id: "w-4",
                      type: "container",
                      name: "ShowcaseLeft",
                      props: {},
                      children: [
                        { id: "w-5", type: "text", name: "TeamBadge", props: { text: '"ENG"' }, children: [] },
                      ],
                    },
                  ],
                },
              ],
            },
          ],
        },
      ],
    };

    const project: Project = {
      id: "proj-1",
      name: "Linear",
      description: "",
      kind: "frontend",
      stackId: "react",
      colorId: "blue",
      updatedAt: 1,
      elements: [owner],
    };

    render(<NavigatorDrawer project={project} owner={owner} onClose={vi.fn()} />);

    const leafBtn = screen.getByTitle(/^TeamBadge\b/);
    expect(leafBtn).toBeTruthy();

    const delBtn = screen.getByRole("button", { name: "Delete TeamBadge" });
    expect(delBtn.parentElement?.className).toContain("hidden");
    expect(delBtn.parentElement?.className).toContain("group-hover/row:flex");

    // group/row is on the row div, not on the parent <li>
    const rowDiv = leafBtn.parentElement;
    expect(rowDiv?.className).toContain("group/row");
    expect(rowDiv?.parentElement?.className).not.toContain("group/row");
  });
});
