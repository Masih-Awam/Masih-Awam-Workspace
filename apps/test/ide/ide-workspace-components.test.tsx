// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { IdeJobsPanel } from "../../src/features/ide/IdeJobsPanel";
import { getIdeLspDiagnosticsApi, getIdeWorkspaceApi, startIdeJobApi } from "@/features/ide/api/ide-api";
import type { IdeWorkspaceSnapshot } from "@/features/ide/domain/ide";

const workspace: IdeWorkspaceSnapshot = {
  projectId: "proj-1",
  revision: 4,
  treeDigest: "digest-4",
  project: {
    schemaVersion: 1,
    revision: 4,
    treeDigest: "digest-4",
    workspaceKind: "mixed",
    components: [
      { id: "apps/web", root: "apps/web", taskWorkDir: "apps/web", language: "typescript", kind: "web", manifest: "apps/web/package.json", lockfile: "package-lock.json", entrypoint: "apps/web/src/main.tsx" },
      { id: "apps/api", root: "apps/api", taskWorkDir: "apps/api", language: "go", kind: "api", manifest: "apps/api/go.mod", entrypoint: "apps/api/cmd/api/main.go" },
    ],
  },
  instructions: {
    revision: 4,
    treeDigest: "digest-4",
    scopeChain: [],
    agents: [{ path: "AGENTS.md", scope: "", kind: "agents", order: 0, sha256: "a".repeat(64), size: 10 }],
    repoSkills: [{ name: "local", path: "skills/local/SKILL.md", scope: "", sha256: "b".repeat(64), size: 12 }],
    authorityOrder: ["trusted_platform_security_boundary"],
    overrideRule: "override",
    boundary: "boundary",
    defaultsApply: false,
  },
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("IDE workspace components", () => {
  it("renders component selection, manifests, and repo instruction paths", () => {
    const onSelect = vi.fn();
    render(
      <IdeJobsPanel
        projectId="proj-1"
        revision={4}
        jobs={[]}
        activeJob={null}
        diagnostics={[]}
        workspace={workspace}
        selectedComponent=""
        onSelectComponent={onSelect}
        onSelectJob={() => {}}
        onCancelJob={() => {}}
        onEvictCache={() => {}}
        onSelectDiagnostic={() => {}}
        onClose={() => {}}
      />,
    );
    const select = screen.getByLabelText("Select project component") as HTMLSelectElement;
    expect(Array.from(select.options).map((option) => option.value)).toEqual(["", "apps/web", "apps/api"]);
    expect(screen.getByText(/Multiple components: select one before running tasks or LSP/)).toBeTruthy();
    expect(screen.getByText(/Rules: AGENTS.md, skills\/local\/SKILL.md/)).toBeTruthy();
    fireEvent.change(select, { target: { value: "apps/api" } });
    expect(onSelect).toHaveBeenCalledWith("apps/api");
  });

  it("threads component selection through job and LSP API requests", async () => {
    const requests: Array<{ url: string; body?: unknown }> = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = String(input);
        requests.push({ url, body: init?.body ? JSON.parse(String(init.body)) : undefined });
        if (url.includes("/ide/workspace")) {
          return new Response(JSON.stringify(workspace), { status: 200, headers: { "Content-Type": "application/json" } });
        }
        if (url.includes("/ide/jobs")) {
          return new Response(JSON.stringify({ id: "job-1", projectId: "proj-1", revision: 4, treeDigest: "d", taskId: "go_test", component: "apps/api", language: "go", tool: "go", args: ["test"], executionMode: "workspace_sandbox", executionLocation: "workspace_sandbox", provenance: "p", trustedForPublish: false, sandboxDriver: "bwrap", actor: "u", status: "running", exitCode: 0, startedAt: "", durationMs: 0, outputBytes: 0, outputTruncated: false }), { status: 202, headers: { "Content-Type": "application/json" } });
        }
        return new Response(JSON.stringify({ diagnostics: [] }), { status: 200, headers: { "Content-Type": "application/json" } });
      }),
    );
    const ws = await getIdeWorkspaceApi("proj-1", { target: "apps/api/main.go", component: "apps/api" });
    expect(ws.ok).toBe(true);
    expect(requests[0].url).toContain("/ide/workspace?target=apps%2Fapi%2Fmain.go&component=apps%2Fapi");
    const job = await startIdeJobApi("proj-1", "go_test", "apps/api");
    expect(job.ok).toBe(true);
    expect(requests[1].body).toMatchObject({ taskId: "go_test", executionMode: "workspace_sandbox", component: "apps/api" });
    await getIdeLspDiagnosticsApi("proj-1", "go", "apps/api/main.go", "package main", undefined, "apps/api");
    expect(requests[2].body).toMatchObject({ language: "go", path: "apps/api/main.go", component: "apps/api" });
  });
});
