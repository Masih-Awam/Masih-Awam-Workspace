import { describe, expect, it, vi } from "vitest";
import { friendlyFailureCopy } from "@/domain/assistant-failure-copy";
import {
  errorType,
  isLogSeverity,
  readLogAttributes,
  traceHttp,
  validLogAttributes,
  type FlowSpan,
} from "@/domain/flow-telemetry";
import { hasParameters, isFlowElement, isUiElement, type ExternalServiceElement, type FlowNode } from "@/domain/model";
import { executeCallServiceOperation, executeServiceCall } from "@/domain/run-service";

describe("assistant-failure-copy", () => {
  it("resolves known codes, legacy message prefixes, and null fallback", () => {
    expect(friendlyFailureCopy("no_model_block_in_output")).toContain("explanation instead of changes");
    expect(friendlyFailureCopy("no_model_changes")).toContain("nothing to change");
    expect(friendlyFailureCopy("provider_empty_output")).toContain("empty answer");
    expect(friendlyFailureCopy(null, "  Model output contained no <model> block here ")).toContain("explanation instead");
    expect(friendlyFailureCopy(undefined, "Model returned an empty <model> block")).toContain("nothing to change");
    expect(friendlyFailureCopy("", "Provider returned empty output")).toContain("empty answer");
    expect(friendlyFailureCopy("unknown_code", "Unrecognized error")).toBeNull();
    expect(friendlyFailureCopy(null, null)).toBeNull();
  });
});

describe("flow-telemetry", () => {
  it("validates log severities, attributes, and errorType", () => {
    expect(isLogSeverity("INFO")).toBe(true);
    expect(isLogSeverity("TRACE")).toBe(false);

    expect(readLogAttributes(undefined)).toEqual([]);
    expect(readLogAttributes("{bad")).toBeNull();
    expect(readLogAttributes("[123]")).toBeNull();
    expect(readLogAttributes('[{"key":"a","expression":"\\"b\\""}]')).toEqual([{ key: "a", expression: '"b"' }]);

    expect(validLogAttributes([{ key: "k1", expression: "1" }])).toBe(true);
    expect(validLogAttributes([{ key: "k1", expression: "1" }, { key: "k1", expression: "2" }])).toBe(false);
    expect(validLogAttributes([{ key: " ", expression: "1" }])).toBe(false);

    expect(errorType(new Error("boom"))).toBe("Error");
    expect(errorType(new TypeError("bad"))).toBe("TypeError");
    expect(errorType("string")).toBe("unknown");
  });

  it("traceHttp records span metadata for Request, custom method, error status, and abort/throw", async () => {
    const ends: unknown[] = [];
    const child = vi.fn((_name: string, _attrs: Record<string, unknown>) => ({
      child: vi.fn(),
      log: vi.fn(),
      end: (outcome?: unknown) => ends.push(outcome),
    })) as unknown as FlowSpan["child"];
    const parent: FlowSpan = { child, log: vi.fn(), end: vi.fn() };

    const okFetch = vi.fn(async () => new Response("ok", { status: 200 }));
    const traced = traceHttp(okFetch as typeof fetch, parent);
    await traced(new Request("https://api.example.com:8443/v1/items", { method: "POST" }));
    expect(ends[0]).toEqual({ attributes: { "http.response.status_code": 200 }, errorType: undefined });

    const errFetch = vi.fn(async () => new Response("nope", { status: 502 }));
    const ctrl = new AbortController();
    const tracedCustom = traceHttp(errFetch as typeof fetch, parent, ctrl.signal);
    await tracedCustom("not-a-valid-url", { method: "PURGE" });
    expect(ends[1]).toEqual({ attributes: { "http.response.status_code": 502 }, errorType: "502" });

    const failFetch = vi.fn(async () => {
      throw new TypeError("offline");
    });
    await expect(traceHttp(failFetch as typeof fetch, parent, ctrl.signal)("https://x.com")).rejects.toThrow("offline");
    expect(ends[2]).toEqual({ errorType: "TypeError" });

    ctrl.abort();
    await expect(traceHttp(failFetch as typeof fetch, parent, ctrl.signal)("https://x.com")).rejects.toThrow("offline");
    expect(ends[3]).toEqual({ errorType: undefined });
  });
});

describe("model element type guards", () => {
  it("checks isUiElement, isFlowElement, and hasParameters", () => {
    expect(isUiElement({ kind: "screen" })).toBe(true);
    expect(isUiElement({ kind: "block" })).toBe(true);
    expect(isUiElement({ kind: "entity" })).toBe(false);
    expect(isUiElement(null)).toBe(false);

    expect(isFlowElement({ kind: "serverAction" })).toBe(true);
    expect(isFlowElement({ kind: "workflow" })).toBe(true);
    expect(isFlowElement({ kind: "repositoryAction" })).toBe(true);
    expect(isFlowElement({ kind: "externalService" })).toBe(true);
    expect(isFlowElement({ kind: "clientAction" })).toBe(true);
    expect(isFlowElement({ kind: "screen" })).toBe(false);
    expect(isFlowElement(undefined)).toBe(false);

    expect(hasParameters({ kind: "screen" })).toBe(true);
    expect(hasParameters({ kind: "serverAction" })).toBe(true);
    expect(hasParameters({ kind: "entity" })).toBe(false);
    expect(hasParameters(null)).toBe(false);
  });
});

describe("run-service extra coverage", () => {
  const baseService = (overrides?: Partial<ExternalServiceElement>): ExternalServiceElement => ({
    id: "svc1",
    kind: "externalService",
    name: "Stripe",
    protocol: "rest",
    address: "https://api.example.com",
    tls: { mode: "default", files: {} } as unknown as ExternalServiceElement["tls"],
    auth: { type: "none", keyName: "", keyIn: "header", tokenUrl: "", scope: "", secrets: {} },
    headers: [],
    cookies: [],
    operations: [],
    ...overrides,
  }) as unknown as ExternalServiceElement;

  it("validates mTLS, insecure scheme, missing env var, cookie browser block, and oauth2 token errors", async () => {
    const project = { id: "p1", name: "App", kind: "backend" as const, elements: [] };
    const deps = {
      project: project as never,
      options: { onLine: vi.fn() },
      doFetch: vi.fn() as unknown as typeof fetch,
      emit: vi.fn(),
      secretOf: () => "sec",
    };
    const op = { id: "op1", name: "Get", httpMethod: "GET", route: "/items", params: [] } as never;

    await expect(
      executeServiceCall(deps, baseService({ tls: { mode: "mtls", files: {} } }), op, new Map(), 0),
    ).rejects.toThrow("Mutual TLS");

    await expect(
      executeServiceCall(deps, baseService({ address: "http://insecure.com" }), op, new Map(), 0),
    ).rejects.toThrow("must start with https://");

    await expect(
      executeServiceCall(
        deps,
        baseService({ headers: [{ id: "h1", name: "X-Key", value: "missing-env", fromEnvironment: true }] }),
        op,
        new Map(),
        0,
      ),
    ).rejects.toThrow("has no Environment variable");

    await expect(
      executeServiceCall(
        deps,
        baseService({ cookies: [{ id: "c1", name: "sid", value: "123", fromEnvironment: false }] }),
        op,
        new Map(),
        0,
      ),
    ).rejects.toThrow("cannot send cookies");

    await expect(
      executeServiceCall(
        deps,
        baseService({
          auth: { type: "oauth2", keyName: "", keyIn: "header", tokenUrl: "http://bad.com/token", scope: "", secrets: {} },
        }),
        op,
        new Map(),
        0,
      ),
    ).rejects.toThrow("token URL must start with https://");
  });

  it("handles executeCallServiceOperation missing target, not connected, and liveBackend HTTP calls", async () => {
    const node = { id: "n1", kind: "callServiceOperation", name: "Call", props: { serviceId: "svc1", operationId: "op1" } } as unknown as FlowNode;
    const be = {
      id: "be1",
      name: "Backend",
      kind: "backend" as const,
      elements: [
        {
          id: "svc1",
          kind: "exposedService",
          name: "OrdersApi",
          protocol: "rest",
          address: "/api",
          operations: [{ id: "op1", name: "GetOrder", httpMethod: "POST", route: "/orders/{id}", actionId: "act1" }],
          x: 0,
          y: 0,
        },
        { id: "act1", kind: "serverAction", name: "GetOrder", inputs: [{ name: "body", dataType: "text" }], outputs: [{ name: "res", dataType: "text" }], nodes: [], edges: [], x: 0, y: 0 },
      ],
    };
    const fe = {
      id: "fe1",
      name: "Frontend",
      kind: "frontend" as const,
      serviceImports: [{ projectId: "be1", serviceId: "svc1" }],
      elements: [],
    };

    const takeOutputs = vi.fn();
    const emit = vi.fn();

    // Missing target
    await expect(
      executeCallServiceOperation(
        {
          project: fe as never,
          projects: [fe as never],
          options: { onLine: vi.fn() },
          depth: 0,
          emit,
          inputsFor: () => new Map(),
          takeOutputs,
          runAction: vi.fn(),
        },
        node,
      ),
    ).rejects.toThrow("has no operation to call");

    // Not connected (liveBackend false)
    await executeCallServiceOperation(
      {
        project: fe as never,
        projects: [fe as never, be as never],
        options: { onLine: vi.fn(), liveBackend: false },
        depth: 0,
        emit,
        inputsFor: () => new Map(),
        takeOutputs,
        runAction: vi.fn(),
      },
      node,
    );
    expect(emit).toHaveBeenCalledWith("info", expect.stringContaining("not connected"), 0);

    // liveBackend true -> success JSON
    const fetchMock = vi.fn(async () => new Response(JSON.stringify({ ok: true }), { status: 200 }));
    await executeCallServiceOperation(
      {
        project: fe as never,
        projects: [fe as never, be as never],
        options: { onLine: vi.fn(), liveBackend: true, fetch: fetchMock as unknown as typeof fetch },
        depth: 0,
        emit,
        inputsFor: () => new Map([["body", { id: "42" }]]),
        takeOutputs,
        runAction: vi.fn(),
      },
      node,
    );
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/runtime/be1/api/orders/42", expect.objectContaining({ method: "POST" }));
    expect(takeOutputs).toHaveBeenCalled();

    // liveBackend 503 runtime_stopped & generic 500
    const fetch503 = vi.fn(async () => new Response(JSON.stringify({ error: "runtime_stopped" }), { status: 503 }));
    await expect(
      executeCallServiceOperation(
        {
          project: fe as never,
          projects: [fe as never, be as never],
          options: { onLine: vi.fn(), liveBackend: true, fetch: fetch503 as unknown as typeof fetch },
          depth: 0,
          emit,
          inputsFor: () => new Map(),
          takeOutputs,
          runAction: vi.fn(),
        },
        node,
      ),
    ).rejects.toThrow("sedang mati");

    const fetch500 = vi.fn(async () => new Response(JSON.stringify({ detail: "boom" }), { status: 500 }));
    await expect(
      executeCallServiceOperation(
        {
          project: fe as never,
          projects: [fe as never, be as never],
          options: { onLine: vi.fn(), liveBackend: true, fetch: fetch500 as unknown as typeof fetch },
          depth: 0,
          emit,
          inputsFor: () => new Map(),
          takeOutputs,
          runAction: vi.fn(),
        },
        node,
      ),
    ).rejects.toThrow("boom");
  });
});
