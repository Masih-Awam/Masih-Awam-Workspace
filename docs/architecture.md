# Architecture

Layered topology, canonical storage authority, modular-monolith boundaries, and trust boundaries for Masih Awam Workspace.

## Modular Monolith Boundary Map

![Feature-based modular monolith showing lazy frontend features, thin HTTP/MCP transports, cohesive backend feature modules, and shared/platform boundaries](assets/diagrams/modular-monolith.svg)

Masih Awam Workspace remains **one native Go binary + embedded SPA**, organized as a feature-based modular monolith inside the existing monorepo:

- **Frontend:** `apps/src/app` is the composition root (providers + lazy routes). `features/{auth,projects,ide,studio}` own their pages/state/API/domain; `shared/` and existing `components/ui` hold genuinely reused primitives; `domain/` holds pure shared model contracts. Feature cross-imports are limited to `studio -> ide` through public `index.ts`; `scripts/check-boundaries.mjs` rejects deep cross-feature imports, feature->app imports, undeclared edges/cycles, and React/Zustand imports in moved pure domain modules.
- **Backend:** `cmd/*` + `internal/appserver` + `internal/http` compose; `internal/http` (`routes.go` route registration) and `internal/mcpserver` are thin transports sharing application services; cohesive packages remain feature or platform owners (`sourcefiles`/`workspace`, `execbroker`, `codegen`, `github`, `projectdeps`, `publish`, `skills`, `governance`, `oidc`, while `sandboxd`/`sandbox`, connectors, storage, config/security and web embed stay platform). Shared contracts (`domain`, `studio` model, `syncstate`, `toolchain`, `dependency`, `buildinfo`) never import features/transports. The same deterministic checker enforces these directions with zero violations.
- **Development vs production:** `npm run dev` runs a loopback-only Vite dev server with secure same-origin proxy and React Fast Refresh alongside a Go watcher; UI edits never invoke Go build/embed sync/production bundling, Go edits restart only the backend, and skills edits sync only skills. `npm run build` remains the clean production pipeline (incremental app-only TS typecheck -> production SPA -> content-aware SPA/skills sync -> embedded Go binary); default production embed fails closed without synced SPA, while explicit `-tags mawam_dev` clean-checkout dev never embeds placeholders. `npm start` verifies SPA source/output content fingerprints, content-syncs assets, and always runs the cached Go build so deleted/preserved-mtime inputs are never missed.

Full ownership matrix, migration map, build invalidation matrix and before/after benchmark evidence live in [Architecture Module Map](agent-references/architecture-module-map.md). Developer commands and sync safety are in [Development & Build Workflow](development-build.md).

![Development vs production build flow](assets/diagrams/dev-build-flow.svg)

![Layered system architecture showing Interfaces, Loopback Runtime, Services and OS Sandbox, Canonical Storage, and external Nexus, GitHub, and OSV boundaries](assets/diagrams/architecture-layers.svg)

## Core Authorities

| Concern | Authority | Notes |
| --- | --- | --- |
| **Low-Code projects** | `model.yaml`, `layout.json`, `.revision.json` | Optimistic concurrency (`ETag` / `409`) |
| **High-Code source** | `source/.revision.json` + committed `treeDigest` | Immutable snapshots |
| **Auth & sessions** | App DB + `HttpOnly` sealed cookie | Built-in Nexus device pairing (RFC 8628), browser/desktop bound, zero tokens in JS; downstream Workspace OIDC provider retained |
| **API mutations** | Same-origin JSON + CSRF guard | RFC 9457 `application/problem+json` errors |
| **Project DBs** | Isolated `_connector` multicall binaries | Browser never opens project DBs directly |
| **Live UI sync** | Metadata-only SSE + authoritative reads | Hidden panels stay lazy |

## Three Compute Lanes

![Three separate compute lanes: Focused dev on agent compute, Project publish on Workspace OS sandbox, and CI/release on GitHub-hosted runners](assets/diagrams/architecture-compute-lanes.svg)

## Security Boundaries

- **Preview isolation:** `/api/v1/runtime/*` runs under strict sandboxed CSP while the Studio SPA enforces `script-src 'self'`.
- **OS isolation:** `bwrap`/Landlock (Linux) and Seatbelt (Intel macOS) fail closed by default.
- **Standards & traceability:** See [Standards Traceability](standards-traceability.md) for RFC 9457, W3C Trace Context, OWASP, and the MCP OAuth 2.1 gap.
