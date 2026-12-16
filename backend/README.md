# Masih Awam Workspace Backend

Pure Go (`cmd/mawam`, Fiber + GORM) CLI and server bundling the Workspace SPA (`go:embed`), session auth & OIDC SSO, codegen/1-Click Publish, multicall DB connectors, unprivileged OS-isolated runtimes, and the Nexus AI assistant into one binary.

## Architecture

```mermaid
flowchart LR
  B["Browser"] -->|"HTTPS / Same-Origin"| A["mawam (:8787)\nEmbedded SPA + API + OIDC + Codegen"]
  A --> DB[("Primary DB\nSQLite WAL / Postgres / MySQL")]
  A --> S["In-Process sandboxd\nMulticall Connectors + AES-256-GCM Creds"]
  S -->|"DB drivers"| PDB[("Project DBs\nSQLite / Postgres / MySQL / MariaDB")]
  S -->|"bwrap / Landlock / Seatbelt + rlimit"| R["Isolated React & Node.js Runtimes"]
  A -.->|"Optional OIDC + SSE"| N["Masih Awam Nexus"]
```

## Auth & OIDC SSO

```mermaid
sequenceDiagram
  participant B as Browser
  participant A as Workspace (mawam)
  B->>A: POST /api/login {email, password}
  A-->>B: 204 + Set-Cookie mawam_session (HttpOnly, SameSite=Lax)
  B->>A: /api/* (same-origin JSON + cookie)
  A-->>B: SHA-256 session lookup (8h TTL)
  B->>A: /oidc/authorize (PKCE S256)
  A-->>B: Code -> /oidc/token (RS256 ID/access tokens)
```

- **First-boot admin**: created once from `ADMIN_EMAIL` (default `admin@masihawam.com`) and `ADMIN_PASSWORD` / `ADMIN_PASSWORD_FILE` (min 12 chars); if unset, a random password is written to the mode-0600 bootstrap file in the XDG state directory.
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

## Quick Start

```bash
# Build embedded SPA + unified Go CLI from repo root:
npm run build
./bin/mawam doctor
./bin/mawam serve
```

Or run `go -C backend run ./cmd/mawam serve` during backend development.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `MAWAM_HOME` | unset (uses XDG) | Optional single root overriding XDG data/state/config dirs |
| `BIND_HOST` / `PORT` | `127.0.0.1` / `8787` | Listen host & port |
| `ISSUER` | `http://localhost:8787` | Public origin & OIDC issuer (`https://` enables `Secure` cookies) |
| `WEB_DIR` | unset (embedded SPA) | Optional built SPA directory on disk overriding `go:embed` |
| `DB_DRIVER` / `DB_DSN` | `sqlite` / XDG SQLite DB | Primary DB (`sqlite`, `postgres`, `mysql`, `mariadb`) |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD*` | `admin@masihawam.com` / auto | First-boot admin (`*_FILE` overrides env var) |
| `OIDC_CLIENTS*` | none | JSON array of external OIDC clients (`S256` PKCE required) |
| `SANDBOX_DRIVER` | `auto` | OS isolation backend (`auto`, `bwrap`, `landlock`, `seatbelt`, `basic`) |
| `WORKLOAD_REQUIRE_OS_SANDBOX` | `false` | Require `bwrap`, Landlock, or `sandbox-exec` |
| `PROJECT_DB_HOSTS` / `PROJECT_DB_DIR` | none / XDG project-dbs | Sandbox DB host allowlist & SQLite root |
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
golangci-lint run
go test -race ./...
govulncheck ./...
```
