import { describe, expect, it } from "vitest";
import {
  buildGitHubOAuthStartUrl,
  requiresDestructiveConfirm,
  syncStateLabel,
} from "@/domain/github";

describe("github domain helpers", () => {
  it("formats sync states in natural English", () => {
    expect(syncStateLabel("unlinked")).toBe("Not linked");
    expect(syncStateLabel("in_sync")).toBe("In sync");
    expect(syncStateLabel("diverged")).toBe("Diverged");
    expect(syncStateLabel("empty_remote")).toBe("Empty remote branch");
  });

  it("detects destructive deletions in diff list", () => {
    expect(requiresDestructiveConfirm(undefined)).toBe(false);
    expect(requiresDestructiveConfirm([{ path: "a.ts", status: "modified" }])).toBe(false);
    expect(requiresDestructiveConfirm([{ path: "a.ts", status: "deleted" }])).toBe(true);
  });

  it("builds safe same-origin OAuth start URLs", () => {
    expect(buildGitHubOAuthStartUrl("/projects/p1")).toBe(
      "/api/v1/github/oauth/start?return_to=%2Fprojects%2Fp1",
    );
    expect(buildGitHubOAuthStartUrl("https://evil.example")).toBe(
      "/api/v1/github/oauth/start?return_to=%2Fprojects",
    );
  });
});
