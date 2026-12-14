import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AssistantEvent } from "../../src/domain/assistant";
import type { DocumentInput, LibraryDocument } from "../../src/domain/documents";
import { installCandidateServerFake } from "../support/candidate-server-fake";

type SendBody = { content?: string; conversation_id?: string };
const sendMessage = vi.fn<(body: SendBody, onEvent: (e: AssistantEvent) => void, signal: AbortSignal) => Promise<void>>();
vi.mock("@/adapters/assistant-api", () => ({
  AssistantError: class AssistantError extends Error {
    code?: string;
    status?: number;
  },
  sendMessage: (body: SendBody, onEvent: (e: AssistantEvent) => void, signal: AbortSignal) => sendMessage(body, onEvent, signal),
  fetchSpec: () => Promise.resolve({ phase: "requirements", requirements: "", design: "", tasks: "" }),
  listConversations: () => Promise.resolve([]),
  conversationMessages: () => Promise.resolve([]),
  attachConversationStream: () => Promise.resolve(false),
}));

const saveDocument = vi.fn<(input: DocumentInput) => Promise<LibraryDocument>>();
vi.mock("@/adapters/documents-api", () => ({
  DocumentApiError: class DocumentApiError extends Error {
    constructor(
      readonly status: number,
      readonly code: string,
      message: string,
    ) {
      super(message);
    }
  },
  saveDocument: (input: DocumentInput) => saveDocument(input),
}));

const storage = { setItem: vi.fn(), getItem: () => null, removeItem: vi.fn() };
vi.stubGlobal("localStorage", storage);
vi.stubGlobal("sessionStorage", storage);

const { useAssistantStore } = await import("../../src/store/assistant-store");

const CONVERSATION = "11111111-1111-4111-8111-111111111111";
const announced = { id: "msg-77", role: "assistant" as const, content: "Research for this request is done: 2 findings from 3 sources, delivered as research.md." };

const researchTurn = (onEvent: (e: AssistantEvent) => void) => {
  onEvent({ type: "start", conversation: { id: CONVERSATION, title: "Shop", context: null }, message: { id: "msg-76", role: "user", content: "Buat toko" } });
  onEvent({ type: "status", label: "Research: searching (5 queries)" });
  onEvent({ type: "document", name: "research.md", mimeType: "text/markdown", content: "# Research: Buat toko\n\n1. A finding. [1]" });
  onEvent({ type: "document", name: "research.json", mimeType: "application/json", content: '{"version":2}' });
  onEvent({ type: "delta", text: announced.content });
  onEvent({ type: "done", message: announced, outcome: "completed" });
};

beforeEach(() => {
  installCandidateServerFake();
  vi.clearAllMocks();
  saveDocument.mockImplementation((input) =>
    Promise.resolve({ id: "doc-1", kind: input.kind, name: input.name, title: "Research: Buat toko", mime_type: "text/markdown", size: input.content.length, created_at: "x", updated_at: "x", content: input.content, message_id: input.message_id ?? "" }),
  );
  useAssistantStore.setState({
    activeId: CONVERSATION,
    mode: "chat",
    project: { id: "p1", name: "Shop", kind: "frontend" },
    messages: [],
    sending: false,
    spec: null,
    error: null,
    documentsByMessage: {},
  });
});

describe("a research turn", () => {
  it("is saved in the library for the message that announced it, and the chat remembers it", async () => {
    sendMessage.mockImplementationOnce((_b, onEvent) => {
      researchTurn(onEvent);
      return Promise.resolve();
    });
    await useAssistantStore.getState().send("Buatkan toko online");
    // The save runs behind the stream; let it finish.
    await vi.waitFor(() => expect(saveDocument).toHaveBeenCalledTimes(1));
    expect(saveDocument).toHaveBeenCalledWith(
      expect.objectContaining({ kind: "research", name: "research.md", data: '{"version":2}', conversation_id: CONVERSATION, message_id: "msg-77", project_id: "p1" }),
    );
    await vi.waitFor(() => expect(useAssistantStore.getState().documentsByMessage["msg-77"]).toHaveLength(1));
    expect(useAssistantStore.getState().error).toBeNull();
  });

  it("tells the person when the library cannot take it, instead of losing it silently", async () => {
    const { DocumentApiError } = await import("@/adapters/documents-api");
    saveDocument.mockRejectedValueOnce(new DocumentApiError(409, "library_full", "The library is full."));
    sendMessage.mockImplementationOnce((_b, onEvent) => {
      researchTurn(onEvent);
      return Promise.resolve();
    });
    await useAssistantStore.getState().send("Buatkan toko online");
    await vi.waitFor(() => expect(useAssistantStore.getState().error).toMatch(/library is full/i));
    expect(useAssistantStore.getState().documentsByMessage).toEqual({});
  });

  it("saves nothing for a turn that delivered no file", async () => {
    sendMessage.mockImplementationOnce((_b, onEvent) => {
      onEvent({ type: "start", conversation: { id: CONVERSATION, title: "x", context: null }, message: { id: "u", role: "user", content: "hi" } });
      onEvent({ type: "delta", text: "Halo" });
      onEvent({ type: "done", message: { id: "a", role: "assistant", content: "Halo" }, outcome: "completed" });
      return Promise.resolve();
    });
    await useAssistantStore.getState().send("halo");
    expect(saveDocument).not.toHaveBeenCalled();
  });
});
