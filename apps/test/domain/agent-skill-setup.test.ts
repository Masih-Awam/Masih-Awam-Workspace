import { describe, expect, it } from "vitest";
import { buildAgentSkillInstallPrompt, normalizeWorkspaceOrigin } from "@/domain/agent-skill-setup";

const VENDOR_NAMES = ["claude", "cursor", "windsurf", "copilot", "codex", "gemini"];

describe("buildAgentSkillInstallPrompt", () => {
  it("defaults to OAuth 2.1 / OIDC discovery with HTTP skill bundle", () => {
    const prompt = buildAgentSkillInstallPrompt({
      origin: " https://studio.example.com/// ",
    });
    expect(prompt).toContain("Streamable HTTP");
    expect(prompt).toContain("https://studio.example.com/mcp");
    expect(prompt).toContain("OAuth 2.1 / OIDC");
    expect(prompt).toContain("https://studio.example.com/.well-known/oauth-protected-resource");
    expect(prompt).toContain("https://studio.example.com/.well-known/oauth-authorization-server");
    expect(prompt).toContain("https://studio.example.com/api/v1/skills/bundle.tar.gz");
    expect(prompt).toContain("https://studio.example.com/api/v1/skills");
    expect(prompt).toContain("Install or update");
    expect(prompt).toContain("even if already installed");
    expect(prompt).toContain("Do not search the local filesystem");
    expect(prompt).toContain("masih-awam-workspace/SKILL.md");
    expect(prompt).toContain("masih-awam-workspace/references/project-workflow.md");
    expect(prompt).toContain("README.md");
    expect(prompt).toContain("16 companion skills");
    expect(prompt).toContain("expectedVersion");
    expect(prompt).toContain("project_list");
    expect(prompt).toContain("workspace://catalogs/stacks");
    expect(prompt).toContain("workspace://catalogs/widgets");
    expect(prompt).toContain("workspace://catalogs/flow-nodes");
    expect(prompt).toContain("tailored to your own agent/harness");
    expect(prompt).toContain("bullet points");
    expect(prompt).not.toContain("e.g. `/mcp`");

    const lower = prompt.toLowerCase();
    expect(lower).not.toContain("stdio");
    for (const vendor of VENDOR_NAMES) {
      expect(lower).not.toContain(vendor);
    }
  });

  it("falls back to default origin when omitted or blank", () => {
    expect(normalizeWorkspaceOrigin()).toBe("http://localhost:8787");
    expect(buildAgentSkillInstallPrompt()).toContain("http://localhost:8787/mcp");
    expect(buildAgentSkillInstallPrompt({ origin: "   " })).toContain("http://localhost:8787/api/v1/skills/bundle.tar.gz");
  });
});
