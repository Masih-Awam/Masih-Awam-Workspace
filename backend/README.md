# Masih Awam Workspace Backend

Pure Go (`cmd/mawam`, Fiber + GORM) CLI and server bundling the Workspace SPA (`go:embed`), session auth & OIDC SSO, codegen/1-Click Publish, multicall DB connectors, and unprivileged OS-isolated runtimes into one binary. An optional thin Wails v3.2.0 desktop shell lives in its own nested module `cmd/mawam-desktop/` and reuses this exact runtime through the shared loopback origin; the standalone CLI never links Wails/GTK/WebKit.

## Architecture

```mermaid
flowchart LR
  B["Browser"] -->|"HTTPS / Same-Origin"| A["mawam (:8787)\nEmbedded SPA + API + OIDC + Codegen"]
  A --> DB[("Primary DB\nSQLite WAL / Postgres / MySQL")]
  A --> S["In-Process sandboxd\nMulticall Connectors + AES-256-GCM Creds"]
  S -->|"DB drivers"| PDB[("Project DBs\nSQLite / Postgres / MySQL / MariaDB")]
  S -->|"bwrap / Landlock / Seatbelt + rlimit"| R["Isolated React & Node.js Runtimes"]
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

Desktop shell source/module boundary: `backend/cmd/mawam-desktop` (`go.mod` pins `github.com/wailsapp/wails/v3 v3.2.0`; Linux builds use `-tags production,gtk3` with GTK3 + WebKitGTK 4.1). Shared lifecycle/verification lives in `internal/launch`; desktop package/installer scripts live in `scripts/desktop/` and are documented in [../docs/desktop.md](../docs/desktop.md).

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `MAWAM_HOME` | unset (uses XDG) | Optional single root overriding XDG data/state/config dirs |
| `BIND_HOST` / `PORT` | `127.0.0.1` / `8787` | Listen host & port |
| `ISSUER` | `http://localhost:8787` | Local Workspace public origin & local OIDC/MCP provider issuer (`https://` enables `Secure` cookies) |
| `OIDC_ISSUER` / `NEXUS_OIDC_ISSUER` | `https://masihawam.com/oidc` | Upstream Nexus SSO issuer for Workspace sign-in (PKCE `S256`, `workspace` public client; override explicitly for local Nexus dev) |
| `WEB_DIR` | unset (embedded SPA) | Optional built SPA directory on disk overriding `go:embed` |
| `DB_DRIVER` / `DB_DSN` | `sqlite` / XDG SQLite DB | Primary DB (`sqlite`, `postgres`, `mysql`, `mariadb`) |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD*` | `admin@masihawam.com` / auto | First-boot admin (`*_FILE` overrides env var) |
| `OIDC_CLIENTS*` | none | JSON array of external OIDC clients (`S256` PKCE required) |
| `SANDBOX_DRIVER` | `auto` | OS isolation backend (`auto`, `bwrap`, `landlock`, `seatbelt`, `basic`) |
| `WORKLOAD_REQUIRE_OS_SANDBOX` | `false` | Require `bwrap`, Landlock, or `sandbox-exec` |
| `PROJECT_DB_HOSTS` / `PROJECT_DB_DIR` | none / XDG project-dbs | Sandbox DB host allowlist & SQLite root |

## API Surface

| Group | Endpoints |
| --- | --- |
| **Auth & OIDC** | `/api/v1/auth/{status,login,callback,logout}`, desktop handoff `/api/v1/auth/desktop/{start,authorize,status,cancel}`, `/.well-known/openid-configuration`, `/oidc/{authorize,login,token,userinfo,jwks,logout}` |
| **Projects, SSE & Codegen** | `/api/projects`, `/api/projects/{id}`, `/api/v1/projects/{id}/events` (SSE), `/api/projects/{id}/{codegen,publish,migrations,migrations/{migration}/rollback}` |
| **MCP (Streamable HTTP)** | `/mcp` (`POST` JSON-RPC / SSE, `GET` notifications, OAuth 2.1 + PKCE) |
| **Connectors & Data** | `/api/connectors`, `/api/connectors/{engine}/{install,skip}`, `/api/db/test`, `/api/projects/{id}/{connection,data}` |
| **Runtime** | `/api/runtime/{project}/{start,stop,status,logs}` & `/api/runtime/{project}/*` |
| **Health & runtime ownership** | `/healthz` (version/revision headers), challenge-response `/api/v1/runtime/identity`, HMAC-authenticated `POST /api/v1/runtime/shutdown`; mode-`0600`/ACL-verified `mawam.instance.json` (owner, PID+process identity, profile, listener) + serialized `mawam.lock` under XDG/`MAWAM_HOME` state |

## Checks

Run only when the owner explicitly requests final verification (focused tests/typecheck only during development; no numeric coverage gate). Never dispatch or rerun CI unless the owner explicitly asks for that run.

```bash
gofmt -l .
go vet ./...
golangci-lint run
go test -race ./...
govulncheck ./...
```
