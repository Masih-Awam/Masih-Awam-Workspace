# Architecture

## System Topology

```mermaid
flowchart LR
  Browser["Browser"] <--> App["app (:8787) · Go + Fiber + SPA"]
  App <-- "X-Sandbox-Token (private network)" --> Sandbox["sandbox (:9000) · sandboxd"]
  Sandbox --> Connectors["DB Connectors (Postgres / MySQL / MariaDB / SQLite)"]
  Sandbox --> Runtimes["Generated Runtimes (HTML / Vite / Express / NestJS)"]
  App --> AppDB[("App SQLite (WAL) / Postgres")]
  Connectors --> ProjectDB[("Project Databases")]
```

- **One Origin (`:8787`)**: Go serves both `apps/dist` (SPA) and `/api/*`, `/oidc/*`, `/api/runtime/*`.
- **Zero Direct DB Access from `app`**: All project DB queries, migrations, codegen builds, tests, and live runtimes execute inside `sandbox`.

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

- **Encrypted DB Credentials**: Project DB passwords are encrypted at rest (`AES-256-GCM`) inside `sandbox` and never returned to the browser.
