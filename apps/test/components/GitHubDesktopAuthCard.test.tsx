// @vitest-environment jsdom
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
  start: vi.fn(),
  poll: vi.fn(),
  cancel: vi.fn(),
  open: vi.fn(),
}));

vi.mock("@/adapters/desktop-api", () => ({
  startDesktopGitHubAuth: (...args: unknown[]) => mocks.start(...args),
  pollDesktopGitHubAuth: (...args: unknown[]) => mocks.poll(...args),
  cancelDesktopGitHubAuth: (...args: unknown[]) => mocks.cancel(...args),
  openExternalUrl: (...args: unknown[]) => mocks.open(...args),
}));

import { GitHubDesktopAuthCard } from "@/components/GitHubDesktopAuthCard";

describe("GitHubDesktopAuthCard", () => {
  afterEach(() => {
    vi.clearAllMocks();
  });

  it("shows waiting/cancel state and completes after browser authorization", async () => {
    mocks.start.mockResolvedValue({ handoffId: "h".repeat(64), browserUrl: "http://localhost:8787/api/v1/github/desktop/authorize?handoff=" + "h".repeat(64) });
    mocks.poll.mockResolvedValue({ status: "pending" });
    mocks.cancel.mockResolvedValue(undefined);
    const onConnected = vi.fn();
    const onCancel = vi.fn();
    render(<GitHubDesktopAuthCard returnTo="/projects" onConnected={onConnected} onCancel={onCancel} />);
    await screen.findByText(/Finish authorizing GitHub in your browser/i);
    fireEvent.click(screen.getByRole("button", { name: /Open browser again/i }));
    expect(mocks.open).toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: /Cancel/i }));
    await waitFor(() => expect(mocks.cancel).toHaveBeenCalledWith("h".repeat(64)));
    expect(onCancel).toHaveBeenCalled();
  });

  it("completes when polling reports complete", async () => {
    mocks.start.mockResolvedValue({ handoffId: "i".repeat(64), browserUrl: "http://localhost:8787/api/v1/github/desktop/authorize?handoff=" + "i".repeat(64) });
    mocks.poll.mockResolvedValue({ status: "complete" });
    const onConnected = vi.fn();
    render(<GitHubDesktopAuthCard returnTo="/projects" onConnected={onConnected} />);
    await waitFor(() => expect(onConnected).toHaveBeenCalledTimes(1));
  });

  it("shows denial error and allows retry", async () => {
    mocks.start.mockResolvedValue({ handoffId: "j".repeat(64), browserUrl: "http://localhost:8787/api/v1/github/desktop/authorize?handoff=" + "j".repeat(64) });
    mocks.poll.mockResolvedValue({ status: "error", error: "access_denied" });
    render(<GitHubDesktopAuthCard returnTo="/projects" onConnected={vi.fn()} />);
    await screen.findByRole("alert");
    expect(screen.getByRole("alert").textContent).toContain("cancelled");
    fireEvent.click(screen.getByRole("button", { name: /Try Again/i }));
    await waitFor(() => expect(mocks.start).toHaveBeenCalledTimes(2));
    await screen.findByRole("alert");
  });
});
