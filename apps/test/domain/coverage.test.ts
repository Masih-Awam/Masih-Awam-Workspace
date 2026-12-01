import { describe, expect, it } from "vitest";
import { computeFlowCoverage, computeProjectCoverage } from "../../src/domain/coverage";
import { defaultConnection } from "../../src/domain/database";
import { buildElement, createProject } from "../../src/domain/factories";
import { defaultAuth } from "../../src/domain/services";
import { runTestCase, runTestSuite } from "../../src/domain/test-runner";
import type {
  EntityElement,
  ExposedServiceElement,
  RepositoryActionElement,
  ServerActionElement,
  TestSuiteElement,
} from "../../src/domain/model";

describe("flow and project test coverage", () => {
  it("calculates node and branch coverage across cases and ignores dbStub on black-box handlers", async () => {
    const project = createProject({ name: "CovApp", description: "", kind: "backend", stackId: "express", colorId: "blue" });
    project.database = defaultConnection("postgres");

    const itemEntity: EntityElement = {
      ...(buildElement("entity", "Item") as EntityElement),
      id: "ent-item",
    };

    const repo: RepositoryActionElement = {
      ...(buildElement("repositoryAction", "WriteItem") as RepositoryActionElement),
      id: "ra-write",
      inputs: [{ id: "ri-1", name: "Name", dataType: "text" }],
      outputs: [{ id: "ro-1", name: "Id", dataType: "text" }],
      nodes: [
        { id: "rn-s", type: "start", name: "Start", x: 0, y: 0, props: {}, assignments: [] },
        {
          id: "rn-ea",
          type: "entityAction",
          name: "InsertItem",
          x: 0,
          y: 100,
          props: { action: "Create", entityId: itemEntity.id, values: "{}" },
          assignments: [],
        },
        {
          id: "rn-assign",
          type: "assign",
          name: "SetId",
          x: 0,
          y: 200,
          props: {},
          assignments: [{ id: "ra-1", variableId: "ro-1", value: "InsertItem.Id" }],
        },
        { id: "rn-e", type: "end", name: "End", x: 0, y: 300, props: {}, assignments: [] },
      ],
      edges: [
        { id: "re-1", from: "rn-s", port: "out", to: "rn-ea" },
        { id: "re-2", from: "rn-ea", port: "out", to: "rn-assign" },
        { id: "re-3", from: "rn-assign", port: "out", to: "rn-e" },
      ],
    };

    const sa: ServerActionElement = {
      ...(buildElement("serverAction", "CheckFlag") as ServerActionElement),
      id: "sa-flag",
      inputs: [{ id: "si-1", name: "Flag", dataType: "boolean" }],
      nodes: [
        { id: "sn-s", type: "start", name: "Start", x: 0, y: 0, props: {}, assignments: [] },
        { id: "sn-if", type: "if", name: "IsFlagTrue", x: 0, y: 100, props: { condition: "Flag" }, assignments: [] },
        { id: "sn-t", type: "httpResponse", name: "Ok200", x: -100, y: 200, props: { status: "200", body: `'{"ok":true}'` }, assignments: [] },
        { id: "sn-f", type: "raiseException", name: "Err400", x: 100, y: 200, props: { status: "400", message: '"Bad"' }, assignments: [] },
      ],
      edges: [
        { id: "se-1", from: "sn-s", port: "out", to: "sn-if" },
        { id: "se-2", from: "sn-if", port: "true", to: "sn-t" },
        { id: "se-3", from: "sn-if", port: "false", to: "sn-f" },
      ],
    };

    const repoSuite: TestSuiteElement = {
      id: "ts-repo",
      name: "WriteItem Test",
      kind: "testSuite",
      layer: "repository",
      methodology: "whitebox",
      targetId: repo.id,
      cases: [
        {
          id: "rc-1",
          name: "Stubbed Insert",
          inputs: { Name: "Item A" },
          dbStub: { behavior: "return", id: "item-99" },
          assertions: [
            { id: "a1", kind: "succeeded", operator: "eq", expected: "true" },
            { id: "a2", kind: "outputField", target: "Id", operator: "eq", expected: "item-99" },
          ],
        },
        {
          id: "rc-2",
          name: "Stubbed Error",
          inputs: { Name: "Item A" },
          dbStub: { behavior: "throw", errorMessage: "constraint error" },
          assertions: [
            { id: "a3", kind: "succeeded", operator: "eq", expected: "false" },
          ],
        },
      ],
    };

    const logicSuite: TestSuiteElement = {
      id: "ts-logic",
      name: "CheckFlag Test",
      kind: "testSuite",
      layer: "logic",
      methodology: "whitebox",
      targetId: sa.id,
      cases: [
        {
          id: "lc-1",
          name: "True branch",
          inputs: { Flag: true },
          assertions: [{ id: "a1", kind: "httpStatus", operator: "eq", expected: "200" }],
        },
      ],
    };

    project.elements.push(itemEntity, repo, sa, repoSuite, logicSuite);

    const logicRes1 = await runTestSuite(project, [project], logicSuite);
    const covPartial = computeProjectCoverage(project, { [logicSuite.id]: logicRes1 });
    expect(covPartial.bySuiteId[logicSuite.id].branches.pct).toBe(50);
    expect(covPartial.bySuiteId[logicSuite.id].branches.uncoveredLabels).toEqual(["IsFlagTrue (false)"]);

    // Add second case covering false branch -> 100% node & branch coverage
    logicSuite.cases.push({
      id: "lc-2",
      name: "False branch",
      inputs: { Flag: false },
      assertions: [{ id: "a2", kind: "httpStatus", operator: "eq", expected: "400" }],
    });
    const logicRes2 = await runTestSuite(project, [project], logicSuite);
    const repoRes = await runTestSuite(project, [project], repoSuite);
    const covFull = computeProjectCoverage(project, { [logicSuite.id]: logicRes2, [repoSuite.id]: repoRes });

    expect(covFull.targets.pct).toBe(100);
    expect(covFull.byLayer.logic.nodes.pct).toBe(100);
    expect(covFull.byLayer.logic.branches.pct).toBe(100);
    expect(covFull.byLayer.repository.nodes.pct).toBe(100);
    expect(covFull.nodes.pct).toBe(100);
    expect(covFull.branches.pct).toBe(100);
  });

  it("chains preRequest Set-Cookie token into Protected Handler authInputs", async () => {
    const project = createProject({ name: "PreReqApp", description: "", kind: "backend", stackId: "express", colorId: "blue" });

    const loginAction: ServerActionElement = {
      ...(buildElement("serverAction", "Login") as ServerActionElement),
      id: "sa-login",
      nodes: [
        { id: "ls", type: "start", name: "Start", x: 0, y: 0, props: {}, assignments: [] },
        {
          id: "l200",
          type: "httpResponse",
          name: "Ok",
          x: 0,
          y: 100,
          props: {
            status: "200",
            body: `'{"ok":true}'`,
            cookies: JSON.stringify([{ name: "__Host-sess", value: '"tok-from-login"', httpOnly: true, secure: true, sameSite: "Lax", path: "/", domain: "", maxAge: "3600" }]),
          },
          assignments: [],
        },
      ],
      edges: [{ id: "le1", from: "ls", port: "out", to: "l200" }],
    };

    const verifyAction: ServerActionElement = {
      ...(buildElement("serverAction", "Verify") as ServerActionElement),
      id: "sa-verify",
      inputs: [{ id: "vi-1", name: "Token", dataType: "text" }],
      nodes: [
        { id: "vs", type: "start", name: "Start", x: 0, y: 0, props: {}, assignments: [] },
        { id: "vif", type: "if", name: "HasTok", x: 0, y: 100, props: { condition: 'Token = "tok-from-login"' }, assignments: [] },
        { id: "vok", type: "end", name: "End", x: -100, y: 200, props: {}, assignments: [] },
        { id: "v401", type: "raiseException", name: "Unauth", x: 100, y: 200, props: { status: "401", message: '"Unauthorized"', challenge: "Bearer" }, assignments: [] },
      ],
      edges: [
        { id: "ve1", from: "vs", port: "out", to: "vif" },
        { id: "ve2", from: "vif", port: "true", to: "vok" },
        { id: "ve3", from: "vif", port: "false", to: "v401" },
      ],
    };

    const protectedAction: ServerActionElement = {
      ...(buildElement("serverAction", "SecretData") as ServerActionElement),
      id: "sa-secret",
      nodes: [
        { id: "ps", type: "start", name: "Start", x: 0, y: 0, props: {}, assignments: [] },
        { id: "p200", type: "httpResponse", name: "Ok", x: 0, y: 100, props: { status: "200", body: `'{"secret":42}'` }, assignments: [] },
      ],
      edges: [{ id: "pe1", from: "ps", port: "out", to: "p200" }],
    };

    const svc: ExposedServiceElement = {
      ...(buildElement("exposedService", "Api") as ExposedServiceElement),
      id: "svc-api",
      auth: { ...defaultAuth(), type: "action", authActionId: verifyAction.id },
      address: "/api",
      operations: [
        { id: "op-login", name: "Login", httpMethod: "POST", route: "/login", actionId: loginAction.id, allowAnonymous: true },
        { id: "op-secret", name: "Secret", httpMethod: "GET", route: "/secret", actionId: protectedAction.id, allowAnonymous: false },
      ],
    };

    const e2eSuite: TestSuiteElement = {
      id: "ts-e2e",
      name: "GET /secret E2E",
      kind: "testSuite",
      layer: "handlers",
      methodology: "blackbox",
      targetId: svc.id,
      operationId: "op-secret",
      cases: [
        {
          id: "ec-1",
          name: "Authenticated via PreRequest",
          inputs: {},
          preRequest: {
            serviceId: svc.id,
            operationId: "op-login",
            inputs: {},
            extractCookie: "__Host-sess",
            assignToAuthPath: "Token",
          },
          assertions: [
            { id: "ea1", kind: "httpStatus", operator: "eq", expected: "200" },
            { id: "ea2", kind: "bodyField", target: "secret", operator: "eq", expected: "42" },
          ],
        },
      ],
    };

    project.elements.push(loginAction, verifyAction, protectedAction, svc, e2eSuite);
    const res = await runTestCase(project, [project], e2eSuite, e2eSuite.cases[0]);
    expect(res.passed).toBe(true);

    // Ensure computeFlowCoverage handles empty sets safely
    const emptyCov = computeFlowCoverage(verifyAction, new Set(), new Set());
    expect(emptyCov.nodes.pct).toBe(0);
    expect(emptyCov.branches.pct).toBe(0);
  });
});
