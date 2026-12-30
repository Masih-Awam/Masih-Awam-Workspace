import { describe, expect, it } from "vitest";
import { buildAgentSkillInstallPrompt, normalizeWorkspaceOrigin } from "@/domain/agent-skill-setup";

const VENDOR_NAMES = ["claude", "cursor", "windsurf", "copilot", "codex", "gemini"];

describe("buildAgentSkillInstallPrompt", () => {
  it("embeds the active 24h Bearer token with canonical 24-skill bundle and governance guidance", () => {
    const prompt = buildAgentSkillInstallPrompt({
      origin: " https://studio.example.com/// ",
      bearerToken: "mawam_mcp_testtoken123",
      expiresAt: "2026-12-26T10:00:00.000Z",
    });
    expect(prompt).toContain("Streamable HTTP");
    expect(prompt).toContain("https://studio.example.com/mcp");
    expect(prompt).toContain("Authorization: Bearer mawam_mcp_testtoken123");
    expect(prompt).toContain("2026-12-26T10:00:00.000Z");
    expect(prompt).toContain("no browser login or OAuth flow required");
    expect(prompt).toContain("MAWAM_MCP_TOKEN");
    expect(prompt).not.toContain("oauth-protected-resource");
    expect(prompt).not.toContain("oauth-authorization-server");
    expect(prompt).toContain("https://studio.example.com/api/v1/skills");
    expect(prompt).toContain("bundleDigest");
    expect(prompt).toContain("installerUrl");
    expect(prompt).toContain("installerSha256");
    expect(prompt).toContain("mawam-skills-installer.mjs");
    expect(prompt).toContain("source_workspace_discover");
    expect(prompt).toContain("AGENTS.override.md");
    expect(prompt).not.toContain("tar -xzf");
    expect(prompt).toContain("Install or update");
    expect(prompt).toContain("even if already installed");
    expect(prompt).toContain("Do not search the local filesystem");
    expect(prompt).toContain("engineering-constitution/SKILL.md");
    expect(prompt).toContain("masih-awam-workspace/SKILL.md");
    expect(prompt).toContain("masih-awam-workspace/references/project-workflow.md");
    expect(prompt).toContain("24 canonical skills");
    expect(prompt).toContain("skills_route");
    expect(prompt).toContain("research_fetch");
    expect(prompt).toContain("expectedVersion");
    expect(prompt).toContain("governance_policy");
    expect(prompt).toContain("project_list");
    expect(prompt).toContain("workspace://catalogs/stacks");
    expect(prompt).toContain("workspace://catalogs/widgets");
    expect(prompt).toContain("workspace://catalogs/flow-nodes");
    expect(prompt).toContain("bullet points");
    expect(prompt).not.toContain("e.g. `/mcp`");

    const lower = prompt.toLowerCase();
    expect(lower).not.toContain("stdio");
    for (const vendor of VENDOR_NAMES) {
      expect(lower).not.toContain(vendor);
    }
  });

  it("falls back to default origin and placeholder when omitted or blank", () => {
    expect(normalizeWorkspaceOrigin()).toBe("http://localhost:8787");
    const fallback = buildAgentSkillInstallPrompt();
    expect(fallback).toContain("http://localhost:8787/mcp");
    expect(fallback).toContain("<generate-token-in-workspace-settings>");
    expect(buildAgentSkillInstallPrompt({ origin: "   " })).toContain("http://localhost:8787/api/v1/skills");
  });
});
