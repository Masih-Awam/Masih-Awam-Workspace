import { describe, expect, it } from "vitest";
import { upgradeProjects } from "../src/domain/migrate";
import type { Project } from "../src/domain/project";
import { addressProblem, routeProblem } from "../src/domain/services";
import { validateProject } from "../src/domain/validate";

describe("upgradeProjects and validator null/shape guards", () => {
  it("normalizes MCP-shaped exposedService with basePath/path/method and missing params/auth", () => {
    const rawProject = {
      id: "orderflow-test",
      name: "OrderFlow Test",
      kind: "fullstack",
      stackId: "nextjs",
      elements: [
        {
          id: "api-orders",
          kind: "exposedService",
          name: "OrdersApi",
          basePath: "/api/orders",
          operations: [
            {
              id: "op-list",
              name: "ListOrdersOp",
              method: "GET",
              path: "/list",
              actionId: "srv-list",
              allowAnonymous: true,
            },
          ],
        },
        {
          id: "ent-order",
          kind: "entity",
          name: "Order",
          isStatic: false,
          attributes: [{ id: "ord-id", name: "Id", dataType: "text", mandatory: true }],
          records: [{ id: "r1", values: { "ord-id": 123 as unknown as string } }],
        },
        {
          id: "srv-list",
          kind: "serverAction",
          name: "ListOrdersServer",
          nodes: [
            { id: "n1", type: "start", name: "Start" },
            { id: "n2", type: "end", name: "End" },
          ],
          edges: [{ id: "e1", from: "n1", port: "out", to: "n2" }],
        },
        {
          id: "repo-list",
          kind: "repositoryAction",
          name: "RepoListOrders",
          nodes: [
            { id: "n1", type: "start", name: "Start" },
            { id: "n2", type: "end", name: "End" },
          ],
          edges: [{ id: "e1", from: "n1", port: "out", to: "n2" }],
        },
        {
          id: "ts-1",
          kind: "testSuite",
          name: "RepoListOrdersTests",
          layer: "repository",
          targetId: "repo-list",
          cases: [{ id: "tc-1", name: "basic case" }],
        },
      ],
    } as unknown as Project;

    const [upgraded] = upgradeProjects([rawProject]);
    const api = upgraded.elements.find((e) => e.id === "api-orders");
    expect(api?.kind).toBe("exposedService");
    if (api?.kind === "exposedService") {
      expect(api.protocol).toBe("rest");
      expect(api.address).toBe("/api/orders");
      expect(api.auth.type).toBe("none");
      expect(api.operations[0]?.httpMethod).toBe("GET");
      expect(api.operations[0]?.route).toBe("/list");
      expect(Array.isArray(api.operations[0]?.params)).toBe(true);
    }

    const entity = upgraded.elements.find((e) => e.id === "ent-order");
    if (entity?.kind === "entity") {
      expect(entity.records[0]?.values["ord-id"]).toBe("123");
    }

    expect(() => validateProject(upgraded, [upgraded])).not.toThrow();
  });

  it("handles undefined address/route without throwing trim errors", () => {
    expect(addressProblem("rest", true, undefined as unknown as string)).toBeTruthy();
    expect(routeProblem("rest", undefined as unknown as string, true)).toBeTruthy();
  });

  it("sanitizes unknown widget types (such as legacy 'table') to container without crashing", () => {
    const rawProject = {
      id: "widget-sanitize-test",
      name: "Widget Sanitize Test",
      kind: "frontend",
      stackId: "react",
      elements: [
        {
          id: "scr-1",
          kind: "screen",
          name: "Home",
          route: "/",
          widgets: [
            {
              id: "w-tbl",
              type: "table",
              name: "DataTable",
              props: {},
              children: [],
            },
          ],
        },
      ],
    } as unknown as Project;

    const [upgraded] = upgradeProjects([rawProject]);
    const scr = upgraded.elements.find((e) => e.id === "scr-1");
    expect(scr?.kind).toBe("screen");
    if (scr?.kind === "screen") {
      expect(scr.widgets[0]?.type).toBe("container");
    }
    expect(() => validateProject(upgraded, [upgraded])).not.toThrow();
  });
});
