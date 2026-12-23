import { afterEach, describe, expect, it, vi } from "vitest";
import {
  codegenDownloadUrl,
  fetchToolchainsApi,
  getLatestCodegenApi,
  installToolchainApi,
  listToolchainsApi,
  runCodegenApi,
  runGeneratedTestsApi,
} from "@/adapters/codegen-api";

describe("codegen-api", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("fetchToolchainsApi, listToolchainsApi, and installToolchainApi handle success, HTTP errors, and network errors", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce({ ok: true, json: async () => [{ stack: "nodejs" }] }));
    expect(await fetchToolchainsApi()).toEqual({ ok: true, items: [{ stack: "nodejs" }] });

    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce({ ok: false, json: async () => ({ detail: "catalog down" }) }));
    expect(await fetchToolchainsApi()).toEqual({ ok: false, message: "catalog down" });

    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect(await fetchToolchainsApi()).toEqual({ ok: false, message: "Sandbox is unavailable." });

    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce({ ok: true, json: async () => [{ stack: "nodejs" }] }));
    expect(await listToolchainsApi()).toEqual([{ stack: "nodejs" }]);

    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce({ ok: false }));
    expect(await listToolchainsApi()).toEqual([]);

    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect(await listToolchainsApi()).toEqual([]);

    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce({ ok: true, json: async () => ({ stack: "nodejs" }) }));
    expect(await installToolchainApi("nodejs")).toEqual({ ok: true, item: { stack: "nodejs" } });

    const profileFetch = vi.fn().mockResolvedValueOnce({
      ok: true,
      json: async () => ({ stack: "nodejs", profiles: ["frontend", "fullstack"] }),
    });
    vi.stubGlobal("fetch", profileFetch);
    expect(await installToolchainApi("nodejs", ["frontend", "fullstack"])).toEqual({
      ok: true,
      item: { stack: "nodejs", profiles: ["frontend", "fullstack"] },
    });
    expect(profileFetch).toHaveBeenCalledWith(
      "/api/v1/toolchains/nodejs/install",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({ profiles: ["frontend", "fullstack"] }),
      }),
    );

    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce({ ok: false, json: async () => ({ detail: "no disk" }) }));
    expect(await installToolchainApi("nodejs")).toEqual({ ok: false, message: "no disk" });

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        json: async () => {
          throw new Error("bad");
        },
      }),
    );
    expect(await installToolchainApi("nodejs")).toEqual({ ok: false, message: "Failed to install toolchain." });

    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect(await installToolchainApi("nodejs")).toEqual({ ok: false, message: "Sandbox is unavailable." });
  });

  it("runCodegenApi, getLatestCodegenApi, codegenDownloadUrl, and runGeneratedTestsApi cover all branches", async () => {
    expect(codegenDownloadUrl("p 1")).toBe("/api/v1/projects/p%201/codegen/download");

    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce({ ok: true, json: async () => ({ ok: true, stack: "nodejs" }) }));
    expect(await runCodegenApi("p1", { contract_revision: 1 })).toEqual({
      ok: true,
      artifact: { ok: true, stack: "nodejs" },
    });

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({ ok: false, json: async () => ({ error: "redis_required", message: "Need Redis" }) }),
    );
    expect(await runCodegenApi("p1")).toEqual({ ok: false, code: "redis_required", message: "Need Redis" });

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        json: async () => {
          throw new Error("bad");
        },
      }),
    );
    expect(await runCodegenApi("p1")).toEqual({
      ok: false,
      code: "codegen_failed",
      message: "Code generation failed.",
    });

    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect(await runCodegenApi("p1")).toEqual({
      ok: false,
      code: "network_error",
      message: "Could not reach backend server.",
    });

    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce({ ok: true, json: async () => ({ ok: true }) }));
    expect(await getLatestCodegenApi("p1")).toEqual({ ok: true });

    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce({ ok: false }));
    expect(await getLatestCodegenApi("p1")).toBeNull();

    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect(await getLatestCodegenApi("p1")).toBeNull();

    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce({ ok: true, json: async () => ({ ok: true, total: 1 }) }));
    expect(await runGeneratedTestsApi("p1", { suiteIds: ["s1"] })).toEqual({
      ok: true,
      result: { ok: true, total: 1 },
    });

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({ ok: false, json: async () => ({ error: "code_not_generated", detail: "Run publish" }) }),
    );
    expect(await runGeneratedTestsApi("p1")).toEqual({
      ok: false,
      code: "code_not_generated",
      message: "Run publish",
    });

    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce({
        ok: false,
        json: async () => {
          throw new Error("bad");
        },
      }),
    );
    expect(await runGeneratedTestsApi("p1")).toEqual({
      ok: false,
      code: "test_run_failed",
      message: "Failed to run generated tests.",
    });

    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect(await runGeneratedTestsApi("p1")).toEqual({
      ok: false,
      code: "network_error",
      message: "Could not reach backend server.",
    });
  });
});
