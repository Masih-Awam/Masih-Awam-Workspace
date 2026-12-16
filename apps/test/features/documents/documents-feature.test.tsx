// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

const { mockDocsApi, mockProjectsStore, mockAssistantStore } = vi.hoisted(() => ({
  mockDocsApi: {
    listDocuments: vi.fn(),
    getDocument: vi.fn(),
    deleteDocument: vi.fn(),
  },
  mockProjectsStore: vi.fn(),
  mockAssistantStore: vi.fn(),
}));

vi.mock("@/adapters/documents-api", () => mockDocsApi);
vi.mock("@/store/projects-store", () => ({
  useProjectsStore: (sel: (s: unknown) => unknown) => mockProjectsStore(sel),
}));
vi.mock("@/store/assistant-store", () => ({
  useAssistantStore: (sel: (s: unknown) => unknown) => mockAssistantStore(sel),
}));
vi.mock("@/components/theme-toggle", () => ({
  ThemeToggle: () => <button type="button">Theme</button>,
}));
vi.mock("@/components/user-menu", () => ({
  UserMenu: () => <button type="button">User</button>,
}));

import { downloadDocument } from "@/features/documents/download";
import { DocumentViewer } from "@/features/documents/DocumentViewer";
import { PlanBuildPanel } from "@/features/documents/PlanBuildPanel";
import { MessageDocuments } from "@/features/documents/MessageDocuments";
import { LibraryPage } from "@/features/documents/LibraryPage";
import type { DocumentSummary } from "@/domain/documents";

const docResearch: DocumentSummary = {
  id: "d1",
  kind: "research",
  name: "research.md",
  title: "Auth Research",
  project_id: "p1",
  conversation_id: "c1",
  message_id: "m1",
  mime_type: "text/markdown",
  size: 512,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

const docPlan: DocumentSummary = {
  id: "d2",
  kind: "plan",
  name: "plan.md",
  title: "Build Plan",
  project_id: "",
  conversation_id: "c1",
  message_id: "m1",
  mime_type: "text/markdown",
  size: 2048,
  created_at: "2026-01-02T00:00:00Z",
  updated_at: "2026-01-02T00:00:00Z",
};

describe("downloadDocument", () => {
  it("creates object URL, clicks anchor, removes it, and revokes URL", () => {
    vi.useFakeTimers();
    const createUrl = vi.fn(() => "blob:test-1");
    const revokeUrl = vi.fn();
    vi.stubGlobal("URL", { createObjectURL: createUrl, revokeObjectURL: revokeUrl });
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => undefined);

    downloadDocument({ kind: "plan", title: "My Plan" }, "# Plan");
    expect(createUrl).toHaveBeenCalledTimes(1);
    expect(clickSpy).toHaveBeenCalledTimes(1);
    vi.runAllTimers();
    expect(revokeUrl).toHaveBeenCalledWith("blob:test-1");
    clickSpy.mockRestore();
    vi.useRealTimers();
  });
});

describe("DocumentViewer", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.stubGlobal("URL", { createObjectURL: vi.fn(() => "blob:x"), revokeObjectURL: vi.fn() });
  });
  afterEach(cleanup);

  it("loads markdown document, downloads, and closes", async () => {
    mockDocsApi.getDocument.mockResolvedValueOnce({ ...docResearch, content: "# Hello [Link](https://example.com)" });
    const onClose = vi.fn();
    render(<DocumentViewer summary={docResearch} onClose={onClose} />);
    expect(screen.getByText("Opening…")).toBeTruthy();

    await waitFor(() => expect(screen.getByText(/Hello/)).toBeTruthy());
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => undefined);
    fireEvent.click(screen.getByRole("button", { name: /Download \.md/i }));
    expect(clickSpy).toHaveBeenCalled();
    clickSpy.mockRestore();

    fireEvent.click(screen.getAllByRole("button", { name: "Close" })[0]!);
    expect(onClose).toHaveBeenCalled();
  });

  it("shows error when getDocument fails", async () => {
    mockDocsApi.getDocument.mockRejectedValueOnce(new Error("Read failed"));
    render(<DocumentViewer summary={docResearch} onClose={vi.fn()} />);
    await waitFor(() => expect(screen.getByRole("alert").textContent).toBe("Read failed"));
  });
});

describe("PlanBuildPanel & MessageDocuments", () => {
  beforeEach(() => vi.clearAllMocks());
  afterEach(cleanup);

  it("renders PlanBuildPanel in idle, building, failed, and done states", () => {
    const buildPlan = vi.fn();
    const stop = vi.fn();

    const setState = (state: Record<string, unknown>) =>
      mockAssistantStore.mockImplementation((sel: (s: unknown) => unknown) => sel(state));

    setState({ planBuild: null, sending: false, project: null, buildPlan, stop });
    const { rerender } = render(<PlanBuildPanel doc={docPlan} />);
    const btn = screen.getByRole("button", { name: /Approve and build/i }) as HTMLButtonElement;
    expect(btn.disabled).toBe(true);

    setState({ planBuild: null, sending: false, project: { id: "p1", name: "App" }, buildPlan, stop });
    rerender(<PlanBuildPanel doc={docPlan} />);
    fireEvent.click(screen.getByRole("button", { name: /Approve and build/i }));
    expect(buildPlan).toHaveBeenCalledWith("d2");

    setState({
      planBuild: { documentId: "d2", status: "building", current: "Home", built: ["Login"], total: 2, index: 1 },
      sending: true,
      project: { id: "p1", name: "App" },
      buildPlan,
      stop,
    });
    rerender(<PlanBuildPanel doc={docPlan} />);
    expect(screen.getByText(/Built: Login/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Stop/i }));
    expect(stop).toHaveBeenCalled();

    setState({
      planBuild: { documentId: "d2", status: "failed", current: "Home", built: ["Login"], total: 2, index: 1, error: "Boom" },
      sending: false,
      project: { id: "p1", name: "App" },
      buildPlan,
      stop,
    });
    rerender(<PlanBuildPanel doc={docPlan} />);
    expect(screen.getByRole("button", { name: /Continue building/i })).toBeTruthy();

    setState({
      planBuild: { documentId: "d2", status: "done", current: null, built: ["Login", "Home"], total: 2, index: 2 },
      sending: false,
      project: { id: "p1", name: "App" },
      buildPlan,
      stop,
    });
    rerender(<PlanBuildPanel doc={docPlan} />);
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("renders MessageDocuments null when empty and opens viewer when clicked", async () => {
    mockAssistantStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ documentsByMessage: {}, planBuild: null, sending: false, project: { id: "p1", name: "App" }, buildPlan: vi.fn(), stop: vi.fn() }),
    );
    const { container, rerender } = render(<MessageDocuments messageId="m0" />);
    expect(container.firstChild).toBeNull();

    mockAssistantStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({
        documentsByMessage: { m1: [docResearch, docPlan] },
        planBuild: null,
        sending: false,
        project: { id: "p1", name: "App" },
        buildPlan: vi.fn(),
        stop: vi.fn(),
      }),
    );
    mockDocsApi.getDocument.mockResolvedValueOnce({ ...docResearch, content: "Body" });
    rerender(<MessageDocuments messageId="m1" />);
    fireEvent.click(screen.getByRole("button", { name: /Auth Research/i }));
    await waitFor(() => expect(screen.getByText("Body")).toBeTruthy());
    fireEvent.click(screen.getAllByRole("button", { name: "Close" })[0]!);
  });
});

describe("LibraryPage", () => {
  const loadProjects = vi.fn().mockResolvedValue(undefined);
  const projectsState = { projects: [{ id: "p1", name: "App One" }], load: loadProjects };
  beforeEach(() => {
    vi.clearAllMocks();
    mockDocsApi.listDocuments.mockResolvedValue([]);
    mockProjectsStore.mockImplementation((sel: (s: unknown) => unknown) => sel(projectsState));
  });
  afterEach(cleanup);

  it("handles error + retry, filtering, download failure, viewer, and delete confirmation", async () => {
    mockDocsApi.listDocuments.mockRejectedValueOnce(new Error("DB error"));
    render(
      <MemoryRouter>
        <LibraryPage />
      </MemoryRouter>,
    );
    await waitFor(() => expect(screen.getByRole("alert").textContent).toContain("DB error"));

    mockDocsApi.listDocuments.mockResolvedValueOnce([docResearch, docPlan]);
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(screen.getByText("Auth Research")).toBeTruthy());

    // Filter by kind and project
    fireEvent.click(screen.getByRole("button", { name: "Plans" }));
    expect(screen.queryByText("Auth Research")).toBeNull();
    expect(screen.getByText("Build Plan")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "All" }));
    fireEvent.change(screen.getByLabelText("Project"), { target: { value: "p1" } });
    expect(screen.queryByText("Build Plan")).toBeNull();
    fireEvent.change(screen.getByLabelText("Project"), { target: { value: "all" } });

    // Download error notice
    mockDocsApi.getDocument.mockRejectedValueOnce(new Error("Download failed"));
    fireEvent.click(screen.getByRole("button", { name: "Download Auth Research" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toBe("Download failed"));

    // Open viewer
    mockDocsApi.getDocument.mockResolvedValueOnce({ ...docResearch, content: "Details" });
    fireEvent.click(screen.getByText("Auth Research"));
    await waitFor(() => expect(screen.getByText("Details")).toBeTruthy());
    fireEvent.click(screen.getAllByRole("button", { name: "Close" })[0]!);

    // Delete failure then success
    fireEvent.click(screen.getByRole("button", { name: "Delete Auth Research" }));
    mockDocsApi.deleteDocument.mockRejectedValueOnce(new Error("Cannot delete"));
    fireEvent.click(screen.getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toBe("Cannot delete"));

    mockDocsApi.deleteDocument.mockResolvedValueOnce(undefined);
    fireEvent.click(screen.getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(screen.queryByText("Auth Research")).toBeNull());
  });
});
