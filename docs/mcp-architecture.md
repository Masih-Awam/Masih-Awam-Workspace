# MCP Architecture

AI coding agents connect to Masih Awam Workspace through its native Go **Model Context Protocol (MCP)** server, sharing the same domain engine and validators as the Studio UI.

![Two distinct MCP paths: Streamable HTTP /mcp with Nexus SSO and Bearer/session auth, versus standalone local stdio mawam mcp with OS-user trust and codegen_only mode, both driving the shared domain engine, 116 tools, 15 resources, and 24 Agent Skills](assets/diagrams/mcp-dual-paths.svg)

## Two Transport Paths

| Dimension | Streamable HTTP (`/mcp`) | Local `stdio` (`mawam mcp`) |
| --- | --- | --- |
| **Clients** | Remote/cloud agents, multi-client sessions | Local CLI/IDE agents (Claude, Cursor, Gemini) |
| **Auth** | Workspace Bearer token or session (after Nexus SSO) | Local OS-user trust (no IdP call) |
| **Publish verifier** | Wired to sandbox verifier when enabled | `codegen_only` (never `verified=true`) |
| **OSV audit start** | Requires user-approved `consentId` + `confirm=true` | Fails closed (`consent_required`) |

## Key Safety Guarantees

- **Same engine:** REST and MCP enforce identical validation, auto-layout, and optimistic concurrency (`409 Conflict`).
- **Destructive hints:** High-impact operations mark `destructiveHint: true`; SQL migrations stay Studio-gated.
- **Bundled Agent Skills:** 24 `agentskills.io` playbooks live in `skills/` and load progressively on demand.

Complete inventory of **15 resources**, **117 tools** (83 core + 34 GitHub), **transport-separated parity matrix**, **LC-B01–LC-B12 findings**, and **24 Agent Skills** lives in [`docs/agent-references/mcp-contracts-and-inventory.md`](agent-references/mcp-contracts-and-inventory.md).
