// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { GitHubGrantsSection } from "@/components/GitHubGrantsSection";

describe("GitHubGrantsSection", () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it("handles load errors with retry, empty credentials, validation, issue-scoped grant creation, copy, and revoke", async () => {
    let failFirstLoad = true;
    let activeGrant: Record<string, unknown> | null = null;
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText },
      configurable: true,
    });
    Element.prototype.scrollIntoView = vi.fn();

    const fetchMock = vi.fn().mockImplementation((url: string, init?: RequestInit) => {
      if (url.endsWith("/github/grants") && (!init?.method || init.method === "GET")) {
        if (failFirstLoad) {
          failFirstLoad = false;
          return Promise.resolve(new Response(JSON.stringify({ detail: "boom" }), { status: 500 }));
        }
        return Promise.resolve(
          new Response(
            JSON.stringify({
              grants: activeGrant ? [activeGrant] : [],
              credentials: [{ credentialId: "mcp:c1", label: "Agent Key", scope: "owner" }],
            }),
            { status: 200 },
          ),
        );
      }
      if (url.endsWith("/github/grants") && init?.method === "POST") {
        const body = JSON.parse(String(init.body ?? "{}")) as { operation?: string; issueNumber?: number };
        activeGrant = {
          id: "ghg-1",
          actorId: "u1",
          credentialId: "mcp:c1",
          projectId: "proj-1",
          repoId: 42,
          branch: "dev/alice",
          operation: body.operation ?? "issue_close",
          issueNumber: body.issueNumber ?? 64,
          issuedAt: "2026-12-27T00:00:00Z",
          expiresAt: "2026-12-27T00:10:00Z",
        };
        return Promise.resolve(new Response(JSON.stringify(activeGrant), { status: 201 }));
      }
      if (url.endsWith("/github/grants/ghg-1/revoke") && init?.method === "POST") {
        activeGrant = null;
        return Promise.resolve(new Response(JSON.stringify({ revoked: true }), { status: 200 }));
      }
      return Promise.resolve(new Response("{}", { status: 200 }));
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<GitHubGrantsSection projectId="proj-1" branch="dev/alice" localRevision={1} />);
    fireEvent.click(screen.getByRole("button", { name: "Manage" }));

    // 1. Initial load fails -> Retry recovers.
    await waitFor(() => {
      expect(screen.getByRole("alert")).toBeTruthy();
    });
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    await waitFor(() => {
      expect(screen.getByRole("button", { name: /Issue Single-Use Grant/i })).toBeTruthy();
    });

    // 2. Switch operation to issue_close via Select trigger, validate missing issue #, then enter 64.
    const triggers = screen.getAllByRole("combobox");
    fireEvent.click(triggers[1]);
    await waitFor(() => {
      expect(screen.getByText("issue_close")).toBeTruthy();
    });
    fireEvent.click(screen.getByText("issue_close"));

    fireEvent.click(screen.getByRole("button", { name: /Issue Single-Use Grant/i }));
    expect(screen.getByRole("alert").textContent).toContain("valid positive issue number");

    const issueInput = screen.getByLabelText("Issue number");
    fireEvent.change(issueInput, { target: { value: "64" } });
    fireEvent.click(screen.getByRole("button", { name: /Issue Single-Use Grant/i }));

    await waitFor(() => {
      expect(screen.getByText("ghg-1")).toBeTruthy();
      expect(screen.getByText("#64")).toBeTruthy();
    });

    // 3. Copy and Revoke active grant.
    const rowButtons = screen.getByText("ghg-1").closest("li")!.querySelectorAll("button");
    fireEvent.click(rowButtons[0]);
    expect(writeText).toHaveBeenCalledWith("ghg-1");

    fireEvent.click(rowButtons[1]);
    await waitFor(() => {
      expect(screen.queryByText("ghg-1")).toBeNull();
    });
  });

  it("renders empty credentials message when no MCP credentials exist", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(new Response(JSON.stringify({ grants: [], credentials: [] }), { status: 200 })),
    );
    render(<GitHubGrantsSection projectId="proj-1" branch="dev/alice" localRevision={1} />);
    fireEvent.click(screen.getByRole("button", { name: "Manage" }));
    await waitFor(() => {
      expect(screen.getByText(/No active MCP Bearer credentials found/i)).toBeTruthy();
    });
  });

  it("shows error when issuing or revoking a grant fails", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.endsWith("/github/grants") && (!init?.method || init.method === "GET")) {
        return new Response(
          JSON.stringify({
            grants: [
              {
                id: "ghg-1",
                actorId: "u1",
                credentialId: "mcp:c1",
                projectId: "proj-1",
                repoId: 42,
                operation: "commit_push",
                branch: "dev/alice",
                status: "active",
                expiresAt: "2026-12-31T00:00:00Z",
              },
            ],
            credentials: [{ credentialId: "mcp:c1", label: "Builder Agent", scope: "owner" }],
          }),
          { status: 200 },
        );
      }
      if (url.endsWith("/github/grants") && init?.method === "POST") {
        return new Response(JSON.stringify({ detail: "grant_issue_failed" }), { status: 500 });
      }
      if (url.endsWith("/github/grants/ghg-1/revoke") && init?.method === "POST") {
        return new Response(JSON.stringify({ detail: "grant_revoke_failed" }), { status: 500 });
      }
      return new Response("not found", { status: 404 });
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<GitHubGrantsSection projectId="proj-1" branch="dev/alice" localRevision={1} />);
    fireEvent.click(screen.getByRole("button", { name: "Manage" }));
    await waitFor(() => {
      expect(screen.getByRole("button", { name: /Issue Single-Use Grant/i })).toBeTruthy();
    });

    fireEvent.click(screen.getByRole("button", { name: /Issue Single-Use Grant/i }));
    await waitFor(() => {
      expect(screen.getByRole("alert").textContent).toContain("grant_issue_failed");
    });

    const rowButtons = screen.getByText("ghg-1").closest("li")!.querySelectorAll("button");
    fireEvent.click(rowButtons[1]);
    await waitFor(() => {
      expect(screen.getByRole("alert").textContent).toContain("grant_revoke_failed");
    });
  });
});
