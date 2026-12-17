// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AssistantStatus } from "@/domain/assistant";

const fetchStatus = vi.fn<() => Promise<AssistantStatus>>();
const configureNexus = vi.fn<(nexusUrl: string, clientId?: string) => Promise<AssistantStatus>>();
const listConversations = vi.fn();

vi.mock("@/adapters/assistant-api", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/adapters/assistant-api")>();
  return {
    ...actual,
    fetchStatus: () => fetchStatus(),
    configureNexus: (nexusUrl: string, clientId?: string) => configureNexus(nexusUrl, clientId),
    listConversations: () => listConversations(),
  };
});

const { useAssistantStore } = await import("@/store/assistant-store");
const { AssistantLauncher } = await import("@/features/assistant/AssistantLauncher");

function renderLauncher() {
  return render(
    <MemoryRouter initialEntries={["/projects"]}>
      <AssistantLauncher />
    </MemoryRouter>,
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  listConversations.mockResolvedValue([]);
  useAssistantStore.setState({
    status: null,
    conversations: [],
    activeId: null,
    panelOpen: false,
    error: null,
  });
});

afterEach(() => {
  cleanup();
});

describe("AssistantLauncher floating button and Nexus SSO setup", () => {
  it("keeps the floating AI launcher visible when unconfigured and lets the user configure Nexus SSO", async () => {
    fetchStatus
      .mockResolvedValueOnce({ configured: false, connected: false })
      .mockResolvedValueOnce({
        configured: true,
        connected: false,
        connectMode: "redirect",
        nexusUrl: "https://nexus.example.com",
        clientId: "workspace",
      });
    configureNexus.mockResolvedValue({
      configured: true,
      connected: false,
      connectMode: "redirect",
      nexusUrl: "https://nexus.example.com",
      clientId: "workspace",
    });

    renderLauncher();

    const trigger = await screen.findByRole("button", { name: "Open Masih Awam Assistant" });
    expect(trigger).toBeTruthy();
    fireEvent.click(trigger);

    expect(await screen.findByText("Configure Masih Awam Nexus SSO")).toBeTruthy();

    // Rejects repository links before hitting the API.
    const urlInput = screen.getByLabelText("Nexus server URL");
    fireEvent.change(urlInput, { target: { value: "https://github.com/farismnrr/Masih-Awam-Nexus" } });
    fireEvent.click(screen.getByRole("button", { name: "Save & Continue" }));
    expect(screen.getByRole("alert").textContent).toMatch(/not a repository link/i);
    expect(configureNexus).not.toHaveBeenCalled();

    // Saves valid Nexus server URL and transitions to SSO connect CTA.
    fireEvent.change(urlInput, { target: { value: "https://nexus.example.com" } });
    fireEvent.click(screen.getByRole("button", { name: "Save & Continue" }));

    await waitFor(() => expect(configureNexus).toHaveBeenCalledWith("https://nexus.example.com", "workspace"));
    const connectLink = await screen.findByRole("link", { name: "Connect with Masih Awam Nexus" });
    expect(connectLink.getAttribute("href")).toBe("/api/v1/ai/connect?return_to=%2Fprojects");
  });
});
