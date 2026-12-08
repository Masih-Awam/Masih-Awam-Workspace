import { beforeEach, describe, expect, it, vi } from "vitest";
import { runCodegenApi } from "@/adapters/codegen-api";
import { collectCodegenIssues } from "./assistant-store-helpers";
import { useProjectsStore } from "./projects-store";

vi.mock("@/adapters/codegen-api", () => ({
  runCodegenApi: vi.fn(),
}));

describe("collectCodegenIssues", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useProjectsStore.setState({
      projects: [
        { id: "fe-1", name: "Frontend App", kind: "frontend", elements: [] } as never,
        { id: "ui-1", name: "UIUX App", kind: "uiux", elements: [] } as never,
      ],
    });
  });

  it("skips non-frontend/backend projects", async () => {
    expect(await collectCodegenIssues("ui-1")).toEqual([]);
    expect(runCodegenApi).not.toHaveBeenCalled();
  });

  it("returns empty when codegen and linter pass", async () => {
    vi.mocked(runCodegenApi).mockResolvedValue({
      ok: true,
      artifact: {
        ok: true,
        stack: "react",
        framework: "react",
        steps: [{ name: "Lint", ok: true, durationMs: 120 }],
        files: [],
        hasZip: true,
        generatedAt: "2026-01-01T00:00:00Z",
      },
    });
    expect(await collectCodegenIssues("fe-1")).toEqual([]);
  });

  it("reports failed codegen/linter/typecheck steps as diagnostics", async () => {
    vi.mocked(runCodegenApi).mockResolvedValue({
      ok: true,
      artifact: {
        ok: false,
        stack: "react",
        framework: "react",
        steps: [
          { name: "Generate IR & Code", ok: true, durationMs: 10 },
          { name: "Biome Lint", ok: false, durationMs: 50, output: "src/App.tsx: unused import" },
          { name: "Typecheck", ok: false, durationMs: 80, output: "TS2304: Cannot find name 'Foo'" },
        ],
        files: [],
        hasZip: false,
        generatedAt: "2026-01-01T00:00:00Z",
      },
    });
    expect(await collectCodegenIssues("fe-1")).toEqual([
      "[Codegen error] Biome Lint: src/App.tsx: unused import",
      "[Codegen error] Typecheck: TS2304: Cannot find name 'Foo'",
    ]);
  });

  it("does not block when sandbox toolchain is not installed", async () => {
    vi.mocked(runCodegenApi).mockResolvedValue({
      ok: false,
      code: "toolchain_not_installed",
      message: "Toolchain missing",
    });
    expect(await collectCodegenIssues("fe-1")).toEqual([]);
  });
});
