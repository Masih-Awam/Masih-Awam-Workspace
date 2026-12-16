import { afterEach, describe, expect, it, vi } from "vitest";
import {
  approveSpec,
  AssistantError,
  attachConversationStream,
  deleteConversation,
  disconnect,
  fetchConversation,
  fetchConversations,
  fetchSpec,
  fetchStatus,
  pollDeviceConnect,
  sendMessage,
  startDeviceConnect,
  stopConversationRun,
  submitBuildVerification,
  updateSpec,
} from "@/adapters/assistant-api";

function sseResponse(chunks: string[], status = 200): Response {
  const encoder = new TextEncoder();
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const c of chunks) controller.enqueue(encoder.encode(c));
      controller.close();
    },
  });
  return new Response(stream, { status, headers: { "Content-Type": "text/event-stream" } });
}

describe("assistant-api", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("handles JSON endpoints, device connect, spec endpoints, and AssistantError with traceId", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce({ ok: true, json: async () => ({ user_code: "U1", verification_uri: "https://x", expires_in: 600, interval: 5 }) })
      .mockResolvedValueOnce({ ok: true, json: async () => ({ status: "connected", email: "a@b.c" }) })
      .mockResolvedValueOnce({ ok: true, json: async () => ({ configured: true, connected: true, email: "a@b.c", connectMode: "redirect" }) })
      .mockResolvedValueOnce({ ok: true, json: async () => [{ id: "c1", title: "Chat" }] })
      .mockResolvedValueOnce({ ok: true, json: async () => ({ messages: [], running: false }) })
      .mockResolvedValueOnce({ ok: true })
      .mockResolvedValueOnce({ ok: true, json: async () => ({ phase: "design", design: "hi" }) })
      .mockResolvedValueOnce({ ok: true, json: async () => ({ phase: "design", design: "updated" }) })
      .mockResolvedValueOnce({ ok: true, json: async () => ({ phase: "approved", content: "updated" }) })
      .mockResolvedValueOnce({ ok: true })
      .mockResolvedValueOnce({ ok: true, json: async () => ({ terminalState: "verified", blockers: [], harness: null }) });
    vi.stubGlobal("fetch", fetchMock);

    expect((await startDeviceConnect()).user_code).toBe("U1");
    expect((await pollDeviceConnect()).status).toBe("connected");
    expect((await fetchStatus()).connected).toBe(true);
    expect(await fetchConversations()).toHaveLength(1);
    expect((await fetchConversation("c 1")).running).toBe(false);
    await deleteConversation("c 1");
    expect((await fetchSpec("c1")).design).toBe("hi");
    expect((await updateSpec("c1", "design", "updated")).design).toBe("updated");
    expect((await approveSpec("c1")).phase).toBe("approved");
    await disconnect();
    expect((await submitBuildVerification("c1", "p1")).terminalState).toBe("verified");

    // Error paths with traceId, without traceId, and malformed JSON body
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 502,
        json: async () => ({
          code: "assistant_unavailable",
          detail: "Upstream down",
          traceId: "0123456789abcdef0123456789abcdef",
        }),
      }),
    );
    await expect(fetchConversations()).rejects.toMatchObject({
      name: "AssistantError",
      status: 502,
      code: "assistant_unavailable",
      traceId: "0123456789abcdef0123456789abcdef",
    });

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        status: 500,
        json: async () => {
          throw new Error("bad json");
        },
      }),
    );
    await expect(deleteConversation("c1")).rejects.toBeInstanceOf(AssistantError);

    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce({ ok: false, status: 500, json: async () => ({}) }));
    await expect(disconnect()).rejects.toBeInstanceOf(AssistantError);

    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce({ ok: false, status: 500, json: async () => ({}) }));
    await expect(submitBuildVerification("c1", "p1")).rejects.toBeInstanceOf(AssistantError);
  });

  it("handles SSE streaming (sendMessage, attachConversationStream) and stopConversationRun", async () => {
    const events: unknown[] = [];
    const ac = new AbortController();

    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(sseResponse(['event: delta\ndata: {"text":"hi"}\n\n']))
        .mockResolvedValueOnce({ ok: false, status: 400, body: null, json: async () => ({ code: "bad" }) })
        .mockResolvedValueOnce({ ok: false, status: 204 })
        .mockResolvedValueOnce(sseResponse(['event: done\ndata: {}\n\n']))
        .mockResolvedValueOnce({ ok: true, status: 200, body: null })
        .mockResolvedValueOnce({ ok: false, status: 500, json: async () => ({ code: "err" }) })
        .mockResolvedValueOnce({ ok: false, status: 204 })
        .mockResolvedValueOnce({ ok: false, status: 500, json: async () => ({ code: "stop_err" }) }),
    );

    await sendMessage({ content: "hi" }, (e) => events.push(e), ac.signal, { "X-Extra": "1" });
    expect(events.length).toBeGreaterThanOrEqual(1);

    await expect(sendMessage({ content: "fail" }, () => {}, ac.signal)).rejects.toBeInstanceOf(AssistantError);

    expect(await attachConversationStream("c1", () => {}, ac.signal, { "X-Extra": "1" })).toBe(false);
    expect(await attachConversationStream("c1", (e) => events.push(e), ac.signal)).toBe(true);
    expect(await attachConversationStream("c1", () => {}, ac.signal)).toBe(true); // body === null branch
    await expect(attachConversationStream("c1", () => {}, ac.signal)).rejects.toBeInstanceOf(AssistantError);

    await stopConversationRun("c1");
    await expect(stopConversationRun("c1")).rejects.toBeInstanceOf(AssistantError);
  });
});
