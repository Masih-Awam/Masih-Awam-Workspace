// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { IdePreviewPanel } from "@/features/ide/IdePreviewPanel";
import { IdeApiTab, IdeSqlTab } from "@/features/ide/IdeWorkloadTabs";
import { IdeArtifactsTab as IdeMediaTab } from "@/features/ide/artifacts/IdeArtifactsTab";
import * as api from "@/features/ide/api/ide-workloads-api";
import * as artifactsApi from "@/features/ide/api/ide-artifacts-api";

describe("M5 Preview & Workloads UI", () => {
  afterEach(() => {
    cleanup();
  });

  beforeEach(() => {
    vi.restoreAllMocks();
  });
  it("renders sandboxed preview iframe without allow-same-origin, viewport switcher, and fullscreen toggle without Agentation", async () => {
    vi.spyOn(api, "getIdePreviewStatusApi").mockResolvedValue({
      ok: true,
      data: {
        projectId: "p1",
        running: true,
        stale: false,
        revision: 2,
        latestRevision: 2,
        proxyBaseUrl: "/api/v1/projects/p1/ide/preview/proxy/",
      },
    });

    render(<IdePreviewPanel projectId="p1" revision={2} previewSupported />);
    const iframe = await screen.findByTitle("Isolated project preview");
    expect(iframe).toHaveAttribute("sandbox", "allow-scripts allow-forms");
    expect(iframe.getAttribute("sandbox")).not.toContain("allow-same-origin");

    fireEvent.click(screen.getByRole("button", { name: /mobile viewport/i }));
    expect(iframe).toHaveStyle({ width: "375px" });
    expect(screen.queryByText(/Agentation Feedback/i)).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: /fullscreen preview/i }));
    expect(screen.getByRole("button", { name: /exit fullscreen/i })).toBeInTheDocument();
  });

  it("keeps preview stopped after clicking Stop Preview and starts only on Start Preview", async () => {
    vi.spyOn(api, "getIdePreviewStatusApi").mockResolvedValue({
      ok: true,
      data: {
        projectId: "p1",
        running: true,
        stale: false,
        revision: 2,
        latestRevision: 2,
        proxyBaseUrl: "/api/v1/projects/p1/ide/preview/proxy/",
      },
    });
    const stopSpy = vi.spyOn(api, "stopIdePreviewApi").mockResolvedValue({
      ok: true,
      data: { stopped: true },
    });
    const startSpy = vi.spyOn(api, "startIdePreviewApi").mockResolvedValue({
      ok: true,
      data: {
        projectId: "p1",
        running: true,
        stale: false,
        revision: 2,
        latestRevision: 2,
        proxyBaseUrl: "/api/v1/projects/p1/ide/preview/proxy/",
      },
    });

    render(<IdePreviewPanel projectId="p1" revision={2} previewSupported />);
    const stopBtn = await screen.findByRole("button", { name: /stop preview/i });
    fireEvent.click(stopBtn);

    await waitFor(() => expect(stopSpy).toHaveBeenCalledWith("p1"));
    const startBtn = await screen.findByRole("button", { name: /start preview/i });
    expect(startSpy).not.toHaveBeenCalled();

    fireEvent.click(startBtn);
    await waitFor(() => expect(startSpy).toHaveBeenCalledWith("p1"));
    expect(await screen.findByRole("button", { name: /stop preview/i })).toBeInTheDocument();
  });

  it("renders OpenAPI, SQL ERD + AGENTS.md §6 block, and Media render metadata", async () => {
    vi.spyOn(api, "getIdeOpenApiApi").mockResolvedValue({
      ok: true,
      data: {
        projectId: "p1",
        specPath: "openapi.json",
        openapi: "3.1.0",
        title: "Sample API",
        version: "1.0.0",
        operations: [{ path: "/health", method: "GET", summary: "Health", hasRfc9457: false }],
        hasRfc9457: true,
        docsUrl: "/api/v1/projects/p1/ide/openapi/docs",
        specUrl: "/api/v1/projects/p1/ide/openapi/spec",
      },
    });
    vi.spyOn(api, "inspectIdeSqlApi").mockResolvedValue({
      ok: true,
      data: {
        projectId: "p1",
        revision: 1,
        tables: [{ name: "users", source: "migrations/0001.sql", columns: [{ name: "id", type: "INTEGER", primaryKey: true }] }],
        edges: [],
        migrations: [{ path: "migrations/0001.sql", sha256: "abcdef0123456789", statements: ["CREATE TABLE"] }],
        mutationStatus: "blocked",
        mutationPolicy: "Raw SQL migration execution is BLOCKED by AGENTS.md §6.",
      },
    });
    vi.spyOn(artifactsApi, "listIdeArtifactsApi").mockResolvedValue({
      ok: true,
      data: {
        projectId: "p1",
        latestRevision: 1,
        artifacts: [],
        targets: [{ name: "render", title: "Demo Render", outputs: [{ path: "dist/out.mp4" }] }],
        policy: {
          maxArtifactBytes: 64 * 1024 * 1024,
          maxProjectQuotaBytes: 256 * 1024 * 1024,
          maxArtifactsPerProject: 50,
          maxOutputsPerTarget: 16,
          maxMediaDurationSec: 300,
          maxMediaWidth: 3840,
          maxMediaHeight: 2160,
          maxMediaFps: 60,
        },
        recentJobs: [],
      },
    });
    vi.spyOn(api, "getIdeMediaApi").mockResolvedValue({
      ok: true,
      data: {
        spec: { engine: "ffmpeg", title: "Demo Render", width: 640, height: 360, fps: 24, durationSec: 2 },
        renders: [],
      },
    });

    render(
      <div>
        <IdeApiTab projectId="p1" />
        <IdeSqlTab projectId="p1" />
        <IdeMediaTab projectId="p1" />
      </div>,
    );

    await waitFor(() => expect(screen.getByText("Sample API")).toBeInTheDocument());
    expect(screen.getByText(/Raw SQL migration execution is BLOCKED/i)).toBeInTheDocument();
    expect(screen.getByText("Demo Render")).toBeInTheDocument();
  });
});
