export interface AgentSkillPromptOptions {
  origin?: string;
}

const DEFAULT_ORIGIN = "http://localhost:8787";

export function normalizeWorkspaceOrigin(origin?: string): string {
  const trimmed = (origin ?? "").trim().replace(/\/+$/, "");
  return trimmed || DEFAULT_ORIGIN;
}

/**
 * Builds a detailed, agent-agnostic setup prompt instructing any standards-compliant
 * AI coding agent to connect to the Workspace Streamable HTTP MCP server via OAuth 2.1 / OIDC,
 * download all built-in Agent Skills over HTTP, guide the user through manual browser sign-in
 * when needed, and report concisely in bullet points.
 */
export function buildAgentSkillInstallPrompt(options: AgentSkillPromptOptions = {}): string {
  const origin = normalizeWorkspaceOrigin(options.origin);

  return [
    "Set up Masih Awam Workspace integration in your environment using the Model Context Protocol (MCP) and the Agent Skills open standard:",
    "",
    "1. Register the Workspace MCP server (Streamable HTTP):",
    "   - Server name: `mawam`",
    "   - Transport: Streamable HTTP",
    `   - Endpoint URL: \`${origin}/mcp\``,
    "   - Authentication: OAuth 2.1 / OIDC (PKCE + Dynamic Client Registration, no static token required)",
    `   - Discovery metadata: \`${origin}/.well-known/oauth-protected-resource\` and \`${origin}/.well-known/oauth-authorization-server\``,
    "   - Protocol headers: JSON-RPC 2.0 with `Accept: application/json, text/event-stream`",
    "",
    "2. Install or update the open-standard Agent Skills (`agentskills.io`) directly over HTTP:",
    "   - Do not search the local filesystem or git repositories for skills; always download and overwrite existing skill folders from the Workspace server—even if already installed—so your skills stay up to date with the latest MCP tools and guidelines:",
    `     \`curl -fsSL ${origin}/api/v1/skills/bundle.tar.gz | tar -xz -C <your-agent-skills-directory>\``,
    `   - Or inspect the JSON manifest at \`${origin}/api/v1/skills\` (includes \`masih-awam-workspace/SKILL.md\`, \`masih-awam-workspace/references/project-workflow.md\`, \`README.md\`, and all 16 companion skills).`,
    "   - Follow `masih-awam-workspace/SKILL.md` for all Workspace operations: inspect state before mutating, use semantic MCP tools instead of raw JSON edits, pass `expectedVersion` for optimistic concurrency (re-sync on `409 Conflict`), and require explicit user confirmation before destructive actions (`project_delete` or database migrations).",
    "",
    "3. Verify connectivity (read-only) and report:",
    "   - If `mawam` is already authenticated, call `project_list` and read `workspace://catalogs/stacks`, `workspace://catalogs/widgets`, and `workspace://catalogs/flow-nodes`.",
    "   - If `mawam` requires interactive OAuth sign-in, stop and give the user a clear, step-by-step guide tailored to your own agent/harness on how to complete authentication (including reloading MCP servers if your harness requires it), then ask them to reply once signed in so verification can finish.",
    "   - Keep your final report brief, clear, and scannable using concise bullet points.",
  ].join("\n");
}
