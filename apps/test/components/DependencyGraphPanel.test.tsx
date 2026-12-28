// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { DependencyGraphPanel } from "../../src/features/studio/shell/DependencyGraphPanel";
import type { Project } from "../../src/domain/project";

const project: Project = {
  id: "lc-deps",
  name: "Atlas Storefront",
  description: "",
  kind: "frontend",
  stackId: "react",
  colorId: "blue",
  updatedAt: 1798457695573,
  elements: [],
};

function makeReport(overrides: Record<string, string> = {}) {
  return {
    ok: true,
    auditedAt: "2026-12-28T00:00:00Z",
    totalPackages: 3,
    directCount: 1,
    summary: { info: 0, low: 0, moderate: 1, high: 0, critical: 0, total: 1 },
    vulnerabilities: [],
    graph: [
      {
        name: "vite",
        version: "5.3.0",
        direct: true,
        dependencies: ["esbuild"],
        dependents: [],
        vulnerabilities: [
          {
            package: "vite",
            severity: "moderate",
            title: "Moderate advisory for vite",
            range: "<5.4.0",
            isDirect: true,
            fixAvailable: "5.4.0",
            via: ["GHSA-vite-mod"],
          },
        ],
      },
      { name: "esbuild", version: "0.21.0", direct: false, dependencies: [], dependents: ["vite"] },
      { name: "loose-envify", version: "1.4.0", direct: false, dependencies: [], dependents: [] },
    ],
    overrides,
  };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("Low-Code DependencyGraphPanel", () => {
  it("preserves compact presentation, expandable rows, relationship jump and overrides", async () => {
    const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
      if (String(url).includes("/overrides") && init?.method === "PUT") {
        const body = JSON.parse(String(init.body)) as { overrides: Record<string, string> };
        return new Response(JSON.stringify(makeReport(body.overrides)), { status: 200 });
      }
      return new Response(JSON.stringify(makeReport()), { status: 200 });
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<DependencyGraphPanel project={project} onClose={vi.fn()} />);

    expect(await screen.findByText("1 vulnerability")).toBeInTheDocument();
    expect(screen.getByText("1 direct")).toBeInTheDocument();
    expect(screen.getByText("3 packages")).toBeInTheDocument();
    expect(screen.getByPlaceholderText("Search packages")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "All" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Direct" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Findings (1)" })).toBeInTheDocument();

    fireEvent.click(screen.getByTitle("vite@5.3.0"));
    expect(screen.getByText("Moderate advisory for vite")).toBeInTheDocument();
    expect(screen.getByText("Moderate")).toBeInTheDocument();
    expect(screen.getByText("Fix: 5.4.0")).toBeInTheDocument();
    expect(screen.getByText("Uses (1)")).toBeInTheDocument();
    expect(screen.getByText("Used by (0)")).toBeInTheDocument();
    expect(screen.getByText("Root project dependency")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "esbuild" }));
    expect(screen.getByTitle("esbuild@0.21.0")).toBeInTheDocument();
    expect(screen.getByText("Used by (1)")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: /Add/ }));
    fireEvent.change(screen.getByPlaceholderText("Package name (e.g. cookie)"), { target: { value: "cookie" } });
    fireEvent.change(screen.getByPlaceholderText("Version (e.g. ^1.0.2)"), { target: { value: "^1.0.2" } });
    fireEvent.click(screen.getByRole("button", { name: "Pin" }));

    await waitFor(() => expect(screen.getByText("cookie@^1.0.2")).toBeInTheDocument());
    const putCall = fetchMock.mock.calls.find(([, init]) => init?.method === "PUT");
    expect(putCall).toBeTruthy();
    expect(String(putCall![0])).toContain("/api/v1/projects/lc-deps/dependencies/overrides");
    expect(JSON.parse(String((putCall![1] as RequestInit).body))).toEqual({ overrides: { cookie: "^1.0.2" } });
  });
});
