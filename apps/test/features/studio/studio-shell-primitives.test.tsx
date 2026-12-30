// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";

const { mockStudioStore, mockProjectsStore } = vi.hoisted(() => ({
  mockStudioStore: vi.fn(),
  mockProjectsStore: vi.fn(),
}));

vi.mock("@/features/studio/state/studio-store", () => ({
  useStudioStore: (sel: (s: unknown) => unknown) => mockStudioStore(sel),
}));
vi.mock("@/shared/state/projects-store", () => ({
  useProjectsStore: (sel: (s: unknown) => unknown) => mockProjectsStore(sel),
}));

import { MobileNav } from "@/features/studio/shell/MobileNav";
import { UnsavedBar } from "@/features/studio/shell/UnsavedBar";
import { ReadOnly, Row } from "@/features/studio/shell/PropertyRow";
import type { Project } from "@/domain/project";

describe("studio shell primitives", () => {
  beforeEach(() => vi.clearAllMocks());
  afterEach(cleanup);

  it("renders PropertyRow", () => {
    render(
      <>
        <Row label="Id">
          <ReadOnly mono>abc-123</ReadOnly>
        </Row>
        <Row label="Name">
          <ReadOnly>Home</ReadOnly>
        </Row>
      </>,
    );
    expect(screen.getByText("abc-123")).toBeTruthy();
    expect(screen.getByText("Home")).toBeTruthy();
  });

  it("renders MobileNav and switches panes", () => {
    const setMobilePane = vi.fn();
    mockStudioStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ mobilePane: "editor", setMobilePane }),
    );
    render(<MobileNav issueCount={3} />);
    expect(screen.getByText("3")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Output/i }));
    expect(setMobilePane).toHaveBeenCalledWith("output");
  });

  it("renders UnsavedBar, saves via click or Ctrl+S, and confirms discard", () => {
    const saveProject = vi.fn().mockResolvedValue({ ok: true });
    const cancelProject = vi.fn();
    const baseProj = { id: "p1", name: "App", elements: [] } as unknown as Project;
    const editedProj = { id: "p1", name: "App Renamed", elements: [] } as unknown as Project;

    mockProjectsStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({
        pending: { p1: baseProj },
        saving: [],
        saveError: { p1: "Save failed" },
        conflicts: {},
        remoteVersion: {},
        remoteDeleted: {},
        saveProject,
        reloadProject: vi.fn().mockResolvedValue({ ok: true }),
        forceSaveProject: vi.fn().mockResolvedValue({ ok: true }),
        cancelProject,
      }),
    );

    render(<UnsavedBar project={editedProj} />);
    expect(screen.getByText("Unsaved changes")).toBeTruthy();
    expect(screen.getByRole("alert").textContent).toBe("Save failed");

    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    fireEvent.keyDown(window, { key: "s", ctrlKey: true });
    expect(saveProject).toHaveBeenCalledTimes(2);

    fireEvent.click(screen.getByRole("button", { name: "Discard" }));
    fireEvent.click(screen.getByRole("button", { name: "Discard changes" }));
    expect(cancelProject).toHaveBeenCalledWith("p1");
  });

  it("renders UnsavedBar conflict banner with Reload latest and Overwrite actions", () => {
    const reloadProject = vi.fn().mockResolvedValue({ ok: true });
    const forceSaveProject = vi.fn().mockResolvedValue({ ok: true });
    const baseProj = { id: "p1", name: "App", version: 1, elements: [] } as unknown as Project;
    const editedProj = { id: "p1", name: "App Local", version: 1, elements: [] } as unknown as Project;

    mockProjectsStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({
        pending: { p1: baseProj },
        saving: [],
        saveError: {},
        conflicts: {
          p1: {
            message: "This project was updated elsewhere. Reload the latest version or overwrite to resolve the conflict.",
            currentVersion: 3,
          },
        },
        remoteVersion: {},
        remoteDeleted: {},
        saveProject: vi.fn(),
        reloadProject,
        forceSaveProject,
        cancelProject: vi.fn(),
      }),
    );

    render(<UnsavedBar project={editedProj} />);
    expect(screen.getByRole("alert").textContent).toContain("Server version: v3");

    fireEvent.click(screen.getByRole("button", { name: "Overwrite" }));
    expect(forceSaveProject).toHaveBeenCalledWith("p1");

    fireEvent.click(screen.getByRole("button", { name: "Reload latest" }));
    expect(reloadProject).toHaveBeenCalledWith("p1");
  });
});
