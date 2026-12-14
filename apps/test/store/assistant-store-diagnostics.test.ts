import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AssistantEvent } from "../../src/domain/assistant";
import { installCandidateServerFake } from "../support/candidate-server-fake";

type SendBody = { content?: string; action?: string; conversation_id?: string; validation_issues?: string[]; diagnostics_checked?: boolean };
vi.mock("@/adapters/codegen-api", () => ({
  runCodegenApi: vi.fn().mockResolvedValue({
    ok: true,
    artifact: { ok: true, stack: "react", framework: "react", steps: [{ name: "Lint", ok: true, durationMs: 1 }], files: [], hasZip: false, generatedAt: "2026-01-01T00:00:00Z" },
  }),
}));
const sendMessage = vi.fn<(body: SendBody, onEvent: (e: AssistantEvent) => void, signal: AbortSignal) => Promise<void>>();
vi.mock("@/adapters/assistant-api", () => ({
  AssistantError: class AssistantError extends Error {},
  sendMessage: (body: SendBody, onEvent: (e: AssistantEvent) => void, signal: AbortSignal) => sendMessage(body, onEvent, signal),
  approveSpec: () => Promise.resolve({}),
  fetchSpec: () => Promise.resolve({ phase: "requirements", requirements: "", design: "", tasks: "" }),
  listConversations: () => Promise.resolve([]),
  conversationMessages: () => Promise.resolve([]),
  attachConversationStream: () => Promise.resolve(false),
}));
const storage = { setItem: vi.fn(), getItem: () => null, removeItem: vi.fn() };
vi.stubGlobal("localStorage", storage);
vi.stubGlobal("sessionStorage", storage);

const { useAssistantStore } = await import("../../src/store/assistant-store");
const { useProjectsStore } = await import("../../src/store/projects-store");
const { createProject } = await import("../../src/domain/factories");
const { compileFrontendModel } = await import("../../src/domain/frontend-model");

const model = `<model>${JSON.stringify({ screens: [{ name: "Home", route: "/", widgets: [] }] })}</model>`;

describe("a typed request to fix errors, end to end through the store", () => {
  beforeEach(() => {
    installCandidateServerFake();
    vi.clearAllMocks();
    // A screen with no test suite: the coverage check has something to report, so there is something to fix.
    const project = createProject({ name: "Opname", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const compiled = compileFrontendModel({ screens: [{ name: "Home", route: "/", widgets: [] }] } as never, project);
    useProjectsStore.setState({ projects: [{ ...project, elements: compiled.elements }], saveProject: vi.fn().mockResolvedValue({ ok: true }) });
    useAssistantStore.setState({
      activeId: "11111111-1111-4111-8111-111111111111",
      mode: "chat",
      project: { id: project.id, name: "Opname", kind: "frontend" },
      messages: [],
      sending: false,
      approvalStatus: "idle",
      spec: null,
      error: null,
      imageIssue: null,
      blockedIssues: [],
    });
  });

  it("checks the project when Nexus asks, fixes one piece, then keeps going round by round instead of stopping after one", async () => {
    sendMessage
      .mockImplementationOnce((_b, onEvent) => {
        onEvent({ type: "done", outcome: "diagnostics_needed", message: null });
        return Promise.resolve();
      })
      .mockImplementation((_b, onEvent) => {
        onEvent({ type: "done", outcome: "generated_unapplied", message: { id: `m-${sendMessage.mock.calls.length}`, role: "assistant", content: model } });
        return Promise.resolve();
      });

    await useAssistantStore.getState().send("fix all error");

    // 1 the typed request, 2 the explicit fix with the first piece, then at least one more round from the loop.
    expect(sendMessage.mock.calls.length).toBeGreaterThanOrEqual(3);
    expect(sendMessage.mock.calls[0]![0]).toMatchObject({ content: "fix all error" });
    expect(sendMessage.mock.calls[1]![0].action).toBe("fix_validation");
    expect(sendMessage.mock.calls[1]![0].validation_issues?.every((i) => i.startsWith("[Coverage error]"))).toBe(true);
    for (const call of sendMessage.mock.calls.slice(1)) expect(call[0].action).toBe("fix_validation");
    // It stops by itself, and says why, when the rounds do not reduce what is wrong.
    expect(useAssistantStore.getState().error).toContain("Stopped");
    expect(useAssistantStore.getState().sending).toBe(false);
  });

  it("sends the message again as typed, marked checked, when the checks find nothing", async () => {
    useProjectsStore.setState({ projects: [{ ...useProjectsStore.getState().projects[0]!, elements: [] }] });
    sendMessage
      .mockImplementationOnce((_b, onEvent) => {
        onEvent({ type: "done", outcome: "diagnostics_needed", message: null });
        return Promise.resolve();
      })
      .mockImplementation((_b, onEvent) => {
        onEvent({ type: "done", outcome: "completed", message: { id: "m-2", role: "assistant", content: "Nothing to fix." } });
        return Promise.resolve();
      });

    await useAssistantStore.getState().send("fix all error");
    expect(sendMessage).toHaveBeenCalledTimes(2);
    expect(sendMessage.mock.calls[1]![0]).toMatchObject({ content: "fix all error", diagnostics_checked: true });
    expect(useAssistantStore.getState().error).toBeNull();
  });
});
