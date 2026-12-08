import { describe, expect, it } from "vitest";
import { compileBackendModel } from "@/domain/backend-model";
import { resolveEnvVisibility } from "@/domain/env-visibility";
import { createProject } from "@/domain/factories";
import type { VariableElement } from "@/domain/model";
import { syncBackendServiceEnvs } from "@/domain/service-env";

describe("env visibility classification", () => {
  it("resolves explicit and legacy visibilities fail-closed", () => {
    expect(resolveEnvVisibility("public", "JWT_SECRET", "backend")).toBe("public");
    expect(resolveEnvVisibility("private", "APP_URL", "frontend")).toBe("private");
    expect(resolveEnvVisibility("secret", "APP_ENV", "frontend")).toBe("secret");
    expect(resolveEnvVisibility(undefined, "API_TOKEN", "frontend")).toBe("secret");
    expect(resolveEnvVisibility(undefined, "JwtSecret", "backend")).toBe("secret");
    expect(resolveEnvVisibility(undefined, "HR_BACKEND_URL", "frontend")).toBe("private");
    expect(resolveEnvVisibility("public", "HR_BACKEND_URL", "frontend")).toBe("public");
    expect(resolveEnvVisibility(undefined, "APP_ENV", "backend")).toBe("private");
  });

  it("marks synced frontend backend-service envs as public", () => {
    const be = createProject({ name: "HR Service", description: "", colorId: "blue", kind: "backend", stackId: "nodejs" });
    const fe = {
      ...createProject({ name: "HR App", description: "", colorId: "amber", kind: "frontend", stackId: "react" }),
      serviceImports: [{ projectId: be.id, serviceId: "exp-hr-api" }],
    };

    const synced = syncBackendServiceEnvs(fe, [be, fe], []);
    const envs = synced.elements.filter((el): el is VariableElement => el.kind === "siteProperty");
    expect(envs.length).toBe(2);
    for (const env of envs) {
      expect(env.visibility).toBe("public");
    }
  });

  it("validates and persists environment visibility in compileBackendModel", () => {
    const be = createProject({ name: "Core API", description: "", colorId: "blue", kind: "backend", stackId: "nodejs" });
    const ok = compileBackendModel(
      {
        environments: [
          { name: "JwtSecret", type: "text", visibility: "secret", value: "synthetic-32-char-secret-key-12345" },
          { name: "PublicBaseUrl", type: "text", visibility: "public", value: "https://api.example.com" },
          { name: "InternalPort", type: "text", value: "4000" },
        ],
      },
      be,
    );
    expect(ok.problems).toEqual([]);
    const envs = ok.elements.filter((el): el is VariableElement => el.kind === "siteProperty");
    expect(envs.find((e) => e.name === "JwtSecret")?.visibility).toBe("secret");
    expect(envs.find((e) => e.name === "PublicBaseUrl")?.visibility).toBe("public");
    expect(envs.find((e) => e.name === "InternalPort")?.visibility).toBe("private");

    const bad = compileBackendModel(
      {
        environments: [{ name: "BadVar", type: "text", visibility: "exposed" as never, value: "x" }],
      },
      be,
    );
    expect(bad.problems.some((p) => p.includes("unknown visibility"))).toBe(true);
  });
});
