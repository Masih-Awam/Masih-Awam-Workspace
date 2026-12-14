# Masih Awam Workspace Backend

Go + Fiber + GORM server serving the Workspace SPA (`apps/dist`), session auth & OIDC SSO, codegen/1-Click Publish, sandboxed database connectors, isolated app runtimes, and the Nexus AI assistant on one origin.

## Architecture

```mermaid
flowchart LR
  B["Browser"] -->|"HTTPS / Same-Origin"| A["app (:8787)\nSPA + API + OIDC + Codegen"]
  A --> DB[("Primary DB\nSQLite WAL / Postgres / MySQL")]
  A -->|"Bearer token (internal)"| S["sandbox (:9000)\nConnectors + AES-256-GCM creds"]
  S -->|"DB drivers"| PDB[("Project DBs\nSQLite / Postgres / MySQL / MariaDB")]
  S -->|"Bearer token (internal)"| R["runner (:9001)\nIsolated React & Node.js runtimes"]
  A -.->|"Optional OIDC + SSE"| N["Masih Awam Nexus"]
```

## Auth & OIDC SSO

```mermaid
sequenceDiagram
  participant B as Browser
  participant A as Workspace (app)
  B->>A: POST /api/login {email, password}
  A-->>B: 204 + Set-Cookie mawam_session (HttpOnly, SameSite=Lax)
  B->>A: /api/* (same-origin JSON + cookie)
  A-->>B: SHA-256 session lookup (8h TTL)
  B->>A: /oidc/authorize (PKCE S256)
  A-->>B: Code -> /oidc/token (RS256 ID/access tokens)
```

- **First-boot admin**: created once from `ADMIN_EMAIL` (default `admin@masihawam.com`) and `ADMIN_PASSWORD` / `ADMIN_PASSWORD_FILE` (min 12 chars); if unset, a random password is generated and logged once.
- **CSRF guard**: mutating `/api/*` routes require `sameOriginJSON` (`Origin` / `Sec-Fetch-Site` + JSON).

## Config & Secret Isolation

```mermaid
flowchart LR
  SP["siteProperty"] --> C{"visibility"}
  C -->|"public"| FE["React ENV_DEFAULTS + dist/env.js + Backend"]
  C -->|"private"| BE["Backend runtime process.env + .env"]
  C -->|"secret"| SEC["Backend runtime process.env only\n(masked in .env, .env.example, env.ts, FE)"]
```

Legacy variables without `visibility` fail closed: secret-like names (`SECRET`, `TOKEN`, `KEY`, `PASSWORD`, `DSN`, `AUTH`, etc.) → `secret`; frontend non-secrets → `public`; backend/fullstack non-secrets → `private`.

## Nexus AI Assistant

```mermaid
sequenceDiagram
  participant B as Browser
  participant A as Workspace (app)
  participant N as Masih Awam Nexus
  B->>A: GET /api/ai/connect
  A-->>B: 303 Nexus /oidc/auth (PKCE + state cookie)
  N-->>A: /api/ai/callback?code=...
  A->>A: Seal tokens (AES-256-GCM + HKDF, local 0600 key) in nexus_links
  B->>A: POST /api/ai/messages
  A->>N: POST /api/chat/messages (Bearer) -> SSE stream
```

## Quick Start

**Local** (requires Go 1.27+ and Node 26 LTS):

```bash
cd apps && npm ci && npm run build
cd ../backend && go run ./cmd/server
```

Open <http://localhost:8787> (do not use a separate Vite dev server port; auth requires the Go server's origin).

**Docker** (distroless `app`, `sandbox`, `runner`; standalone with SQLite by default):

```bash
docker compose pull && docker compose up -d --no-build
# Optional local shared dev DBs (Postgres, MySQL, MariaDB):
docker compose -f compose.shared-dbs.yaml up -d --wait
docker compose -f compose.yaml -f compose.shared.yaml up -d --no-build
```

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `BIND_HOST` / `PORT` | `127.0.0.1` / `8787` | Listen host & port |
| `ISSUER` | `http://localhost:8787` | Public origin & OIDC issuer (`https://` enables `Secure` cookies) |
| `WEB_DIR` | `../apps/dist` | Built React SPA directory |
| `DB_DRIVER` / `DB_DSN` | `sqlite` / `data/masihawam.db` | Primary DB (`sqlite`, `postgres`, `mysql`, `mariadb`) |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD*` | `admin@masihawam.com` / auto | First-boot admin (`*_FILE` overrides env var) |
| `OIDC_CLIENTS*` | none | JSON array of external OIDC clients (`S256` PKCE required) |
| `SANDBOX_URL` / `SANDBOX_TOKEN*` | none | Sandbox endpoint & shared bearer token |
| `PROJECT_DB_HOSTS` / `PROJECT_DB_DIR` | none / `/data/projects` | Sandbox DB host allowlist & SQLite root |
| `NEXUS_URL` / `NEXUS_INTERNAL_URL` | none | Browser & server URLs for Nexus AI (1-way public native PKCE client) |
| `NEXUS_CLIENT_ID` / `NEXUS_TOKEN_KEY*` | `workspace` / auto | Nexus client ID & local AES-256-GCM sealing key (auto-generated `0600` file if unset) |

## API Surface

| Group | Endpoints |
| --- | --- |
| **Auth & OIDC** | `/api/login`, `/api/me`, `/api/logout`, `/.well-known/openid-configuration`, `/oidc/{authorize,login,token,userinfo,jwks,logout}` |
| **Projects & Migrations** | `/api/projects`, `/api/projects/{id}`, `/api/projects/{id}/{publish,migrations,migrations/{migration}/rollback}` |
| **Connectors & Data** | `/api/connectors`, `/api/connectors/{engine}/{install,skip}`, `/api/db/test`, `/api/projects/{id}/{connection,data}` |
| **Runtime** | `/api/runtime/{project}/{start,stop,status,logs}` & `/api/runtime/{project}/*` |
| **AI Assistant** | `/api/ai/{status,connect,callback,disconnect,conversations,messages}` |
| **Health** | `/healthz` |

## Checks

```bash
gofmt -l .
go vet ./...
go test -race ./...
govulncheck ./...
```
