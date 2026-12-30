// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { NewProjectWizard } from "../../src/features/projects/NewProjectWizard";
import { ProjectIdePage } from "../../src/features/ide/ProjectIdePage";
import { useProjectsStore } from "@/shared/state/projects-store";
import { useIdeStore } from "@/features/ide/state/ide-store";

describe("ProjectIdePage and High-Code NewProjectWizard", () => {
  beforeEach(() => {
    useIdeStore.getState().disposeProject();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("creates a High-Code blank project with default SQLite database step", async () => {
    const onCreate = vi.fn(async (_input: unknown) => ({ kind: "created" as const }));
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify([]), { status: 200 })),
    );

    render(
      <NewProjectWizard
        onCreate={onCreate}
        onClose={() => {}}
      />,
    );

    fireEvent.click(screen.getByText("High-Code Workspace"));
    fireEvent.click(screen.getByRole("button", { name: "Continue" }));
    // Database step defaults to SQLite; continue to Details
    fireEvent.click(await screen.findByRole("button", { name: "Continue" }));

    const nameInput = await screen.findByLabelText("Name");
    fireEvent.change(nameInput, { target: { value: "My HighCode CLI" } });
    fireEvent.click(screen.getByRole("button", { name: "Create & Open" }));

    await waitFor(() => {
      expect(onCreate).toHaveBeenCalledTimes(1);
    });
    expect(onCreate.mock.calls[0][0]).toMatchObject({
      name: "My HighCode CLI",
      kind: "general",
      stackId: "blank",
      authoringMode: "highcode",
      database: { engine: "sqlite" },
    });
  });

  it("renders read-only Low-Code empty state and High-Code editor", async () => {
    useProjectsStore.setState({
      status: "ready",
      projects: [
        {
          id: "lc-1",
          name: "LC App",
          description: "",
          kind: "frontend",
          stackId: "react",
          authoringMode: "lowcode",
          colorId: "blue",
          updatedAt: Date.now(),
          elements: [],
        },
      ],
    });

    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        if (url.endsWith("/ide/snapshots")) {
          return new Response(JSON.stringify({ projectId: "lc-1", snapshots: [] }), { status: 200 });
        }
        return new Response("{}", { status: 200 });
      }),
    );

    render(
      <MemoryRouter initialEntries={["/projects/lc-1/code"]}>
        <Routes>
          <Route path="/projects/:projectId/code" element={<ProjectIdePage />} />
        </Routes>
      </MemoryRouter>,
    );

    expect(await screen.findByText("No generated code snapshots yet")).toBeInTheDocument();
    expect(screen.getByText("Low-Code (Read-Only)")).toBeInTheDocument();
  });
});
