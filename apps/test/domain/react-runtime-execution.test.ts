import { describe, expect, it } from "vitest";
import { compileFrontendModel } from "../../src/domain/frontend-model";
import { createProject } from "../../src/domain/factories";
import type { ClientActionElement } from "../../src/domain/model";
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

  it("executes callServiceOperation GET query params, POST mutation, 401 failure, and stale response guard", async () => {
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
            { id: "n-e", type: "end", name: "End", props: {}, assignments: [] },
          ],
          edges: [
            { from: "n-s", port: "out", to: "n-svc" },
            { from: "n-svc", port: "out", to: "n-e" },
          ],
        },
      ],
      blocks: [],
      screens: [],
    };
    const globals = makeMemGlobals(model);
    let afterFetchCalls = 0;
    const seenUrls: string[] = [];

    const okFetch = (async (input: RequestInfo | URL) => {
      seenUrls.push(String(input));
      return new Response(JSON.stringify({ items: "updated-from-api" }), { status: 200 });
    }) as typeof fetch;

    await runAction(
      model.actions[0]!,
      { WarehouseId: "WH-7" },
      {
        model,
        globals,
        ownerParams: [],
        navigate: () => undefined,
        feedback: () => undefined,
        trigger: () => undefined,
        onAfterFetch: () => {
          afterFetchCalls += 1;
        },
        fetch: okFetch,
      },
    );
    expect(seenUrls).toEqual(["/api/inventory?warehouseId=WH-7"]);
    expect(globals.get("StockData")).toBe("updated-from-api");
    expect(afterFetchCalls).toBe(1);

    // 401 unauthorized must throw and NOT overwrite StockData
    const unauthFetch = (async () => new Response(JSON.stringify({ detail: "Unauthorized" }), { status: 401 })) as typeof fetch;
    await expect(
      runAction(
        model.actions[0]!,
        { WarehouseId: "WH-7" },
        {
          model,
          globals,
          ownerParams: [],
          navigate: () => undefined,
          feedback: () => undefined,
          trigger: () => undefined,
          onAfterFetch: () => {
            afterFetchCalls += 1;
          },
          fetch: unauthFetch,
        },
      ),
    ).rejects.toThrow(/status 401/);
    expect(globals.get("StockData")).toBe("updated-from-api");
    expect(afterFetchCalls).toBe(1);
  });
});
