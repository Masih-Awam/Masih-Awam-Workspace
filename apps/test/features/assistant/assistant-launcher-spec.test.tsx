// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

const { mockAssistantStore, mockProjectsStore, mockAnnotationStore, mockCopyTextSafe } = vi.hoisted(() => ({
  mockAssistantStore: Object.assign(vi.fn(), { getState: vi.fn() }),
  mockProjectsStore: vi.fn(),
  mockAnnotationStore: vi.fn(),
  mockCopyTextSafe: vi.fn(),
}));

vi.mock("@/store/assistant-store", () => ({
  useAssistantStore: mockAssistantStore,
}));
vi.mock("@/store/projects-store", () => ({
  useProjectsStore: (sel: (s: unknown) => unknown) => mockProjectsStore(sel),
}));
vi.mock("@/store/annotation-store", () => ({
  useAnnotationStore: (sel: (s: unknown) => unknown) => mockAnnotationStore(sel),
  copyTextSafe: mockCopyTextSafe,
}));
vi.mock("@/features/assistant/AssistantChatPanel", () => ({
  Chat: ({ onOpenSpec }: { onOpenSpec: (phase: string) => void }) => (
    <button type="button" onClick={() => onOpenSpec("plan")}>
      MockChatOpenSpec
    </button>
  ),
}));
vi.mock("@/features/assistant/AssistantMessageParts", () => ({
  AssistantLogoMark: ({ className }: { className?: string }) => <svg className={className} />,
  ConnectPrompt: () => <div>MockConnectPrompt</div>,
}));

import { AssistantLauncher } from "@/features/assistant/AssistantLauncher";
import { AnnotateStrip, PanelMenu, SpecBar, SpecView } from "@/features/assistant/AssistantSpecPanel";
import { ComposerBar, ProjectContextChip } from "@/features/assistant/AssistantContextControls";

describe("AssistantSpecPanel & AssistantContextControls & AssistantLauncher", () => {
  const baseAssistantState = {
    status: { configured: true, connected: true, email: "u@example.com" },
    loadStatus: vi.fn().mockResolvedValue(undefined),
    loadConversations: vi.fn().mockResolvedValue(undefined),
    conversations: [
      { id: "c1", title: "First Chat", context: { mode: "planner", project: { id: "p1", name: "App1" } } },
    ],
    open: vi.fn().mockResolvedValue(undefined),
    remove: vi.fn().mockResolvedValue(undefined),
    disconnect: vi.fn().mockResolvedValue(undefined),
    startNew: vi.fn(),
    mode: "planner",
    project: { id: "p1", name: "App1", kind: "frontend" },
    referenceProjects: [],
    toggleReferenceProject: vi.fn(),
    syncRouteProject: vi.fn(),
    setProject: vi.fn(),
    sendExternalPrompt: vi.fn().mockResolvedValue(undefined),
    spec: {
      phase: "requirements",
      requirements: "Req text",
      design: "",
      plan: "",
      tasks: "",
    },
    panelOpen: false,
    setPanelOpen: vi.fn(),
    sending: false,
    approvalStatus: "idle",
    approve: vi.fn().mockResolvedValue(undefined),
    resumeBuild: vi.fn().mockResolvedValue(undefined),
    saveSpec: vi.fn().mockResolvedValue(true),
    activeId: null,
  };

  const baseProjectsState = {
    projects: [
      { id: "p1", name: "App1", kind: "frontend", tech: "react", elements: [] },
      { id: "p2", name: "Backend2", kind: "backend", tech: "nodejs", elements: [] },
    ],
    status: "ready",
    load: vi.fn().mockResolvedValue(undefined),
  };

  const baseAnnState = {
    previewContext: { projectId: "p1", projectName: "App1", projectKind: "frontend" },
    annotateMode: false,
    setAnnotateMode: vi.fn(),
    annotations: [
      { id: "a1", index: 1, screenName: "Home", screenRoute: "/", viewport: { width: 1280, height: 720 }, target: { selector: "#btn", classes: ["btn"], tag: "button", fullPath: "button#btn", rect: { x: 0, y: 0, width: 100, height: 32 }, point: { x: 10, y: 10, xPct: 10, yPct: 10 } }, comment: "Fix padding" },
    ],
    deleteAnnotation: vi.fn(),
    clearAnnotations: vi.fn(),
  };

  beforeEach(() => {
    vi.clearAllMocks();
    mockCopyTextSafe.mockResolvedValue(true);
    mockAssistantStore.mockImplementation((sel: (s: unknown) => unknown) => sel(baseAssistantState));
    mockAssistantStore.getState.mockReturnValue(baseAssistantState);
    mockProjectsStore.mockImplementation((sel: (s: unknown) => unknown) => sel(baseProjectsState));
    mockAnnotationStore.mockImplementation((sel: (s: unknown) => unknown) => sel(baseAnnState));
    vi.stubGlobal("URL", { createObjectURL: vi.fn(() => "blob:s"), revokeObjectURL: vi.fn() });
  });

  afterEach(cleanup);

  it("renders SpecBar, SpecView (empty, single, multi-tab + edit/copy/download), PanelMenu, and AnnotateStrip", async () => {
    const onToggle = vi.fn();
    const onApprove = vi.fn();
    const onReqChanges = vi.fn();
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => undefined);

    render(
      <>
        <SpecBar showSpec={false} onToggle={onToggle} onApproveTriggered={onApprove} />
        <SpecView spec={null} title="App1" onRequestChanges={onReqChanges} />
        <SpecView spec={baseAssistantState.spec as never} title="App1" onRequestChanges={onReqChanges} />
        <PanelMenu onOpenConversation={vi.fn()} />
        <AnnotateStrip onCollapsePanel={vi.fn()} />
      </>,
    );

    expect(screen.getByText(/Nothing written yet/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Spec" }));
    expect(onToggle).toHaveBeenCalled();

    // Edit spec, save, copy, download, request changes
    fireEvent.click(screen.getByRole("button", { name: "Edit spec" }));
    fireEvent.change(screen.getByLabelText("Edit Implementation Plan specification"), { target: { value: "Updated plan" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(baseAssistantState.saveSpec).toHaveBeenCalledWith("requirements", "Updated plan"));

    fireEvent.click(screen.getByRole("button", { name: "Copy the spec" }));
    fireEvent.click(screen.getByRole("button", { name: "Download the spec" }));
    expect(clickSpy).toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Request changes" }));
    expect(onReqChanges).toHaveBeenCalled();

    // AnnotateStrip actions
    fireEvent.click(screen.getByRole("button", { name: /Annotate/i }));
    expect(baseAnnState.setAnnotateMode).toHaveBeenCalledWith(true);
    fireEvent.click(screen.getByTitle("View UI annotations"));
    expect(screen.getByText("Fix padding")).toBeTruthy();
    fireEvent.click(screen.getByTitle("Copy all annotations as Markdown"));
    fireEvent.click(screen.getByTitle("Send all annotations to chat"));
    expect(baseAssistantState.sendExternalPrompt).toHaveBeenCalled();
    expect(baseAnnState.clearAnnotations).toHaveBeenCalled();
    clickSpy.mockRestore();
  });

  it("renders ProjectContextChip in unlocked and route-locked states", () => {
    const { rerender } = render(
      <MemoryRouter initialEntries={["/projects"]}>
        <ComposerBar />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole("button", { name: /App1/i }));
    fireEvent.click(screen.getByRole("tab", { name: "References" }));
    fireEvent.click(screen.getByRole("button", { name: /Backend2/i }));
    expect(baseAssistantState.toggleReferenceProject).toHaveBeenCalled();

    fireEvent.click(screen.getByRole("tab", { name: "Switch project" }));
    fireEvent.click(screen.getByRole("button", { name: "Clear selected project" }));
    expect(baseAssistantState.syncRouteProject).toHaveBeenCalledWith(null);

    // No project selected state
    mockAssistantStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ ...baseAssistantState, project: null }),
    );
    rerender(
      <MemoryRouter initialEntries={["/projects"]}>
        <ProjectContextChip />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole("button", { name: /Choose a project/i }));
    fireEvent.change(screen.getByLabelText("Search projects"), { target: { value: "Backend2" } });
    fireEvent.click(screen.getByRole("button", { name: /Backend2/i }));
    expect(baseAssistantState.syncRouteProject).toHaveBeenCalledWith({
      id: "p2",
      name: "Backend2",
      kind: "backend",
    });
  });

  it("renders AssistantLauncher pill, opens panel, toggles expand/spec, and closes", () => {
    const setPanelOpen = vi.fn();
    mockAssistantStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ ...baseAssistantState, panelOpen: false, setPanelOpen }),
    );
    const { rerender } = render(
      <MemoryRouter initialEntries={["/projects"]}>
        <AssistantLauncher />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Open Masih Awam Assistant" }));
    expect(setPanelOpen).toHaveBeenCalledWith(true);

    mockAssistantStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ ...baseAssistantState, panelOpen: true, setPanelOpen }),
    );
    rerender(
      <MemoryRouter initialEntries={["/projects"]}>
        <AssistantLauncher />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Expand panel" }));
    fireEvent.click(screen.getByRole("button", { name: "Restore panel size" }));
    fireEvent.click(screen.getByRole("button", { name: "MockChatOpenSpec" }));
    expect(screen.getByRole("button", { name: "Edit spec" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "New chat" }));
    expect(baseAssistantState.startNew).toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Close the assistant" }));
    expect(setPanelOpen).toHaveBeenCalledWith(false);
  });
});
