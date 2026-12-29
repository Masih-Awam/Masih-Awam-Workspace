# Architecture

Layered topology, canonical storage authority, and trust boundaries for Masih Awam Workspace.

![Layered system architecture showing Interfaces, Loopback Runtime, Services and OS Sandbox, Canonical Storage, and external Nexus, GitHub, and OSV boundaries](assets/diagrams/architecture-layers.svg)

## Core Authorities

| Concern | Authority | Notes |
| --- | --- | --- |
| **Low-Code projects** | `model.yaml`, `layout.json`, `.revision.json` | Optimistic concurrency (`ETag` / `409`) |
| **High-Code source** | `source/.revision.json` + committed `treeDigest` | Immutable snapshots |
| **Auth & sessions** | App DB + `HttpOnly` sealed cookie | Nexus OIDC PKCE S256; zero tokens in JS |
| **API mutations** | Same-origin JSON + CSRF guard | RFC 9457 `application/problem+json` errors |
| **Project DBs** | Isolated `_connector` multicall binaries | Browser never opens project DBs directly |
| **Live UI sync** | Metadata-only SSE + authoritative reads | Hidden panels stay lazy |

## Three Compute Lanes

![Three separate compute lanes: Focused dev on agent compute, Project publish on Workspace OS sandbox, and CI/release on GitHub-hosted runners](assets/diagrams/architecture-compute-lanes.svg)

## Security Boundaries

- **Preview isolation:** `/api/v1/runtime/*` runs under strict sandboxed CSP while the Studio SPA enforces `script-src 'self'`.
- **OS isolation:** `bwrap`/Landlock (Linux) and Seatbelt (Intel macOS) fail closed by default.
- **Standards & traceability:** See [Standards Traceability](standards-traceability.md) for RFC 9457, W3C Trace Context, OWASP, and the MCP OAuth 2.1 gap.
