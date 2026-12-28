# GitHub Integration

Per-user GitHub connection, scoped write grants, and repository synchronization for both Low-Code and High-Code projects.

![Actor-based sequence diagram between Browser, Workspace, and GitHub for Device Flow or OAuth auth, encrypted token storage, write grant approval, and bundle or source sync](assets/diagrams/github-auth-sync.svg)

## Auth Modes

| Mode | Default | Notes |
| --- | --- | --- |
| **GitHub App Device Flow** | Yes | Zero callback URL setup; opens in system browser |
| **Direct GitHub App** | Optional | Self-hosted App credentials |
| **Broker OAuth** | Optional | Explicit opt-in broker configuration |

Tokens are encrypted at rest and never exposed to browser JavaScript or agent prompts.

## Sync Behavior

| Project mode | What syncs | Conflict safety |
| --- | --- | --- |
| **Low-Code** | Portable `mawam-workspace.json` bundle | Explicit conflict review before overwrite |
| **High-Code** | Canonical source revision tree | Atomic commits & branch-switch journal |

## Policy & Limits

- **Permissions:** `Contents` (R/W), `Pull requests` (R/W), `Issues` (R/W), `Checks` (read-only). Never dispatches GitHub Actions workflows.
- **Single-use grants:** Write mutations require an explicit actor/project/operation-bound grant.
- **Recovery:** Interrupted branch switches report `recovery_required` and reconcile in-app. Never delete `.github-sync-journals/`.

Detailed MCP GitHub tool inventory (13 read + 21 write) lives in [`docs/agent-references/mcp-contracts-and-inventory.md`](agent-references/mcp-contracts-and-inventory.md).
