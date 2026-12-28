# Architecture

Masih Awam Workspace is one native Go runtime (`cmd/mawam`) serving the embedded React Studio SPA, authenticated API, OIDC provider/SSO client, MCP server, and OS-isolated workloads on a single loopback origin. Low-Code models and High-Code canonical source are independent authorities that share the same project catalog, sandbox, and realtime invalidation bus.

## System Topology

```mermaid
flowchart LR
  subgraph Clients["Clients (loopback :8787)"]
    Browser["Desktop WebView / Browser SPA"]
    CLI["mawam CLI"]
    Agents["MCP agents / HTTP / stdio"]
  end
  subgraph Runtime["mawam Go runtime"]
    HTTP["Fiber HTTP /api/v1 + /mcp + /oidc"]
    Studio["Studio domain + codegen + dependency graph"]
    Sync["EventBus + ProjectWatcher\nSSE invalidation + heads"]
    Sandbox["sandboxd / execbroker\nconnectors · toolchains · previews"]
  end
  subgraph Storage["Durable authority"]
    AppDB[("App DB: auth, sessions, tokens, history")]
    Files["FileProjectStore + sourcefiles\nmodel/layout/.revision · source revisions"]
    Resources["Independent resource stores\ndependency evidence/audits · reports · handoff · artifacts"]
  end
  Browser --> HTTP
  CLI --> HTTP
  Agents --> HTTP
  HTTP --> Studio
  Studio --> Files
  Studio --> Resources
  Studio --> AppDB
  Sync -. "observes committed markers" .-> Files
  Sync -. "fingerprints" .-> Resources
  HTTP --> Sandbox
  Sandbox -->|"multicall _connector binaries"| ProjectDB[("Project DBs: SQLite / Postgres / MySQL / MariaDB")]
  Sandbox -->|"bwrap / Landlock / Seatbelt + rlimits"| Workloads["Generated runtimes / jobs / previews"]
```

- **One origin (`:8787`)**: `apps/` builds to static assets served with `/api/v1/*`, `/mcp`, `/oidc/*`, `/healthz`, `/openapi.json`, and Scalar `/docs`. There is no second app server or origin.
- **Native desktop**: Wails v3.2.0 shell in nested module `backend/cmd/mawam-desktop` attaches to the verified loopback runtime (HMAC challenge-response, process identity, owner-only metadata) and loads the same Studio origin; details in [desktop.md](desktop.md).
- **OS isolation**: project builds, tests, previews, and managed toolchains execute under `internal/sandboxd` drivers (`bwrap`, Linux Landlock, macOS Seatbelt, or explicit degraded `basic` only when opted out); unsupported strict sandbox fails closed. The app never opens project databases directly.

## Canonical Authority & Realtime Observation

```mermaid
flowchart TD
  M["HTTP / MCP / stdio / UI mutations"] --> C["Atomic canonical commit under project lock"]
  C --> Model["model.yaml + layout.json + .revision.json"]
  C --> Catalog[".catalog.json generation marker"]
  C --> Source["source/.revision.json + committed manifest + treeDigest"]
  C --> Res["Resource files/persistence"]
  C --> P1["Post-commit EventBus publish"]
  Model --> W["ProjectWatcher (subscribed projects, 250ms)"]
  Catalog --> W
  Source --> W
  Res --> W
  W --> P2["Cross-process publish (dedup vs local head/fingerprint)"]
  P1 --> Bus["Bounded EventBus (epoch/cursor, 32-event subscriber buffer)"]
  P2 --> Bus
  Bus --> SSE["Authenticated SSE: connected, project/source/resource/catalog updates, heads, resync_required"]
  SSE --> FE["Shared project/catalog sync coordinator"]
  Heads["GET /api/v1/projects/:project/head"] --> FE
  FE --> Reconcile["Authoritative reads applied only to visible resources"]
  Reconcile --> UI["IDE · Low-Code Studio · catalog · dependency sidebar"]
```

| Domain | Durable authority | Lightweight signal | Consumers |
| --- | --- | --- | --- |
| Low-Code model | `<projects>/<id>/model.yaml`, `layout.json`, `.revision.json`, `.revisions/v<N>/` | model `version` (`project.updated`) | Studio, projects store, Low-Code panels |
| Project catalog | Project directories + `.catalog.json` generation marker | `catalog.updated` (no project IDs) | `subscribeCatalogSync` + `reconcileCatalog` |
| High-Code source | `source/.revision.json` + committed/prepared manifest under `source/.revisions/`, `treeDigest` | `revision`/`treeDigest` (`source.updated`), `sourcefiles.Service.Head` | IDE tree/editor/history/diffs |
| Independent resources | Dependency evidence/audits, report directories, `.handoff.json`, artifact registry | SHA-256 metadata fingerprints (`resource.updated`) | Dependencies sidebar, artifacts, report readers |
| Auth / history | App DB (`sqlite` WAL default, Postgres/MySQL/MariaDB) | Server-side session lookup | API auth, query history, migration journal |

The SSE stream is invalidation metadata only — never file contents, secrets, or another user's project identifiers. Source/model independence is enforced: a model `version` is never compared to a source `revision`; independent resources use durable fingerprints/generations rather than digest ordering. Details, event schema, recovery, and measured evidence are in [realtime-sync.md](realtime-sync.md).

## Authentication, Sessions & OIDC

```mermaid
sequenceDiagram
  participant B as Browser / Desktop WebView
  participant W as Workspace (:8787)
  participant N as Nexus OIDC
  B->>W: GET /api/v1/auth/login?return_to=/projects
  W-->>B: 303 to Nexus + HttpOnly sealed mawam_oidc_tx (state, nonce, PKCE S256)
  N->>W: GET /api/v1/auth/callback?code&state
  W->>W: Verify state, nonce, PKCE, issuer, signature; seal session
  W-->>B: 303 + HttpOnly mawam_sso_session (8h)
  B->>W: GET /api/v1/me and /api/v1/projects (cookie)
  W-->>B: 200 JSON; no tokens in JS or browser storage
  B->>W: POST /api/v1/projects/:id/... (sameOriginJSON + cookie)
  W-->>B: 204/200 Problem Details on error
```

- **Workspace UI sign-in** is Nexus OIDC SSO via the backend BFF (`/api/v1/auth/{status,login,callback,logout}`, `/api/v1/logout`). Legacy local password login/setup routes are removed; the app shows only “Continue with Nexus”. Desktop uses the separate RFC 8252 external-browser handoff (`/api/v1/auth/desktop/*`) with no token pass-through.
- **Built-in OIDC provider** for configured external clients (`OIDC_CLIENTS`): discovery at `/.well-known/openid-configuration`, authorization code + PKCE `S256` at `/oidc/authorize`, RS256 tokens at `/oidc/token`, `/oidc/userinfo`, `/oidc/jwks`, `/oidc/logout`. There is no self-registration; `ADMIN_EMAIL` + `ADMIN_PASSWORD`/`ADMIN_PASSWORD_FILE` optionally seed an initial local user row, and `mawam reset-admin-password` updates it.
- **CSRF / cookie safety**: mutating `/api/v1/*` routes require `sameOriginJSON` (JSON content type and same-origin `Origin` / `Sec-Fetch-Site` enforcement); cookies are `HttpOnly` and `Secure` when `ISSUER` is HTTPS; no browser tokens or credentials in `localStorage`/`sessionStorage`.
- **MCP HTTP** authenticates 24h encrypted `mawam_mcp_*` Bearer tokens (optional project scoping) or an authenticated same-origin session cookie; DCR/PRM OAuth 2.1 discovery endpoints are not enabled (see [mcp-architecture.md](mcp-architecture.md)).

## Security, CSP & Storage Boundaries

| Route prefix | `X-Frame-Options` | CSP / policy | Purpose |
| --- | --- | --- | --- |
| `/` (Studio SPA) | `DENY` (unless explicit `FRAME_ANCESTORS`) | `spaCSP`: `script-src 'self'`, `frame-src 'self'`, no inline scripts | Studio editor |
| `/api/v1/*`, `/mcp`, `/oidc/*`, `/.well-known/*`, `/healthz`, `/openapi.json` | `DENY` | `idpCSP`: `default-src 'none'`, no-store | Auth, API, MCP |
| `/docs` | `DENY` | `docsCSP` scoped for Scalar CDN assets, no-store | Interactive OpenAPI 3.1 explorer |
| `/api/v1/runtime/:project/*` | `SAMEORIGIN` | `runtimeCSP`: `sandbox allow-scripts`, `connect-src 'none'`, opaque origin | Generated backend/preview proxy |

- **Encrypted DB credentials & SQL console safety**: project DB connections (including passwords) are stored encrypted with AES-256-GCM under XDG sandbox state (`connections/`, `connections.key`) and never returned to the browser. SQL Console defaults to engine-native read-only transactions, requires confirmation for destructive/multi-statement writes, and redacts inline secret literals in query history.
- **Crash-consistent project persistence**: `FileProjectStore` stages `model.yaml`/`layout.json` under `.revisions/v<N>/` with `fsync` + atomic rename before updating `.revision.json`; `sourcefiles` commits immutable source revisions with committed markers and tree digests; rejected/conflicting writes publish no events.
- **OWASP/RFC 9457 infrastructure**: RFC 9457 `application/problem+json` errors with W3C `traceparent`/`X-Request-Id`, ISO 8601 UTC timestamps, structured logs, `nosniff`/`no-referrer`/`Permissions-Policy`/`HSTS`/`Cache-Control: no-store` API headers, disabled framework fingerprinting, and bounded request bodies.

## Agent-Owned Compute vs Explicit Execution

```mermaid
flowchart LR
  Dev["Routine edits / focused tests"] --> AC["Agent-owned compute\nsource_checkout or generated export"]
  AC --> Report["Revision-bound AGENT_REPORTED evidence"]
  User["Explicit user request"] --> Pub["Project publication / verification gate"]
  Pub --> Gate["Validation · codegen · build · lint · critical tests · security/browser"]
  Owner["Explicit owner authorization"] --> CI["Owner manual workflow_dispatch"]
  CI --> GH["GitHub-hosted runners\nchecks + AMD64 assets + release"]
```

| Activity | Where it runs | Trigger |
| --- | --- | --- |
| Routine agent tests / typecheck / builds | Agent-owned compute (not Workspace sandbox) | Normal development; focused on the changed behavior |
| Workspace preview, sandbox job, toolchain install, explicit OSV audit | `internal/sandboxd` / `execbroker` | Explicit user/API action only; background sync never invokes these |
| Low-Code 1-Click Publish / HTTP MCP `project_verify_publish` | Project sandbox verifier (HTTP only; stdio is `codegen_only`) | User explicitly requests publication; requires 0 validation errors/warnings, codegen, build/lint, critical tests with meaningful assertions, security/browser gates (coverage diagnostic only) |
| High-Code `source_verify` / `publish` | Server-owned verification pipeline | Explicit request; remains fail-closed on `trusted_evidence_boundary` until an external attestation verifier is provisioned |
| Repository CI & release | GitHub-hosted runners | Only an owner-authorized manual `workflow_dispatch` in `.github/workflows/ci.yml` |

## Demand-Driven Loading & Async State Lifecycle

```mermaid
flowchart LR
  V["Visible / Active Feature"] --> L["Lazy Chunk + Scoped Fetch (AbortController)"]
  L --> S["Content-Shaped Skeleton (Initial)"]
  S --> R["Ready / Empty / Error + Retry"]
  R --> RF["Refresh (Keep Valid Data + Sequence Guard)"]
  RF --> P["Pause Nonessential Polls on document.hidden"]
```

| Surface layer | Rule |
| --- | --- |
| Routes, editors, drawers, optional panels (`apps/`, `web/`) | `React.lazy` + local `<Suspense>` with shared `Skeleton`; above-the-fold hero/auth stays eager |
| Stores, sync coordinator & async hooks (`apps/src/store/`, `apps/src/lib/`) | In-flight dedupe, `AbortController`, monotonic generation/scope guards, per-consumer pending/error states, visibility-aware polling |
| Backend reads & sync (`backend/internal/http/`, `github/`, `syncstate/`) | Bounded summary reads before heavy work, fail-closed authorization, lightweight head/fingerprint reads without tree walks, event handlers never execute workloads |
