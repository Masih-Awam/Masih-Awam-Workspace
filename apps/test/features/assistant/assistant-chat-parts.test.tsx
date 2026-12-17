// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

const { mockAssistantStore, mockProjectsStore } = vi.hoisted(() => ({
  mockAssistantStore: Object.assign(vi.fn(), { getState: vi.fn() }),
  mockProjectsStore: vi.fn(),
}));

vi.mock("@/store/assistant-store", () => ({
  useAssistantStore: mockAssistantStore,
}));
vi.mock("@/store/projects-store", () => ({
  useProjectsStore: (sel: (s: unknown) => unknown) => mockProjectsStore(sel),
}));
vi.mock("@/features/documents/MessageDocuments", () => ({
  MessageDocuments: ({ messageId }: { messageId: string }) => <div data-testid={`docs-${messageId}`} />,
}));

import { AssistantLogoMark, Bubble, InlineNotice, QuestionCard } from "@/features/assistant/AssistantMessageParts";
import { Chat } from "@/features/assistant/AssistantChatPanel";

describe("AssistantMessageParts", () => {
  const baseAssistant = {
    project: { id: "p1", name: "App1", kind: "frontend" },
    spec: null,
    sending: false,
    applyScreens: vi.fn(),
    approvalStatus: "idle",
    resumeBuild: vi.fn(),
  };

  beforeEach(() => {
    vi.clearAllMocks();
    mockAssistantStore.mockImplementation((sel: (s: unknown) => unknown) => sel(baseAssistant));
    mockProjectsStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ projects: [{ id: "p1", name: "App1", kind: "frontend", elements: [] }] }),
    );
  });

  afterEach(cleanup);

  it("renders AssistantLogoMark, InlineNotice, and Bubble variants", () => {
    render(
      <>
        <AssistantLogoMark className="size-8" />
        <InlineNotice tone="warning" title="Warn" reason="Details" actions={<button type="button">Fix</button>} />
        <Bubble role="user" content="[Approved — start building]" />
        <Bubble role="user" content="Hello user" />
        <Bubble messageId="m1" role="assistant" content="Hi **there**" isLatestApplied />
        <Bubble role="assistant" content="Thinking" pending />
      </>,
    );
    expect(screen.getByText("Warn")).toBeTruthy();
    expect(screen.getByText("Approved — start building")).toBeTruthy();
    expect(screen.getByText("Hello user")).toBeTruthy();
    expect(screen.getByTestId("docs-m1")).toBeTruthy();
  });

  it("renders QuestionCard and submits selected option or custom answer", () => {
    const onSubmit = vi.fn();
    render(
      <QuestionCard
        disabled={false}
        questions={[
          {
            question: "Pick style",
            options: ["Minimal (Recommended)", "Bold"],
          },
        ]}
        onSubmit={onSubmit}
      />,
    );
    fireEvent.click(screen.getByText(/Minimal/));
    fireEvent.click(screen.getByRole("button", { name: "Submit answers" }));
    expect(onSubmit).toHaveBeenCalledTimes(1);
  });
});

describe("Chat", () => {
  const baseChatState = {
    mode: "chat",
    activeId: "c1",
    project: { id: "p1", name: "App1", kind: "frontend" },
    referenceProjects: [],
    toggleReferenceProject: vi.fn(),
    syncRouteProject: vi.fn(),
    spec: null,
    approvalStatus: "idle",
    messages: [],
    draft: null,
    activity: "Thinking...",
    activitySteps: ["Step 1", "Thinking..."],
    sending: false,
    error: null,
    imageIssue: null,
    continueWithoutImages: vi.fn(),
    retryWithImages: vi.fn(),
    dismissImageIssue: vi.fn(),
    send: vi.fn(),
    approve: vi.fn(),
    resumeBuild: vi.fn(),
    stop: vi.fn(),
    composerDraft: null,
    setComposerDraft: vi.fn(),
    composerInput: "Build home",
    setComposerInput: vi.fn(),
    lastFailedInput: null,
    retryLastFailed: vi.fn(),
    blockedIssues: [],
    fixBlockedIssues: vi.fn(),
    fixAllDiagnostics: vi.fn(),
    candidateStale: false,
    discardStaleCandidate: vi.fn(),
    revalidateRetained: vi.fn(),
    pendingApproval: null,
    approvePendingModel: vi.fn(),
    rejectPendingModel: vi.fn(),
  };

  beforeEach(() => {
    vi.clearAllMocks();
    mockAssistantStore.mockImplementation((sel: (s: unknown) => unknown) => sel(baseChatState));
    mockAssistantStore.getState.mockReturnValue(baseChatState);
    mockProjectsStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ projects: [{ id: "p1", name: "App1", kind: "frontend", elements: [] }], load: vi.fn().mockResolvedValue(undefined) }),
    );
  });

  afterEach(cleanup);

  it("renders empty prompt, submits message, and handles sending/stop", () => {
    const { rerender } = render(
      <MemoryRouter>
        <Chat onOpenSpec={vi.fn()} focusSignal={0} />
      </MemoryRouter>,
    );
    expect(screen.getByText(/Ask about App1/)).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Send" }));
    expect(baseChatState.send).toHaveBeenCalledWith("Build home", undefined, undefined, []);

    mockAssistantStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ ...baseChatState, sending: true, draft: "Drafting..." }),
    );
    rerender(
      <MemoryRouter>
        <Chat onOpenSpec={vi.fn()} focusSignal={1} />
      </MemoryRouter>,
    );
    expect(screen.getByText("Step 1")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Stop" }));
    expect(baseChatState.stop).toHaveBeenCalled();
  });

  it("renders error recovery actions, imageIssue actions, handoff_failed, and pendingApproval", () => {
    mockAssistantStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({
        ...baseChatState,
        error: "Blocked.",
        lastFailedInput: "retry me",
        candidateStale: true,
        blockedIssues: ["err 1"],
        imageIssue: "img down",
        approvalStatus: "handoff_failed",
        pendingApproval: { securityDiff: ["auth changed"] },
      }),
    );

    render(
      <MemoryRouter>
        <Chat onOpenSpec={vi.fn()} focusSignal={0} />
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(baseChatState.retryLastFailed).toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Discard stale candidate" }));
    expect(baseChatState.discardStaleCandidate).toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Revalidate (no AI)" }));
    expect(baseChatState.revalidateRetained).toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Fix diagnostics once" }));
    expect(baseChatState.fixBlockedIssues).toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Fix all" }));
    expect(baseChatState.fixAllDiagnostics).toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: "Retry with images" }));
    expect(baseChatState.retryWithImages).toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Continue without images" }));
    expect(baseChatState.continueWithoutImages).toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Dismiss" }));
    expect(baseChatState.dismissImageIssue).toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: "Resume Build" }));
    expect(baseChatState.resumeBuild).toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: /Approve & Apply/i }));
    expect(baseChatState.approvePendingModel).toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Reject" }));
    expect(baseChatState.rejectPendingModel).toHaveBeenCalled();
  });
});
