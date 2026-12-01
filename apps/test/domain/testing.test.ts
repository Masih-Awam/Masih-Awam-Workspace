import { describe, expect, it } from "vitest";
import { defaultConnection } from "../../src/domain/database";
import { buildElement, createProject } from "../../src/domain/factories";
import { runTestCase, runTestSuite } from "../../src/domain/test-runner";
import { allowedAssertionKinds, methodologyForLayer } from "../../src/domain/testing";
import { validateProject } from "../../src/domain/validate";
import { defaultAuth } from "../../src/domain/services";
import type {
  ExposedServiceElement,
  RepositoryActionElement,
  ServerActionElement,
  TestSuiteElement,
} from "../../src/domain/model";

describe("layered testing methodology and rules", () => {
  it("enforces black-box for handlers and white-box for logic and repository", () => {
    expect(methodologyForLayer("handlers")).toBe("blackbox");
    expect(methodologyForLayer("logic")).toBe("whitebox");
    expect(methodologyForLayer("repository")).toBe("whitebox");

    const blackboxAssertions = allowedAssertionKinds("blackbox", "handlers");
    expect(blackboxAssertions).toContain("httpStatus");
    expect(blackboxAssertions).toContain("headerContains");
    expect(blackboxAssertions).toContain("bodyField");
    expect(blackboxAssertions).not.toContain("nodeExecuted");
    expect(blackboxAssertions).not.toContain("nodeNotExecuted");
    expect(blackboxAssertions).not.toContain("outputField");

    const whiteboxLogic = allowedAssertionKinds("whitebox", "logic");
    expect(whiteboxLogic).toContain("nodeExecuted");
    expect(whiteboxLogic).toContain("nodeNotExecuted");
    expect(whiteboxLogic).toContain("outputField");
    expect(whiteboxLogic).toContain("dbQueryCountMax");
  });

  it("warns in validateProject when a black-box handler suite uses stubs or white-box assertions", () => {
    const project = createProject({ name: "Test", description: "", kind: "backend", stackId: "express", colorId: "blue" });
    const sa = { ...(buildElement("serverAction", "GetItems") as ServerActionElement), id: "sa-1" };
    const svc: ExposedServiceElement = {
      ...(buildElement("exposedService", "ItemsAPI") as ExposedServiceElement),
      id: "svc-1",
      operations: [{ id: "op-1", name: "List", httpMethod: "GET", route: "/items", actionId: sa.id }],
    };
    const suite: TestSuiteElement = {
      id: "ts-bad",
      name: "Items E2E",
      kind: "testSuite",
      layer: "handlers",
      methodology: "blackbox",
      targetId: svc.id,
      operationId: "op-1",
      cases: [
        {
          id: "c1",
          name: "BadCase",
          inputs: {},
          stubs: [{ id: "st1", calleeId: "ra-1", behavior: "return", outputs: {} }],
          assertions: [{ id: "a1", kind: "nodeExecuted", operator: "eq", expected: "Start" }],
        },
      ],
    };
    project.elements.push(sa, svc, suite);
    const issues = validateProject(project);
    expect(issues.some((i) => i.id === "ts-bad:blackbox-violation")).toBe(true);
  });
});

describe("white-box unit, repository integration, and black-box E2E execution", () => {
  it("runs Logic white-box unit test with mocked Repository dependency (0 DB queries, branch coverage)", async () => {
    const project = createProject({ name: "Logic Unit", description: "", kind: "backend", stackId: "express", colorId: "blue" });

    const repo: RepositoryActionElement = {
      ...(buildElement("repositoryAction", "FindAccount") as RepositoryActionElement),
      id: "ra-acc",
      inputs: [{ id: "ri-1", name: "Email", dataType: "text" }],
      outputs: [
        { id: "ro-1", name: "Found", dataType: "boolean" },
        { id: "ro-2", name: "Role", dataType: "text" },
      ],
    };

    const sa: ServerActionElement = {
      ...(buildElement("serverAction", "CheckAdminService") as ServerActionElement),
      id: "sa-check",
      inputs: [{ id: "si-1", name: "Email", dataType: "text" }],
      outputs: [{ id: "so-1", name: "IsAdmin", dataType: "boolean" }],
      nodes: [
        { id: "n-start", type: "start", name: "Start", x: 0, y: 0, props: {}, assignments: [] },
        {
          id: "n-call",
          type: "runRepositoryAction",
          name: "FetchAcc",
          x: 0,
          y: 100,
          props: { actionId: repo.id, "in:ri-1": "Email", "out:ro-1": "so-1" },
          assignments: [],
        },
        {
          id: "n-if",
          type: "if",
          name: "CheckFound",
          x: 0,
          y: 200,
          props: { condition: "IsAdmin" },
          assignments: [],
        },
        {
          id: "n-yes",
          type: "assign",
          name: "MarkAdmin",
          x: -100,
          y: 300,
          props: {},
          assignments: [{ id: "a1", variableId: "so-1", value: "True" }],
        },
        {
          id: "n-no",
          type: "assign",
          name: "MarkDenied",
          x: 100,
          y: 300,
          props: {},
          assignments: [{ id: "a2", variableId: "so-1", value: "False" }],
        },
        { id: "n-end", type: "end", name: "End", x: 0, y: 400, props: {}, assignments: [] },
      ],
      edges: [
        { id: "e1", from: "n-start", port: "out", to: "n-call" },
        { id: "e2", from: "n-call", port: "out", to: "n-if" },
        { id: "e3", from: "n-if", port: "true", to: "n-yes" },
        { id: "e4", from: "n-if", port: "false", to: "n-no" },
        { id: "e5", from: "n-yes", port: "out", to: "n-end" },
        { id: "e6", from: "n-no", port: "out", to: "n-end" },
      ],
    };

    const suite: TestSuiteElement = {
      id: "ts-logic",
      name: "CheckAdminService Test",
      kind: "testSuite",
      layer: "logic",
      methodology: "whitebox",
      targetId: sa.id,
      cases: [
        {
          id: "case-hit",
          name: "Found via Stub",
          inputs: { Email: "admin@erp.local" },
          stubs: [{ id: "st-1", calleeId: repo.id, behavior: "return", outputs: { Found: true, Role: "HRAdmin" } }],
          assertions: [
            { id: "as-1", kind: "succeeded", operator: "eq", expected: "true" },
            { id: "as-2", kind: "outputField", target: "IsAdmin", operator: "eq", expected: "true" },
            { id: "as-3", kind: "nodeExecuted", operator: "eq", expected: "MarkAdmin" },
            { id: "as-4", kind: "nodeNotExecuted", operator: "eq", expected: "MarkDenied" },
            { id: "as-5", kind: "dbQueryCountMax", operator: "lte", expected: "0" },
          ],
        },
        {
          id: "case-err",
          name: "Stub Throws DB Error",
          inputs: { Email: "admin@erp.local" },
          stubs: [{ id: "st-2", calleeId: repo.id, behavior: "throw", errorMessage: "DB connection lost" }],
          assertions: [
            { id: "as-6", kind: "succeeded", operator: "eq", expected: "false" },
            { id: "as-7", kind: "errorContains", operator: "contains", expected: "DB connection lost" },
          ],
        },
      ],
    };

    project.elements.push(repo, sa, suite);

    const res = await runTestSuite(project, [project], suite, {
      runQuery: async () => {
        throw new Error("Real DB must not be called when stubbed!");
      },
    });
    expect(res.passedCount).toBe(2);
    expect(res.failedCount).toBe(0);
  });

  it("runs Repository white-box integration test with query count budget", async () => {
    const project = createProject({ name: "Repo Int", description: "", kind: "backend", stackId: "express", colorId: "blue" });
    project.database = { ...defaultConnection("postgres"), database: "erp", username: "app", schema: "auth" };

    const repo: RepositoryActionElement = {
      ...(buildElement("repositoryAction", "FindUser") as RepositoryActionElement),
      id: "ra-user",
      inputs: [{ id: "ri-1", name: "Email", dataType: "text" }],
      outputs: [{ id: "ro-1", name: "Found", dataType: "boolean" }],
      nodes: [
        { id: "n-start", type: "start", name: "Start", x: 0, y: 0, props: {}, assignments: [] },
        {
          id: "n-sql",
          type: "sql",
          name: "QueryUser",
          x: 0,
          y: 120,
          props: {
            sql: "SELECT id FROM auth.users WHERE email = @Email",
            readOnly: "true",
            params: JSON.stringify([{ id: "p1", name: "Email", valueExpr: "Email" }]),
          },
          assignments: [],
        },
        {
          id: "n-assign",
          type: "assign",
          name: "SetFound",
          x: 0,
          y: 240,
          props: {},
          assignments: [{ id: "a1", variableId: "ro-1", value: "not QueryUser.Empty" }],
        },
        { id: "n-end", type: "end", name: "End", x: 0, y: 360, props: {}, assignments: [] },
      ],
      edges: [
        { id: "e1", from: "n-start", port: "out", to: "n-sql" },
        { id: "e2", from: "n-sql", port: "out", to: "n-assign" },
        { id: "e3", from: "n-assign", port: "out", to: "n-end" },
      ],
    };

    const suite: TestSuiteElement = {
      id: "ts-repo",
      name: "FindUser Test",
      kind: "testSuite",
      layer: "repository",
      methodology: "whitebox",
      targetId: repo.id,
      cases: [
        {
          id: "c-repo",
          name: "Existing User",
          inputs: { Email: "admin@erp.local" },
          assertions: [
            { id: "a1", kind: "succeeded", operator: "eq", expected: "true" },
            { id: "a2", kind: "outputField", target: "Found", operator: "eq", expected: "true" },
            { id: "a3", kind: "nodeExecuted", operator: "eq", expected: "SetFound" },
            { id: "a4", kind: "dbQueryCountMax", operator: "lte", expected: "1" },
          ],
        },
      ],
    };
    project.elements.push(repo, suite);

    const res = await runTestCase(project, [project], suite, suite.cases[0], {
      runQuery: async () => ({
        ok: true,
        rows: [{ id: "1" }],
        count: 1,
        rowsAffected: 0,
        truncated: false,
        durationMs: 4,
      }),
    });
    expect(res.passed).toBe(true);
    expect(res.dbCount).toBe(1);
  });

  it("runs Handler black-box E2E test with Protected Auth Middleware", async () => {
    const project = createProject({ name: "Handler E2E", description: "", kind: "backend", stackId: "express", colorId: "blue" });

    const authAction: ServerActionElement = {
      ...(buildElement("serverAction", "VerifySession") as ServerActionElement),
      id: "sa-auth",
      inputs: [{ id: "ai-1", name: "Token", dataType: "text" }],
      nodes: [
        { id: "a-s", type: "start", name: "Start", x: 0, y: 0, props: {}, assignments: [] },
        { id: "a-if", type: "if", name: "HasToken", x: 0, y: 100, props: { condition: 'Token <> ""' }, assignments: [] },
        { id: "a-ok", type: "end", name: "End", x: -100, y: 200, props: {}, assignments: [] },
        {
          id: "a-401",
          type: "raiseException",
          name: "Reject401",
          x: 100,
          y: 200,
          props: { status: "401", message: '"Unauthorized"', challenge: "Bearer" },
          assignments: [],
        },
      ],
      edges: [
        { id: "ae1", from: "a-s", port: "out", to: "a-if" },
        { id: "ae2", from: "a-if", port: "true", to: "a-ok" },
        { id: "ae3", from: "a-if", port: "false", to: "a-401" },
      ],
    };

    const handlerAction: ServerActionElement = {
      ...(buildElement("serverAction", "ListGrades") as ServerActionElement),
      id: "sa-list",
      nodes: [
        { id: "h-s", type: "start", name: "Start", x: 0, y: 0, props: {}, assignments: [] },
        {
          id: "h-200",
          type: "httpResponse",
          name: "Ok200",
          x: 0,
          y: 120,
          props: { status: "200", body: `'{"items":["G1","G2"]}'` },
          assignments: [],
        },
      ],
      edges: [{ id: "he1", from: "h-s", port: "out", to: "h-200" }],
    };

    const svc: ExposedServiceElement = {
      ...(buildElement("exposedService", "GradesAPI") as ExposedServiceElement),
      id: "svc-grades",
      auth: { ...defaultAuth(), type: "action", authActionId: authAction.id },
      address: "/api/v1/grades",
      operations: [{ id: "op-list", name: "List", httpMethod: "GET", route: "/", actionId: handlerAction.id }],
    };

    const suite: TestSuiteElement = {
      id: "ts-e2e",
      name: "GET /grades E2E",
      kind: "testSuite",
      layer: "handlers",
      methodology: "blackbox",
      targetId: svc.id,
      operationId: "op-list",
      cases: [
        {
          id: "c-401",
          name: "Unauthorized without token",
          inputs: {},
          authInputs: { Token: "" },
          assertions: [{ id: "ea1", kind: "httpStatus", operator: "eq", expected: "401" }],
        },
        {
          id: "c-200",
          name: "Authorized returns items",
          inputs: {},
          authInputs: { Token: "valid-token" },
          assertions: [
            { id: "ea2", kind: "httpStatus", operator: "eq", expected: "200" },
            { id: "ea3", kind: "bodyField", target: "items.0", operator: "eq", expected: "G1" },
          ],
        },
      ],
    };

    project.elements.push(authAction, handlerAction, svc, suite);
    const res = await runTestSuite(project, [project], suite);
    expect(res.passedCount).toBe(2);
    expect(res.failedCount).toBe(0);
  });
});
