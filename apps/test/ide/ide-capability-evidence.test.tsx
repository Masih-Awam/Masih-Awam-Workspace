// @vitest-environment jsdom
import "@testing-library/jest-dom/vitest";
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { IdeFooter } from "../../src/features/ide/IdeFooter";
import { resetSyncStore } from "../../src/store/sync-store";

vi.mock("../../src/lib/project-sync", () => ({
  requestProjectSyncReconcile: vi.fn(),
}));

afterEach(() => {
  cleanup();
  resetSyncStore();
});

describe("IDE metadata evidence labels", () => {
  it("distinguishes last-verified, presence-only, and pinned-pending-admission status", () => {
    render(
      <IdeFooter
        projectId="p1"
        mode="highcode"
        revision={2}
        capabilities={null}
        lspServers={[
          { language: "go", server: "gopls", status: "supported", version: "v0.25.0", active: false, evidence: "last_verified_metadata" },
          { language: "rust", server: "rust-analyzer", status: "supported", version: "0.3.1", active: false, evidence: "owner_pinned_metadata_pending_admission" },
          { language: "typescript", server: "typescript-language-server", status: "supported", version: "4.4.0", active: false, evidence: "host_presence_only" },
        ]}
        activeTab={null}
        cursorPos={{ line: 1, col: 1 }}
      />,
    );
    expect(screen.getByText(/gopls \(last verified\)/)).toBeInTheDocument();
    expect(screen.getByText(/rust-analyzer \(pin pending admission\)/)).toBeInTheDocument();
    expect(screen.getByText(/typescript-language-server \(presence only\)/)).toBeInTheDocument();
  });
});
