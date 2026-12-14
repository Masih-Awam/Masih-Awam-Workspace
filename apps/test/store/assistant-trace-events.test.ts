import { afterEach, describe, expect, it, vi } from "vitest";
import { flushPendingStages, flushStages, noteStage } from "../../src/store/assistant-trace-events";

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

  it("reports a failed retention, keeps the events queued, and delivers them on the next attempt", async () => {
    const fetchMock = vi.fn().mockResolvedValueOnce(new Response("{}", { status: 503 })).mockResolvedValue(new Response("{}", { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    const log = vi.spyOn(console, "error").mockImplementation(() => undefined);
    noteStage(TRACE, { stage: "ui_outcome", status: "ok" });
    expect(await flushStages(TRACE)).toMatch(/could not be retained.*HTTP 503/);
    expect(log).toHaveBeenCalled();
    expect(await flushPendingStages()).toEqual([]);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    const body = JSON.parse(String((fetchMock.mock.calls[1]![1] as RequestInit).body)) as { events: { stage: string }[] };
    expect(body.events.map((e) => e.stage)).toEqual(["ui_outcome"]);
    expect(await flushPendingStages()).toEqual([]);
    expect(fetchMock).toHaveBeenCalledTimes(2); // delivered once, nothing left
    log.mockRestore();
  });

  it("a response lost after the server stored the events is retried, never dropped", async () => {
    const fetchMock = vi.fn().mockRejectedValueOnce(new TypeError("network lost")).mockResolvedValue(new Response("{}", { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    const log = vi.spyOn(console, "error").mockImplementation(() => undefined);
    noteStage(TRACE, { stage: "apply", status: "ok" });
    expect(await flushStages(TRACE)).toMatch(/network lost/);
    expect(await flushStages(TRACE)).toBeNull();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    log.mockRestore();
  });
});
