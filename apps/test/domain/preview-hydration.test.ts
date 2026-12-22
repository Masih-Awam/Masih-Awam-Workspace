import { describe, expect, it } from "vitest";
import { previewScope } from "@/domain/preview";
import type { Project } from "@/domain/project";
import { startingValue } from "@/domain/run";

describe("startingValue and previewScope hydration", () => {
  it("hydrates primitive clientVariable values in startingValue", () => {
    expect(startingValue({ dataType: "text", value: "Hello Studio" }, [])).toBe("Hello Studio");
    expect(startingValue({ dataType: "integer", value: "42.9" }, [])).toBe(42);
    expect(startingValue({ dataType: "decimal", value: "3.14" }, [])).toBe(3.14);
    expect(startingValue({ dataType: "boolean", value: "true" }, [])).toBe(true);
    expect(startingValue({ dataType: "boolean", value: "false" }, [])).toBe(false);
  });

  it("loads list and structure JSON mock data into previewScope", () => {
    const project: Project = {
      id: "proj-1",
      name: "Studio",
      description: "",
      colorId: "blue",
      updatedAt: 0,
      kind: "frontend",
      stackId: "react-tailwind-shadcn",
      elements: [
        {
          id: "st-project",
          kind: "structure",
          name: "Project",
          layer: "logic",
          attributes: [
            { id: "a1", name: "Title", dataType: "text" },
            { id: "a2", name: "Photo", dataType: "text" },
          ],
        },
        {
          id: "var-all",
          kind: "clientVariable",
          name: "AllProjects",
          dataType: "list",
          item: { dataType: "structure", refStructureId: "st-project" },
          value: JSON.stringify([
            { Title: "Meridian Audio", Photo: "/api/v1/projects/proj-1/assets/meridian.webp" },
          ]),
        },
        {
          id: "sc-projects",
          kind: "screen",
          name: "Projects",
          route: "/projects",
          access: "anyone",
          inputs: [],
          outputs: [],
          locals: [],
          handlers: {},
          widgets: [],
        },
      ],
    };

    const screen = project.elements.find((el) => el.id === "sc-projects")!;
    const scope = previewScope(project, screen as Extract<typeof screen, { kind: "screen" }>);
    expect(scope.get("AllProjects")).toEqual([
      { Title: "Meridian Audio", Photo: "/api/v1/projects/proj-1/assets/meridian.webp" },
    ]);
  });
});
