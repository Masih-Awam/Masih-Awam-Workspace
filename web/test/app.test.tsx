import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import App from "@/App";

describe("Landing App and entrypoint", () => {
  it("renders all landing page sections", () => {
    render(<App />);

    expect(
      screen.getByRole("heading", { level: 1, name: "From prompt to production code" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { level: 2, name: "One flow, from idea to running app" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { level: 2, name: "Built for agents, not retrofitted" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { level: 2, name: "Frequently asked questions" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { level: 2, name: "Get Masih Awam Workspace" }),
    ).toBeInTheDocument();
    expect(screen.getByText(/All rights reserved\./)).toBeInTheDocument();
  });

  it("mounts App into #root in main.tsx", async () => {
    const rootEl = document.createElement("div");
    rootEl.id = "root";
    document.body.appendChild(rootEl);

    const renderMock = vi.fn();
    const createRootMock = vi.fn(() => ({ render: renderMock }));

    vi.resetModules();
    vi.doMock("react-dom/client", () => ({
      createRoot: createRootMock,
    }));

    await import("@/main");

    expect(createRootMock).toHaveBeenCalledWith(rootEl);
    expect(renderMock).toHaveBeenCalledTimes(1);

    vi.doUnmock("react-dom/client");
    rootEl.remove();
  });
});
