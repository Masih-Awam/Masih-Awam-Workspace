import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AssistantEvent } from "../../src/domain/assistant";

type SendBody = { content?: string; action?: string; conversation_id?: string };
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
});
