import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AssistantEvent } from "../../src/domain/assistant";

type SendBody = { content?: string; action?: string; conversation_id?: string; validation_issues?: string[] };
const sendMessage = vi.fn<(body: SendBody, onEvent: (e: AssistantEvent) => void, signal: AbortSignal) => Promise<void>>();
vi.mock("@/adapters/assistant-api", () => ({
  sendMessage: (body: SendBody, onEvent: (e: AssistantEvent) => void, signal: AbortSignal) => sendMessage(body, onEvent, signal),
  listConversations: () => Promise.resolve([]),
  conversationMessages: () => Promise.resolve([]),
  attachConversationStream: () => Promise.resolve(false),
}));

const storage = { setItem: vi.fn(), getItem: () => null, removeItem: vi.fn() };
vi.stubGlobal("localStorage", storage);
vi.stubGlobal("sessionStorage", storage);

const { useAssistantStore } = await import("../../src/store/assistant-store");
const { collectProjectIssues } = await import("../../src/store/assistant-store-helpers");
const { useProjectsStore } = await import("../../src/store/projects-store");

const stopped: AssistantEvent = {
  type: "error",
  code: "molab_unavailable",
  detail: "Molab image generator is unavailable: Molab notebook is not reachable.",
};

beforeEach(() => {
  vi.clearAllMocks();
  useAssistantStore.setState({
    activeId: "11111111-1111-4111-8111-111111111111",
    mode: "chat",
    project: { id: "p1", name: "Cafe", kind: "uiux" },
    messages: [],
    sending: false,
    error: null,
    imageIssue: null,
  });
});

describe("assistant store when the image generator is down", () => {
  it("keeps the reason apart from ordinary errors, so the person can choose", async () => {
    sendMessage.mockImplementationOnce((_b, onEvent) => {
      onEvent(stopped);
      return Promise.resolve();
    });
    await useAssistantStore.getState().send("Build the home screen");
    expect(useAssistantStore.getState()).toMatchObject({ imageIssue: stopped.type === "error" ? stopped.detail : "", error: null });
  });

  it("still shows other errors as errors", async () => {
    sendMessage.mockImplementationOnce((_b, onEvent) => {
      onEvent({ type: "error", code: "model_failed", detail: "The model answered HTTP 500." });
      return Promise.resolve();
    });
    await useAssistantStore.getState().send("Build the home screen");
    expect(useAssistantStore.getState()).toMatchObject({ error: "The model answered HTTP 500.", imageIssue: null });
  });

  it("continues the same conversation with an opaque action and no text, then clears the notice", async () => {
    useAssistantStore.setState({ imageIssue: "Molab image generator is unavailable: down." });
    sendMessage.mockResolvedValueOnce(undefined);
    await useAssistantStore.getState().continueWithoutImages();
    expect(sendMessage).toHaveBeenCalledTimes(1);
    const body = sendMessage.mock.calls[0]![0];
    expect(body).toMatchObject({ action: "continue_without_molab", conversation_id: "11111111-1111-4111-8111-111111111111" });
    expect(body.content).toBeUndefined();
    expect(useAssistantStore.getState().imageIssue).toBeNull();
  });

  it("lets the person cancel", () => {
    useAssistantStore.setState({ imageIssue: "down" });
    useAssistantStore.getState().dismissImageIssue();
    expect(useAssistantStore.getState().imageIssue).toBeNull();
    expect(sendMessage).not.toHaveBeenCalled();
  });

  it("collects deduplicated errors first then warnings for zero-warning verification", () => {
    useProjectsStore.setState({
      projects: [
        {
          id: "p1",
          name: "Cafe",
          kind: "uiux",
          stackId: "html",
          elements: [
            {
              id: "s1",
              name: "Home",
              kind: "screen",
              route: "/",
              inputs: [],
              locals: [],
              handlers: {},
              widgets: [],
              actions: [],
              html: "<html><body><a href='/missing'>Go</a><p>⏳ Pending</p></body></html>",
            },
          ],
        } as never,
      ],
    });
    const issues = collectProjectIssues("p1", [
      "[warning] Duplicate warning",
      "[warning] Duplicate warning",
      "[error] Critical broken tag",
    ]);
    expect(issues[0]).toBe("[error] Critical broken tag");
    expect(issues.filter((i) => i === "[warning] Duplicate warning")).toHaveLength(1);
    expect(issues.some((i) => i.includes("raw Unicode emoji"))).toBe(true);
  });

  it("holds unverified completion replies and auto-fixes until 0 errors and 0 warnings remain", async () => {
    useProjectsStore.setState({
      projects: [
        {
          id: "p1",
          name: "Cafe",
          kind: "uiux",
          stackId: "html",
          elements: [],
        } as never,
      ],
      saveProject: vi.fn().mockResolvedValue({ ok: true }),
    });

    sendMessage
      .mockImplementationOnce((_b, onEvent) => {
        onEvent({
          type: "done",
          message: {
            id: "m1",
            role: "assistant",
            content: '<screen name="Home" route="/"><html><body><a href="/missing">Go</a><p>⏳ Pending</p></body></html></screen>\n\nBuilt Home.',
          },
        });
        return Promise.resolve();
      })
      .mockImplementationOnce((_b, onEvent) => {
        onEvent({
          type: "done",
          message: {
            id: "m2",
            role: "assistant",
            content: '<screen name="Home" route="/"><html><body><main><h1>Home</h1></main></body></html></screen>\n\nVerified clean.',
          },
        });
        return Promise.resolve();
      });

    await useAssistantStore.getState().send("Build Home");
    expect(sendMessage).toHaveBeenCalledTimes(2);
    expect(sendMessage.mock.calls[1]![0].action).toBe("fix_validation");
    expect(sendMessage.mock.calls[1]![0].validation_issues?.length).toBeGreaterThanOrEqual(2);
    expect(useAssistantStore.getState().error).toBeNull();
    expect(useAssistantStore.getState().messages.map((m) => m.id)).toEqual(["m2"]);
  });

  it("stops and reports a blocker if diagnostics stagnate across auto-fix rounds", async () => {
    useProjectsStore.setState({
      projects: [
        {
          id: "p1",
          name: "Cafe",
          kind: "uiux",
          stackId: "html",
          elements: [],
        } as never,
      ],
      saveProject: vi.fn().mockResolvedValue({ ok: true }),
    });

    const brokenReply = '<screen name="Home" route="/"><html><body><p>⏳ Still broken</p></body></html></screen>';
    sendMessage.mockImplementation((_b, onEvent) => {
      onEvent({
        type: "done",
        message: { id: `m-${sendMessage.mock.calls.length}`, role: "assistant", content: brokenReply },
      });
      return Promise.resolve();
    });

    await useAssistantStore.getState().send("Build Home");
    expect(sendMessage).toHaveBeenCalledTimes(2);
    expect(useAssistantStore.getState().error).toContain("Verification blocked:");
  });
});
