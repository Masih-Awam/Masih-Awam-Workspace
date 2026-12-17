// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

const { mockAssistantApi, mockAssistantStore } = vi.hoisted(() => ({
  mockAssistantApi: {
    configureNexus: vi.fn(),
    startDeviceConnect: vi.fn(),
    pollDeviceConnect: vi.fn(),
  },
  mockAssistantStore: vi.fn(),
}));

vi.mock("@/adapters/assistant-api", () => mockAssistantApi);
vi.mock("@/store/assistant-store", () => ({
  useAssistantStore: (sel: (s: unknown) => unknown) => mockAssistantStore(sel),
}));

import { MarkdownText } from "@/features/assistant/MarkdownText";
import { ConnectPrompt } from "@/features/assistant/AssistantConnectPrompt";

describe("MarkdownText", () => {
  afterEach(cleanup);

  it("renders headings, hr, tables, quotes, tasks, lists, code blocks, inline tokens, and safe links", () => {
    const md = [
      "# Heading 1",
      "## Heading 2",
      "### Heading 3",
      "#### Heading 4",
      "---",
      "| Left | Center | Right |",
      "|:---|:---:|---:|",
      "| **bold** | ~~strike~~ | *em* |",
      "| `#ff00aa` | #abc | [Link](https://example.com) |",
      "| [XSS](javascript:alert(1)) | plain \\| pipe | |",
      "",
      "> Quote line",
      "",
      "- [x] Done task",
      "- [ ] Open task",
      "",
      "- Bullet 1",
      "",
      "1. Ordered 1",
      "",
      "```ts",
      "const x = 1;",
      "```",
    ].join("\n");

    const { container } = render(<MarkdownText text={md} className="custom-md" />);
    expect(screen.getByText("Heading 1")).toBeTruthy();
    expect(screen.getByText("Heading 2")).toBeTruthy();
    expect(screen.getByText("Heading 3")).toBeTruthy();
    expect(screen.getByText("Heading 4")).toBeTruthy();
    expect(container.querySelector("hr")).toBeTruthy();
    expect(container.querySelector("table")).toBeTruthy();
    expect(screen.getByRole("link", { name: "Link" }).getAttribute("href")).toBe("https://example.com/");
    expect(screen.queryByRole("link", { name: "XSS" })).toBeNull();
    expect(screen.getByText(/XSS/)).toBeTruthy();
    expect(screen.getByText("Quote line")).toBeTruthy();
    expect(screen.getByText("Done task")).toBeTruthy();
    expect(screen.getByText("Open task")).toBeTruthy();
    expect(screen.getByText("Bullet 1")).toBeTruthy();
    expect(screen.getByText("Ordered 1")).toBeTruthy();
    expect(screen.getByText("const x = 1;")).toBeTruthy();
  });
});

describe("ConnectPrompt", () => {
  const loadStatus = vi.fn().mockResolvedValue(undefined);

  beforeEach(() => {
    vi.clearAllMocks();
    Object.assign(navigator, {
      clipboard: { writeText: vi.fn().mockResolvedValue(undefined) },
    });
  });

  afterEach(() => {
    vi.useRealTimers();
    cleanup();
  });

  it("renders OAuth redirect link when connectMode is not device", () => {
    mockAssistantStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ status: { configured: true, connected: false, connectMode: "oauth" }, loadStatus }),
    );
    render(
      <MemoryRouter initialEntries={["/projects?x=1"]}>
        <ConnectPrompt />
      </MemoryRouter>,
    );
    const link = screen.getByRole("link", { name: "Connect with Masih Awam Nexus" });
    expect(link.getAttribute("href")).toContain("return_to=");
  });

  it("handles device connect flow: start error, pending -> connected, copy, cancel, denied, expired", async () => {
    mockAssistantStore.mockImplementation((sel: (s: unknown) => unknown) =>
      sel({ status: { configured: true, connected: false, connectMode: "device" }, loadStatus }),
    );

    mockAssistantApi.startDeviceConnect.mockRejectedValueOnce(new Error("Start failed"));
    render(
      <MemoryRouter>
        <ConnectPrompt />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Connect with Masih Awam Nexus" }));
    await waitFor(() => expect(screen.getByRole("alert").textContent).toBe("Start failed"));

    vi.useFakeTimers();
    mockAssistantApi.startDeviceConnect.mockResolvedValue({
      user_code: "ABCD-1234",
      verification_uri: "https://auth.example.com",
      verification_uri_complete: "https://auth.example.com?code=ABCD-1234",
      interval: 2,
    });
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    await act(async () => {
      await Promise.resolve();
    });
    expect(screen.getByText("ABCD-1234")).toBeTruthy();

    // Copy code
    fireEvent.click(screen.getByRole("button", { name: "Copy verification code" }));
    await act(async () => {
      await Promise.resolve();
    });

    // Poll: pending -> connected
    mockAssistantApi.pollDeviceConnect
      .mockResolvedValueOnce({ status: "pending", interval: 2 })
      .mockResolvedValueOnce({ status: "connected" });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2000);
    });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2000);
    });
    expect(loadStatus).toHaveBeenCalledTimes(1);

    // Denied path
    fireEvent.click(screen.getByRole("button", { name: "Connect with Masih Awam Nexus" }));
    await act(async () => {
      await Promise.resolve();
    });
    mockAssistantApi.pollDeviceConnect.mockResolvedValueOnce({ status: "denied" });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2000);
    });
    expect(screen.getByRole("alert").textContent).toContain("cancelled");

    // Expired path
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    await act(async () => {
      await Promise.resolve();
    });
    mockAssistantApi.pollDeviceConnect.mockResolvedValueOnce({ status: "expired" });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2000);
    });
    expect(screen.getByRole("alert").textContent).toContain("expired");

    // Cancel button
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    await act(async () => {
      await Promise.resolve();
    });
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.getByRole("button", { name: "Connect with Masih Awam Nexus" })).toBeTruthy();
  });
});
