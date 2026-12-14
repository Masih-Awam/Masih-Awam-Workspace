import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ProjectContextChip } from "@/features/assistant/AssistantContextControls";

const mockAssistantState = {
  project: null as { id: string; name: string; kind?: string } | null,
  sending: false,
  referenceProjects: [] as { id: string; name: string; kind?: string }[],
  toggleReferenceProject: vi.fn(),
  syncRouteProject: vi.fn((next: { id: string; name: string; kind?: string } | null) => {
    mockAssistantState.project = next;
  }),
};

const mockProjectsState = {
  projects: [] as { id: string; name: string; kind: string }[],
  load: vi.fn(),
};

vi.mock("@/store/assistant-store", () => ({
  useAssistantStore: (selector: (s: typeof mockAssistantState) => unknown) => selector(mockAssistantState),
}));

vi.mock("@/store/projects-store", () => ({
  useProjectsStore: (selector: (s: typeof mockProjectsState) => unknown) => selector(mockProjectsState),
}));

function renderChip(pathname: string): string {
  return renderToStaticMarkup(
    createElement(
      MemoryRouter,
      { initialEntries: [pathname] },
      createElement(ProjectContextChip),
    ),
  );
}

describe("ProjectContextChip", () => {
  beforeEach(() => {
    mockAssistantState.project = null;
    mockAssistantState.sending = false;
    mockAssistantState.referenceProjects = [];
    mockProjectsState.projects = [];
    vi.clearAllMocks();
  });

  it("renders 'Choose a project' with aria-expanded=false when no project is selected on /projects", () => {
    const html = renderChip("/projects");
    expect(html).toContain("Choose a project");
    expect(html).toContain('aria-expanded="false"');
    expect(html).toContain('aria-haspopup="dialog"');
  });

  it("allows switching project when a project is selected outside Studio on /projects", () => {
    mockAssistantState.project = { id: "p1", name: "Shop", kind: "frontend" };
    const html = renderChip("/projects");
    expect(html).toContain("Shop");
    expect(html).toContain("Click to switch project or attach read-only references.");
    expect(html).not.toContain("Bound to");
    expect(html).not.toContain("Open another project");
  });

  it("locks the project picker when inside Studio on /projects/:projectId", () => {
    mockAssistantState.project = { id: "p1", name: "Shop", kind: "frontend" };
    const html = renderChip("/projects/p1");
    expect(html).toContain("Shop");
    expect(html).toContain("Bound to Shop (open in Studio). Click to attach read-only reference projects.");
  });
});
