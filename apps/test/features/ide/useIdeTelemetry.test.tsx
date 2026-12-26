// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";
import { useIdeTelemetry } from "@/features/ide/useIdeTelemetry";

describe("useIdeTelemetry", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("scopes telemetry and active jobs by projectId and aborts obsolete reads on project switch", async () => {
    let abortedProjA = false;
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation((url: string, init?: RequestInit) => {
        if (url.includes("/projects/proj-a/ide/capabilities")) {
          init?.signal?.addEventListener("abort", () => {
            abortedProjA = true;
          });
          return Promise.resolve(
            new Response(
              JSON.stringify({
                projectId: "proj-a",
                authoringMode: "highcode",
                capabilities: { canRun: true, stack: "go", runtime: "go1.24" },
              }),
              { status: 200 },
            ),
          );
        }
        if (url.includes("/projects/proj-b/ide/capabilities")) {
          return Promise.resolve(
            new Response(
              JSON.stringify({
                projectId: "proj-b",
                authoringMode: "highcode",
                capabilities: { canRun: true, stack: "node", runtime: "node22" },
              }),
              { status: 200 },
            ),
          );
        }
        if (url.includes("/ide/lsp/status")) {
          return Promise.resolve(new Response(JSON.stringify({ servers: [] }), { status: 200 }));
        }
        if (url.includes("/ide/workload")) {
          return Promise.resolve(
            new Response(JSON.stringify({ kind: "web", tasks: [], preview: { supported: false } }), { status: 200 }),
          );
        }
        if (url.includes("/ide/jobs")) {
          return Promise.resolve(new Response(JSON.stringify({ jobs: [] }), { status: 200 }));
        }
        return Promise.resolve(new Response("{}", { status: 200 }));
      }),
    );

    const { result, rerender } = renderHook(
      ({ pid }: { pid: string }) => useIdeTelemetry(pid, "highcode", false),
      { initialProps: { pid: "proj-a" } },
    );

    await waitFor(() => {
      expect((result.current.capabilities as { stack?: string } | null)?.stack).toBe("go");
    });

    act(() => {
      result.current.setActiveJob({
        job: { id: "job-a", projectId: "proj-a", taskId: "test", status: "running", createdAt: "" } as never,
        output: "running A",
        nextOffset: 9,
        done: false,
      });
    });
    expect(result.current.activeJob?.job.id).toBe("job-a");

    rerender({ pid: "proj-b" });
    expect(abortedProjA).toBe(true);
    // Project A's activeJob and capabilities must NOT leak onto Project B.
    expect(result.current.activeJob).toBeNull();

    await waitFor(() => {
      expect((result.current.capabilities as { stack?: string } | null)?.stack).toBe("node");
    });

    // Returning to Project A preserves Project A's scoped data.
    rerender({ pid: "proj-a" });
    expect(result.current.activeJob?.job.id).toBe("job-a");
  });
});
