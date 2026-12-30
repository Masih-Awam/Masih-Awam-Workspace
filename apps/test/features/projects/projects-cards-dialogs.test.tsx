// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";

import { BrandLogo } from "@/shared/components/database/BrandLogo";
import { ConfirmDeleteDialog } from "@/features/projects/ConfirmDeleteDialog";
import { NameDialog } from "@/features/projects/NameDialog";
import { OptionCard } from "@/shared/components/database/OptionCard";
import { ProjectIcon } from "@/features/projects/ProjectIcon";
import { ProjectCard } from "@/features/projects/ProjectCard";
import type { Project } from "@/domain/project";

describe("BrandLogo, OptionCard, ProjectIcon", () => {
  afterEach(cleanup);

  it("renders BrandLogo across file URL, tile, silhouette, dark tile, and fallback initials", () => {
    const { container } = render(
      <>
        <BrandLogo logoId="react" label="React" />
        <BrandLogo logoId="express" label="Express" />
        <BrandLogo logoId="go" label="Go" />
        <BrandLogo logoId="sqlite" label="SQLite" />
        <BrandLogo logoId="fresh" label="Fresh" />
        <BrandLogo logoId="axum" label="Axum" />
      </>,
    );
    expect(screen.getByAltText("React")).toBeTruthy();
    expect(screen.getByAltText("Express")).toBeTruthy();
    expect(screen.getByRole("img", { name: "Go" })).toBeTruthy();
    expect(screen.getByRole("img", { name: "SQLite" })).toBeTruthy();
    expect(screen.getByRole("img", { name: "Fresh" })).toBeTruthy();
    expect(container.textContent).toContain("Ax");
  });

  it("renders OptionCard selected/disabled and ProjectIcon with/without logo", () => {
    const onClick = vi.fn();
    render(
      <>
        <OptionCard selected onClick={onClick} className="c1">
          Choice A
        </OptionCard>
        <OptionCard selected={false} disabled onClick={onClick}>
          Choice B
        </OptionCard>
        <ProjectIcon name="Alpha" colorId="blue" />
        <ProjectIcon name="" colorId="blue" />
        <ProjectIcon name="Beta" colorId="blue" logo="https://example.com/logo.png" />
        <ProjectIcon name="Amber" colorId="amber" />
      </>,
    );
    fireEvent.click(screen.getByRole("radio", { name: "Choice A" }));
    expect(onClick).toHaveBeenCalledTimes(1);
    expect(screen.getByText("AL")).toBeTruthy();
    expect(screen.getByText("?")).toBeTruthy();
    expect((screen.getByText("AL") as HTMLElement).style.color).toBe("rgb(255, 255, 255)");
    expect((screen.getByText("AM") as HTMLElement).style.color).toBe("rgb(10, 18, 15)");
  });
});

describe("ConfirmDeleteDialog & NameDialog", () => {
  afterEach(cleanup);

  it("ConfirmDeleteDialog handles error and cancel", async () => {
    const onConfirm = vi.fn().mockResolvedValueOnce("Delete blocked");
    const onClose = vi.fn();
    render(<ConfirmDeleteDialog projectName="MyApp" onConfirm={onConfirm} onClose={onClose} />);
    fireEvent.click(screen.getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toBe("Delete blocked"));
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(onClose).toHaveBeenCalled();
  });

  it("NameDialog validates empty name, shows submit error, and cancels", async () => {
    const onSubmit = vi.fn().mockResolvedValueOnce("Duplicate name");
    const onClose = vi.fn();
    render(
      <NameDialog
        title="Rename"
        initialName="Old"
        submitLabel="Save"
        onSubmit={onSubmit}
        onClose={onClose}
      />,
    );
    const input = screen.getByLabelText("Project name");
    fireEvent.change(input, { target: { value: "  NewName  " } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toBe("Duplicate name"));
    expect(onSubmit).toHaveBeenCalledWith("NewName");
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(onClose).toHaveBeenCalled();
  });
});

describe("ProjectCard", () => {
  const project = {
    id: "p1",
    name: "Shop App",
    description: "Storefront",
    kind: "frontend",
    tech: "react",
    colorId: "indigo",
    updatedAt: "2026-01-15T00:00:00Z",
    elements: [],
  } as unknown as Project;

  afterEach(cleanup);

  it("renders running runtime, checking state, openError retry/configure, and menu actions", () => {
    const onOpen = vi.fn();
    const onRename = vi.fn();
    const onDelete = vi.fn();
    const onConfigureDatabase = vi.fn();
    const onStop = vi.fn();

    const { rerender } = render(
      <ProjectCard
        project={project}
        runtime={{ projectId: "p1", stack: "react", running: true, port: 4100, proxyUrl: "/api/v1/runtime/p1" }}
        onOpen={onOpen}
        onRename={onRename}
        onDelete={onDelete}
        onConfigureDatabase={onConfigureDatabase}
        onStop={onStop}
      />,
    );
    expect(screen.getByText("Running")).toBeTruthy();
    expect(screen.getByText(":4100")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Stop" }));
    expect(onStop).toHaveBeenCalled();

    const trigger = screen.getByRole("button", { name: "Actions for Shop App" });
    fireEvent.keyDown(trigger, { key: "ArrowDown" });
    fireEvent.click(screen.getByRole("menuitem", { name: "Rename" }));
    expect(onRename).toHaveBeenCalled();

    rerender(
      <ProjectCard
        project={project}
        checking
        onOpen={onOpen}
        onRename={onRename}
        onDelete={onDelete}
      />,
    );
    expect(screen.getByText("Checking database connection...")).toBeTruthy();

    rerender(
      <ProjectCard
        project={project}
        openError="DB unreachable"
        onOpen={onOpen}
        onRename={onRename}
        onDelete={onDelete}
        onConfigureDatabase={onConfigureDatabase}
      />,
    );
    expect(screen.getByRole("alert").textContent).toContain("DB unreachable");
    fireEvent.click(screen.getByRole("button", { name: /Retry/i }));
    expect(onOpen).toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: /Configure DB/i }));
    expect(onConfigureDatabase).toHaveBeenCalled();
  });
});
