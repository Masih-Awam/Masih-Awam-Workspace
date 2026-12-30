// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { createProject } from "@/domain/factories";
import { LAYOUT_PATTERNS } from "@/domain/shadcn-patterns";
import type { ScreenElement } from "@/domain/model";
import { ContainerContentsEditor } from "@/features/studio/shell/ContainerContentsEditor";
import { useProjectsStore } from "@/shared/state/projects-store";

afterEach(() => {
  cleanup();
});

function setupStatCardsScreen() {
  const project = createProject({ name: "Stats App", description: "", kind: "frontend", stackId: "react", colorId: "zinc" });
  const statRow = LAYOUT_PATTERNS.find((p) => p.id === "stat-cards")!.build([]);
  const screenEl: ScreenElement = {
    id: "scr-1",
    name: "Dashboard",
    kind: "screen",
    route: "/",
    access: "anyone",
    inputs: [],
    outputs: [],
    locals: [],
    handlers: {},
    widgets: [statRow],
  };
  project.elements = [screenEl];
  useProjectsStore.setState({ projects: [project] });
  return { projectId: project.id, screenId: screenEl.id, statRow };
}

describe("ContainerContentsEditor", () => {
  it("edits KPI card label/value inline and adds or removes cards with grid column sync", () => {
    const { projectId, screenId, statRow } = setupStatCardsScreen();
    render(
      <ContainerContentsEditor
        projectId={projectId}
        ownerId={screenId}
        widget={statRow}
        classes={statRow.classes ?? ""}
      />,
    );

    expect(screen.getByText(/KPI Cards/)).toBeInTheDocument();
    const labelInput = screen.getByLabelText("Card 1 Label") as HTMLInputElement;
    expect(labelInput.value).toBe("Total Revenue");

    fireEvent.change(labelInput, { target: { value: "Net ARR" } });
    const updatedScreen = useProjectsStore
      .getState()
      .projects[0].elements.find((e): e is ScreenElement => e.id === screenId)!;
    expect(updatedScreen.widgets[0].children[0].children[0].props.text).toBe('"Net ARR"');

    // Add 4th card -> md:grid-cols-4
    fireEvent.click(screen.getByRole("button", { name: /Add card/i }));
    const afterAdd = useProjectsStore
      .getState()
      .projects[0].elements.find((e): e is ScreenElement => e.id === screenId)!;
    expect(afterAdd.widgets[0].children).toHaveLength(4);
    expect(afterAdd.widgets[0].classes).toContain("md:grid-cols-4");

    // Remove Card 2 from original 3-card widget -> 2 cards & md:grid-cols-2
    cleanup();
    useProjectsStore.setState((s) => ({
      projects: s.projects.map((p) =>
        p.id === projectId
          ? {
              ...p,
              elements: p.elements.map((e) => (e.id === screenId ? { ...e, widgets: [statRow] } : e)),
            }
          : p,
      ),
    }));
    render(
      <ContainerContentsEditor
        projectId={projectId}
        ownerId={screenId}
        widget={statRow}
        classes={statRow.classes ?? ""}
      />,
    );
    fireEvent.click(screen.getAllByRole("button", { name: /^Remove / })[1]);
    const afterRemove = useProjectsStore
      .getState()
      .projects[0].elements.find((e): e is ScreenElement => e.id === screenId)!;
    expect(afterRemove.widgets[0].children).toHaveLength(2);
    expect(afterRemove.widgets[0].classes).toContain("md:grid-cols-2");
  });
});
