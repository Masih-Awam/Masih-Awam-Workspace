import { afterEach, describe, expect, it, vi } from "vitest";
import type { CodegenArtifact } from "../../src/adapters/codegen-api";
import {
  appAddress,
  getRuntimeStatusApi,
  listRuntimeStatusesApi,
  runAppApi,
  startRuntimeApi,
  stopRuntimeApi,
  viewAppApi,
  type RuntimeStatus,
} from "../../src/adapters/runtime-api";

function jsonResponse(status: number, body: unknown) {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(body),
  };
}

function sampleArtifact(ok: boolean): CodegenArtifact {
  return {
    ok,
    stack: "react",
    framework: "",
    steps: [
      { name: "Generate IR & Code", ok: true, durationMs: 1 },
      { name: "Vitest Unit Tests", ok, durationMs: 100, output: ok ? "passed" : "test failed" },
    ],
    files: [{ path: "src/App.tsx", content: "export default function App() { return null; }" }],
    hasZip: true,
    generatedAt: "2026-12-10T03:00:00Z",
    message: ok ? "All checks passed." : "Verification failed. Inspect step logs.",
  };
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("runtime-api", () => {
  it("appAddress formats react port URLs and proxy URLs", () => {
    vi.stubGlobal("window", { location: { protocol: "https:", hostname: "studio.local" } });
    expect(appAddress({ projectId: "p1", stack: "react", port: 9100 })).toBe("https://studio.local:9100/");
    expect(appAddress({ projectId: "p1", stack: "nodejs", port: 0, proxyUrl: "/proxy/p1" })).toBe("/proxy/p1/");
    expect(appAddress({ projectId: "p1", stack: "nodejs", port: 0 })).toBe("/api/v1/runtime/p1/");
  });

  it("getRuntimeStatusApi, listRuntimeStatusesApi, startRuntimeApi, and stopRuntimeApi cover all branches", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(jsonResponse(200, { projectId: "p1", running: true })));
    expect(await getRuntimeStatusApi("p1")).toEqual({ projectId: "p1", running: true });
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(jsonResponse(404, {})));
    expect(await getRuntimeStatusApi("p1")).toBeNull();
    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect(await getRuntimeStatusApi("p1")).toBeNull();

    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(jsonResponse(200, [{ projectId: "p1" }])));
    expect(await listRuntimeStatusesApi()).toEqual([{ projectId: "p1" }]);
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(jsonResponse(500, {})));
    expect(await listRuntimeStatusesApi()).toEqual([]);
    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect(await listRuntimeStatusesApi()).toEqual([]);

    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(jsonResponse(500, { error: "start_err" })));
    expect(await startRuntimeApi("p1")).toEqual({ ok: false, message: "start_err" });
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce({ ok: false, json: () => Promise.reject(new Error("bad")) }));
    expect(await startRuntimeApi("p1")).toEqual({ ok: false, message: "Failed to start server." });
    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect(await startRuntimeApi("p1")).toEqual({ ok: false, message: "Could not reach workspace server." });

    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(jsonResponse(200, { projectId: "p1", running: false })));
    expect(await stopRuntimeApi("p1")).toEqual({ ok: true, status: { projectId: "p1", running: false } });
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(jsonResponse(500, { message: "stop err" })));
    expect(await stopRuntimeApi("p1")).toEqual({ ok: false, message: "stop err" });
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce({ ok: false, json: () => Promise.reject(new Error("bad")) }));
    expect(await stopRuntimeApi("p1")).toEqual({ ok: false, message: "Failed to stop server." });
    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("offline")));
    expect(await stopRuntimeApi("p1")).toEqual({ ok: false, message: "Could not reach workspace server." });
  });

  it("viewAppApi handles already running, auto-start, start failures, and blocked popup", async () => {
    const mockTab = {
      closed: false,
      opener: {} as unknown,
      location: { href: "" },
      close: vi.fn(),
      document: {
        title: "",
        body: {
          childElementCount: 0,
          appendChild: vi.fn(),
        },
        createElement: vi.fn(() => ({ textContent: "", style: { cssText: "" } })),
      },
    };
    vi.stubGlobal("window", {
      location: { protocol: "http:", hostname: "localhost" },
      open: vi.fn(() => mockTab),
    });

    // Already running -> navigates tab
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce(jsonResponse(200, { projectId: "p1", stack: "nodejs", running: true, port: 0 })),
    );
    expect(await viewAppApi("p1")).toEqual({ ok: true });
    expect(mockTab.location.href).toBe("/api/v1/runtime/p1/");
    expect(mockTab.opener).toBeNull();

    // Not running, start succeeds -> navigates tab
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(jsonResponse(200, { projectId: "p1", stack: "nodejs", running: false, port: 0 }))
        .mockResolvedValueOnce(jsonResponse(200, { projectId: "p1", stack: "nodejs", running: true, port: 0 })),
    );
    expect(await viewAppApi("p1")).toEqual({ ok: true });

    // Start fails -> closes tab
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(jsonResponse(404, {}))
        .mockResolvedValueOnce(jsonResponse(500, { message: "boom" })),
    );
    expect(await viewAppApi("p1")).toEqual({ ok: false, message: "boom" });
    expect(mockTab.close).toHaveBeenCalled();

    // Started status still not running -> closes tab
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(jsonResponse(404, {}))
        .mockResolvedValueOnce(jsonResponse(200, { projectId: "p1", stack: "nodejs", running: false, port: 0 })),
    );
    expect(await viewAppApi("p1")).toEqual({ ok: false, message: "The app did not start." });

    // Popup blocked (window.open returns null) & tab.document throwing
    const throwingTab = {
      closed: false,
      opener: {} as unknown,
      location: { href: "" },
      close: vi.fn(),
      get document(): Document {
        throw new Error("cross-origin");
      },
    };
    vi.stubGlobal("window", {
      location: { protocol: "http:", hostname: "localhost" },
      open: vi.fn(() => throwingTab),
    });
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce(jsonResponse(200, { projectId: "p1", stack: "nodejs", running: true, port: 0 })),
    );
    expect(await viewAppApi("p1")).toEqual({ ok: true });

    vi.stubGlobal("window", {
      location: { protocol: "http:", hostname: "localhost" },
      open: vi.fn(() => null),
    });
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce(jsonResponse(200, { projectId: "p1", stack: "nodejs", running: true, port: 0 })),
    );
    expect(await viewAppApi("p1")).toEqual({
      ok: false,
      message: "Popup blocked by browser.",
      url: "/api/v1/runtime/p1/",
    });
  });

  it("runAppApi handles save failure, runtime error, and success", async () => {
    expect(await runAppApi("fe-1", async () => ({ ok: false, message: "save err" }))).toEqual({
      ok: false,
      message: "save err",
    });
    expect(await runAppApi("fe-1", async () => ({ ok: false }))).toEqual({
      ok: false,
      message: "Could not save the project.",
    });

    vi.stubGlobal("window", { location: { protocol: "http:", hostname: "127.0.0.1" } });
    const artifact = sampleArtifact(true);
    const runtime: RuntimeStatus = {
      projectId: "fe-1",
      stack: "react",
      running: true,
      port: 9105,
      proxyUrl: "/api/v1/runtime/fe-1",
    };
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce(jsonResponse(200, artifact)).mockResolvedValueOnce(jsonResponse(200, runtime)),
    );
    expect(await runAppApi("fe-1", async () => ({ ok: true }))).toEqual({
      ok: true,
      url: "http://127.0.0.1:9105/",
      artifact,
      runtime,
    });

    // Artifact failed without step output / message
    const bareFail = { ...sampleArtifact(false), message: "", steps: [] };
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(jsonResponse(200, bareFail)));
    expect(await runAppApi("fe-1", async () => ({ ok: true }))).toEqual({
      ok: false,
      artifact: bareFail,
      message: "The app did not build.",
      logs: undefined,
    });

    // Artifact failed with failed step that has no output & non-ok without error/message
    const noOutFail = { ...sampleArtifact(false), message: "", steps: [{ name: "Build", ok: false, durationMs: 1 }] };
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(jsonResponse(200, noOutFail)));
    expect(await runAppApi("fe-1", async () => ({ ok: true }))).toEqual({
      ok: false,
      artifact: noOutFail,
      message: "The app did not build: Build failed.",
      logs: undefined,
    });

    // Runtime started with error / running: false (with and without error string)
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(jsonResponse(200, artifact))
        .mockResolvedValueOnce(jsonResponse(200, { projectId: "fe-1", stack: "react", running: false, port: 0, error: "port in use", logs: ["l1"] })),
    );
    expect(await runAppApi("fe-1", async () => ({ ok: true }))).toMatchObject({
      ok: false,
      message: "port in use",
      logs: ["l1"],
    });

    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(jsonResponse(200, artifact))
        .mockResolvedValueOnce(jsonResponse(200, { projectId: "fe-1", stack: "react", running: false, port: 0 })),
    );
    expect(await runAppApi("fe-1", async () => ({ ok: true }))).toMatchObject({
      ok: false,
      message: "The server did not start.",
    });

    // runAppApi when runCodegenApi returns !built.ok, failed step WITH output, and startRuntimeApi !started.ok
    vi.stubGlobal("fetch", vi.fn().mockRejectedValueOnce(new Error("codegen offline")));
    expect(await runAppApi("fe-1", async () => ({ ok: true }))).toEqual({
      ok: false,
      code: "network_error",
      message: "Could not reach backend server.",
    });

    const outFail = { ...sampleArtifact(false), message: "", steps: [{ name: "Build", ok: false, durationMs: 1, output: "compile err" }] };
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(jsonResponse(200, outFail)));
    expect(await runAppApi("fe-1", async () => ({ ok: true }))).toEqual({
      ok: false,
      artifact: outFail,
      message: "The app did not build: Build failed.",
      logs: ["compile err"],
    });

    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(jsonResponse(200, artifact))
        .mockRejectedValueOnce(new Error("start offline")),
    );
    expect(await runAppApi("fe-1", async () => ({ ok: true }))).toEqual({
      ok: false,
      artifact,
      message: "Could not reach workspace server.",
    });

    const staleArtifact = { ...sampleArtifact(true), stale: true };
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(jsonResponse(200, staleArtifact)));
    expect(await runAppApi("fe-1", async () => ({ ok: true }))).toMatchObject({
      ok: false,
      artifact: staleArtifact,
    });

    const unverifiedArtifact = { ...sampleArtifact(true), verified: false, publishReady: false };
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(jsonResponse(200, unverifiedArtifact)));
    expect(await runAppApi("fe-1", async () => ({ ok: true }))).toMatchObject({
      ok: false,
      artifact: unverifiedArtifact,
    });
  });
});
