import { describe, expect, it } from "vitest";
import { validateAiModelBeforeApply } from "@/domain/ai-model-guard";

describe("validateAiModelBeforeApply (OWASP LLM05)", () => {
  it("accepts a valid backend model", () => {
    const res = validateAiModelBeforeApply(
      "backend",
      { id: "proj-1", kind: "backend" },
      {
        environments: [{ name: "DATABASE_URL", secret: true, value: "postgres://user:pass@db:5432/app" }],
        exposedServices: [
          {
            name: "Orders",
            auth: "jwt",
            endpoints: [{ method: "POST", path: "/orders", roles: ["USER"] }],
          },
        ],
      },
    );
    expect(res).toEqual({ ok: true });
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

  it("rejects mutating or role-protected backend endpoints that disable auth (#20)", () => {
    const unauthPost = validateAiModelBeforeApply(
      "backend",
      { id: "be-1", kind: "backend" },
      {
        exposedServices: [
          {
            name: "Admin",
            endpoints: [{ method: "DELETE", path: "/users/:id", auth: "none" }],
          },
        ],
      },
    );
    expect(unauthPost.ok).toBe(false);

    const roleWithNone = validateAiModelBeforeApply(
      "backend",
      { id: "be-1", kind: "backend" },
      {
        exposedServices: [
          {
            name: "Admin",
            endpoints: [{ method: "GET", path: "/audit", roles: ["ADMIN"], auth: "none" }],
          },
        ],
      },
    );
    expect(roleWithNone.ok).toBe(false);
  });
});
