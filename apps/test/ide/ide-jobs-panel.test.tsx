// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { IdeJobsPanel } from "@/features/ide/IdeJobsPanel";
import { WorkspaceToolchainsTab } from "@/components/WorkspaceToolchainsTab";
import * as workloadsApi from "@/features/ide/api/ide-workloads-api";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("IdeJobsPanel", () => {
  it("lists Makefile targets in Tasks, streams output, and supports Problems, Logs, Verify", async () => {
    const onStartTask = vi.fn();
    const onSelectJob = vi.fn();
    const onSelectDiagnostic = vi.fn();
    const onCancelJob = vi.fn();

    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        new Response(
          JSON.stringify({
            projectId: "p1",
            file: "Makefile",
            targets: [
              { name: "build", description: "Compile binary", category: "Build", phony: true },
              { name: "test", description: "Run tests", category: "Build", phony: true },
            ],
          }),
          { status: 200 },
        ),
      ),
    );
    vi.spyOn(workloadsApi, "getIdePreviewLogsApi").mockResolvedValue({
      ok: true,
      data: { logs: "Preview server listening on unix socket", nextOffset: 40, truncated: false },
    });

    render(
      <IdeJobsPanel
        projectId="p1"
        revision={2}
        jobs={[
          {
            id: "job-1",
            projectId: "p1",
            revision: 2,
            treeDigest: "abc",
            taskId: "make:test",
            language: "go",
            tool: "make",
            args: ["test"],
            executionMode: "workspace_sandbox",
            executionLocation: "workspace_sandbox",
            provenance: "WORKSPACE_SANDBOX_DEV",
            trustedForPublish: false,
            sandboxDriver: "bwrap",
            actor: "owner",
            status: "running",
            exitCode: 0,
            startedAt: "2026-12-25T00:00:00Z",
            durationMs: 100,
            outputBytes: 14,
            outputTruncated: false,
          },
        ]}
        activeJob={{
          job: {
            id: "job-1",
            projectId: "p1",
            revision: 2,
            treeDigest: "abc",
            taskId: "make:test",
            language: "go",
            tool: "make",
            args: ["test"],
            executionMode: "workspace_sandbox",
            executionLocation: "workspace_sandbox",
            provenance: "WORKSPACE_SANDBOX_DEV",
            trustedForPublish: false,
            sandboxDriver: "bwrap",
            actor: "owner",
            status: "running",
            exitCode: 0,
            startedAt: "2026-12-25T00:00:00Z",
            durationMs: 100,
            outputBytes: 14,
            outputTruncated: false,
          },
          output: "=== RUN TestOK",
          nextOffset: 14,
          done: false,
        }}
        diagnostics={[
          {
            path: "main.go",
            line: 3,
            col: 5,
            endLine: 3,
            endCol: 10,
            severity: "error",
            message: "undefined: missing",
          },
        ]}
        startingJob={false}
        onStartTask={onStartTask}
        onSelectJob={onSelectJob}
        onCancelJob={onCancelJob}
        onEvictCache={vi.fn()}
        onSelectDiagnostic={onSelectDiagnostic}
        onClose={vi.fn()}
      />,
    );

    expect(screen.queryByRole("button", { name: /sandbox jobs/i })).toBeNull();
    expect(screen.queryByRole("button", { name: /capabilities/i })).toBeNull();
    expect(screen.getByRole("button", { name: /problems/i })).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: /tasks \(2\)/i })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /logs/i })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /verify & publish/i })).toBeInTheDocument();

    expect(screen.getByText("=== RUN TestOK")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: /^run make build$/i }));
    expect(onStartTask).toHaveBeenCalledWith("make:build");

    fireEvent.click(screen.getByText("Run tests"));
    expect(onSelectJob).toHaveBeenCalledWith("job-1");

    const filterInput = screen.getByLabelText(/filter makefile targets/i);
    fireEvent.change(filterInput, { target: { value: "test" } });
    expect(screen.queryByText("Compile binary")).toBeNull();
    expect(screen.getByText("Run tests")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: /cancel/i }));
    expect(onCancelJob).toHaveBeenCalledWith("job-1");

    fireEvent.click(screen.getByRole("button", { name: /problems/i }));
    fireEvent.click(screen.getByText(/undefined: missing/i));
    expect(onSelectDiagnostic).toHaveBeenCalledWith("main.go", 4);

    fireEvent.click(screen.getByRole("button", { name: /logs/i }));
    expect(await screen.findByText(/Preview server listening on unix socket/i)).toBeInTheDocument();
  });

  it("renders WorkspaceToolchainsTab with 1-click install for missing LSP/toolchain", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        new Response(
          JSON.stringify([
            {
              stack: "go-lsp",
              name: "Go Language Server (gopls)",
              tools: ["gopls"],
              bundled: "v0.18.0",
              installed: null,
              supported: true,
            },
          ]),
          { status: 200 },
        ),
      ),
    );
    render(<WorkspaceToolchainsTab />);
    expect(await screen.findByText("Go Language Server (gopls)")).toBeInTheDocument();
    const row = document.querySelector('[data-settings-item="toolchain:go-lsp"]');
    expect(row).not.toBeNull();
    const rowQueries = within(row as HTMLElement);
    expect(rowQueries.getByText("Go Language Server (gopls)")).toBeInTheDocument();
    expect(rowQueries.getAllByText("Not installed")).toHaveLength(3);
    expect(rowQueries.getByRole("button", { name: /^install$/i })).toBeInTheDocument();
  });
});
