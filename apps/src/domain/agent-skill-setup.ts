export interface AgentSkillPromptOptions {
  origin?: string;
  bearerToken?: string;
  expiresAt?: string;
}

const DEFAULT_ORIGIN = "http://localhost:8787";

export function normalizeWorkspaceOrigin(origin?: string): string {
  const trimmed = (origin ?? "").trim().replace(/\/+$/, "");
  return trimmed || DEFAULT_ORIGIN;
}

/**
 * Builds an agent-agnostic setup prompt instructing any standards-compliant AI coding agent
 * to connect to the Workspace Streamable HTTP MCP server using a 24h Bearer token,
 * download and verify the canonical Agent Skills bundle over HTTP, and follow lazy activation
 * and mandatory live research governance without interactive login.
 */
export function buildAgentSkillInstallPrompt(options: AgentSkillPromptOptions = {}): string {
  const origin = normalizeWorkspaceOrigin(options.origin);
  const token = (options.bearerToken ?? "").trim() || "<generate-token-in-workspace-settings>";
  const expiryLine = options.expiresAt
    ? `   - Token expires at: \`${options.expiresAt}\``
    : "   - Token lifetime: 24 hours (1 day)";

  return [
    "Set up Masih Awam Workspace integration in your environment using the Model Context Protocol (MCP) and the Agent Skills open standard:",
    "",
    "1. Register the Workspace MCP server (Streamable HTTP):",
    "   - Server name: `mawam`",
    "   - Transport: Streamable HTTP",
    `   - Endpoint URL: \`${origin}/mcp\``,
    "   - Authentication: Bearer token (valid 24 hours; no browser login or OAuth flow required; store in your client's secure secret store or `MAWAM_MCP_TOKEN` environment variable rather than pasting into chat)",
    `   - Authorization header: \`Authorization: Bearer ${token}\``,
    expiryLine,
    "   - Protocol headers: JSON-RPC 2.0 with `Accept: application/json, text/event-stream`",
    "",
    "2. Install or update the canonical open-standard Agent Skills (`agentskills.io`) directly over HTTP:",
    "   - Do not search the local filesystem or git repositories for skills; always download and verify the bundle checksum (`bundleDigest` / `X-Bundle-SHA256`) from the Workspace server—even if already installed—and remove obsolete managed files atomically:",
    `     \`curl -fsSL ${origin}/api/v1/skills/bundle.tar.gz -o /tmp/mawam-skills.tar.gz && tar -xzf /tmp/mawam-skills.tar.gz -C <your-agent-skills-directory>\``,
    `   - Or inspect the JSON manifest at \`${origin}/api/v1/skills\` (24 canonical skills: \`engineering-constitution/SKILL.md\`, \`masih-awam-workspace/SKILL.md\`, \`masih-awam-workspace/references/project-workflow.md\`, 17 Low-Code/shared companion skills, and 5 High-Code skills, with per-file SHA-256 checksums).`,
    "   - Keep `engineering-constitution/SKILL.md` active; use `skills_route` for metadata-only discovery and `skills_get` on demand. Before any mutation, run `research_fetch` and `research_register_evidence`, pass `expectedVersion` for optimistic concurrency, and require explicit user confirmation before destructive actions (`project_delete` or database migrations).",
    "",
    "3. Verify connectivity (read-only) and report:",
    "   - Immediately call `governance_policy`, `project_list`, and read `workspace://catalogs/stacks`, `workspace://catalogs/widgets`, and `workspace://catalogs/flow-nodes` using the Bearer token above.",
    "   - If `/mcp` returns `401 Unauthorized`, the Bearer token has expired or been revoked; ask the user to open Workspace Settings -> Agent & MCP to generate a fresh 24h Bearer token.",
    "   - Keep your final report brief, clear, and scannable using concise bullet points.",
  ].join("\n");
}
