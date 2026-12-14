import { describe, expect, it } from "vitest";
import { createProject } from "@/domain/factories";
import { backendPortEnvName, backendUrlEnvName, syncBackendServiceEnvs } from "@/domain/service-env";
import type { VariableElement } from "@/domain/model";

describe("syncBackendServiceEnvs", () => {
  it("auto-maps URL and Port env vars for imported backend projects and updates on sync", () => {
    const be = createProject({ name: "ERP HR Backend", description: "", colorId: "blue", kind: "backend", stackId: "nodejs" });
    const fe = {
      ...createProject({ name: "ERP HR Frontend", description: "", colorId: "amber", kind: "frontend", stackId: "react" }),
      serviceImports: [{ projectId: be.id, serviceId: "exp-auth-api" }],
    };

    const syncedRunning = syncBackendServiceEnvs(fe, [fe, be], [
      { projectId: be.id, stack: "nodejs", running: true, port: 43219, proxyUrl: `/api/v1/runtime/${be.id}` },
    ]);
    const envVars = syncedRunning.elements.filter((e): e is VariableElement => e.kind === "siteProperty");
    expect(envVars.find((v) => v.name === backendUrlEnvName(be))?.value).toBe(`/api/v1/runtime/${be.id}`);
    expect(envVars.find((v) => v.name === backendPortEnvName(be))?.value).toBe("43219");

    const syncedStopped = syncBackendServiceEnvs(syncedRunning, [syncedRunning, be], [
      { projectId: be.id, stack: "nodejs", running: false, port: 0, proxyUrl: `/api/v1/runtime/${be.id}` },
    ]);
    const envVarsAfter = syncedStopped.elements.filter((e): e is VariableElement => e.kind === "siteProperty");
    expect(envVarsAfter.find((v) => v.name === backendPortEnvName(be))?.value).toBe("");
  });
});
