import { describe, expect, it } from "vitest";
import { compileBackendModel } from "@/domain/backend-model";
import { createProject } from "@/domain/factories";
import { validateProject } from "@/domain/validate";

describe("compileBackendModel", () => {
  it("compiles entities, structures, roles, actions, exposed services, timers, and feature folders with zero TrueChange issues", () => {
    const project = createProject({
      name: "Stock Opname Backend",
      description: "",
      kind: "backend",
      stackId: "nodejs",
      colorId: "blue",
    });

    const result = compileBackendModel(
      {
        environments: [
          { name: "JwtSecret", type: "text", value: "0123456789abcdef0123456789abcdef" },
        ],
        roles: [
          { name: "Pemilik", folder: "Auth" },
          { name: "Penjaga", folder: "Auth" },
        ],
        entities: [
          {
            name: "Product",
            trackTimes: true,
            attributes: [
              { name: "Sku", type: "text", required: true, unique: true },
              { name: "Name", type: "text", required: true },
            ],
          },
          {
            name: "CountSession",
            trackTimes: true,
            attributes: [
              { name: "Status", type: "text", required: true },
              { name: "ProductId", type: "entityId", ref: "Product", required: true },
            ],
          },
        ],
        structures: [
          { name: "SessionInput", layer: "logic", folder: "Opname", fields: [{ name: "status", type: "text" }] },
          { name: "SessionOut", layer: "logic", folder: "Opname", fields: [{ name: "ok", type: "boolean" }] },
          { name: "SessionRow", layer: "repository", folder: "Opname", fields: [{ name: "status", type: "text" }] },
        ],
        repositoryActions: [
          {
            name: "InsertSession",
            folder: "Opname",
            inputs: [{ name: "Row", type: "SessionRow" }],
            steps: [{ entityAction: { entity: "CountSession", action: "Create" } }],
          },
        ],
        serverActions: [
          {
            name: "CreateOpnameSession",
            folder: "Opname/Sessions",
            inputs: [{ name: "Input", type: "SessionInput" }],
            outputs: [{ name: "Out", type: "SessionOut" }],
            locals: [{ name: "Row", type: "SessionInput" }],
            steps: [
              { checkRole: "Pemilik" },
              {
                if: "Trim(Input.status) = \"\"",
                then: [{ raiseException: { status: 400, message: "\"Status required.\"" } }],
                else: [{ assign: [{ to: "Out.ok", value: "true" }] }],
              },
              { runRepositoryAction: "InsertSession" },
            ],
          },
          {
            name: "CleanupExpiredSessions",
            folder: "Shared/Jobs",
            steps: [{ runRepositoryAction: "InsertSession" }],
          },
        ],
        exposedServices: [
          {
            name: "OpnameApi",
            address: "/api/v1",
            auth: { type: "jwt", secretEnv: "JwtSecret" },
            operations: [
              { name: "CreateSession", method: "POST", route: "/opname/sessions", action: "CreateOpnameSession" },
            ],
          },
        ],
        timers: [
          { name: "SessionCleanup", action: "CleanupExpiredSessions", schedule: "daily", time: "03:00" },
        ],
      },
      project,
    );

    expect(result.problems).toEqual([]);
    const issues = validateProject({ ...project, elements: result.elements, folders: result.folders });
    expect(issues).toEqual([]);

    expect(result.folders.some((f) => f.scope === "server-actions" && f.name === "Opname")).toBe(true);
    expect(result.folders.some((f) => f.scope === "server-actions" && f.name === "Sessions")).toBe(true);
    expect(result.folders.some((f) => f.scope === "roles" && f.name === "Auth")).toBe(true);
    expect(result.elements.some((e) => e.kind === "exposedService" && e.name === "OpnameApi")).toBe(true);
    expect(result.elements.some((e) => e.kind === "timer" && e.name === "SessionCleanup")).toBe(true);
  });

  it("is idempotent when re-compiling updated elements by name", () => {
    const project = createProject({ name: "BE", description: "", kind: "backend", stackId: "nodejs", colorId: "blue" });
    const first = compileBackendModel(
      {
        roles: [{ name: "Admin", folder: "Auth" }],
        entities: [{ name: "Item", attributes: [{ name: "Title", type: "text", required: true }] }],
      },
      project,
    );
    const second = compileBackendModel(
      {
        roles: [{ name: "Admin", folder: "Auth" }],
      },
      { ...project, elements: first.elements, folders: first.folders },
    );
    expect(second.problems).toEqual([]);
    expect(second.elements.filter((e) => e.kind === "role")).toHaveLength(1);
    expect(second.elements.filter((e) => e.kind === "entity")).toHaveLength(1);
  });

  it("fails fast with explicit problems on unknown types, invalid HTTP methods, invalid auth types, and unknown steps", () => {
    const project = createProject({ name: "BE", description: "", kind: "backend", stackId: "nodejs", colorId: "blue" });
    const res = compileBackendModel(
      {
        environments: [{ name: "BadEnv", type: "bogusType", value: "1" }],
        entities: [
          {
            name: "Broken",
            attributes: [
              { name: "UnknownAttr", type: "nonExistentType" },
              { name: "MissingRef", type: "entityId" },
            ],
          },
        ],
        serverActions: [
          {
            name: "DoWork",
            steps: [{ unknownStep: true } as unknown as never],
          },
        ],
        exposedServices: [
          {
            name: "BadMethodApi",
            address: "/api/v1",
            operations: [{ name: "BadOp", method: "TRACE" as unknown as "GET", route: "/bad", action: "DoWork" }],
          },
          {
            name: "BadAuthApi",
            address: "/api/v2",
            auth: { type: "magic" as unknown as "jwt" },
            operations: [],
          },
        ],
      },
      project,
    );

    expect(res.problems.some((p) => p.includes('environment BadEnv: unknown type "bogusType"'))).toBe(true);
    expect(res.problems.some((p) => p.includes('entity Broken.UnknownAttr: unknown type "nonExistentType"'))).toBe(true);
    expect(res.problems.some((p) => p.includes('entity Broken.MissingRef: entityId requires "ref"'))).toBe(true);
    expect(res.problems.some((p) => p.includes("serverAction DoWork step 1: unsupported step"))).toBe(true);
    expect(res.problems.some((p) => p.includes('exposedService BadMethodApi.BadOp: invalid HTTP method "TRACE"'))).toBe(true);
    expect(res.problems.some((p) => p.includes('exposedService BadAuthApi: invalid auth type "magic"'))).toBe(true);
  });

  it("compiles list:<Structure> and list:<basic> with item type so validateProject reports 0 errors and 0 warnings", () => {
    const project = createProject({
      name: "ProblemDetail Backend",
      description: "",
      kind: "backend",
      stackId: "nodejs",
      colorId: "zinc",
    });

    const res = compileBackendModel(
      {
        structures: [
          {
            name: "FieldError",
            layer: "logic",
            folder: "Shared",
            fields: [
              { name: "Pointer", type: "text" },
              { name: "Detail", type: "text" },
            ],
          },
          {
            name: "ProblemDetail",
            layer: "logic",
            folder: "Shared",
            fields: [
              { name: "Title", type: "text" },
              { name: "Errors", type: "list:FieldError" },
              { name: "Tags", type: "list:text" },
            ],
          },
        ],
      },
      project,
    );

    expect(res.problems).toEqual([]);
    const fieldError = res.elements.find((e) => e.kind === "structure" && e.name === "FieldError");
    const problemDetail = res.elements.find((e) => e.kind === "structure" && e.name === "ProblemDetail");
    expect(fieldError).toBeDefined();
    expect(problemDetail?.kind === "structure").toBe(true);
    if (problemDetail?.kind === "structure") {
      const errorsAttr = problemDetail.attributes.find((a) => a.name === "Errors");
      const tagsAttr = problemDetail.attributes.find((a) => a.name === "Tags");
      expect(errorsAttr?.dataType).toBe("list");
      expect(errorsAttr?.item).toEqual({ dataType: "structure", refStructureId: fieldError!.id });
      expect(tagsAttr?.dataType).toBe("list");
      expect(tagsAttr?.item).toEqual({ dataType: "text" });
    }

    const updated = { ...project, elements: res.elements, folders: res.folders };
    const issues = validateProject(updated, [updated]);
    expect(issues).toEqual([]);
  });
});
