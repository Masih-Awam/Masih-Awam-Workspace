import { afterEach, describe, expect, it, vi } from "vitest";
import type { CodegenArtifact } from "../../src/adapters/codegen-api";
import { runAppApi, type RuntimeStatus } from "../../src/adapters/runtime-api";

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

describe("runAppApi", () => {
  it("returns artifact, runtime, and app URL when codegen and runtime start succeed", async () => {
    vi.stubGlobal("window", { location: { protocol: "http:", hostname: "127.0.0.1" } });
    const artifact = sampleArtifact(true);
    const runtime: RuntimeStatus = {
      projectId: "fe-1",
      stack: "react",
      running: true,
      port: 9105,
      proxyUrl: "/api/v1/runtime/fe-1",
    };
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(jsonResponse(200, artifact))
      .mockResolvedValueOnce(jsonResponse(200, runtime));
    vi.stubGlobal("fetch", fetchMock);

    const res = await runAppApi("fe-1", async () => ({ ok: true }));
    expect(res).toEqual({
      ok: true,
      url: "http://127.0.0.1:9105/",
      artifact,
      runtime,
    });
  });

  it("returns failed artifact and step logs when verification fails", async () => {
    const artifact = sampleArtifact(false);
    vi.stubGlobal("fetch", vi.fn().mockResolvedValueOnce(jsonResponse(200, artifact)));

    const res = await runAppApi("fe-1", async () => ({ ok: true }));
    expect(res.ok).toBe(false);
    if (!res.ok) {
      expect(res.artifact).toEqual(artifact);
      expect(res.message).toBe("Verification failed. Inspect step logs.");
      expect(res.logs).toEqual(["test failed"]);
    }
  });

  it("surfaces toolchain_not_installed code and RFC 9457 detail when codegen returns 409", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce(
        jsonResponse(409, {
          error: "toolchain_not_installed",
          detail: "Node.js toolchain is not installed in the sandbox.",
        }),
      ),
    );

    const res = await runAppApi("fe-1", async () => ({ ok: true }));
    expect(res).toEqual({
      ok: false,
      code: "toolchain_not_installed",
      message: "Node.js toolchain is not installed in the sandbox.",
    });
  });

  it("preserves built artifact and parses RFC 9457 detail when runtime start fails", async () => {
    const artifact = sampleArtifact(true);
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(jsonResponse(200, artifact))
      .mockResolvedValueOnce(
        jsonResponse(400, {
          type: "https://masihawam.dev/problems/invalid-request",
          status: 400,
          code: "invalid_request",
          detail: "The sandbox rejected the request parameters.",
        }),
      );
    vi.stubGlobal("fetch", fetchMock);

    const res = await runAppApi("fe-1", async () => ({ ok: true }));
    expect(res).toEqual({
      ok: false,
      artifact,
      message: "The sandbox rejected the request parameters.",
    });
  });
});
