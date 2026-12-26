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
        if (url.includes("/ide/jobs/job-a")) {
          return Promise.resolve(
            new Response(
              JSON.stringify({
                job: { id: "job-a", projectId: "proj-a", taskId: "test", status: "running", createdAt: "" },
                output: "running A",
                nextOffset: 9,
                done: false,
              }),
              { status: 200 },
            ),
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

    await act(async () => {
      await result.current.selectJob("job-a");
    });
    expect(result.current.activeJob?.job.id).toBe("job-a");

    rerender({ pid: "proj-b" });
    expect(abortedProjA).toBe(true);
    expect(result.current.activeJob).toBeNull();

    await waitFor(() => {
      expect((result.current.capabilities as { stack?: string } | null)?.stack).toBe("node");
    });

    rerender({ pid: "proj-a" });
    expect(result.current.activeJob?.job.id).toBe("job-a");
  });

  it("binds delayed startTask completion to originating project across A->B navigation", async () => {
    let resolveStartA!: (res: Response) => void;
    const polledUrls: string[] = [];

    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation((url: string, init?: RequestInit) => {
        if (url === "/api/v1/projects/proj-a/ide/jobs" && init?.method === "POST") {
          return new Promise<Response>((res) => {
            resolveStartA = res;
          });
        }
        if (url.includes("/ide/jobs/")) {
          polledUrls.push(url);
        }
        if (url.includes("/ide/capabilities")) {
          return Promise.resolve(
            new Response(
              JSON.stringify({ projectId: "x", authoringMode: "highcode", capabilities: { canRun: true } }),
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
        return Promise.resolve(new Response(JSON.stringify({ jobs: [] }), { status: 200 }));
      }),
    );

    const { result, rerender } = renderHook(
      ({ pid }: { pid: string }) => useIdeTelemetry(pid, "highcode", false),
      { initialProps: { pid: "proj-a" } },
    );

    let pendingStart!: Promise<void>;
    act(() => {
      pendingStart = result.current.startTask("test");
    });
    expect(result.current.startingJob).toBe(true);

    // Navigate to proj-b while proj-a startTask is still in flight.
    rerender({ pid: "proj-b" });
    expect(result.current.startingJob).toBe(false);
    expect(result.current.activeJob).toBeNull();
    expect(result.current.jobs).toEqual([]);

    // Now proj-a startTask resolves while user is on proj-b.
    await act(async () => {
      resolveStartA(
        new Response(
          JSON.stringify({ id: "job-from-a", projectId: "proj-a", taskId: "test", status: "running", createdAt: "" }),
          { status: 202 },
        ),
      );
      await pendingStart;
    });

    // proj-b MUST remain clean and MUST NOT poll job-from-a.
    expect(result.current.activeJob).toBeNull();
    expect(result.current.jobs).toEqual([]);
    expect(polledUrls.some((u) => u.includes("/projects/proj-b/ide/jobs/job-from-a"))).toBe(false);

    // Switching back to proj-a shows the job bound to proj-a.
    rerender({ pid: "proj-a" });
    expect(result.current.activeJob?.job.id).toBe("job-from-a");
    expect(result.current.jobs.map((j) => j.id)).toEqual(["job-from-a"]);
  });

  it("rejects superseded selectJob completions on the same project", async () => {
    let resolveJob1!: (res: Response) => void;
    let resolveJob2!: (res: Response) => void;

    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation((url: string) => {
        if (url.includes("/ide/jobs/job-1")) {
          return new Promise<Response>((res) => {
            resolveJob1 = res;
          });
        }
        if (url.includes("/ide/jobs/job-2")) {
          return new Promise<Response>((res) => {
            resolveJob2 = res;
          });
        }
        if (url.includes("/ide/capabilities")) {
          return Promise.resolve(
            new Response(
              JSON.stringify({ projectId: "proj-a", authoringMode: "highcode", capabilities: { canRun: true } }),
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
        return Promise.resolve(new Response(JSON.stringify({ jobs: [] }), { status: 200 }));
      }),
    );

    const { result } = renderHook(() => useIdeTelemetry("proj-a", "highcode", false));
    let p1!: Promise<void>;
    let p2!: Promise<void>;
    act(() => {
      p1 = result.current.selectJob("job-1");
      p2 = result.current.selectJob("job-2");
    });

    await act(async () => {
      resolveJob2(
        new Response(
          JSON.stringify({
            job: { id: "job-2", projectId: "proj-a", taskId: "build", status: "succeeded", createdAt: "" },
            output: "two",
            nextOffset: 3,
            done: true,
          }),
          { status: 200 },
        ),
      );
      await p2;
    });
    expect(result.current.activeJob?.job.id).toBe("job-2");

    await act(async () => {
      resolveJob1(
        new Response(
          JSON.stringify({
            job: { id: "job-1", projectId: "proj-a", taskId: "lint", status: "succeeded", createdAt: "" },
            output: "one",
            nextOffset: 3,
            done: true,
          }),
          { status: 200 },
        ),
      );
      await p1;
    });
    expect(result.current.activeJob?.job.id).toBe("job-2");
  });
});
