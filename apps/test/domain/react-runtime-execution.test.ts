import { describe, expect, it } from "vitest";
import { compileFrontendModel } from "../../src/domain/frontend-model";
import { buildElement, createProject } from "../../src/domain/factories";
import type { ClientActionElement, ExposedServiceElement, ServerLogicElement } from "../../src/domain/model";
import { runAction } from "../../../backend/internal/codegen/react/runtime/flow";
import { Globals } from "../../../backend/internal/codegen/react/runtime/store";
import type { ActionDef, Model } from "../../../backend/internal/codegen/react/runtime/types";

function makeMemGlobals(model: Model) {
  const mem = new Map<string, string>();
  return new Globals(model, {
    getItem: (k) => mem.get(k) ?? null,
    setItem: (k, v) => {
      mem.set(k, v);
    },
  });
}

describe("generated React runtime execution (loops, services, events, exceptions)", () => {
  it("executes compiled forEach loops with 0, 1, and multiple items without infinite recursion", async () => {
    const proj = createProject({ name: "LoopApp", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    const compiled = compileFrontendModel(
      {
        schemaVersion: 2,
        variables: [{ name: "Items", type: "list:text", value: "[]" }],
        actions: [
          {
            name: "SumItems",
            inputs: [{ name: "List", type: "list:text" }],
            outputs: [{ name: "Count", type: "integer" }],
            steps: [
              { assign: [{ to: "Count", value: "0" }] },
              {
                forEach: "List",
                steps: [{ assign: [{ to: "Count", value: "Count + 1" }] }],
              },
            ],
          },
        ],
      },
      proj,
    );
    expect(compiled.problems).toEqual([]);
    const act = compiled.elements.find((e): e is ClientActionElement => e.kind === "clientAction" && e.name === "SumItems")!;

    const model: Model = {
      projectId: proj.id,
      structures: [],
      variables: [],
      actions: [act as unknown as ActionDef],
      blocks: [],
      screens: [],
    };
    const globals = makeMemGlobals(model);
    const ctx = {
      model,
      globals,
      ownerParams: [],
      navigate: () => undefined,
      feedback: () => undefined,
      trigger: () => undefined,
    };

    expect(await runAction(model.actions[0]!, { List: [] }, ctx)).toEqual({ Count: 0 });
    expect(await runAction(model.actions[0]!, { List: ["a"] }, ctx)).toEqual({ Count: 1 });
    expect(await runAction(model.actions[0]!, { List: ["a", "b", "c"] }, ctx)).toEqual({ Count: 3 });
  });

  it("compiles linked-backend serviceImports via operationTarget and executes GET and POST through runAction", async () => {
    const getServerAct: ServerLogicElement = {
      ...(buildElement("serverAction", "GetInventory") as ServerLogicElement),
      id: "srv-act-get",
      inputs: [{ id: "sp-wh", name: "warehouseId", dataType: "text" }],
      outputs: [{ id: "sp-items", name: "items", dataType: "text" }],
    };
    const postServerAct: ServerLogicElement = {
      ...(buildElement("serverAction", "SubmitCount") as ServerLogicElement),
      id: "srv-act-post",
      inputs: [
        { id: "sp-item-id", name: "itemId", dataType: "text" },
        { id: "sp-qty", name: "counted", dataType: "integer" },
      ],
      outputs: [{ id: "sp-var", name: "variance", dataType: "integer" }],
    };
    const exposedSvc: ExposedServiceElement = {
      ...(buildElement("exposedService", "InventoryApi") as ExposedServiceElement),
      id: "exp-svc-1",
      protocol: "rest",
      address: "/api/v1",
      operations: [
        { id: "op-get", name: "ListInventory", httpMethod: "GET", route: "/inventory", actionId: getServerAct.id },
        { id: "op-post", name: "RecordCount", httpMethod: "POST", route: "/counts", actionId: postServerAct.id },
      ],
    };
    const backendProj = createProject({ name: "BackendSvc", description: "", kind: "backend", stackId: "go", colorId: "slate" });
    backendProj.elements = [getServerAct, postServerAct, exposedSvc];

    const frontendProj = createProject({ name: "FrontendApp", description: "", kind: "frontend", stackId: "react", colorId: "blue" });
    frontendProj.serviceImports = [{ projectId: backendProj.id, serviceId: exposedSvc.id }];

    const compiled = compileFrontendModel(
      {
        schemaVersion: 2,
        variables: [
          { name: "StockData", type: "text", value: '"initial"' },
          { name: "LastVariance", type: "integer", value: "0" },
        ],
        actions: [
          {
            name: "LoadStock",
            inputs: [{ name: "WarehouseId", type: "text" }],
            steps: [
              {
                callService: {
                  service: "InventoryApi",
                  operation: "ListInventory",
                  inputs: { warehouseId: "WarehouseId" },
                  outputs: { items: "StockData" },
                },
              },
            ],
          },
          {
            name: "SaveCount",
            inputs: [
              { name: "ItemId", type: "text" },
              { name: "Qty", type: "integer" },
            ],
            steps: [
              {
                callService: {
                  service: "InventoryApi",
                  operation: "RecordCount",
                  inputs: { itemId: "ItemId", counted: "Qty" },
                  outputs: { variance: "LastVariance" },
                },
              },
            ],
          },
        ],
      },
      frontendProj,
      { projects: [backendProj, frontendProj] },
    );
    expect(compiled.problems).toEqual([]);

    const loadAct = compiled.elements.find((e): e is ClientActionElement => e.kind === "clientAction" && e.name === "LoadStock")!;
    const loadSvcNode = loadAct.nodes.find((n) => n.type === "callServiceOperation")!;
    expect(loadSvcNode.props["in:sp-wh"]).toBe("WarehouseId");
    expect(loadSvcNode.props["inName:sp-wh"]).toBe("warehouseId");
    expect(loadSvcNode.props["outName:sp-items"]).toBe("items");
    const saveAct = compiled.elements.find((e): e is ClientActionElement => e.kind === "clientAction" && e.name === "SaveCount")!;
    const model: Model = {
      projectId: frontendProj.id,
      structures: [],
      variables: compiled.elements.filter((e) => e.kind === "clientVariable") as unknown as Model["variables"],
      services: [{ id: exposedSvc.id, projectId: backendProj.id, name: exposedSvc.name, basePath: exposedSvc.address }],
      actions: [loadAct as unknown as ActionDef, saveAct as unknown as ActionDef],
      blocks: [],
      screens: [],
    };
    const globals = makeMemGlobals(model);
    const seen: { url: string; method: string; body?: string }[] = [];
    let afterFetchCalls = 0;

    const mockFetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      const method = init?.method ?? "GET";
      seen.push({ url, method, body: typeof init?.body === "string" ? init.body : undefined });
      if (url.includes("/inventory")) {
        return new Response(JSON.stringify({ items: "WH-7:100" }), { status: 200 });
      }
      return new Response(JSON.stringify({ variance: -5 }), { status: 200 });
    }) as typeof fetch;

    const ctx = {
      model,
      globals,
      ownerParams: [],
      navigate: () => undefined,
      feedback: () => undefined,
      trigger: () => undefined,
      onAfterFetch: () => {
        afterFetchCalls += 1;
      },
      fetch: mockFetch,
    };

    await runAction(model.actions[0]!, { WarehouseId: "WH-7" }, ctx);
    expect(globals.get("StockData")).toBe("WH-7:100");
    await runAction(model.actions[1]!, { ItemId: "SKU-1", Qty: 95 }, ctx);
    expect(globals.get("LastVariance")).toBe(-5);
    expect(afterFetchCalls).toBe(2);
    expect(seen).toEqual([
      { url: "/api/v1/inventory?warehouseId=WH-7", method: "GET", body: undefined },
      { url: "/api/v1/counts", method: "POST", body: JSON.stringify({ itemId: "SKU-1", counted: 95 }) },
    ]);
  });

  it("handles 401 failures, stops superseded stale responses before downstream nodes, and isolates concurrent block instances", async () => {
    const model: Model = {
      projectId: "p-svc",
      structures: [],
      variables: [{ id: "v-stock", name: "StockData", dataType: "text", kind: "client", value: '"initial"' }],
      services: [{ id: "svc-1", projectId: "svc-proj", name: "InventoryApi", basePath: "/api" }],
      actions: [
        {
          id: "a-get",
          name: "FetchStock",
          inputs: [{ id: "in-wh", name: "WarehouseId", dataType: "text" }],
          outputs: [],
          locals: [],
          nodes: [
            { id: "n-s", type: "start", name: "Start", props: {}, assignments: [] },
            {
              id: "n-svc",
              type: "callServiceOperation",
              name: "GetInventory",
              props: {
                serviceId: "svc-1",
                operationId: "op-get",
                method: "GET",
                path: "/inventory",
                "in:warehouseId": "WarehouseId",
                "out:items": "v-stock",
              },
              assignments: [],
            },
            {
              id: "n-fb",
              type: "feedbackMessage",
              name: "NotifyDone",
              props: { message: '"loaded"', messageType: "success" },
              assignments: [],
            },
            { id: "n-e", type: "end", name: "End", props: {}, assignments: [] },
          ],
          edges: [
            { from: "n-s", port: "out", to: "n-svc" },
            { from: "n-svc", port: "out", to: "n-fb" },
            { from: "n-fb", port: "out", to: "n-e" },
          ],
        },
      ],
      blocks: [],
      screens: [],
    };
    const globals = makeMemGlobals(model);
    const feedbackCalls: string[] = [];

    // 401 unauthorized must throw and NOT overwrite StockData or emit success feedback
    const unauthFetch = (async () => new Response(JSON.stringify({ detail: "Unauthorized" }), { status: 401 })) as typeof fetch;
    await expect(
      runAction(
        model.actions[0]!,
        { WarehouseId: "WH-1" },
        {
          model,
          globals,
          ownerParams: [],
          navigate: () => undefined,
          feedback: (_k, text) => feedbackCalls.push(text),
          trigger: () => undefined,
          fetch: unauthFetch,
        },
      ),
    ).rejects.toThrow(/status 401/);
    expect(globals.get("StockData")).toBe("initial");
    expect(feedbackCalls).toEqual([]);

    // Out-of-order responses on the same instanceId: slow call #1 must NOT overwrite fast call #2 or fire NotifyDone twice
    let releaseFirst!: () => void;
    const firstGate = new Promise<void>((r) => {
      releaseFirst = r;
    });
    let callNum = 0;
    const racingFetch = (async () => {
      callNum += 1;
      const myCall = callNum;
      if (myCall === 1) {
        await firstGate;
        return new Response(JSON.stringify({ items: "stale-first" }), { status: 200 });
      }
      return new Response(JSON.stringify({ items: "fresh-second" }), { status: 200 });
    }) as typeof fetch;

    const p1 = runAction(
      model.actions[0]!,
      { WarehouseId: "WH-1" },
      {
        model,
        globals,
        ownerParams: [],
        instanceId: "inst-same",
        navigate: () => undefined,
        feedback: (_k, text) => feedbackCalls.push(text),
        trigger: () => undefined,
        fetch: racingFetch,
      },
    );
    const p2 = runAction(
      model.actions[0]!,
      { WarehouseId: "WH-2" },
      {
        model,
        globals,
        ownerParams: [],
        instanceId: "inst-same",
        navigate: () => undefined,
        feedback: (_k, text) => feedbackCalls.push(text),
        trigger: () => undefined,
        fetch: racingFetch,
      },
    );
    await p2;
    releaseFirst();
    await p1;
    expect(globals.get("StockData")).toBe("fresh-second");
    expect(feedbackCalls).toEqual(["loaded"]);

    // Concurrent calls on two distinct block instances must NOT cancel each other
    feedbackCalls.length = 0;
    let releaseInstA!: () => void;
    const instAGate = new Promise<void>((r) => {
      releaseInstA = r;
    });
    let instSeq = 0;
    const multiInstFetch = (async () => {
      instSeq += 1;
      const n = instSeq;
      if (n === 1) {
        await instAGate;
        return new Response(JSON.stringify({ items: "from-block-a" }), { status: 200 });
      }
      return new Response(JSON.stringify({ items: "from-block-b" }), { status: 200 });
    }) as typeof fetch;

    const blockA = runAction(
      model.actions[0]!,
      { WarehouseId: "A" },
      {
        model,
        globals,
        ownerParams: [],
        instanceId: "block-a",
        navigate: () => undefined,
        feedback: (_k, text) => feedbackCalls.push(text),
        trigger: () => undefined,
        fetch: multiInstFetch,
      },
    );
    const blockB = runAction(
      model.actions[0]!,
      { WarehouseId: "B" },
      {
        model,
        globals,
        ownerParams: [],
        instanceId: "block-b",
        navigate: () => undefined,
        feedback: (_k, text) => feedbackCalls.push(text),
        trigger: () => undefined,
        fetch: multiInstFetch,
      },
    );
    await blockB;
    releaseInstA();
    await blockA;
    expect(feedbackCalls).toEqual(["loaded", "loaded"]);
  });

  it("propagates nested child action cancellation so parent does not run downstream feedback or assignments", async () => {
    const model: Model = {
      projectId: "p-nested",
      structures: [],
      variables: [{ id: "v-done", name: "ParentDone", dataType: "boolean", kind: "client", value: "false" }],
      services: [{ id: "svc-1", projectId: "svc-proj", name: "InventoryApi", basePath: "/api" }],
      actions: [
        {
          id: "a-child",
          name: "ChildFetch",
          inputs: [],
          outputs: [],
          locals: [],
          nodes: [
            { id: "c-s", type: "start", name: "Start", props: {}, assignments: [] },
            {
              id: "c-svc",
              type: "callServiceOperation",
              name: "GetInventory",
              props: { serviceId: "svc-1", operationId: "op-1", method: "GET", path: "/inventory" },
              assignments: [],
            },
            { id: "c-e", type: "end", name: "End", props: {}, assignments: [] },
          ],
          edges: [
            { from: "c-s", port: "out", to: "c-svc" },
            { from: "c-svc", port: "out", to: "c-e" },
          ],
        },
        {
          id: "a-parent",
          name: "ParentFlow",
          inputs: [],
          outputs: [],
          locals: [],
          nodes: [
            { id: "p-s", type: "start", name: "Start", props: {}, assignments: [] },
            { id: "p-call", type: "runClientAction", name: "RunChild", props: { actionId: "a-child" }, assignments: [] },
            { id: "p-assign", type: "assign", name: "MarkDone", props: {}, assignments: [{ variableId: "v-done", value: "true" }] },
            { id: "p-fb", type: "feedbackMessage", name: "Toast", props: { message: '"parent-done"', messageType: "success" }, assignments: [] },
            { id: "p-e", type: "end", name: "End", props: {}, assignments: [] },
          ],
          edges: [
            { from: "p-s", port: "out", to: "p-call" },
            { from: "p-call", port: "out", to: "p-assign" },
            { from: "p-assign", port: "out", to: "p-fb" },
            { from: "p-fb", port: "out", to: "p-e" },
          ],
        },
      ],
      blocks: [],
      screens: [],
    };
    const globals = makeMemGlobals(model);
    const feedbackCalls: string[] = [];
    const ac = new AbortController();

    const abortingFetch = (async () => {
      ac.abort();
      return new Response(JSON.stringify({}), { status: 200 });
    }) as typeof fetch;

    await runAction(
      model.actions[1]!,
      {},
      {
        model,
        globals,
        ownerParams: [],
        signal: ac.signal,
        navigate: () => undefined,
        feedback: (_k, text) => feedbackCalls.push(text),
        trigger: () => undefined,
        fetch: abortingFetch,
      },
    );
    expect(globals.get("ParentDone")).toBe(false);
    expect(feedbackCalls).toEqual([]);
  });
});
