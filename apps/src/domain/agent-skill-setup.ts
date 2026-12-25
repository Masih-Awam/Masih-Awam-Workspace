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
 * to connect to the Workspace Streamable HTTP MCP server using the active 24h Bearer token,
 * download all built-in Agent Skills over HTTP, and verify connectivity without interactive login.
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
    "   - Authentication: Bearer token (valid 24 hours; no browser login or OAuth flow required)",
    `   - Authorization header: \`Authorization: Bearer ${token}\``,
    expiryLine,
    "   - Protocol headers: JSON-RPC 2.0 with `Accept: application/json, text/event-stream`",
    "",
    "2. Install or update the open-standard Agent Skills (`agentskills.io`) directly over HTTP:",
    "   - Do not search the local filesystem or git repositories for skills; always download and overwrite existing skill folders from the Workspace server—even if already installed—so your skills stay up to date with the latest MCP tools and guidelines:",
    `     \`curl -fsSL ${origin}/api/v1/skills/bundle.tar.gz | tar -xz -C <your-agent-skills-directory>\``,
    `   - Or inspect the JSON manifest at \`${origin}/api/v1/skills\` (includes \`masih-awam-workspace/SKILL.md\`, \`masih-awam-workspace/references/project-workflow.md\`, \`README.md\`, and all 16 companion skills).`,
    "   - Follow `masih-awam-workspace/SKILL.md` for all Workspace operations: inspect state before mutating, use semantic MCP tools instead of raw JSON edits, pass `expectedVersion` for optimistic concurrency (re-sync on `409 Conflict`), and require explicit user confirmation before destructive actions (`project_delete` or database migrations).",
    "",
    "3. Verify connectivity (read-only) and report:",
    "   - Immediately call `project_list` and read `workspace://catalogs/stacks`, `workspace://catalogs/widgets`, and `workspace://catalogs/flow-nodes` using the Bearer token above.",
    "   - If `/mcp` returns `401 Unauthorized`, the Bearer token has expired or been revoked; ask the user to open Workspace Settings -> Agent & MCP to generate a fresh 24h Bearer token and share the updated prompt.",
    "   - Keep your final report brief, clear, and scannable using concise bullet points.",
  ].join("\n");
}
