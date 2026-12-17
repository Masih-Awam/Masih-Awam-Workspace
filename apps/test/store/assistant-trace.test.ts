import { afterEach, describe, expect, it, vi } from "vitest";
import {
  collectReferenceProjectIds,
  createOperationTrace,
  fetchAssistantTrace,
  formatCausalError,
} from "@/store/assistant-trace";

describe("assistant-trace", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("createOperationTrace generates W3C traceparent and X-Request-Id with and without crypto", () => {
    const t1 = createOperationTrace();
    expect(t1.traceId).toMatch(/^[0-9a-f]{32}$/);
    const h1 = t1.nextHeaders();
    expect(h1.traceparent).toMatch(new RegExp(`^00-${t1.traceId}-[0-9a-f]{16}-01$`));
    expect(h1["X-Request-Id"]).toBeTruthy();

    // Fallback when crypto.getRandomValues / randomUUID are unavailable
    const origCrypto = globalThis.crypto;
    vi.stubGlobal("crypto", undefined);
    const t2 = createOperationTrace();
    const h2 = t2.nextHeaders();
    expect(h2.traceparent).toMatch(new RegExp(`^00-${t2.traceId}-[0-9a-f]{16}-01$`));
    expect(h2["X-Request-Id"]).toMatch(new RegExp(`^${t2.traceId.slice(0, 8)}-[0-9a-f]{16}$`));
    vi.stubGlobal("crypto", origCrypto);
  });

  it("formatCausalError formats friendly copy, diagnostics, and trace IDs", () => {
    expect(formatCausalError(null, "", null)).toBe("Assistant operation failed.");
    expect(formatCausalError({ message: "Boom", diagnostics: ["Boom", "Detail 1"] } as never, "fallback", "tr-1")).toBe(
      "Boom (Detail 1) [Trace: tr-1]",
    );
    expect(formatCausalError({ message: "Already [Trace: tr-1]", traceId: "tr-1" } as never, "fallback")).toBe(
      "Already [Trace: tr-1]",
    );
  });

  it("fetchAssistantTrace handles empty id, non-ok response, and JSON success", async () => {
    expect(await fetchAssistantTrace("")).toBeNull();
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce({ ok: false }));
    expect(await fetchAssistantTrace("tr-1")).toBeNull();
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce({ ok: true, json: async () => ({ traceId: "tr-1" }) }));
    expect(await fetchAssistantTrace("tr 1")).toEqual({ traceId: "tr-1" });
  });

  it("collectReferenceProjectIds collects forward, reverse, and name-similar siblings bounded to 5", () => {
    expect(collectReferenceProjectIds(undefined, [], ["exp-1"], "sel-1")).toEqual(["exp-1"]);

    const bound = {
      id: "p0",
      name: "Order Billing Portal",
      serviceImports: [{ projectId: "svc-1" }],
      imports: [{ projectId: "imp-1" }],
    };
    const all = [
      bound,
      { id: "rev-1", name: "Warehouse", serviceImports: [{ projectId: "p0" }] },
      { id: "rev-2", name: "Reporting", imports: [{ projectId: "p0" }] },
      { id: "sib-hi", name: "Order Billing API" },
      { id: "sib-lo", name: "Unrelated" },
      { id: "sel-1", name: "Order Selected" },
    ];
    const refs = collectReferenceProjectIds(bound, all, ["exp-1"], "sel-1");
    expect(refs).toEqual(["exp-1", "svc-1", "imp-1", "rev-1", "rev-2"]);
    expect(refs).not.toContain("sel-1");

    // Exercise sorting comparator with fewer imports so siblings are compared
    const refs2 = collectReferenceProjectIds({ id: "p0", name: "Order Billing" }, [
      { id: "p0", name: "Order Billing" },
      { id: "s1", name: "Unrelated" },
      { id: "s2", name: "Order Billing Admin" },
    ], []);
    expect(refs2).toEqual(["s2", "s1"]);
  });
});
