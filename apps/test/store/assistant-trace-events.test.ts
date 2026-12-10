import { afterEach, describe, expect, it, vi } from "vitest";
import { flushStages, noteStage } from "../../src/store/assistant-trace-events";

const TRACE = "4bf92f3577b34da6a3ce929d0e0e4736";

afterEach(() => vi.unstubAllGlobals());

describe("Workspace stage events for an operation trace", () => {
  it("sends the noted stages once, under the operation's trace id", async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response("{}", { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    noteStage(TRACE, { stage: "apply", status: "ok" });
    noteStage(TRACE, { stage: "verify", status: "error", code: "verification_blocked", detail: "first cause" });
    expect(await flushStages(TRACE)).toBeNull();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const body = JSON.parse(String((fetchMock.mock.calls[0]![1] as RequestInit).body)) as { trace_id: string; events: { stage: string }[] };
    expect(body.trace_id).toBe(TRACE);
    expect(body.events.map((e) => e.stage)).toEqual(["apply", "verify"]);
    expect(await flushStages(TRACE)).toBeNull(); // nothing left: no duplicate send
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("never invents a trace id and never sends for a malformed one", async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    noteStage("not-a-trace", { stage: "apply", status: "ok" });
    noteStage(undefined, { stage: "apply", status: "ok" });
    expect(await flushStages("not-a-trace")).toBeNull();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("reports a failed retention instead of swallowing it", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("{}", { status: 503 })));
    const log = vi.spyOn(console, "error").mockImplementation(() => undefined);
    noteStage(TRACE, { stage: "ui_outcome", status: "ok" });
    expect(await flushStages(TRACE)).toMatch(/could not be retained.*HTTP 503/);
    expect(log).toHaveBeenCalled();
    log.mockRestore();
  });
});
