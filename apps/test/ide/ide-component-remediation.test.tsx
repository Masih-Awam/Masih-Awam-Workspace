// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { IdeJobsPanel } from "../../src/features/ide/IdeJobsPanel";
import { ScopedGrantsCard } from "../../src/components/ScopedGrantsCard";
import { useProjectsStore } from "@/shared/state/projects-store";
import type { IdeWorkspaceSnapshot } from "@/features/ide/domain/ide";

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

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
    agents: [],
    repoSkills: [],
    authorityOrder: ["trusted_platform_security_boundary"],
    overrideRule: "override",
    boundary: "boundary",
    defaultsApply: false,
  },
};

function jobsPanelProps(overrides: Partial<React.ComponentProps<typeof IdeJobsPanel>> = {}) {
  return {
    projectId: "proj-1",
    revision: 4,
    jobs: [],
    activeJob: null,
    diagnostics: [],
    workspace,
    selectedComponent: "",
    onSelectComponent: () => {},
    onSelectJob: () => {},
    onCancelJob: () => {},
    onEvictCache: () => {},
    onSelectDiagnostic: () => {},
    onClose: () => {},
    ...overrides,
  };
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("IDE component remediation UI", () => {
  it("requests component/revision Makefile targets and shows nested selection requirement", async () => {
    const calls: string[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        calls.push(url);
        if (url.includes("component=apps%2Fapi")) {
          return jsonResponse({ projectId: "proj-1", revision: 4, component: "apps/api", file: "apps/api/Makefile", targets: [{ name: "api-test", description: "API", phony: true }] });
        }
        if (url.includes("/ide/makefile")) {
          return jsonResponse({
            projectId: "proj-1",
            revision: 4,
            targets: [],
            selectionRequired: true,
            reason: "Multiple component Makefiles found; select a component to list its targets.",
            available: [
              { component: "apps/web", file: "apps/web/Makefile", dir: "apps/web", targets: [{ name: "web-test", phony: true }] },
              { component: "apps/api", file: "apps/api/Makefile", dir: "apps/api", targets: [{ name: "api-test", phony: true }] },
            ],
          });
        }
        return jsonResponse({});
      }),
    );
    const { rerender } = render(<IdeJobsPanel {...jobsPanelProps()} />);
    await waitFor(() => expect(screen.getByText(/Multiple component Makefiles found/)).toBeInTheDocument());
    expect(calls[0]).toContain("revision=4");
    expect(calls[0]).not.toContain("component=");

    rerender(<IdeJobsPanel {...jobsPanelProps({ selectedComponent: "apps/api" })} />);
    await waitFor(() => expect(screen.getByText("api-test")).toBeInTheDocument());
    expect(calls.some((u) => u.includes("component=apps%2Fapi") && u.includes("revision=4"))).toBe(true);
  });

  it("aborts stale Makefile discovery when component selection changes", async () => {
    const signals: AbortSignal[] = [];
    let resolveFirst!: (r: Response) => void;
    let resolveSecond!: (r: Response) => void;
    vi.stubGlobal(
      "fetch",
      vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
        const url = String(input);
        if (init?.signal) signals.push(init.signal);
        if (url.includes("component=apps%2Fapi")) {
          return new Promise<Response>((resolve) => { resolveSecond = resolve; });
        }
        return new Promise<Response>((resolve) => { resolveFirst = resolve; });
      }),
    );
    const { rerender } = render(<IdeJobsPanel {...jobsPanelProps({ selectedComponent: "apps/web" })} />);
    await waitFor(() => expect(signals.length).toBe(1));
    rerender(<IdeJobsPanel {...jobsPanelProps({ selectedComponent: "apps/api" })} />);
    await waitFor(() => expect(signals.length).toBe(2));
    expect(signals[0].aborted).toBe(true);
    resolveSecond(jsonResponse({ projectId: "proj-1", revision: 4, component: "apps/api", file: "apps/api/Makefile", targets: [{ name: "api-test", phony: true }] }));
    await waitFor(() => expect(screen.getByText("api-test")).toBeInTheDocument());
    resolveFirst(jsonResponse({ projectId: "proj-1", revision: 4, component: "apps/web", file: "apps/web/Makefile", targets: [{ name: "stale-web-test", phony: true }] }));
    await new Promise((r) => setTimeout(r, 20));
    expect(screen.queryByText("stale-web-test")).toBeNull();
    expect(screen.getByText("api-test")).toBeInTheDocument();
  });

  it("issues component-scoped grants from the settings card and displays scope", async () => {
    useProjectsStore.setState({
      status: "ready",
      projects: [{
        id: "hc-1", name: "HC", description: "", kind: "general", stackId: "go",
        authoringMode: "highcode", colorId: "blue", updatedAt: 1, elements: [],
      }],
    });
    const issuedBodies: Array<Record<string, unknown>> = [];
    const issuedGrant = {
      id: "grant-1", kind: "dev_session", actorId: "u", credentialId: "mcp:tok", issuedBy: "owner",
      projectId: "hc-1", capability: "sandbox.dev", tasks: ["go_test", "lsp"], executionLocation: "workspace_sandbox",
      component: "apps/web", issuedAt: "2026-12-30T00:00:00Z", expiresAt: "2026-12-30T01:00:00Z",
    };
    let grants = [] as typeof issuedGrant[];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = String(input);
        if (url.includes("/ide/workspace")) {
          return jsonResponse({ ...workspace, projectId: "hc-1" });
        }
        if (url.includes("/ide/grants") && init?.method === "POST") {
          const body = JSON.parse(String(init.body)) as Record<string, unknown>;
          issuedBodies.push(body);
          grants = [{ ...issuedGrant, component: String(body.component ?? "") }];
          return jsonResponse(grants[0], 201);
        }
        if (url.includes("/ide/grants")) {
          return jsonResponse({
            grants,
            audit: grants.length ? [{ timestamp: "2026-12-30T00:00:00Z", action: "issued", grantId: "grant-1", actorId: "u", projectId: "hc-1", capability: "sandbox.dev", component: "apps/web" }] : [],
            credentials: [{ credentialId: "mcp:tok", tokenId: "tok", label: "Agent", scope: "project", createdAt: "2026-12-30T00:00:00Z", expiresAt: "2027-01-01T00:00:00Z" }],
          });
        }
        return jsonResponse({});
      }),
    );
    render(<ScopedGrantsCard />);
    const select = await screen.findByLabelText("Grant component scope");
    fireEvent.change(select, { target: { value: "apps/web" } });
    fireEvent.click(screen.getByRole("button", { name: /Start Dev Session/ }));
    await waitFor(() => expect(issuedBodies.length).toBe(1));
    expect(issuedBodies[0]).toMatchObject({ component: "apps/web", credentialId: "mcp:tok", capability: "sandbox.dev" });
    expect(await screen.findByText("Component scope: apps/web")).toBeInTheDocument();
  });
});
