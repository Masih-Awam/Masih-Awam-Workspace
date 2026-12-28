# Masih Awam Workspace Backend

Pure Go (`cmd/mawam`, Fiber + GORM) CLI and server bundling the Workspace SPA (`go:embed`), Nexus OIDC SSO + built-in OIDC provider, MCP server (HTTP + stdio), codegen/1-Click Publish, multicall DB connectors, dependency provisioning, and an unprivileged OS-isolated workload sandbox (`internal/sandboxd`) into one binary. The optional thin Wails v3.2.0 desktop shell lives in its own nested module `cmd/mawam-desktop/` and reuses the same loopback runtime; the standalone CLI never links Wails/GTK/WebKit.

## Architecture

```mermaid
flowchart LR
  B["Desktop WebView / Browser SPA"] -->|"same-origin :8787"| A["mawam Go runtime\nEmbedded SPA + /api/v1 + /mcp + /oidc"]
  A --> DB[("App DB (SQLite WAL / Postgres / MySQL / MariaDB)\nauth · sessions · tokens · history")]
  A --> FP["FileProjectStore + sourcefiles\nmodel.yaml/layout.json/.revision.json/source"]
  A --> EV["EventBus + ProjectWatcher\nSSE invalidation · cross-process markers"]
  A --> S["internal/sandboxd\nmulticall connectors · credentials · toolchains"]
  S -->|"separate connector processes"| PDB[("Project DBs\nSQLite / Postgres / MySQL / MariaDB")]
  S -->|"bwrap / Landlock / Seatbelt + rlimits"| R["Isolated generated runtimes & checks"]
```

### Authority, Realtime Sync & Compute Boundaries

| Area | Durable authority | Notes |
| --- | --- | --- |
| Low-Code project / catalog | `<projects>/<id>/model.yaml`, `layout.json`, `.revision.json`, `.revisions/`; catalog marker `.catalog.json` | Atomic temp+fsync+rename; OCC `version`; `.catalog.json` generation lets a separate process notify the catalog stream without listing all projects |
| High-Code source | `source/.revision.json` + committed/prepared revision manifests under `source/.revisions/`; `treeDigest` | `sourcefiles.Service.Head` reads committed markers under shared read lock without walking the tree |
| Independent resources | `dependency-data/{evidence,audits}`, `.reports`/`source/.reports`, `source/.handoff.json`, `.execbroker/artifacts/<project>/registry.json` | Lightweight bounded `syncstate` fingerprints (metadata only); events carry hints, never file contents |
| Notifications | `studio.EventBus` (project + catalog, bounded subscriber channels, epoch/cursor) and `ProjectWatcher` polling only subscribed projects at 250ms | `GET /api/v1/projects/:project/head`, `/events`, `/api/v1/catalog/events`; SSE carries invalidation metadata and visible `heads` heartbeats (default 20s), revalidates session access every 5s |
| Agent-owned compute | Agent checkout (`source_checkout`) or exported generated source (`project_export_generated_source`) | Routine agent checks and reports (`AGENT_REPORTED`) run outside the Workspace sandbox; no automatic full suites/coverage |
| Explicit runtime/verification | `sandboxd` / `execbroker` preview, jobs, toolchain install, dependency audits, publish/verify | Only explicit actions run sandbox workloads; High-Code trusted publication remains fail-closed on `trusted_evidence_boundary` |

See [../docs/realtime-sync.md](../docs/realtime-sync.md) and [../docs/architecture.md](../docs/architecture.md).

## Auth, Sessions & OIDC

```mermaid
sequenceDiagram
  participant B as Browser / Desktop WebView
  participant W as Workspace Go server
  participant N as Nexus OIDC provider
  B->>W: GET /api/v1/auth/login?return_to=...
  W-->>B: 303 to Nexus + sealed mawam_oidc_tx cookie (state/nonce/PKCE S256)
  B->>N: Authorize
  N->>W: GET /api/v1/auth/callback?code&state
  W->>N: Token exchange + PKCE/state/nonce/issuer/signature checks
  W-->>B: 303 + HttpOnly mawam_sso_session (AES-256-GCM sealed, 8h)
  B->>W: GET /api/v1/me (cookie)
  W-->>B: 200 user JSON
```

- **Workspace sign-in** uses configured Masih Awam Nexus OIDC SSO (`OIDC_ISSUER` / `NEXUS_OIDC_ISSUER`, public client `workspace`, PKCE `S256`). Legacy local password login, email-check, setup, and change-password routes are removed (`/api/v1/login`, `/api/v1/auth/setup`, etc. return 404/405).
- **Cookies are the only browser credential**: `mawam_sso_session` (and legacy/provider `mawam_session`) are `HttpOnly`; no tokens in JS, `localStorage`, or `sessionStorage`. Mutating `/api/v1/*` routes use `sameOriginJSON` (JSON content type + same-origin `Origin` / `Sec-Fetch-Site`).
- **Optional local admin seed**: `ADMIN_EMAIL` (default `admin@masihawam.com`) + `ADMIN_PASSWORD` / `ADMIN_PASSWORD_FILE` seed an initial local user row on a fresh install (explicit password required; no random bootstrap password is generated). `mawam reset-admin-password` updates that account. This is separate from Nexus SSO sign-in.
- **Built-in OIDC provider** for configured external clients (`OIDC_CLIENTS`): `/.well-known/openid-configuration`, `/oidc/{authorize,token,userinfo,jwks,logout}`, RS256 tokens, PKCE `S256` required.
- **MCP HTTP auth**: 24-hour encrypted `mawam_mcp_*` Bearer tokens (optional project scoping) or authenticated same-origin session cookie; OAuth 2.1 DCR/PRM discovery endpoints are not enabled.
- **Desktop handoff** (`/api/v1/auth/desktop/*`, `/api/v1/github/desktop/*`): RFC 8252 external-browser authorization, single-use server-side transaction bound to the desktop instance/generation; no tokens in URL/JS/native bridge. Full security model in [../docs/desktop.md](../docs/desktop.md).

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `MAWAM_HOME` | unset (XDG dirs) | Single root overriding data/state/config directories |
| `BIND_HOST` / `PORT` | `127.0.0.1` / `8787` | Loopback listen address & single HTTP port |
| `ISSUER` | `http://localhost:8787` | Workspace public origin & local OIDC/MCP issuer (`https://` enables `Secure` cookies) |
| `OIDC_ISSUER` / `NEXUS_OIDC_ISSUER` | `https://masihawam.com/oidc` | Upstream Nexus OIDC issuer for Workspace sign-in (`OIDC_ISSUER` takes precedence) |
| `OIDC_CLIENT_ID` / `OIDC_REDIRECT_URI` | `workspace` / `<ISSUER>/api/v1/auth/callback` | Upstream OIDC client settings (`OIDC_*` takes precedence over legacy `NEXUS_OIDC_*`) |
| `WEB_DIR` | unset (embedded SPA) | Optional built SPA directory overriding `go:embed` |
| `PROJECTS_DIR` | `<data-dir>/workspace-projects` | Durable canonical project/workspace storage |
| `DB_DRIVER` / `DB_DSN` | `sqlite` / `<data-dir>/masihawam.db` | App DB (`sqlite`, `postgres`, `mysql`, `mariadb`) |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD*` | `admin@masihawam.com` / unset | Optional initial local admin seed (`*_FILE` takes precedence) |
| `OIDC_CLIENTS` | none | JSON array of built-in OIDC provider clients (PKCE `S256` required) |
| `SANDBOX_DRIVER` / `WORKLOAD_REQUIRE_OS_SANDBOX` | `auto` / `true` | OS isolation backend (`bwrap`, `landlock`, `seatbelt`, `basic`) and fail-closed requirement; `WORKLOAD_ALLOW_UNSAFE_BASIC=true` is an explicit development opt-out |
| `PROJECT_DB_HOSTS` / `PROJECT_DB_DIR` | none / `<data-dir>/project-dbs` | Sandbox DB host allowlist and SQLite root |
| `SANDBOX_URL` / `SANDBOX_TOKEN*` | none | Optional remote sandbox endpoint and token |

Full environment and CLI options: [../docs/cli-and-env.md](../docs/cli-and-env.md).

## API Surface

All browser routes are under one origin (`/api/v1/*`, `/mcp`, `/oidc/*`, `/healthz`, `/openapi.json`, `/docs`).

| Group | Key endpoints |
| --- | --- |
| **Auth & session** | `GET /api/v1/auth/{status,login,callback}`, `POST /api/v1/auth/logout`, `POST /api/v1/logout`, `GET /api/v1/me`; desktop handoff `/api/v1/auth/desktop/{start,authorize,status,cancel}`; OIDC provider `/oidc/{authorize,token,userinfo,jwks,logout}` and `/.well-known/openid-configuration` |
| **Projects, catalog, SSE & codegen** | `GET/POST /api/v1/projects`, `GET/PUT/DELETE /api/v1/projects/:project`, `GET /api/v1/projects/:project/{events,head}`, `GET /api/v1/catalog/events`, `/publish`, `/codegen`, `/migrations`, `/migrations/:id/rollback`, assets, connections/data/query |
| **High-Code IDE & source** | `/api/v1/projects/:project/files/{tree,content,search,changeset,history,diff,revert}`, `/ide/{snapshots,jobs,preview,lsp,grants,workload,annotations,openapi,sql,media,artifacts,timeline,verify,publish,export.zip}`, `/ide/artifacts` |
| **Dependencies & provisioning** | `/api/v1/projects/:project/dependencies/{graph,explain,diff,audit-preview,audit-consents,audits,evidence,overrides}`, `/api/v1/dependencies/operations*`, `/api/v1/{connectors,toolchains}` |
| **GitHub** | `/api/v1/github/*` OAuth/device/desktop/import/repo routes, `/api/v1/projects/:project/github/*` link/stage/commit/push/pull/branches/recovery/PR/grant routes |
| **MCP** | `POST/GET/DELETE /mcp` (Streamable HTTP) and `mawam mcp` stdio; `/api/v1/mcp/token*` for user Bearer token lifecycle |
| **Runtime & health** | `/api/v1/projects/:project/runtime/{start,stop,status}`, `/api/v1/runtime/:project/*` (runtime CSP proxy), `/api/v1/runtime/identity` challenge-response, `POST /api/v1/runtime/shutdown`, `/healthz`, `/openapi.json`, Scalar `/docs` |
| **Governance & skills** | `/api/v1/governance/policy`, `/api/v1/governance/research/{fetch,evidence}`, `/api/v1/skills*` |

## Quick Start & Checks

```bash
# From repo root after building apps + syncing embedded assets (see README):
go -C backend run ./cmd/mawam serve
# or the built binary:
./bin/mawam doctor && ./bin/mawam serve
```

Desktop shell boundary: `backend/cmd/mawam-desktop` (`go.mod` pins `github.com/wailsapp/wails/v3 v3.2.0`; Linux builds use `-tags production,gtk3` with GTK3 + WebKitGTK 4.1). Shared lifecycle/verification lives in `internal/launch`; packaging scripts live in `scripts/desktop/` and are documented in [../docs/desktop.md](../docs/desktop.md).

Development checks are focused and risk-based; full gates run only on explicit owner request (or inside the owner-authorized manual CI workflow). Never dispatch or rerun CI without that explicit request:

```bash
# Focused examples:
cd backend && go test ./internal/http ./internal/mcpserver

# Full local gates only when the owner explicitly requests final verification:
gofmt -l .          # must be empty
go vet ./...
golangci-lint run
go test -race ./...
govulncheck ./...
```
