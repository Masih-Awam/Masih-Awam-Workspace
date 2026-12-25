// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { IdeJobsPanel } from "@/features/ide/IdeJobsPanel";
import type { IdeCapabilityReport } from "@/domain/ide";

const sampleCaps: IdeCapabilityReport = {
  os: "linux",
  arch: "amd64",
  discoveredAt: "2026-12-25T00:00:00Z",
  strictReady: true,
  sandbox: {
    activeDriver: "bwrap",
    bwrapAvailable: true,
    landlockAbi: 5,
    networkIsolation: true,
    degradedMode: false,
  },
  toolchains: {
    go: { name: "go", language: "go", role: "toolchain", status: "supported", version: "go1.27.3" },
    tsc: { name: "tsc", language: "typescript", role: "toolchain", status: "unavailable", reason: "tsc not found" },
  },
  lsps: {
    gopls: { name: "gopls", language: "go", role: "lsp", status: "supported", version: "v0.18.0" },
    "rust-analyzer": { name: "rust-analyzer", language: "rust", role: "lsp", status: "unavailable", reason: "not installed" },
  },
  tasks: [
    {
      id: "go_test",
      language: "go",
      title: "Go Test",
      category: "test",
      tool: "go",
      args: ["test", "./..."],
      offlineOnly: true,
      status: "supported",
    },
    {
      id: "go_mod_download",
      language: "go",
      title: "Go Cold Restore",
      category: "restore",
      tool: "go",
      args: ["mod", "download"],
      requiresLockfile: true,
      offlineOnly: true,
      status: "blocked",
      reason: "cold restore requires owner grant",
    },
  ],
  policy: {
    defaultExecutionMode: "agent_first",
    workspaceJobsOptIn: true,
    networkDefault: "deny",
    reservedOwnerPolicies: {},
  },
};

describe("IdeJobsPanel", () => {
  it("renders supported tasks, sanitized job output, problems jump, and truthful capabilities", () => {
    const onStartTask = vi.fn();
    const onSelectDiagnostic = vi.fn();
    const onCancelJob = vi.fn();
    const onStartDevSession = vi.fn();
    const onRevokeGrant = vi.fn();

    render(
      <IdeJobsPanel
        capabilities={sampleCaps}
        lspServers={[
          { language: "go", server: "gopls", status: "supported", version: "v0.18.0", active: false },
          { language: "rust", server: "rust-analyzer", status: "unavailable", active: false },
        ]}
        jobs={[
          {
            id: "job-1",
            projectId: "p1",
            revision: 2,
            treeDigest: "abc",
            taskId: "go_test",
            language: "go",
            tool: "go",
            args: ["test", "./..."],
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
            outputBytes: 12,
            outputTruncated: false,
          },
        ]}
        activeJob={{
          job: {
            id: "job-1",
            projectId: "p1",
            revision: 2,
            treeDigest: "abc",
            taskId: "go_test",
            language: "go",
            tool: "go",
            args: ["test", "./..."],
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
            outputBytes: 12,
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
        credentials={[
          {
            credentialId: "mcp:tok-1",
            tokenId: "tok-1",
            label: "MCP Token tok-1 (project)",
            scope: "project",
            createdAt: "2026-12-25T00:00:00Z",
            expiresAt: "2026-12-26T00:00:00Z",
          },
        ]}
        selectedCredentialId="mcp:tok-1"
        grants={[
          {
            id: "grant-1",
            kind: "dev_session",
            actorId: "owner",
            credentialId: "mcp:tok-1",
            issuedBy: "owner",
            projectId: "p1",
            capability: "sandbox.dev",
            tasks: ["go_test", "lsp"],
            executionLocation: "workspace_sandbox",
            issuedAt: "2026-12-25T00:00:00Z",
            expiresAt: "2099-12-25T00:15:00Z",
          },
        ]}
        grantAudit={[
          {
            timestamp: "2026-12-25T00:00:00Z",
            action: "issued",
            grantId: "grant-1",
            actorId: "owner",
            projectId: "p1",
            capability: "sandbox.dev",
          },
        ]}
        onStartTask={onStartTask}
        onSelectJob={vi.fn()}
        onCancelJob={onCancelJob}
        onEvictCache={vi.fn()}
        onStartDevSession={onStartDevSession}
        onRevokeGrant={onRevokeGrant}
        onSelectDiagnostic={onSelectDiagnostic}
        onClose={vi.fn()}
      />,
    );

    // Only supported tasks appear as run buttons (go_mod_download is blocked)
    expect(screen.getByRole("button", { name: /^go_test$/i })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /go_mod_download/i })).toBeNull();
    expect(screen.getByText("=== RUN TestOK")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: /cancel/i }));
    expect(onCancelJob).toHaveBeenCalledWith("job-1");

    fireEvent.click(screen.getByRole("button", { name: /problems/i }));
    fireEvent.click(screen.getByText(/undefined: missing/i));
    expect(onSelectDiagnostic).toHaveBeenCalledWith("main.go", 4);

    fireEvent.click(screen.getByRole("button", { name: /capabilities/i }));
    expect(screen.getByText(/gopls: supported/i)).toBeInTheDocument();
    expect(screen.getByText(/rust-analyzer: unavailable/i)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: /grants/i }));
    expect(screen.getByLabelText(/target agent credential/i)).toHaveValue("mcp:tok-1");
    expect(screen.getByText(/mcp:tok-1/i)).toBeInTheDocument();
    expect(screen.getByText(/dev_session/i)).toBeInTheDocument();
    expect(screen.getByText(/issued · sandbox\.dev/i)).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /start dev session/i }));
    expect(onStartDevSession).toHaveBeenCalledWith(["go_test", "lsp"], "mcp:tok-1");
    fireEvent.click(screen.getByRole("button", { name: /revoke/i }));
    expect(onRevokeGrant).toHaveBeenCalledWith("grant-1");
  });
});
