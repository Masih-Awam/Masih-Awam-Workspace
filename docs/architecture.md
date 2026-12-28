# Architecture

## System Topology

```mermaid
flowchart LR
  Browser["Browser"] <--> App["mawam CLI (:8787) · Go + Fiber + Embedded SPA"]
  App --> Sandbox["In-Process Sandbox · sandboxd"]
  Sandbox -->|"Multicall _connector"| Connectors["DB Connectors (Postgres / MySQL / MariaDB / SQLite)"]
  Sandbox -->|"bwrap / Landlock / sandbox-exec + rlimit"| Runtimes["Generated Runtimes (HTML / Vite / Express / NestJS)"]
  App --> AppDB[("App SQLite (WAL) / Postgres")]
  Connectors --> ProjectDB[("Project Databases")]
```

- **One Origin (`:8787`)**: Go serves both the embedded SPA (`apps/dist` / `WEB_DIR`) and `/api/*`, `/oidc/*`, `/api/runtime/*`.
- **Unprivileged OS Isolation**: Project builds, tests, and preview runtimes run directly under Bubblewrap namespaces (`bwrap`), Linux Landlock LSM (`go-landlock`), or macOS Seatbelt (`sandbox-exec`) with strict `prlimit`/`setrlimit` caps.

## Authentication & Session Flow

```mermaid
sequenceDiagram
  participant B as Browser (SPA)
  participant G as Go Server (:8787)
  B->>G: POST /api/login {email, password}
  G-->>B: 204 + Set-Cookie mawam_session (HttpOnly, SameSite=Lax)
  B->>G: GET /api/projects (Cookie)
  G-->>B: 200 JSON
  B->>G: POST /api/projects/:id/codegen (Cookie + Origin check)
  G-->>B: 200 Generated Files
```

- **No JS Tokens**: Session ID is stored in an `HttpOnly` cookie (SHA-256 hashed on server, 8h TTL).
- **CSRF Guard**: Every state-changing `/api/*` endpoint enforces `sameOriginJSON` (`Origin` + `Sec-Fetch-Site`).
- **SSO for External Apps**: OIDC Authorization Code + PKCE (`S256`) at `/oidc/authorize` & `/oidc/token`.

## Security & CSP Boundaries

| Route Prefix | `X-Frame-Options` | Script Policy (`CSP`) | Purpose |
| --- | --- | --- | --- |
| `/` (Studio SPA) | `DENY` | `script-src 'self'` (strict, `frame-src 'self'`) | Studio editor |
| `/api/*` & `/oidc/*` | `DENY` | `default-src 'none'` on IdP | Auth & API |
| `/api/runtime/*` | `SAMEORIGIN` | Unrestricted `https:`, `'unsafe-inline'`, `'unsafe-eval'`, custom fonts/CSS | Live app previews |
| `/api/runtime/_preview-shell` | `SAMEORIGIN` | `sandbox allow-scripts allow-forms`, `connect-src 'none'` (opaque origin) | Isolated `srcdoc` host for Studio preview |

- **Encrypted DB Credentials & SQL Console Safety**: Project DB passwords are encrypted at rest (`AES-256-GCM`) inside the XDG sandbox state directory and never returned to the browser. SQL Console defaults to engine-native read-only transactions (`readOnly: true`), requires explicit confirmation for destructive/multi-statement writes, and redacts inline secret literals in recorded query history.
- **Crash-Consistent Project Persistence**: `FileProjectStore` stages `model.yaml` and `layout.json` under `.revisions/v<N>/` with `fsync` + atomic rename before updating `.revision.json`, recovering cleanly from interrupted writes without losing the last committed revision.
- **Realtime Sync**: Authenticated project/catalog SSE streams carry bounded invalidation metadata, cursors and visible head heartbeats; a cross-process watcher observes committed model, source, and catalog markers. A shared frontend coordinator reconciles authoritative heads/read APIs while preserving drafts and conflicts. See [realtime-sync.md](realtime-sync.md).

## Demand-Driven Loading & Async State Lifecycle

```mermaid
flowchart LR
  V["Visible / Active Feature"] --> L["Lazy Chunk + Scoped Fetch (AbortController)"]
  L --> S["Content-Shaped Skeleton (Initial)"]
  S --> R["Ready / Empty / Error + Retry"]
  R --> RF["Refresh (Keep Valid Data + Sequence Guard)"]
  RF --> P["Pause Nonessential Polls on document.hidden"]
```

| Surface Layer | Rule |
| --- | --- |
| Routes, Heavy Editors & Drawers (`apps/`, `web/`) | `React.lazy` + local `<Suspense>` with `Skeleton` fallbacks; above-the-fold hero/auth stays eager |
| Stores & Async Hooks (`apps/src/store/`, `apps/src/lib/`) | In-flight deduplication, `AbortController`, monotonic generation guards, `useVisibilityPoll` |
| Backend Status & Sync (`backend/internal/github/`) | Defer local tree/audit computation until binding, connection, and repo/installation auth pass |
