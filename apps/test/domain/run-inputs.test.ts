import { describe, expect, it } from "vitest";
import { defaultConnection } from "../../src/domain/database";
import { buildElement, createProject } from "../../src/domain/factories";
import {
  buildDefaultInputs,
  isSensitiveFieldName,
  mergeRememberedInputs,
  needsInputPrompt,
  normalizeInputsForRun,
  stripSensitiveValues,
} from "../../src/domain/run-inputs";
import { runFlow, type QueryExecutionRequest, type RunLine } from "../../src/domain/run";
import { defaultAuth } from "../../src/domain/services";
import type {
  ExposedServiceElement,
  RepositoryActionElement,
  ServerActionElement,
  ServiceOperation,
  StructureElement,
} from "../../src/domain/model";

function makeStructure(): StructureElement {
  return {
    ...(buildElement("structure", "LoginRequest") as StructureElement),
    id: "str-login",
    layer: "logic",
    attributes: [
      { id: "attr-email", name: "Email", dataType: "email" },
      { id: "attr-password", name: "Password", dataType: "text" },
      { id: "attr-attempts", name: "Attempts", dataType: "integer" },
      { id: "attr-remember", name: "Remember", dataType: "boolean" },
    ],
  };
}

describe("run-inputs helpers", () => {
  it("flags sensitive field names and ignores regular business fields", () => {
    expect(isSensitiveFieldName("Password")).toBe(true);
    expect(isSensitiveFieldName("PasswordHash")).toBe(true);
    expect(isSensitiveFieldName("Token")).toBe(true);
    expect(isSensitiveFieldName("ApiKey")).toBe(true);
    expect(isSensitiveFieldName("SigningSecret")).toBe(true);
    expect(isSensitiveFieldName("SessionCookie")).toBe(true);

    expect(isSensitiveFieldName("Email")).toBe(false);
    expect(isSensitiveFieldName("Code")).toBe(false);
    expect(isSensitiveFieldName("Name")).toBe(false);
    expect(isSensitiveFieldName("GradeLevel")).toBe(false);
  });

  it("strips nested sensitive values while preserving non-sensitive fields", () => {
    const cleaned = stripSensitiveValues({
      Request: {
        Email: "admin@erp.local",
        Password: "SecretValue123!",
        Token: "tok-abc",
        Attempts: 2,
      },
      Extra: "ok",
    });
    expect(cleaned).toEqual({
      Request: {
        Email: "admin@erp.local",
        Attempts: 2,
      },
      Extra: "ok",
    });
  });

  it("builds default inputs and merges remembered values without keeping stale keys", () => {
    const str = makeStructure();
    const params = [{ id: "in-req", name: "Request", dataType: "structure" as const, refStructureId: str.id }];
    const defaults = buildDefaultInputs(params, [str]);
    expect(defaults).toEqual({
      Request: {
        Email: "",
        Password: "",
        Attempts: 0,
        Remember: false,
      },
    });

    const merged = mergeRememberedInputs(defaults, {
      Request: {
        Email: "admin@erp.local",
        Attempts: 3,
        RemovedOldField: "stale",
      },
      RemovedParam: 123,
    });
    expect(merged).toEqual({
      Request: {
        Email: "admin@erp.local",
        Password: "",
        Attempts: 3,
        Remember: false,
      },
    });
  });

  it("normalizes raw string/boolean/numeric inputs via fromJson", () => {
    const str = makeStructure();
    const params = [{ id: "in-req", name: "Request", dataType: "structure" as const, refStructureId: str.id }];
    const normalized = normalizeInputsForRun(
      params,
      {
        Request: {
          Email: "admin@erp.local",
          Password: "AdminERP2026!",
          Attempts: "42",
          Remember: "true",
        },
      },
      [str],
    );
    expect(normalized).toEqual({
      Request: {
        Email: "admin@erp.local",
        Password: "AdminERP2026!",
        Attempts: 42,
        Remember: true,
      },
    });
  });

  it("detects when an action or its protected auth middleware requires an input prompt", () => {
    const project = createProject({ name: "Test API", description: "", kind: "backend", stackId: "express", colorId: "blue" });
    const authAction: ServerActionElement = {
      ...(buildElement("serverAction", "VerifySessionMiddleware") as ServerActionElement),
      id: "sa-auth",
      inputs: [{ id: "auth-in", name: "Token", dataType: "text" }],
    };
    const publicAction: ServerActionElement = {
      ...(buildElement("serverAction", "ListPublic") as ServerActionElement),
      id: "sa-public",
      inputs: [],
    };
    const actionWithInputs: ServerActionElement = {
      ...(buildElement("serverAction", "CreateItem") as ServerActionElement),
      id: "sa-create",
      inputs: [{ id: "create-in", name: "Name", dataType: "text" }],
    };
    const protectedOp: ServiceOperation = {
      id: "op-protected",
      name: "List",
      httpMethod: "GET",
      route: "/items",
      actionId: publicAction.id,
      allowAnonymous: false,
    };
    const anonymousOp: ServiceOperation = {
      id: "op-anon",
      name: "Health",
      httpMethod: "GET",
      route: "/health",
      actionId: publicAction.id,
      allowAnonymous: true,
    };
    const service: ExposedServiceElement = {
      ...(buildElement("exposedService", "ItemsAPI") as ExposedServiceElement),
      id: "svc-items",
      auth: { ...defaultAuth(), type: "action", authActionId: authAction.id },
      operations: [protectedOp, anonymousOp],
    };
    project.elements.push(authAction, publicAction, actionWithInputs, service);

    expect(needsInputPrompt(project, publicAction)).toBe(false);
    expect(needsInputPrompt(project, actionWithInputs)).toBe(true);
    expect(needsInputPrompt(project, publicAction, { service, operation: protectedOp })).toBe(true);
    expect(needsInputPrompt(project, publicAction, { service, operation: anonymousOp })).toBe(false);
  });

  it("injects supplied inputs into runFlow, binds SQL parameters, and never logs raw input secrets", async () => {
    const project = createProject({ name: "Auth Repo", description: "", kind: "backend", stackId: "express", colorId: "blue" });
    project.database = { ...defaultConnection("postgres"), database: "erp", username: "app", schema: "auth" };

    const str: StructureElement = {
      ...(buildElement("structure", "EmailInput") as StructureElement),
      id: "str-email",
      layer: "repository",
      attributes: [
        { id: "a-email", name: "Email", dataType: "text" },
        { id: "a-secret", name: "Password", dataType: "text" },
      ],
    };

    const repo: RepositoryActionElement = {
      ...(buildElement("repositoryAction", "FindUserByEmail") as RepositoryActionElement),
      id: "ra-find",
      inputs: [{ id: "in-1", name: "Input", dataType: "structure", refStructureId: str.id }],
      outputs: [
        { id: "out-found", name: "Found", dataType: "boolean" },
        { id: "out-email", name: "Email", dataType: "text" },
      ],
      nodes: [
        { id: "n-start", type: "start", name: "Start", x: 0, y: 0, props: {}, assignments: [] },
        {
          id: "n-sql",
          type: "sql",
          name: "QueryUser",
          x: 0,
          y: 120,
          props: {
            sql: "SELECT email FROM auth.users WHERE email = @Email",
            readOnly: "true",
            params: JSON.stringify([{ id: "p1", name: "Email", valueExpr: "Input.Email" }]),
          },
          assignments: [],
        },
        {
          id: "n-assign",
          type: "assign",
          name: "MapOutput",
          x: 0,
          y: 240,
          props: {},
          assignments: [
            { id: "as-1", variableId: "out-found", value: "not QueryUser.Empty" },
            { id: "as-2", variableId: "out-email", value: "QueryUser.Current.email" },
          ],
        },
        { id: "n-end", type: "end", name: "End", x: 0, y: 360, props: {}, assignments: [] },
      ],
      edges: [
        { id: "e1", from: "n-start", port: "out", to: "n-sql" },
        { id: "e2", from: "n-sql", port: "out", to: "n-assign" },
        { id: "e3", from: "n-assign", port: "out", to: "n-end" },
      ],
    };
    project.elements.push(str, repo);

    const capturedQueries: QueryExecutionRequest[] = [];
    const lines: RunLine[] = [];

    const ok = await runFlow(project, repo, {
      onLine: (line) => lines.push(line),
      inputs: {
        Input: {
          Email: "admin@erp.local",
          Password: "SuperSecretPassword99!",
        },
      },
      runQuery: async (req) => {
        capturedQueries.push(req);
        return {
          ok: true,
          rows: [{ email: "admin@erp.local" }],
          count: 1,
          rowsAffected: 0,
          truncated: false,
          durationMs: 7,
        };
      },
    });

    expect(ok).toBe(true);
    expect(capturedQueries).toHaveLength(1);
    expect(capturedQueries[0].params).toEqual(["admin@erp.local"]);

    const outputLine = lines.find((l) => l.text === "FindUserByEmail output");
    expect(outputLine?.detail).toContain("Found = true");
    expect(outputLine?.detail).toContain("admin@erp.local");

    const allText = lines.map((l) => `${l.text}\n${l.detail ?? ""}`).join("\n");
    expect(allText).not.toContain("SuperSecretPassword99!");
  });
});
