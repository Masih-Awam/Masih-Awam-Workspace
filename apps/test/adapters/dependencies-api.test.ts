import { afterEach, describe, expect, it, vi } from "vitest";
import {
  fetchDependencyOperation,
  fetchDependencyOperations,
  retryDependencyOperation,
  startDependencyOperation,
} from "../../src/adapters/dependencies-api";

const op = {
  id: "op-1",
  kind: "connector",
  targetId: "sqlite",
  action: "install",
  os: "linux",
  arch: "amd64",
  status: "running",
  phase: "checksum",
  createdAt: "2026-12-28T00:00:00Z",
  updatedAt: "2026-12-28T00:00:01Z",
  retryable: false,
  latestSequence: 2,
  events: [{ sequence: 2, timestamp: "2026-12-28T00:00:01Z", level: "info", message: "verified" }],
};

afterEach(() => vi.unstubAllGlobals());

describe("dependencies api", () => {
  it("parses RFC 9457 Problem Details without dropping typed fields", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            status: 422,
            detail: "missing reviewed pin",
            code: "trust_pin_missing",
            remediation: "Update the manifest.",
            retryable: false,
            phase: "checksum",
          }),
          { status: 422, headers: { "Content-Type": "application/problem+json" } },
        ),
      ),
    );
    const res = await startDependencyOperation({ kind: "toolchain", targetId: "nodejs", action: "install" });
    expect(res.ok).toBe(false);
    if (!res.ok) {
      expect(res.problem).toMatchObject({ code: "trust_pin_missing", message: "missing reviewed pin", remediation: "Update the manifest.", phase: "checksum" });
      expect(res.message).toContain("missing reviewed pin");
    }
  });

  it("reads operation history, incremental detail and retry with JSON POST", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(new Response(JSON.stringify([op]), { status: 200 }))
      .mockResolvedValueOnce(new Response(JSON.stringify(op), { status: 200 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ ...op, id: "op-2", previousOperationId: "op-1", status: "queued" }), { status: 202 }));
    vi.stubGlobal("fetch", fetchMock);
    const list = await fetchDependencyOperations({ kind: "connector", targetId: "sqlite", limit: 5 });
    expect(list.ok && list.operations[0].events?.[0].message).toBe("verified");
    const detail = await fetchDependencyOperation("op-1", 2);
    expect(detail.ok && detail.operation.phase).toBe("checksum");
    const retry = await retryDependencyOperation("op-1");
    expect(retry.ok && retry.operation.previousOperationId).toBe("op-1");
    expect((fetchMock.mock.calls[1] as [string, RequestInit])[0]).toBe("/api/v1/dependencies/operations/op-1?after=2");
    const retryInit = (fetchMock.mock.calls[2] as [string, RequestInit])[1];
    expect(retryInit.method).toBe("POST");
    expect(retryInit.headers).toEqual({ "Content-Type": "application/json" });
  });

  it("rejects malformed operation payloads instead of faking success", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(JSON.stringify({ id: "x" }), { status: 200 })));
    const res = await fetchDependencyOperation("x");
    expect(res.ok).toBe(false);
  });
});
