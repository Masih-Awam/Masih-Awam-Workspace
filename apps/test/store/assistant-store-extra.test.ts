import { beforeEach, describe, expect, it, vi } from "vitest";

const {
  mockApi,
  mockDocsApi,
  mockHelpers,
  mockDiagnosticsFollowUp,
  mockRestoreLedger,
} = vi.hoisted(() => ({
  mockApi: {
    fetchStatus: vi.fn(),
    listConversations: vi.fn(),
    fetchConversation: vi.fn(),
    fetchSpec: vi.fn(),
    attachConversationStream: vi.fn(),
    sendMessage: vi.fn(),
    stopConversationRun: vi.fn(),
    deleteConversation: vi.fn(),
    approveSpec: vi.fn(),
    updateSpec: vi.fn(),
    disconnect: vi.fn(),
    AssistantError: class AssistantError extends Error {
      code?: string;
      status?: number;
      traceId?: string;
      constructor(msg: string, opts?: { code?: string; status?: number; traceId?: string }) {
        super(msg);
        this.code = opts?.code;
        this.status = opts?.status;
        this.traceId = opts?.traceId;
      }
    },
  },
  mockDocsApi: {
    listDocuments: vi.fn(),
  },
  mockHelpers: {
    applyGeneratedScreens: vi.fn(),
    collectCodegenIssues: vi.fn(),
    collectProjectIssues: vi.fn(),
    collectTestStructureIssues: vi.fn(),
    commitApprovedCandidate: vi.fn(),
  },
  mockDiagnosticsFollowUp: vi.fn(),
  mockRestoreLedger: vi.fn(),
}));

vi.mock("@/adapters/assistant-api", () => mockApi);
vi.mock("@/adapters/documents-api", () => mockDocsApi);
vi.mock("./assistant-diagnostic-gate", () => ({ diagnosticsFollowUp: mockDiagnosticsFollowUp }));
vi.mock("@/store/assistant-diagnostic-gate", () => ({ diagnosticsFollowUp: mockDiagnosticsFollowUp }));
vi.mock("@/store/assistant-candidate", async (orig) => {
  const actual = await orig<typeof import("@/store/assistant-candidate")>();
  return { ...actual, restoreLedgerState: mockRestoreLedger };
});
vi.mock("@/store/assistant-store-helpers", async (orig) => {
  const actual = await orig<typeof import("@/store/assistant-store-helpers")>();
  return {
    ...actual,
    applyGeneratedScreens: mockHelpers.applyGeneratedScreens,
    collectCodegenIssues: mockHelpers.collectCodegenIssues,
    collectProjectIssues: mockHelpers.collectProjectIssues,
    collectTestStructureIssues: mockHelpers.collectTestStructureIssues,
    commitApprovedCandidate: mockHelpers.commitApprovedCandidate,
  };
});

import { useAssistantStore } from "@/store/assistant-store";
import { useProjectsStore } from "@/store/projects-store";
import { IMAGE_GENERATOR_UNAVAILABLE } from "@/domain/assistant";

const proj = { id: "p1", name: "App", kind: "frontend" as const };
const conv = { id: "c1", title: "Chat", updatedAt: "2026-01-01", context: { mode: "chat", project: { id: "p1", name: "App" } } };

describe("useAssistantStore extra actions & branches", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useAssistantStore.getState().startNew();
    useProjectsStore.setState({
      projects: [{ id: "p1", name: "App", kind: "frontend", elements: [] } as never],
    });
    useAssistantStore.setState({
      status: { configured: true, connected: true },
      conversations: [conv],
      activeId: null,
      mode: "chat",
      project: proj,
      referenceProjects: [],
      messages: [],
      draft: null,
      activity: null,
      activitySteps: [],
      thinking: "",
      sending: false,
      approvalStatus: "idle",
      error: null,
      imageIssue: null,
      spec: null,
      lastFailedInput: null,
      blockedIssues: [],
      candidateStale: false,
      pendingApproval: null,
      documentsByMessage: {},
    });
    mockDocsApi.listDocuments.mockResolvedValue([]);
    mockRestoreLedger.mockResolvedValue({ blockedIssues: [], candidateStale: false });
    mockHelpers.applyGeneratedScreens.mockResolvedValue({ projectId: null });
    mockHelpers.collectProjectIssues.mockReturnValue([]);
    mockHelpers.collectTestStructureIssues.mockReturnValue([]);
    mockHelpers.collectCodegenIssues.mockResolvedValue([]);
  });

  it("handles loadDocuments catch, setMode, dismissImageIssue, retryLastFailed, stop, remove, and disconnect", async () => {
    mockDocsApi.listDocuments.mockRejectedValueOnce(new Error("docs fail"));
    await useAssistantStore.getState().loadDocuments("c1");

    useAssistantStore.getState().setMode("planner");
    expect(useAssistantStore.getState().mode).toBe("planner");

    useAssistantStore.setState({ imageIssue: "no img" });
    useAssistantStore.getState().dismissImageIssue();
    expect(useAssistantStore.getState().imageIssue).toBeNull();

    // retryLastFailed when empty
    await useAssistantStore.getState().retryLastFailed();

    // stop while sending
    useAssistantStore.setState({ activeId: "c1", sending: true });
    mockApi.stopConversationRun.mockResolvedValueOnce(undefined);
    mockApi.fetchConversation.mockResolvedValueOnce({ messages: [], running: false });
    useAssistantStore.getState().stop();
    await new Promise((r) => setTimeout(r, 10));
    expect(useAssistantStore.getState().sending).toBe(false);

    // remove active conversation + error
    useAssistantStore.setState({ activeId: "c1", conversations: [conv] });
    mockApi.deleteConversation.mockResolvedValueOnce(undefined);
    await useAssistantStore.getState().remove("c1");
    expect(useAssistantStore.getState().activeId).toBeNull();
    mockApi.deleteConversation.mockRejectedValueOnce(new mockApi.AssistantError("gone", { code: "assistant_not_connected" }));
    await useAssistantStore.getState().remove("c2");
    expect(useAssistantStore.getState().status?.connected).toBe(false);

    // disconnect success & error
    mockApi.disconnect.mockResolvedValueOnce(undefined);
    await useAssistantStore.getState().disconnect();
    expect(useAssistantStore.getState().project).toBeNull();
    mockApi.disconnect.mockRejectedValueOnce(new mockApi.AssistantError("fail", { traceId: "t1" }));
    await useAssistantStore.getState().disconnect();
    expect(useAssistantStore.getState().error).toContain("[Trace: t1]");
  });

  it("handles saveSpec and approve flows", async () => {
    // saveSpec guard & success & error
    expect(await useAssistantStore.getState().saveSpec("requirements", "x")).toBe(false);
    useAssistantStore.setState({ activeId: "c1" });
    mockApi.updateSpec.mockResolvedValueOnce({ phase: "requirements", requirements: "ok", plan: "" });
    expect(await useAssistantStore.getState().saveSpec("requirements", "ok")).toBe(true);
    mockApi.updateSpec.mockRejectedValueOnce(new Error("spec err"));
    expect(await useAssistantStore.getState().saveSpec("requirements", "bad")).toBe(false);

    // approve without project
    useAssistantStore.setState({ activeId: "c1", project: null, approvalStatus: "idle", spec: null });
    mockApi.approveSpec.mockResolvedValueOnce({ phase: "done", requirements: "r", plan: "p" });
    await useAssistantStore.getState().approve();
    expect(useAssistantStore.getState().error).toContain("Select or create a project");

    // approve error path
    useAssistantStore.setState({ activeId: "c1", project: proj, approvalStatus: "idle", spec: { phase: "plan", requirements: "r", plan: "p" } as never });
    mockApi.approveSpec.mockRejectedValueOnce(new Error("approve fail"));
    mockApi.fetchSpec.mockResolvedValueOnce({ phase: "done", requirements: "r", plan: "p" });
    await useAssistantStore.getState().approve();
    expect(useAssistantStore.getState().approvalStatus).toBe("handoff_failed");
  });

  it("handles applyScreens branches", async () => {
    useAssistantStore.setState({ project: null });
    await useAssistantStore.getState().applyScreens([]);
    expect(useAssistantStore.getState().error).toContain("Select a Frontend");

    useAssistantStore.setState({ project: proj });
    const screenPayload = [{ name: "Home", route: "/", widgets: [] }] as never;

    mockHelpers.applyGeneratedScreens.mockResolvedValueOnce({
      requiresApproval: true,
      candidateHash: "h1",
      projectId: "p1",
    });
    await useAssistantStore.getState().applyScreens(screenPayload);
    expect(useAssistantStore.getState().pendingApproval).not.toBeNull();

    mockHelpers.applyGeneratedScreens.mockResolvedValueOnce({
      repairable: true,
      problems: ["bad widget"],
    });
    await useAssistantStore.getState().applyScreens(screenPayload);
    expect(useAssistantStore.getState().blockedIssues).toEqual(["bad widget"]);

    mockHelpers.applyGeneratedScreens.mockResolvedValueOnce({
      error: "save boom",
    });
    await useAssistantStore.getState().applyScreens(screenPayload);
    expect(useAssistantStore.getState().error).toContain("save boom");
  });

  it("handles open() with running stream and verification paths", async () => {
    mockApi.fetchConversation.mockResolvedValueOnce({ messages: [], running: true });
    mockApi.fetchSpec.mockRejectedValueOnce(new mockApi.AssistantError("nf", { status: 404 }));
    mockHelpers.applyGeneratedScreens.mockResolvedValueOnce({ projectId: "p1", problems: [] });
    mockHelpers.collectProjectIssues.mockReturnValueOnce(["issue 1"]);

    mockApi.attachConversationStream.mockImplementationOnce(async (_id, onEvent) => {
      onEvent({ type: "start", conversation: conv, message: { id: "m1", role: "user", content: "hi" } });
      onEvent({ type: "status", label: "Working..." });
      onEvent({ type: "delta", text: "```model\n{}\n```" });
      onEvent({
        type: "done",
        outcome: "completed",
        message: { id: "m2", role: "assistant", content: '<model>{"screens":[{"name":"Home","route":"/","widgets":[]}]}</model>' },
        spec: { phase: "done", requirements: "r", plan: "p" },
      });
    });

    await useAssistantStore.getState().open(conv as never);
    expect(useAssistantStore.getState().blockedIssues).toEqual(["issue 1"]);

    // Image unavailable event in open()
    mockApi.fetchConversation.mockResolvedValueOnce({ messages: [], running: true });
    mockApi.fetchSpec.mockResolvedValueOnce(null);
    mockApi.attachConversationStream.mockImplementationOnce(async (_id, onEvent) => {
      onEvent({ type: "error", code: IMAGE_GENERATOR_UNAVAILABLE, detail: "img down" });
    });
    await useAssistantStore.getState().open(conv as never);
    expect(useAssistantStore.getState().imageIssue).toBe("img down");
  });

  it("handles send() guards, stream events, failure recovery, and image actions", async () => {
    // No project guard
    useAssistantStore.setState({ project: null });
    await useAssistantStore.getState().send("hello");
    expect(useAssistantStore.getState().error).toContain("Select a project");

    // send() throws -> restores lastFailedInput & composerInput
    useAssistantStore.setState({ project: proj, composerInput: "" });
    mockApi.sendMessage.mockRejectedValueOnce(new Error("network drop"));
    await useAssistantStore.getState().send("build todo");
    expect(useAssistantStore.getState().lastFailedInput).toBe("build todo");
    expect(useAssistantStore.getState().composerInput).toBe("build todo");

    // retryLastFailed triggers send
    mockApi.sendMessage.mockResolvedValueOnce(undefined);
    await useAssistantStore.getState().retryLastFailed();
    expect(mockApi.sendMessage).toHaveBeenCalledTimes(2);

    // continueWithoutImages & retryWithImages
    mockApi.sendMessage.mockResolvedValue(undefined);
    await useAssistantStore.getState().continueWithoutImages();
    await useAssistantStore.getState().retryWithImages();
    expect(mockApi.sendMessage).toHaveBeenCalledTimes(4);
  });
});
