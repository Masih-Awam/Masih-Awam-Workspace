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

### Broker Bearer Contract

- **Default configuration** uses GitHub App Device Flow with the built-in public App client ID; it does not call the centralized broker and does not retain an OIDC ID token in the Workspace session.
- **Broker mode** is enabled only by explicit `GITHUB_CONNECTOR_BROKER_URL` without direct GitHub App credentials. OAuth start, redeem, and revoke requests send `Authorization: Bearer <Nexus ID token>` to the configured broker; token refresh sends no Workspace bearer and authenticates with the stored GitHub refresh token, matching the existing broker client contract. Web and desktop handoffs use the same start/redeem bearer behavior.
- The verified Nexus device ID token (issuer `https://masihawam.com/oidc`, audience `workspace`, stable account UUID `sub`) is the only upstream credential retained by Workspace, and only when broker mode is configured; default GitHub Device Flow stores no Nexus token in the Workspace session. It stays inside the server-side AES-GCM sealed `HttpOnly` session cookie (never JavaScript); focused HTTP tests assert the sealed broker-mode cookie stays below the browser's 4 KiB per-cookie limit. Access and refresh tokens are never persisted: after UserInfo identity verification Workspace performs best-effort revocation of both at the provider revocation endpoint (failures are ignored and do not roll back an already verified login), and the verified ID token is used by the broker only until its provider-issued JWT expiry. Desktop GitHub handoff carries the same bearer only in server-side memory under the existing generation/session transition lock. Local logout does not revoke existing GitHub grants; explicit Disconnect calls the broker revoke endpoint with the same bearer and removes encrypted GitHub credentials.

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
