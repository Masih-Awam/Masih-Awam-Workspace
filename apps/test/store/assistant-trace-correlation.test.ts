import { beforeEach, describe, expect, it, vi } from "vitest";
import * as api from "@/adapters/assistant-api";
import type { AssistantEvent } from "@/domain/assistant";
import { useAssistantStore } from "@/store/assistant-store";
import { useProjectsStore } from "@/store/projects-store";

vi.mock("@/adapters/assistant-api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/adapters/assistant-api")>();
  return {
    ...actual,
    sendMessage: vi.fn(),
  };
});

describe("Workspace trace correlation and causal error preservation", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useProjectsStore.setState({
      projects: [
        {
          id: "proj-1",
          name: "Stock Opname",
          kind: "frontend",
          stackId: "react",
          elements: [],
        } as never,
      ],
    });
    useAssistantStore.setState({
      activeId: "conv-1",
      mode: "planner",
      project: { id: "proj-1", name: "Stock Opname", kind: "frontend" },
      messages: [],
      sending: false,
      error: null,
      spec: null,
    });
  });

  it("preserves upstream preflight_validation_failed cause and traceId instead of synthesizing generic noOpFix", async () => {
    const capturedHeaders: Record<string, string>[] = [];
    vi.mocked(api.sendMessage).mockImplementation(async (body, onEvent, _signal, extraHeaders) => {
      if (extraHeaders) capturedHeaders.push(extraHeaders);
      expect(body.mode).toBeUndefined();
      onEvent({
        type: "start",
        conversation: { id: "conv-1", title: "Stock Opname", context: null, updated_at: "" },
        message: { id: "u-1", role: "user", content: "[Auto-verification]" },
        traceId: "4bf92f3577b34da6a3ce929d0e0e4736",
      });
      const doneEv: AssistantEvent = {
        type: "done",
        message: null,
        traceId: "4bf92f3577b34da6a3ce929d0e0e4736",
        outcome: "blocked",
        failure: {
          origin: "nexus",
          stage: "preflight_validation",
          code: "preflight_validation_failed",
          message: 'Screen "Counts" (/counts) is missing or not binding required contract action(s): CreateSession.',
          diagnostics: ['Screen "Counts" (/counts) is missing or not binding required contract action(s): CreateSession.'],
          retryable: false,
          traceId: "4bf92f3577b34da6a3ce929d0e0e4736",
          requestId: "req-1",
          turnId: "turn-1",
        },
      };
      onEvent(doneEv);
    });

    await useAssistantStore.getState().send("", "fix_validation", ["Old issue 1", "Old issue 2"]);

    const state = useAssistantStore.getState();
    expect(api.sendMessage).toHaveBeenCalledTimes(1);
    expect(capturedHeaders[0]?.traceparent).toMatch(/^00-[0-9a-f]{32}-[0-9a-f]{16}-01$/);
    expect(capturedHeaders[0]?.["X-Request-Id"]).toBeTruthy();
    expect(state.error).toContain("CreateSession");
    expect(state.error).toContain("4bf92f3577b34da6a3ce929d0e0e4736");
    expect(state.error).not.toContain("Repair turn produced no model changes to apply.");
  });

  it("preserves prior diagnostics and emits traceId on genuine no-op fix_validation without upstream failure", async () => {
    vi.mocked(api.sendMessage).mockImplementation(async (_body, onEvent) => {
      onEvent({
        type: "start",
        conversation: { id: "conv-1", title: "Stock Opname", context: null, updated_at: "" },
        message: { id: "u-1", role: "user", content: "[Auto-verification]" },
      });
      onEvent({
        type: "done",
        message: { id: "a-1", role: "assistant", content: "No edits needed." },
        traceId: "11112222333344445555666677778888",
        outcome: "completed",
      });
    });

    await useAssistantStore.getState().send("", "fix_validation", ["Missing route /reports"]);

    const state = useAssistantStore.getState();
    expect(state.error).toContain("Missing route /reports");
    expect(state.error).toContain("11112222333344445555666677778888");
    // Fail closed: the no-op explicit fix is terminal, never a reason to dispatch another turn.
    expect(api.sendMessage).toHaveBeenCalledTimes(1);
    expect(state.blockedIssues[0]).toBe("Missing route /reports");
  });

  it("preserves traceId on stream error events", async () => {
    vi.mocked(api.sendMessage).mockImplementation(async (_body, onEvent) => {
      onEvent({
        type: "error",
        code: "model_failed",
        detail: "Provider timeout after 120s",
        traceId: "deadbeefdeadbeefdeadbeefdeadbeef",
        failure: {
          origin: "provider",
          stage: "provider_invocation",
          code: "provider_failed",
          message: "Provider timeout after 120s",
          diagnostics: [],
          retryable: false,
          traceId: "deadbeefdeadbeefdeadbeefdeadbeef",
          requestId: "req-err",
          turnId: "turn-err",
        },
      });
    });

    await useAssistantStore.getState().send("Resume build");

    const state = useAssistantStore.getState();
    expect(state.error).toContain("Provider timeout after 120s");
    expect(state.error).toContain("deadbeefdeadbeefdeadbeefdeadbeef");
  });
});

describe("HTTP problem trace correlation", () => {
  it("keeps the trace id of a failed HTTP request and shows it with the original detail", async () => {
    const { AssistantError } = await vi.importActual<typeof import("@/adapters/assistant-api")>("@/adapters/assistant-api");
    vi.mocked(api.sendMessage).mockRejectedValueOnce(new AssistantError(502, "assistant_unavailable", "Masih Awam is not reachable right now.", "0123456789abcdef0123456789abcdef"));
    useAssistantStore.setState({ project: { id: "proj-1", name: "Stock Opname", kind: "frontend" }, sending: false, error: null });
    await useAssistantStore.getState().send("Resume build");
    expect(useAssistantStore.getState().error).toBe("Masih Awam is not reachable right now. [Trace: 0123456789abcdef0123456789abcdef]");
  });
});
