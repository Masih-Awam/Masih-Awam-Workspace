import { describe, expect, it } from "vitest";
import {
  computeCandidateHash,
  detectCompiledSecurityDiff,
  validateAiModelBeforeApply,
  validateUiuxCandidate,
} from "@/domain/ai-model-guard";
import type { ModelElement } from "@/domain/model";
import type { Project } from "@/domain/project";

describe("validateAiModelBeforeApply (OWASP LLM05)", () => {
  it("accepts a valid backend model using the actual operations + auth object schema", () => {
    const res = validateAiModelBeforeApply(
      "backend",
      { id: "proj-1", kind: "backend" },
      {
        environments: [{ name: "DATABASE_URL", secret: true, value: "postgres://user:pass@db:5432/app" }],
        serverActions: [{ name: "RequireJwt", steps: [] }, { name: "CreateOrder", steps: [] }],
        exposedServices: [
          {
            name: "Orders",
            address: "/api/orders",
            auth: { type: "jwt", authAction: "RequireJwt" },
            operations: [{ name: "Create", method: "POST", route: "/orders", action: "CreateOrder" }],
          },
        ],
      },
    );
    expect(res).toEqual({
      ok: true,
      requiresApproval: false,
      securityDiff: [],
      candidateHash: computeCandidateHash({
        kind: "backend",
        targetId: "proj-1",
        model: {
          environments: [{ name: "DATABASE_URL", secret: true, value: "postgres://user:pass@db:5432/app" }],
          serverActions: [{ name: "RequireJwt", steps: [] }, { name: "CreateOrder", steps: [] }],
          exposedServices: [
            {
              name: "Orders",
              address: "/api/orders",
              auth: { type: "jwt", authAction: "RequireJwt" },
              operations: [{ name: "Create", method: "POST", route: "/orders", action: "CreateOrder" }],
            },
          ],
        },
      }),
    });
  });

  it("rejects non-object and prototype-polluted payloads", () => {
    expect(validateAiModelBeforeApply("backend", { id: "p1", kind: "backend" }, null).ok).toBe(false);
    const polluted = JSON.parse('{"__proto__": {"admin": true}}');
    const res = validateAiModelBeforeApply("backend", { id: "p1", kind: "backend" }, polluted);
    expect(res.ok).toBe(false);
    expect(res.error).toContain("__proto__");
  });

  it("rejects cross-project target id or mismatched kind", () => {
    const idMismatch = validateAiModelBeforeApply("frontend", { id: "proj-a", kind: "frontend" }, { projectId: "proj-b" });
    expect(idMismatch.ok).toBe(false);
    expect(idMismatch.error).toContain("proj-b");

    const kindMismatch = validateAiModelBeforeApply("frontend", { id: "proj-a", kind: "frontend" }, { kind: "backend" });
    expect(kindMismatch.ok).toBe(false);
    expect(kindMismatch.error).toContain("backend");
  });

  it("rejects secret env variables in frontend models and public secrets in backend models (#18)", () => {
    const feSecret = validateAiModelBeforeApply(
      "frontend",
      { id: "fe-1", kind: "frontend" },
      { environments: [{ name: "API_SECRET", value: "sk-live-123" }] },
    );
    expect(feSecret.ok).toBe(false);

    const bePublicSecret = validateAiModelBeforeApply(
      "backend",
      { id: "be-1", kind: "backend" },
      { environments: [{ name: "JWT_SECRET", visibility: "public", value: "supersecret" }] },
    );
    expect(bePublicSecret.ok).toBe(false);
  });

  it("rejects mismatched legacy endpoints/string-auth schemas and fail-closed non-anonymous operations (#20/#24)", () => {
    const legacyEndpoints = validateAiModelBeforeApply(
      "backend",
      { id: "be-1", kind: "backend" },
      {
        exposedServices: [
          {
            name: "Admin",
            auth: "jwt",
            endpoints: [{ method: "DELETE", path: "/users/:id" }],
          },
        ],
      },
    );
    expect(legacyEndpoints.ok).toBe(false);

    const unauthOpWithoutOptIn = validateAiModelBeforeApply(
      "backend",
      { id: "be-1", kind: "backend" },
      {
        serverActions: [{ name: "DeleteUser", steps: [] }],
        exposedServices: [
          {
            name: "Admin",
            address: "/api/admin",
            auth: { type: "none" },
            operations: [{ name: "DeleteUser", method: "DELETE", route: "/users/:id", action: "DeleteUser" }],
          },
        ],
      },
    );
    expect(unauthOpWithoutOptIn.ok).toBe(false);
    expect(unauthOpWithoutOptIn.error).toContain("allowAnonymous");

    const danglingAuthAction = validateAiModelBeforeApply(
      "backend",
      { id: "be-1", kind: "backend" },
      {
        serverActions: [{ name: "ListAudit", steps: [] }],
        exposedServices: [
          {
            name: "Admin",
            address: "/api/admin",
            auth: { type: "action", authAction: "MissingAuthAction" },
            operations: [{ name: "ListAudit", method: "GET", route: "/audit", action: "ListAudit" }],
          },
        ],
      },
    );
    expect(danglingAuthAction.ok).toBe(false);
    expect(danglingAuthAction.error).toContain("MissingAuthAction");
  });

  it("flags security-sensitive diffs (new allowAnonymous or weakened auth) for explicit approval", () => {
    const existingProject = {
      id: "be-1",
      name: "Backend",
      kind: "backend",
      elements: [
        {
          id: "svc-1",
          kind: "exposedService",
          name: "Orders",
          protocol: "rest",
          address: "/api/orders",
          auth: { type: "jwt", authActionId: "sa-auth" },
          operations: [],
        },
      ],
    } as unknown as Project;

    const res = validateAiModelBeforeApply(
      "backend",
      { id: "be-1", kind: "backend", existingProject },
      {
        serverActions: [{ name: "HealthCheck", steps: [] }],
        exposedServices: [
          {
            name: "Orders",
            address: "/api/orders",
            auth: { type: "none" },
            operations: [
              { name: "Health", method: "GET", route: "/health", action: "HealthCheck", allowAnonymous: true },
            ],
          },
        ],
      },
    );
    expect(res.ok).toBe(true);
    expect(res.requiresApproval).toBe(true);
    expect(res.securityDiff?.length).toBeGreaterThanOrEqual(2);
    expect(res.candidateHash).toBeTruthy();
  });

  it("detects modified compiled auth serverAction bodies and validates UIUX candidates", () => {
    const existing = {
      id: "be-1",
      name: "Backend",
      kind: "backend",
      elements: [
        { id: "sa-auth", kind: "serverAction", name: "RequireJwt", nodes: [{ id: "n1", type: "checkRole" }], edges: [] },
        { id: "svc-1", kind: "exposedService", name: "Orders", auth: { type: "jwt", authActionId: "sa-auth" }, operations: [] },
      ],
    } as unknown as Project;

    const compiledModified = [
      { id: "sa-auth-new", kind: "serverAction", name: "RequireJwt", nodes: [{ id: "n1", type: "end" }], edges: [] },
      { id: "svc-1", kind: "exposedService", name: "Orders", auth: { type: "jwt", authActionId: "sa-other" }, operations: [] },
    ] as unknown as ModelElement[];

    const diff = detectCompiledSecurityDiff(existing, compiledModified);
    expect(diff.some((d) => d.includes("RequireJwt"))).toBe(true);
    expect(diff.some((d) => d.includes("authActionId"))).toBe(true);

    expect(validateUiuxCandidate([], null).ok).toBe(false);
    expect(validateUiuxCandidate([{ name: "Home", route: "/" }], "<div>{{content}}</div>").ok).toBe(true);
  });
});
